// 本文件（projecttemplates.go）：新项目/工作区治理骨架的生成核心（0112 slice 4b）。
//
// 内嵌资产（AGENTS 模板、workflow 模板）由调用方传入，服务只做选择、渲染与校验；
// CLI 仍负责参数、输出、文件系统安全写入。
//
// truss: v2.7.12-alpha

package projecttemplates

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/contract/records"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

// DefaultWorkflowJSON 是最小 default workflow 预设（只运行 project-check），供
// `truss workflow add default` 与既有调用/测试使用；新项目按开发模式使用
// DefaultWorkflowJSONForMode（governance 也会串联 mode-boundary）。
const DefaultWorkflowJSON = `{
  "schemaVersion": "twc/v1",
  "description": "新项目默认 workflow：只运行 project-check 校验项目契约；项目成长后可改用 dev-workflow 模板或按需加入 go-test 等节点。",
  "nodes": [
    {"id": "project-check", "builtin": "project-check"}
  ]
}
`

// GovernanceDefaultWorkflowJSON 是 governance 模式新项目的 default workflow 预设（CR-399）：
// project-check 之后运行 mode-boundary。没有 architecture.json/governance 配置时该 builtin
// 直接通过；配置 governance.forbidTrussRuntime=true 时执行 GOV-001/GOV-002（0116 §五）。
const GovernanceDefaultWorkflowJSON = `{
    "schemaVersion": "twc/v1",
    "description": "governance 模式默认 workflow：项目契约 → 开发模式边界检查（未配置 architecture.json/governance 时直接通过；配置 forbidTrussRuntime 时执行 GOV-001/GOV-002）。",
    "nodes": [
      {"id": "project-check", "builtin": "project-check"},
      {"id": "mode-boundary", "builtin": "mode-boundary", "after": ["project-check"]}
  ]
}
`

// FrameworkDefaultWorkflowJSON 是 framework 模式新项目的 default workflow 预设（0116）。
// 保留 project-check 作为入口，并串联 v2-24/v2-25 要求的门禁 builtin 节点，保证
// framework 新项目生成后立即通过 project.CheckProjectDir 的 MODE-003 校验。
const FrameworkDefaultWorkflowJSON = `{
    "schemaVersion": "twc/v1",
    "description": "framework 模式默认 workflow：项目契约 → 架构检查 → 插件 schema/文档检查 → 记录/索引校验 → 决策记录门禁 → 大改 CR 门禁。",
    "nodes": [
      {"id": "project-check", "builtin": "project-check"},
      {"id": "arch-check", "builtin": "arch-check", "after": ["project-check"]},
      {"id": "plugin-check", "builtin": "plugin-check", "after": ["arch-check"]},
      {"id": "records-validate", "builtin": "records-validate", "after": ["plugin-check"]},
      {"id": "index-check", "builtin": "index-check", "after": ["records-validate"]},
      {"id": "decision-gate", "builtin": "decision-gate", "after": ["index-check"]},
      {"id": "review-gate", "builtin": "review-gate", "after": ["decision-gate"]}
  ]
}
`

// EmbeddedDefaultWorkflowJSON 是 embedded 模式新项目的 default workflow 预设：
// project-check 之后运行 mode-boundary（EMBED-001/002；embed-smoke/EMBED-003 依赖 0100）。
const EmbeddedDefaultWorkflowJSON = `{
    "schemaVersion": "twc/v1",
    "description": "embedded 模式默认 workflow：项目契约 → 嵌入边界与配置检查（embed-smoke 依赖 0100 后续启用）。",
    "nodes": [
      {"id": "project-check", "builtin": "project-check"},
      {"id": "mode-boundary", "builtin": "mode-boundary", "after": ["project-check"]}
  ]
}
`

// FrameworkArchitectureJSON 是 framework 模式生成/补齐的 truss.project/architecture.json
// v1 预设（0116 §4.1）。严格 JSON；`truss.project/architecture.json` 自身保留在
// sensitivePaths 与 decisionPaths 中，guards 默认阈值 10 文件 / 500 行。
const FrameworkArchitectureJSON = `{
  "schemaVersion": "twc/v1",
  "mode": "framework",
  "sourceRoots": ["cmd/**", "internal/**", "twc/**", "sdk/**", "plugins/**"],
  "layers": [
    {"id": "core", "paths": ["cmd/**", "internal/**", "twc/**"]},
    {"id": "sdk", "paths": ["sdk/**"]},
    {"id": "plugins", "paths": ["plugins/**"]}
  ],
  "importRules": [
    {
      "from": ["plugins/**", "sdk/**"],
      "forbid": ["github.com/TimeOoout/truss/internal/**"],
      "message": "插件/SDK 只能依赖公开契约，不能 import Truss internal"
    }
  ],
  "sensitivePaths": [
    "truss.project/architecture.json",
    "truss.project/project.json",
    "truss.project/workflows/**",
    "cmd/**",
    "internal/**",
    "sdk/**",
    "twc/**"
  ],
  "decisionPaths": [
    "truss.project/architecture.json",
    "truss.project/workflows/**",
    "sdk/**",
    "internal/contract/**",
    "twc/**"
  ],
  "guards": {
    "review": {
      "baselineRef": "",
      "maxFiles": 10,
      "maxChangedLines": 500,
      "excludePaths": [".codereview/**", ".devnote/**", "docs/**", "ROADMAP.md", "README.md", "dist/**", ".truss/**"],
      "requireOnMilestone": true
    },
    "decision": {
      "requireOnMilestone": true
    }
  }
}
`

// AGENTS.md 托管块标记（0116 §三.2）；新项目写入带标记的块，已有项目只替换块内内容。
const (
	AgentsBlockBegin = "<!-- truss:agents:begin -->"
	AgentsBlockEnd   = "<!-- truss:agents:end -->"
)

// AgentTemplates 是 AGENTS.md 的组合模板资产（base + 各模式 overlay）。
// 模板内容由 CLI 内嵌提供，服务只负责替换、拼接与托管块维护。
type AgentTemplates struct {
	Base     string
	Overlays map[string]string
}

// ProjectOptions 是 NewProjectFiles 的可选参数（以变参形式追加，保持旧调用兼容）。
type ProjectOptions struct {
	// Mode 是开发模式：framework / embedded / governance；空值按 governance。
	Mode string
	// Agents 是 base + overlay 模板资产；Base 为空时回退 NewProjectFiles 的位置参数 agentTemplate。
	Agents AgentTemplates
	// TrussVersion 写入 embedded 模式的 embed.json 版本 pin；空值写 dev。
	TrussVersion string
}

// EmbedDefaultConfigJSON 生成 embedded 模式的 truss.project/embed.json 预设。
func EmbedDefaultConfigJSON(trussVersion string) []byte {
	v := strings.TrimSpace(trussVersion)
	if v == "" {
		v = "dev"
	}
	spec := map[string]any{
		"schemaVersion":  "twc/v1",
		"trussVersion":   v,
		"runtimeVariant": "cli-only",
		"dataDir":        ".truss",
		"port":           0,
		"lifecycle":      "host-managed",
	}
	raw, _ := json.MarshalIndent(spec, "", "  ")
	return append(raw, '\n')
}

// DefaultWorkflowJSONForMode 返回 mode 对应的新项目 default workflow 内容。
// framework/embedded/governance 使用各自模式预设；空值按 governance 处理。
// DefaultWorkflowJSON 仍保留为最小兼容预设（例如 `truss workflow add default`），不在此改动。
func DefaultWorkflowJSONForMode(mode string) string {
	switch project.NormalizeDevelopmentMode(mode) {
	case project.DevelopmentModeFramework:
		return FrameworkDefaultWorkflowJSON
	case project.DevelopmentModeEmbedded:
		return EmbeddedDefaultWorkflowJSON
	default:
		return GovernanceDefaultWorkflowJSON
	}
}

// NewWorkspaceBytes 生成 truss.workspace/workspace.json 的初始内容。
func NewWorkspaceBytes(name string, projects []workspace.ProjectRef) []byte {
	spec := workspace.Workspace{
		SchemaVersion: workspace.SchemaVersion,
		Name:          name,
		Description:   name + " workspace（由 truss new 创建）",
		Projects:      projects,
	}
	raw, _ := json.MarshalIndent(spec, "", "  ")
	return append(raw, '\n')
}

// DefaultProjectBytes 生成最小 truss.project/project.json。
// mode 省略或为空时写 governance；新项目一律写出 developmentMode 字段（0116）。
func DefaultProjectBytes(name string, modes ...string) []byte {
	mode := project.DevelopmentModeGovernance
	if len(modes) > 0 {
		if m := project.NormalizeDevelopmentMode(modes[0]); m != "" {
			mode = m
		}
	}
	spec := map[string]any{
		"schemaVersion":   "twc/v1",
		"name":            name,
		"description":     name + " 项目契约；当前目标/里程碑/验收以 ROADMAP.md 为唯一事实来源",
		"developmentMode": mode,
		"acceptance": []string{
			"truss project check 通过",
			"ROADMAP.md 记录当前目标/里程碑与验证证据",
		},
		"failurePolicy": "abort",
	}
	raw, _ := json.MarshalIndent(spec, "", "  ")
	return append(raw, '\n')
}

// normalizeAgentsText 把 CRLF/CR 统一为 LF（0116 §三.2 的换行规范化）。
func normalizeAgentsText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// ComposeAgents 组合 AGENTS.md 托管块正文：base + 当前模式 overlay（0116 §三）。
// 两段模板中的 {{name}} 都替换为项目名，换行规范化为 LF，并保证结果以单个换行结尾。
// 返回内容不含 truss:agents 标记；写入时由 ManagedAgentsBlock 或 UpsertAgentsBlock 包裹。
func ComposeAgents(base, overlay, name string) string {
	render := func(s string) string {
		s = normalizeAgentsText(s)
		s = strings.ReplaceAll(s, "{{name}}", name)
		return strings.Trim(s, "\n")
	}
	b := render(base)
	o := render(overlay)
	switch {
	case b == "" && o == "":
		return ""
	case b == "":
		return o + "\n"
	case o == "":
		return b + "\n"
	default:
		return b + "\n\n" + o + "\n"
	}
}

// ManagedAgentsBlock 把托管块正文包裹为带标记的完整内容（LF、末尾换行）。
// 传入内容若已带一层完整标记会被剥离，避免出现第二层标记。
func ManagedAgentsBlock(body string) []byte {
	b := strings.Trim(normalizeAgentsText(body), "\n")
	if strings.HasPrefix(b, AgentsBlockBegin) && strings.HasSuffix(b, AgentsBlockEnd) {
		b = strings.TrimPrefix(b, AgentsBlockBegin)
		b = strings.TrimSuffix(b, AgentsBlockEnd)
		b = strings.Trim(b, "\n")
	}
	return []byte(AgentsBlockBegin + "\n" + b + "\n" + AgentsBlockEnd + "\n")
}

// extractManagedAgentsBody 从 managed 参数取出托管块正文；允许传入正文或一层完整标记。
// 标记畸形/嵌套/标记外还有内容时返回错误，不猜测不修复。
func extractManagedAgentsBody(managed string) (string, error) {
	m := normalizeAgentsText(managed)
	rawBegin := strings.Count(m, AgentsBlockBegin)
	rawEnd := strings.Count(m, AgentsBlockEnd)
	if rawBegin == 0 && rawEnd == 0 {
		return strings.Trim(m, "\n"), nil
	}
	lines := strings.Split(m, "\n")
	var beginIdx, endIdx []int
	for i, line := range lines {
		switch strings.TrimSpace(line) {
		case AgentsBlockBegin:
			beginIdx = append(beginIdx, i)
		case AgentsBlockEnd:
			endIdx = append(endIdx, i)
		}
	}
	if rawBegin != 1 || rawEnd != 1 || len(beginIdx) != 1 || len(endIdx) != 1 || beginIdx[0] >= endIdx[0] {
		return "", fmt.Errorf("传入的托管块标记畸形：只能包含一对完整且顺序正确的 %s / %s", AgentsBlockBegin, AgentsBlockEnd)
	}
	if strings.TrimSpace(strings.Join(lines[:beginIdx[0]], "\n")) != "" ||
		strings.TrimSpace(strings.Join(lines[endIdx[0]+1:], "\n")) != "" {
		return "", fmt.Errorf("传入的托管块标记外还有内容：managed 只能包含托管块正文或托管块本身")
	}
	return strings.Trim(strings.Join(lines[beginIdx[0]+1:endIdx[0]], "\n"), "\n"), nil
}

// UpsertAgentsBlock 把托管块合并进已有 AGENTS.md 内容（0116 §三.2）：
//   - existing 为空：返回完整托管块；
//   - existing 没有标记：原样保留 existing 与托管块之外的内容，在末尾空行分隔后追加托管块；
//   - existing 恰有一对标记：只替换两标记之间的内容，块外文本逐字节保留；
//   - 只有开始/结束标记、重复标记、结束在开始之前或标记夹在行内：返回错误并拒绝写入。
//
// managed 可以是 ComposeAgents 输出的正文，也可以是带一层标记的完整托管块。
// 输出使用 LF；块外文本除 CRLF→LF 外不做格式化。
func UpsertAgentsBlock(existing, managed string) ([]byte, error) {
	body, err := extractManagedAgentsBody(managed)
	if err != nil {
		return nil, err
	}
	block := string(ManagedAgentsBlock(body))
	norm := normalizeAgentsText(existing)
	rawBegin := strings.Count(norm, AgentsBlockBegin)
	rawEnd := strings.Count(norm, AgentsBlockEnd)
	lines := strings.Split(norm, "\n")
	var beginIdx, endIdx []int
	for i, line := range lines {
		switch strings.TrimSpace(line) {
		case AgentsBlockBegin:
			beginIdx = append(beginIdx, i)
		case AgentsBlockEnd:
			endIdx = append(endIdx, i)
		}
	}
	if rawBegin == 0 && rawEnd == 0 && len(beginIdx) == 0 && len(endIdx) == 0 {
		if strings.TrimSpace(norm) == "" {
			return []byte(block), nil
		}
		out := norm
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		if !strings.HasSuffix(out, "\n\n") {
			out += "\n"
		}
		return []byte(out + block), nil
	}
	if rawBegin != 1 || rawEnd != 1 || len(beginIdx) != 1 || len(endIdx) != 1 || beginIdx[0] >= endIdx[0] {
		return nil, fmt.Errorf("AGENTS.md 托管块标记畸形（begin=%d、end=%d；需要且仅需要一对各占一行的标记，且 begin 在 end 之前）；拒绝写入，请手工修复标记", rawBegin, rawEnd)
	}
	inner := strings.Split(body, "\n")
	if body == "" {
		inner = nil
	}
	out := make([]string, 0, len(lines)-endIdx[0]+beginIdx[0]+len(inner)+2)
	out = append(out, lines[:beginIdx[0]+1]...)
	out = append(out, inner...)
	out = append(out, lines[endIdx[0]:]...)
	return []byte(strings.Join(out, "\n")), nil
}

// GovernanceTemplateFiles 返回标准治理记录骨架（空名字/日期占位）。
func GovernanceTemplateFiles() map[string][]byte {
	return records.GovernanceFiles("", "")
}

// NewProjectFiles 组装新项目治理骨架；extraWorkflowIDs 的模板由 workflowRaw 提供。
// opts 可传 Mode 与 Agents（base + 各模式 overlay）；不传时按 governance 处理，
// 并以 agentTemplate 作为 AGENTS 底座模板，保持旧调用兼容。
// 新项目的 project.json 一律写 developmentMode；framework 模式同时生成
// truss.project/architecture.json 预设和含门禁节点的 default workflow。
// 自定义 AGENTS（hasAgents）原样复制、不加托管块。
func NewProjectFiles(name string, extraWorkflowIDs []string, customAgents []byte, hasAgents bool, agentTemplate string, workflowRaw func(id string) ([]byte, error), opts ...ProjectOptions) (map[string][]byte, error) {
	var opt ProjectOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	mode := project.NormalizeDevelopmentMode(opt.Mode)
	if mode == "" {
		mode = project.DevelopmentModeGovernance
	}
	if !project.IsValidDevelopmentMode(mode) {
		return nil, fmt.Errorf("非法开发模式 %q（可用: %s）", opt.Mode, strings.Join(project.DevelopmentModes(), " / "))
	}
	date := time.Now().Format("2006-01-02")
	roadmapText := string(records.RoadmapTemplate(name, date))
	files := map[string][]byte{
		"truss.project/project.json":           DefaultProjectBytes(name, mode),
		"truss.project/workflows/default.json": []byte(DefaultWorkflowJSONForMode(mode)),
		"ROADMAP.md":                           []byte(roadmapText),
		".gitignore":                           []byte(".truss/\nruns/\nshared/\n.cache/\n"),
	}
	if mode == project.DevelopmentModeFramework {
		files["truss.project/architecture.json"] = []byte(FrameworkArchitectureJSON)
	}
	if mode == project.DevelopmentModeEmbedded {
		files["truss.project/embed.json"] = EmbedDefaultConfigJSON(opt.TrussVersion)
	}
	for rel, raw := range records.GovernanceFiles(name, date) {
		files[rel] = raw
	}
	if hasAgents {
		files["AGENTS.md"] = customAgents
	} else {
		base := agentTemplate
		if opt.Agents.Base != "" {
			base = opt.Agents.Base
		}
		overlay := opt.Agents.Overlays[mode]
		files["AGENTS.md"] = ManagedAgentsBlock(ComposeAgents(base, overlay, name))
	}
	for _, id := range extraWorkflowIDs {
		id = strings.TrimSpace(id)
		if id == "" || id == "default" {
			continue
		}
		raw, err := workflowRaw(id)
		if err != nil {
			return nil, err
		}
		if _, err := project.ParseWorkflowDAG(raw); err != nil {
			return nil, fmt.Errorf("内建 workflow %q 非法: %v", id, err)
		}
		rel := "truss.project/workflows/" + id + ".json"
		if _, exists := files[rel]; exists {
			return nil, fmt.Errorf("workflow 重复: %s", id)
		}
		files[rel] = raw
	}
	roadmapText = AddWorkflowRowsToRoadmap(roadmapText, extraWorkflowIDs)
	files["ROADMAP.md"] = []byte(roadmapText)
	return files, nil
}

// WorkflowDescription 返回内置 workflow 的默认用途说明（缺省回退用）。
// 未知 id 返回空字符串，由调用方决定如何展示“未填写用途说明”。
func WorkflowDescription(id string) string {
	switch id {
	case "default":
		return "日常改动与发布前门禁：检查项目契约，跑测试、go vet 与跨平台构建，同步文档，校验治理记录与 CR 台账并收敛 CR。"
	case "devnote":
		return "记录一次方案决策：按标准模板写 .devnote 记录，校验记录并重建索引后复查项目契约。"
	case "cr":
		return "做一轮 CR 评审与验收：评审 agent 写 findings，人工确认处置与验收结论，再生成 CR 结果、重建索引并同步文档。"
	case "page":
		return "编辑主页/站点：同步文档、构建站点并运行站点检查。"
	case "release":
		return "准备发布：更新发布说明与版本/变更记录，等待人工批准后复查项目契约。"
	default:
		return ""
	}
}

// AddWorkflowRowsToRoadmap 在 ROADMAP.md 的 Workflows 章节追加未列出的 workflow 行。
func AddWorkflowRowsToRoadmap(text string, ids []string) string {
	lines := strings.Split(text, "\n")
	start, end := -1, len(lines)
	for i, line := range lines {
		if strings.TrimSpace(line) == "## Workflows" {
			start = i
			for j := i + 1; j < len(lines); j++ {
				if strings.HasPrefix(lines[j], "## ") {
					end = j
					break
				}
			}
			break
		}
	}
	if start < 0 {
		return text
	}
	sec := strings.Join(lines[start:end], "\n")
	var add []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || strings.Contains(sec, "](truss.project/workflows/"+id+".json)") {
			continue
		}
		add = append(add, fmt.Sprintf("| [%s](truss.project/workflows/%s.json) | %s |", id, id, WorkflowDescription(id)))
	}
	if len(add) == 0 {
		return text
	}
	lastTable := -1
	for i := start + 1; i < end; i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
			lastTable = i
		}
	}
	if lastTable < 0 {
		lastTable = start + 1
	}
	out := append([]string{}, lines[:lastTable+1]...)
	out = append(out, add...)
	out = append(out, lines[lastTable+1:]...)
	return strings.Join(out, "\n")
}
