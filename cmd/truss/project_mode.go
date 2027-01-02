// 本文件（project_mode.go）：`truss project mode` 与开发模式写入共用 helper（v2-23，0116）。
//
// 职责：机械更新 project.json#developmentMode 与根 AGENTS.md 托管块；framework 缺
// architecture.json、embedded 缺 embed.json 时写预设；不静默改已有 workflow。项目初始化
// （project init -mode、新项目 --mode + 外部模板）可通过 EnsureModeScaffold 补齐 default
// workflow 必需节点，使生成的项目立即满足 MODE-003 / embedded 边界检查 / governance 的
// mode-boundary（GOV-001/GOV-002）。写入失败会回滚本次已写文件。
// 规则/模板组合在 twc/project 与 internal/services/projecttemplates，CLI 只做选择与安全写入。
//
// truss: v2.7.12-alpha

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/services/projecttemplates"
	"github.com/TimeOoout/truss/twc/project"
)

const usageProjectModeLine = "用法: truss project mode <framework|embedded|governance> [项目目录]"

// frameworkGateBuiltins 是 MODE-003 要求 framework default workflow 必须包含的 builtin 节点。
var frameworkGateBuiltins = []string{"arch-check", "decision-gate", "review-gate"}

// frameworkWorkflowBuiltins 是 framework 预设 default workflow 的节点顺序（入口 + 记录/索引校验 + 门禁）。
var frameworkWorkflowBuiltins = []string{"project-check", "arch-check", "records-validate", "index-check", "decision-gate", "review-gate"}

// embeddedGateBuiltins 是 embedded 模式 default workflow 必需的边界检查 builtin 节点。
var embeddedGateBuiltins = []string{"mode-boundary"}

// embeddedWorkflowBuiltins 是 embedded 预设 default workflow 的节点顺序。
var embeddedWorkflowBuiltins = []string{"project-check", "mode-boundary"}

// governanceGateBuiltins 是 governance 模式 default workflow 必需的边界检查 builtin 节点
// （architecture.json#governance.forbidTrussRuntime=true 时由它执行 GOV-002；未配置时直接通过）。
var governanceGateBuiltins = []string{"mode-boundary"}

// governanceWorkflowBuiltins 是 governance 预设 default workflow 的节点顺序。
var governanceWorkflowBuiltins = []string{"project-check", "mode-boundary"}

func isConcreteDevelopmentMode(mode string) bool {
	switch project.NormalizeDevelopmentMode(mode) {
	case project.DevelopmentModeFramework, project.DevelopmentModeEmbedded, project.DevelopmentModeGovernance:
		return true
	default:
		return false
	}
}

// runProjectMode 处理 `truss project mode <mode> [dir]`：改 project.json、AGENTS 托管块，
// framework 缺 architecture.json、embedded 缺 embed.json 时写预设；不改已有 workflow，并打印后续同步提示。
func runProjectMode(args []string) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Fprintln(os.Stderr, usageProjectModeLine)
		return 0
	}
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprintln(os.Stderr, usageProjectModeLine)
		return 2
	}
	mode := project.NormalizeDevelopmentMode(args[0])
	if !isConcreteDevelopmentMode(mode) {
		fmt.Fprintf(os.Stderr, "truss project mode: 非法开发模式 %q（可用: %s）\n", args[0], strings.Join(project.DevelopmentModes(), " / "))
		return 2
	}
	dir := "."
	if len(args) == 2 {
		dir = args[1]
	}
	pjDir, err := project.FindProjectRoot(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss project mode:", err)
		return 1
	}
	root := filepath.Dir(pjDir)
	res, err := applyProjectMode(root, mode, modeApplyOptions{TrussVersion: version})
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss project mode:", err)
		return 1
	}
	printProjectModeResult(os.Stdout, root, mode, res)
	return 0
}

type modeApplyOptions struct {
	// EnsureModeScaffold 在 framework/embedded/governance 模式下补齐 default workflow 的必需节点
	// （仅用于新建/初始化项目；已有项目的 `truss project mode` 不重写 workflow）。
	EnsureModeScaffold bool
	// TrussVersion 写入 embedded 模式的 embed.json 版本 pin；空值写 dev。
	TrussVersion string
	// SkipAgents 为 true 时不动 AGENTS.md（--agents 自定义文件原样复制场景）。
	SkipAgents bool
}

type modeApplyResult struct {
	ProjectName         string
	AgentsUpdated       bool
	ArchitectureCreated bool
	ArchitectureExists  bool
	ArchitectureMode    string
	ArchitectureReadErr bool
	EmbedCreated        bool
	EmbedExists         bool
	WorkflowExists      bool
	WorkflowUpdated     bool
	MissingGates        []string
}

type modeFileWrite struct {
	rel string
	raw []byte
}

// applyProjectMode 把 mode 机械写入 root/truss.project/project.json 与根 AGENTS.md 托管块。
// 保留 project.json 其它字段与 AGENTS.md 块外内容；framework 缺 architecture.json、
// embedded 缺 embed.json 时写预设。
func applyProjectMode(root, mode string, opts modeApplyOptions) (modeApplyResult, error) {
	var res modeApplyResult
	mode = project.NormalizeDevelopmentMode(mode)
	if !isConcreteDevelopmentMode(mode) {
		return res, fmt.Errorf("非法开发模式 %q（可用: %s）", mode, strings.Join(project.DevelopmentModes(), " / "))
	}
	const pjRel = "truss.project/project.json"
	rawProject, err := safeReadExistingFile(root, pjRel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return res, fmt.Errorf("找不到 %s（不是 Truss 项目）", filepath.Join(root, filepath.FromSlash(pjRel)))
		}
		return res, fmt.Errorf("读取 project.json 失败: %w", err)
	}
	spec, vs := project.ParseProjectSpec(rawProject)
	if spec == nil {
		return res, fmt.Errorf("project.json 解析失败: %v", vs)
	}
	res.ProjectName = spec.Name
	newProjectJSON, err := withDevelopmentMode(rawProject, mode)
	if err != nil {
		return res, err
	}
	writes := []modeFileWrite{{rel: pjRel, raw: newProjectJSON}}

	if !opts.SkipAgents {
		const agentsRel = "AGENTS.md"
		oldAgents, aerr := safeReadExistingFile(root, agentsRel)
		if aerr != nil && !errors.Is(aerr, os.ErrNotExist) {
			return res, fmt.Errorf("读取 AGENTS.md 失败: %w", aerr)
		}
		managed := projecttemplates.ComposeAgents(agentBaseTemplate(), agentOverlayTemplate(mode), spec.Name)
		newAgents, uerr := projecttemplates.UpsertAgentsBlock(string(oldAgents), managed)
		if uerr != nil {
			return res, fmt.Errorf("AGENTS.md: %w", uerr)
		}
		writes = append(writes, modeFileWrite{rel: agentsRel, raw: newAgents})
		res.AgentsUpdated = true
	}

	const archRel = "truss.project/architecture.json"
	oldArch, archErr := safeReadExistingFile(root, archRel)
	if archErr != nil && !errors.Is(archErr, os.ErrNotExist) {
		return res, fmt.Errorf("读取 architecture.json 失败: %w", archErr)
	}
	res.ArchitectureExists = archErr == nil
	if res.ArchitectureExists {
		var arch struct {
			Mode string `json:"mode"`
		}
		if jerr := json.Unmarshal(oldArch, &arch); jerr != nil {
			res.ArchitectureReadErr = true
		} else {
			res.ArchitectureMode = project.NormalizeDevelopmentMode(arch.Mode)
		}
	} else if mode == project.DevelopmentModeFramework {
		writes = append(writes, modeFileWrite{rel: archRel, raw: []byte(projecttemplates.FrameworkArchitectureJSON)})
		res.ArchitectureCreated = true
	}

	const embedRel = "truss.project/embed.json"
	_, embedErr := safeReadExistingFile(root, embedRel)
	if embedErr != nil && !errors.Is(embedErr, os.ErrNotExist) {
		return res, fmt.Errorf("读取 embed.json 失败: %w", embedErr)
	}
	res.EmbedExists = embedErr == nil
	if mode == project.DevelopmentModeEmbedded && !res.EmbedExists {
		writes = append(writes, modeFileWrite{rel: embedRel, raw: projecttemplates.EmbedDefaultConfigJSON(opts.TrussVersion)})
		res.EmbedCreated = true
	}

	const wfRel = "truss.project/workflows/default.json"
	oldWf, wfErr := safeReadExistingFile(root, wfRel)
	if wfErr != nil && !errors.Is(wfErr, os.ErrNotExist) {
		return res, fmt.Errorf("读取 default workflow 失败: %w", wfErr)
	}
	res.WorkflowExists = wfErr == nil
	if opts.EnsureModeScaffold {
		newWf, werr := ensureModeWorkflow(oldWf, res.WorkflowExists, mode)
		if werr != nil {
			return res, werr
		}
		if !res.WorkflowExists || !bytes.Equal(newWf, oldWf) {
			writes = append(writes, modeFileWrite{rel: wfRel, raw: newWf})
			res.WorkflowUpdated = true
		}
	} else {
		res.MissingGates = missingModeBuiltins(oldWf, res.WorkflowExists, mode)
	}

	if err := writeProjectFilesWithRollback(root, writes); err != nil {
		return res, err
	}
	return res, nil
}

// writeProjectFilesWithRollback 依次安全写入文件；任一失败时回滚本次已写入的文件。
func writeProjectFilesWithRollback(root string, writes []modeFileWrite) error {
	type snapshot struct {
		rel     string
		existed bool
		raw     []byte
	}
	snaps := make([]snapshot, 0, len(writes))
	for _, w := range writes {
		old, err := safeReadExistingFile(root, w.rel)
		existed := err == nil
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("读取 %s 失败: %w", w.rel, err)
		}
		snaps = append(snaps, snapshot{rel: w.rel, existed: existed, raw: old})
	}
	rollback := func(done int) {
		for i := done - 1; i >= 0; i-- {
			s := snaps[i]
			if s.existed {
				_ = safeWriteExistingTree(root, s.rel, s.raw, 0o644)
			} else {
				_ = safeRemoveIfSafe(root, s.rel)
			}
		}
	}
	for i, w := range writes {
		if err := safeWriteExistingTree(root, w.rel, w.raw, 0o644); err != nil {
			rollback(i)
			return fmt.Errorf("写入 %s 失败: %w", w.rel, err)
		}
	}
	return nil
}

// withDevelopmentMode 在保留 project.json 所有其它字段的前提下设置 developmentMode。
// 键顺序由 encoding/json 对 map 的稳定排序决定，重复执行结果幂等。
func withDevelopmentMode(raw []byte, mode string) ([]byte, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("project.json 解析失败: %w", err)
	}
	if obj == nil {
		return nil, errors.New("project.json 顶层必须是对象")
	}
	modeRaw, err := json.Marshal(mode)
	if err != nil {
		return nil, err
	}
	obj["developmentMode"] = modeRaw
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// ensureModeWorkflow 在 framework/embedded/governance 新项目初始化时确保 default workflow 含必需节点：
// 不存在时写对应模式预设；存在时保留原有节点与 inputs/description，仅在末尾串接缺失节点。
func ensureModeWorkflow(raw []byte, existed bool, mode string) ([]byte, error) {
	if !existed {
		preset, ok := modeDefaultWorkflowJSON(mode)
		if !ok {
			return nil, fmt.Errorf("模式 %q 没有 default workflow 预设", mode)
		}
		if _, vs := project.ParseWorkflowDAG([]byte(preset)); len(vs) != 0 {
			return nil, fmt.Errorf("内置 %s default workflow 非法: %v", mode, vs)
		}
		return []byte(preset), nil
	}
	dag, vs := project.ParseWorkflowDAG(raw)
	if dag == nil {
		return nil, fmt.Errorf("default workflow 解析失败: %v", vs)
	}
	for _, v := range vs {
		if v.Severity == project.SeverityError {
			return nil, fmt.Errorf("default workflow 校验失败: %v", v)
		}
	}
	present := map[string]bool{}
	ids := map[string]bool{}
	for _, n := range dag.Nodes {
		if strings.TrimSpace(n.Builtin) != "" {
			present[n.Builtin] = true
		}
		ids[n.ID] = true
	}
	last := ""
	if len(dag.Nodes) > 0 {
		last = dag.Nodes[len(dag.Nodes)-1].ID
	}
	added := false
	for _, builtin := range modeWorkflowBuiltins(mode) {
		if present[builtin] {
			continue
		}
		id := builtin
		for ids[id] || id == last {
			id += "-node"
		}
		node := project.WorkflowNode{ID: id, Builtin: builtin}
		if last != "" {
			node.After = []string{last}
		}
		dag.Nodes = append(dag.Nodes, node)
		present[builtin] = true
		ids[id] = true
		last = id
		added = true
	}
	if !added {
		return raw, nil
	}
	out, err := json.MarshalIndent(dag, "", "  ")
	if err != nil {
		return nil, err
	}
	out = append(out, '\n')
	if _, vs := project.ParseWorkflowDAG(out); len(vs) != 0 {
		return nil, fmt.Errorf("补齐 %s 必需节点后的 default workflow 非法: %v", mode, vs)
	}
	return out, nil
}

// modeDefaultWorkflowJSON 返回 framework/embedded/governance 的内置 default workflow 预设。
func modeDefaultWorkflowJSON(mode string) (string, bool) {
	switch mode {
	case project.DevelopmentModeFramework, project.DevelopmentModeEmbedded, project.DevelopmentModeGovernance:
		return projecttemplates.DefaultWorkflowJSONForMode(mode), true
	default:
		return "", false
	}
}

// modeWorkflowBuiltins 返回初始化时需补齐的节点（framework 含入口与记录/索引校验，
// embedded/governance 含入口与 mode-boundary 边界检查）。
func modeWorkflowBuiltins(mode string) []string {
	switch mode {
	case project.DevelopmentModeEmbedded:
		return embeddedWorkflowBuiltins
	case project.DevelopmentModeGovernance:
		return governanceWorkflowBuiltins
	default:
		return frameworkWorkflowBuiltins
	}
}

// modeGateBuiltins 返回 project mode 仅提示、不自动重写已有 workflow 的必需门禁/边界节点。
func modeGateBuiltins(mode string) []string {
	switch mode {
	case project.DevelopmentModeEmbedded:
		return embeddedGateBuiltins
	case project.DevelopmentModeGovernance:
		return governanceGateBuiltins
	default:
		return frameworkGateBuiltins
	}
}

// missingModeBuiltins 返回 default workflow 缺少的 framework 门禁 / embedded/governance 边界节点。
func missingModeBuiltins(raw []byte, existed bool, mode string) []string {
	required := modeGateBuiltins(mode)
	missing := make([]string, 0, len(required))
	if !existed {
		return append(missing, required...)
	}
	dag, _ := project.ParseWorkflowDAG(raw)
	if dag == nil {
		return append(missing, required...)
	}
	present := map[string]bool{}
	for _, n := range dag.Nodes {
		if strings.TrimSpace(n.Builtin) != "" {
			present[n.Builtin] = true
		}
	}
	for _, b := range required {
		if !present[b] {
			missing = append(missing, b)
		}
	}
	return missing
}

// printProjectModeResult 打印 `truss project mode` 的结果与后续同步提示。
func printProjectModeResult(w io.Writer, root, mode string, res modeApplyResult) {
	fmt.Fprintf(w, "已更新开发模式为 %s: %s\n", mode, filepath.Join(root, "truss.project", "project.json"))
	if res.AgentsUpdated {
		fmt.Fprintf(w, "已同步 AGENTS.md 托管块（块外内容保留）: %s\n", filepath.Join(root, "AGENTS.md"))
	}
	switch {
	case res.ArchitectureCreated:
		fmt.Fprintf(w, "已写入 framework 架构预设: %s\n", filepath.Join(root, "truss.project", "architecture.json"))
	case res.ArchitectureExists && mode == project.DevelopmentModeFramework:
		if res.ArchitectureReadErr {
			fmt.Fprintln(w, "注意: architecture.json 无法解析，未改动；请先修复（ARCH-000/MODE-002）后重跑 project check。")
		} else if res.ArchitectureMode != project.DevelopmentModeFramework {
			fmt.Fprintf(w, "注意: architecture.json 的 mode 为 %q，与 framework 不一致；需手工同步后重跑 project check（MODE-002）。\n", res.ArchitectureMode)
		} else {
			fmt.Fprintln(w, "architecture.json 已存在且 mode 一致（未改动）。")
		}
	case res.ArchitectureExists:
		if res.ArchitectureMode != "" && res.ArchitectureMode != mode {
			fmt.Fprintf(w, "提示: 已保留 architecture.json（mode=%q），非 framework 模式下按需手工同步。\n", res.ArchitectureMode)
		}
	}
	if mode == project.DevelopmentModeEmbedded {
		switch {
		case res.EmbedCreated:
			fmt.Fprintf(w, "已写入 embedded 配置预设: %s\n", filepath.Join(root, "truss.project", "embed.json"))
		case res.EmbedExists:
			fmt.Fprintln(w, "embed.json 已存在（未改动）；请核对 trussVersion 与 dataDir。")
		}
	}
	if mode == project.DevelopmentModeFramework || mode == project.DevelopmentModeEmbedded || mode == project.DevelopmentModeGovernance {
		switch {
		case res.WorkflowUpdated:
			switch mode {
			case project.DevelopmentModeEmbedded:
				fmt.Fprintln(w, "已为 default workflow 补齐 embedded 边界检查节点（project-check → mode-boundary）。")
			case project.DevelopmentModeGovernance:
				fmt.Fprintln(w, "已为 default workflow 补齐 governance 边界检查节点（project-check → mode-boundary）。")
			default:
				fmt.Fprintln(w, "已为 default workflow 补齐 framework 门禁节点（project-check → arch-check → records-validate → index-check → decision-gate → review-gate）。")
			}
		case !res.WorkflowExists:
			switch mode {
			case project.DevelopmentModeEmbedded:
				fmt.Fprintln(w, "注意: default workflow 不存在；请在 truss.project/workflows/default.json 补齐 mode-boundary 节点，否则不会执行嵌入边界检查。")
			case project.DevelopmentModeGovernance:
				fmt.Fprintln(w, "注意: default workflow 不存在；请在 truss.project/workflows/default.json 补齐 mode-boundary 节点，否则 governance 边界检查（GOV-001/GOV-002）不会执行。")
			default:
				fmt.Fprintln(w, "注意: default workflow 不存在；请在 truss.project/workflows/default.json 补齐门禁节点，否则 MODE-003 失败。")
			}
		case len(res.MissingGates) > 0:
			if mode == project.DevelopmentModeEmbedded || mode == project.DevelopmentModeGovernance {
				fmt.Fprintf(w, "需补的 default workflow 节点: %s（project mode 不会自动改已有 workflow；请手工补齐后重跑 default workflow）。\n", strings.Join(res.MissingGates, "、"))
			} else {
				fmt.Fprintf(w, "需补的 default workflow 门禁节点: %s（project mode 不会自动改已有 workflow；请手工补齐后重跑 project check，否则 MODE-003 失败）。\n", strings.Join(res.MissingGates, "、"))
			}
		default:
			switch mode {
			case project.DevelopmentModeEmbedded:
				fmt.Fprintln(w, "default workflow 已包含 mode-boundary 节点（未改动）。")
			case project.DevelopmentModeGovernance:
				fmt.Fprintln(w, "default workflow 已包含 mode-boundary 节点（未改动）。")
			default:
				fmt.Fprintln(w, "default workflow 已包含 framework 必需门禁节点（未改动）。")
			}
		}
	}
	fmt.Fprintln(w, "后续需手动同步（truss project mode 不会自动改 workflow/架构/嵌入配置/schema）：")
	fmt.Fprintln(w, "  - workflow：framework 的 default workflow 需含 arch-check / decision-gate / review-gate 三个 builtin 节点（MODE-003），并按需启用 records-validate / index-check 等。")
	fmt.Fprintln(w, "  - 架构：framework 需保持 truss.project/architecture.json#mode 与 developmentMode 一致，且 truss.project/architecture.json 保留在 sensitivePaths 与 decisionPaths（MODE-002）。")
	fmt.Fprintln(w, "  - 嵌入：embedded 的 default workflow 需含 mode-boundary 节点，并保持 truss.project/embed.json 的 trussVersion/dataDir/port/lifecycle 与宿主一致（EMBED-002；EMBED-001 检查宿主 import 边界）。")
	fmt.Fprintln(w, "  - 边界：governance 的 default workflow 需含 mode-boundary 节点；在 architecture.json 配置 governance.forbidTrussRuntime=true 时由 GOV-002 禁止生产代码引入 Truss 运行时/SDK（未配置时直接通过，插件只用于开发/CI）。")
	fmt.Fprintln(w, "  - 记录：模式迁移在当前 write round 先写 accepted 的 .devnote/ 决策记录（旧模式→新模式、影响范围、迁移计划）并运行 index-build，再按 CR 流程完成独立评审与验收（DEC-*/REV-*）。")
	fmt.Fprintln(w, "  - 验证：truss project check . 与 truss run -workflow default .")
}
