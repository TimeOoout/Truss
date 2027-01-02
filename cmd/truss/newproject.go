// 本文件（newproject.go）：`truss new workspace|project`、`truss quickstart` 与可选内建 workflow 安装。
//
// 语言无关：只生成 truss 的治理骨架（truss.project/、truss.workspace/、ROADMAP.md、AGENTS.md、
// .devnote/.codereview 骨架），不生成实现语言源码，不启动宿主、不安装插件。
//
// truss: v2.7.11-alpha
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TimeOoout/truss/internal/contract/records"
	"github.com/TimeOoout/truss/internal/services/projecttemplates"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

//go:embed assets/agents/*.md assets/workflows/*.json
var newAssets embed.FS

// defaultWorkflowJSON 与 truss new project 生成的默认 workflow 共用同一份定义，
// 避免 `truss workflow add default` 与项目骨架的用途说明漂移。
const defaultWorkflowJSON = projecttemplates.DefaultWorkflowJSON

func usageNew() {
	fmt.Fprintln(os.Stderr, "用法: truss new workspace [-force] [-list] <目录>\n      truss new project [--mode governance|embedded|framework] [--workflow id,id] [--agents 文件] [--template minimal] [-force] [-list] <目录>\n      truss quickstart [--mode governance|embedded|framework] [同上参数] [目录]")
}

func splitWorkflowIDs(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func workflowTemplateNames() []string {
	ents, err := newAssets.ReadDir("assets/workflows")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			out = append(out, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	sort.Strings(out)
	return out
}

func workflowTemplateRaw(id string) ([]byte, error) {
	if id == "default" {
		return []byte(defaultWorkflowJSON), nil
	}
	raw, err := newAssets.ReadFile("assets/workflows/" + id + ".json")
	if err != nil {
		return nil, fmt.Errorf("没有内建 workflow %q（可用: %s）", id, strings.Join(workflowTemplateNames(), ", "))
	}
	return raw, nil
}

func targetPrecheck(abs string, force bool) error {
	info, err := os.Stat(abs)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("目标不是目录: %s", abs)
	}
	if !force {
		ents, err := os.ReadDir(abs)
		if err != nil {
			return err
		}
		if len(ents) > 0 {
			return fmt.Errorf("目标目录非空: %s（用 -force 覆盖同名文件）", abs)
		}
	}
	return nil
}

func nearestExistingDir(abs string) string {
	cur := abs
	for {
		if info, err := os.Stat(cur); err == nil && info.IsDir() {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return cur
		}
		cur = parent
	}
}

func writeNewFiles(abs string, files map[string][]byte) error {
	if fi, err := os.Lstat(abs); err == nil && isLinkLike(fi) {
		return fmt.Errorf("目标目录不能是符号链接: %s", abs)
	}
	for rel, raw := range files {
		clean := filepath.Clean(filepath.FromSlash(rel))
		if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("非法输出路径 %q", rel)
		}
		if err := safeWriteNewFile(abs, clean, raw, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// safeWriteNewFile 逐组件 Lstat，拒绝目标树中的 symlink/junction 以及非普通文件（CR-242）。
func safeWriteNewFile(root, rel string, raw []byte, mode os.FileMode) error {
	if fi, err := os.Lstat(root); err == nil && isLinkLike(fi) {
		return fmt.Errorf("目标根目录是符号链接/junction: %s", root)
	}
	parts := strings.Split(rel, string(filepath.Separator))
	cur := root
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		last := i == len(parts)-1
		fi, err := os.Lstat(cur)
		if err != nil {
			if !os.IsNotExist(err) {
				return err
			}
			if last {
				return os.WriteFile(cur, raw, mode)
			}
			if err := os.Mkdir(cur, 0o755); err != nil {
				return err
			}
			continue
		}
		if isLinkLike(fi) {
			return fmt.Errorf("目标路径包含符号链接/junction: %s", cur)
		}
		if last {
			if !fi.Mode().IsRegular() {
				return fmt.Errorf("目标不是普通文件: %s", cur)
			}
			return os.WriteFile(cur, raw, mode)
		}
		if !fi.IsDir() {
			return fmt.Errorf("目标路径不是目录: %s", cur)
		}
	}
	return fmt.Errorf("非法输出路径 %q", rel)
}

func safeWriteExistingTree(root, rel string, raw []byte, mode os.FileMode) error {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("非法输出路径 %q", rel)
	}
	return safeWriteNewFile(root, clean, raw, mode)
}

// safeReadExistingFile 逐组件 Lstat 后读取普通文件；遇到 symlink/junction 返回错误（CR-284）。
func safeReadExistingFile(root, rel string) ([]byte, error) {
	if fi, err := os.Lstat(root); err == nil && isLinkLike(fi) {
		return nil, fmt.Errorf("目标根目录是符号链接/junction: %s", root)
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("非法输出路径 %q", rel)
	}
	parts := strings.Split(clean, string(filepath.Separator))
	cur := root
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			return nil, err
		}
		if isLinkLike(fi) {
			return nil, fmt.Errorf("目标路径包含符号链接/junction: %s", cur)
		}
		last := i == len(parts)-1
		if last {
			if !fi.Mode().IsRegular() {
				return nil, fmt.Errorf("目标不是普通文件: %s", cur)
			}
			return os.ReadFile(cur)
		}
		if !fi.IsDir() {
			return nil, fmt.Errorf("目标路径不是目录: %s", cur)
		}
	}
	return nil, os.ErrNotExist
}

func safeRemoveIfSafe(root, rel string) error {
	if fi, err := os.Lstat(root); err == nil && isLinkLike(fi) {
		return fmt.Errorf("目标根目录是符号链接/junction: %s", root)
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("非法输出路径 %q", rel)
	}
	parts := strings.Split(clean, string(filepath.Separator))
	cur := root
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if isLinkLike(fi) {
			return fmt.Errorf("目标路径包含符号链接/junction: %s", cur)
		}
		if i == len(parts)-1 {
			return os.Remove(cur)
		}
		if !fi.IsDir() {
			return fmt.Errorf("目标路径不是目录: %s", cur)
		}
	}
	return nil
}

type existingWorkspace struct {
	cfgDir string
	root   string
}

// findExistingWorkspace 在目标不存在时从最近存在的父目录开始寻找 truss.workspace。
func findExistingWorkspace(abs string) *existingWorkspace {
	start := nearestExistingDir(abs)
	cfg, err := workspace.FindWorkspaceRoot(start)
	if err != nil {
		return nil
	}
	root := workspace.RootDir(cfg)
	// CR-244：目标自身的 standalone workspace 不是外层 workspace，--force 不应重复登记。
	if filepath.Clean(root) == filepath.Clean(abs) {
		return nil
	}
	return &existingWorkspace{cfgDir: cfg, root: root}
}

func registerInWorkspace(ws *existingWorkspace, abs, id string) ([]byte, error) {
	cfgPath := filepath.Join(ws.cfgDir, "workspace.json")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, err
	}
	spec, vs := workspace.Parse(raw)
	if spec == nil {
		return nil, fmt.Errorf("workspace.json 非法: %v", vs)
	}
	for _, v := range vs {
		if v.Severity == project.SeverityError {
			return nil, fmt.Errorf("workspace.json 非法: %v", v)
		}
	}
	rel, err := filepath.Rel(ws.root, abs)
	if err != nil {
		return nil, err
	}
	path := filepath.ToSlash(rel)
	if strings.HasPrefix(path, "../") || path == ".." {
		path = abs // 外链项目使用绝对路径（与 workspace 既有模型一致）
	}
	for _, p := range spec.Projects {
		if p.ID == id || p.Path == path {
			if p.ID == id && p.Path == path {
				// CR-282：--force 刷新已登记的 child 项目时复用自身条目。
				return raw, nil
			}
			if p.ID == id {
				return nil, fmt.Errorf("workspace 中已存在项目 id %q", id)
			}
			return nil, fmt.Errorf("workspace 已引用路径 %q", path)
		}
	}
	spec.Projects = append(spec.Projects, workspace.ProjectRef{ID: id, Path: path})
	out, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return nil, err
	}
	_, cvs := workspace.Parse(out)
	for _, v := range cvs {
		if v.Severity == project.SeverityError {
			return nil, fmt.Errorf("新 workspace 配置非法: %v", v)
		}
	}
	return append(out, '\n'), nil
}

func newWorkspaceBytes(name string, projects []workspace.ProjectRef) []byte {
	return projecttemplates.NewWorkspaceBytes(name, projects)
}

func defaultProjectBytes(name string, modes ...string) []byte {
	return projecttemplates.DefaultProjectBytes(name, modes...)
}

func governanceTemplateFiles() map[string][]byte {
	return projecttemplates.GovernanceTemplateFiles()
}

func ensureGovernanceTemplates(root string) error {
	for rel, raw := range records.GovernanceFiles(filepath.Base(root), time.Now().Format("2006-01-02")) {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Lstat(abs); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := safeWriteExistingTree(root, rel, raw, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func newProjectFiles(name string, extraWorkflowIDs []string, customAgents []byte, hasAgents bool, modes ...string) (map[string][]byte, error) {
	mode := project.DevelopmentModeGovernance
	if len(modes) > 0 && strings.TrimSpace(modes[0]) != "" {
		mode = modes[0]
	}
	return projecttemplates.NewProjectFiles(name, extraWorkflowIDs, customAgents, hasAgents, agentBaseTemplate(), workflowTemplateRaw,
		projecttemplates.ProjectOptions{Mode: mode, Agents: embeddedAgentTemplates(), TrussVersion: version})
}

func runNew(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usageNew()
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	switch args[0] {
	case "workspace":
		return runNewWorkspace(args[1:])
	case "project":
		return runNewProjectMode(args[1:], false)
	default:
		fmt.Fprintf(os.Stderr, "truss new: 未知子命令 %q（应为 workspace 或 project）\n", args[0])
		usageNew()
		return 2
	}
}

func runNewWorkspace(args []string) int {
	fs := flag.NewFlagSet("truss new workspace", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	force := fs.Bool("force", false, "允许写入非空目录（只覆盖 new 会写的文件）")
	list := fs.Bool("list", false, "列出可用 workspace 骨架")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *list {
		fmt.Println("default\t标准语言无关 workspace（truss.workspace/workspace.json + shared/ 约定）")
		return 0
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法: truss new workspace [-force] [-list] <目录>")
		return 2
	}
	abs, err := filepath.Abs(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss new workspace:", err)
		return 1
	}
	if err := targetPrecheck(abs, *force); err != nil {
		fmt.Fprintln(os.Stderr, "truss new workspace:", err)
		return 1
	}
	name := templateProjectName(filepath.Base(abs))
	files := map[string][]byte{
		"truss.workspace/workspace.json": newWorkspaceBytes(name, nil),
		".gitignore":                     []byte(".truss/\nruns/\nshared/\n.cache/\n"),
	}
	// 先在临时目录校验，再原子移入（或写入空目录）。
	parent := filepath.Dir(abs)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "truss new workspace:", err)
		return 1
	}
	tmp, err := os.MkdirTemp(parent, ".truss-new-ws-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss new workspace:", err)
		return 1
	}
	defer os.RemoveAll(tmp)
	if err := writeNewFiles(tmp, files); err != nil {
		fmt.Fprintln(os.Stderr, "truss new workspace:", err)
		return 1
	}
	if rep := workspace.CheckDir(filepath.Join(tmp, "truss.workspace")); !rep.OK {
		fmt.Fprintln(os.Stderr, "truss new workspace: workspace 校验失败:", rep.Violations)
		return 1
	}
	if err := commitNewDir(tmp, abs, *force, files); err != nil {
		fmt.Fprintln(os.Stderr, "truss new workspace:", err)
		return 1
	}
	fmt.Printf("已创建 workspace %s（truss.workspace/workspace.json）\n下一步: truss new project %s\n", abs, filepath.Join(abs, "my-project"))
	return 0
}

// commitNewDir 把已校验临时目录移入目标；目标不存在用 rename，已存在且允许时逐文件写入。
func commitNewDir(tmp, abs string, force bool, files map[string][]byte) error {
	_, err := os.Stat(abs)
	if os.IsNotExist(err) {
		return os.Rename(tmp, abs)
	}
	if err != nil {
		return err
	}
	if !force {
		ents, rerr := os.ReadDir(abs)
		if rerr != nil {
			return rerr
		}
		if len(ents) > 0 {
			return fmt.Errorf("目标目录非空: %s", abs)
		}
	}
	return writeNewFiles(abs, files)
}

func runNewProjectMode(args []string, quick bool) int {
	name := "truss new project"
	if quick {
		name = "truss quickstart"
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	force := fs.Bool("force", false, "允许写入非空目录（只覆盖 new 会写的文件）")
	list := fs.Bool("list", false, "列出可用 starter")
	template := fs.String("template", "minimal", "starter（当前内置 minimal）")
	workflows := fs.String("workflow", "", "额外启用的内建 workflow，逗号分隔（devnote,cr,release）")
	agents := fs.String("agents", "", "自定义 AGENTS.md 文件（原样复制）")
	mode := fs.String("mode", project.DevelopmentModeGovernance, "开发模式：governance（默认）/ embedded / framework")
	if err := fs.Parse(reorderFlagsFor(fs, args)); err != nil {
		return 2
	}
	if *list {
		fmt.Println("minimal\t语言无关项目骨架（truss.project + workspace + ROADMAP.md + AGENTS.md + default workflow）")
		return 0
	}
	if fs.NArg() > 1 {
		fmt.Fprintf(os.Stderr, "用法: truss new project [--mode governance|embedded|framework] [--workflow id,id] [--agents 文件] [--template minimal] [-force] [-list] <目录>\n")
		return 2
	}
	modeNorm := project.NormalizeDevelopmentMode(*mode)
	if modeNorm != project.DevelopmentModeGovernance && modeNorm != project.DevelopmentModeEmbedded && modeNorm != project.DevelopmentModeFramework {
		fmt.Fprintf(os.Stderr, "%s: 非法开发模式 %q（可用: %s）\n", name, *mode, strings.Join(project.DevelopmentModes(), " / "))
		return 2
	}
	*mode = modeNorm
	modeSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "mode" {
			modeSet = true
		}
	})
	dir := "."
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, name+":", err)
		return 1
	}
	if err := targetPrecheck(abs, *force); err != nil {
		fmt.Fprintln(os.Stderr, name+":", err)
		return 1
	}
	_, targetStatErr := os.Stat(abs)
	targetExisted := targetStatErr == nil
	projName := templateProjectName(filepath.Base(abs))
	var custom []byte
	hasAgents := false
	if strings.TrimSpace(*agents) != "" {
		raw, err := os.ReadFile(*agents)
		if err != nil {
			fmt.Fprintln(os.Stderr, name+": 读取 --agents 失败:", err)
			return 1
		}
		if len(raw) > 256<<10 || len(strings.TrimSpace(string(raw))) == 0 || !utf8.Valid(raw) {
			fmt.Fprintln(os.Stderr, name+": --agents 必须是非空 UTF-8 文本且 <=256KiB")
			return 1
		}
		custom, hasAgents = raw, true
	}
	extraWF := splitWorkflowIDs(*workflows)
	if strings.TrimSpace(*template) != "" && strings.TrimSpace(*template) != "minimal" {
		if len(extraWF) > 0 {
			fmt.Fprintln(os.Stderr, name+": --workflow 只能用于内置 minimal starter；模板内的 workflow 以模板为准")
			return 2
		}
		if err := importTemplateArchive(*template, abs, *force, custom, hasAgents); err != nil {
			fmt.Fprintln(os.Stderr, name+":", err)
			return 1
		}
		// 外部模板自带 project.json/AGENTS.md：只有显式传 --mode 才覆盖模式并维护托管块，
		// 未传时保持模板原内容（模板自己的 developmentMode 不被默认值覆盖）。
		if modeSet {
			if _, err := applyProjectMode(abs, *mode, modeApplyOptions{
				EnsureModeScaffold: true,
				TrussVersion:       version,
				SkipAgents:         hasAgents,
			}); err != nil {
				fmt.Fprintln(os.Stderr, name+": 应用开发模式失败:", err)
				return 1
			}
			if rep := project.CheckProjectDir(filepath.Join(abs, "truss.project")); !rep.OK {
				fmt.Fprintln(os.Stderr, name+": 应用开发模式后项目校验失败:", rep.Violations)
				return 1
			}
			fmt.Printf("已从模板创建项目 %s（开发模式 %s）\n", abs, *mode)
			return 0
		}
		fmt.Printf("已从模板创建项目 %s\n", abs)
		return 0
	}
	files, err := newProjectFiles(projName, extraWF, custom, hasAgents, *mode)
	if err != nil {
		fmt.Fprintln(os.Stderr, name+":", err)
		return 1
	}
	// 先确定 workspace（不修改它），把新项目登记和 workspace 写入放到校验后。
	ws := findExistingWorkspace(abs)
	var newWorkspaceJSON []byte
	if ws != nil {
		// 暂不写入 workspace，只先计算新配置并验证本项目没有冲突。
		wsJSON, werr := registerInWorkspace(ws, abs, projName)
		if werr != nil {
			fmt.Fprintln(os.Stderr, name+":", werr)
			return 1
		}
		newWorkspaceJSON = wsJSON
	}
	parent := filepath.Dir(abs)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, name+":", err)
		return 1
	}
	tmp, err := os.MkdirTemp(parent, ".truss-new-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, name+":", err)
		return 1
	}
	defer os.RemoveAll(tmp)
	if err := writeNewFiles(tmp, files); err != nil {
		fmt.Fprintln(os.Stderr, name+":", err)
		return 1
	}
	if rep := project.CheckProjectDir(filepath.Join(tmp, "truss.project")); !rep.OK {
		fmt.Fprintln(os.Stderr, name+": 生成项目校验失败:", rep.Violations)
		return 1
	}
	if rerrs := checkRoadmapDir(tmp); len(rerrs) > 0 {
		fmt.Fprintln(os.Stderr, name+": 生成 ROADMAP 校验失败:", rerrs)
		return 1
	}
	if err := commitNewDir(tmp, abs, *force, files); err != nil {
		fmt.Fprintln(os.Stderr, name+":", err)
		return 1
	}
	if ws != nil {
		cfgPath := filepath.Join(ws.cfgDir, "workspace.json")
		old, _ := os.ReadFile(cfgPath)
		if err := os.WriteFile(cfgPath, newWorkspaceJSON, 0o644); err != nil {
			if !targetExisted {
				_ = os.RemoveAll(abs) // 只回收本次刚创建的目标目录
			}
			fmt.Fprintln(os.Stderr, name+": 更新 workspace 失败:", err)
			return 1
		}
		if rep := workspace.CheckDir(ws.cfgDir); !rep.OK {
			_ = os.WriteFile(cfgPath, old, 0o644)
			if !targetExisted {
				_ = os.RemoveAll(abs)
			}
			fmt.Fprintln(os.Stderr, name+": workspace 校验失败（已回滚）:", rep.Violations)
			return 1
		}
	}
	if quick {
		fmt.Printf("已创建项目 %s（%s；开发模式 %s）\n", abs, strings.Join(append([]string{"default"}, extraWF...), ", "), *mode)
		fmt.Println("下一步（主路径：交给 coding agent）:")
		fmt.Printf("  1. cd %s\n", abs)
		fmt.Printf("  2. 把 AGENTS.md 和 ROADMAP.md 交给你的 coding agent（位于 %s）\n", abs)
		fmt.Println("     agent 按 AGENTS.md 走 twc context / round start / truss run 推进，无需手动开多个终端")
		fmt.Println("  需要常驻宿主或浏览器控制台时（agent 或你执行）:")
		fmt.Println("    truss serve -daemon        # 后台常驻宿主（前台交互可直接运行 truss）")
		fmt.Println("    truss status               # 检查宿主与插件状态")
		fmt.Println("    truss workbench            # 打开工作台（本机默认免登录；严格模式用一次性 ticket）")
		fmt.Println("  手动验证 / 可选命令:")
		fmt.Println("    truss project check .      # 离线校验项目")
		fmt.Println("    truss run -workflow default .   # 手动执行 workflow（需宿主运行中）")
		fmt.Println("    truss workflow list --available   # 可选 devnote / cr / release")
		fmt.Println("    truss plugin install --builtin dev-workflow   # 第一方内嵌插件（需宿主运行时）")
		fmt.Println("    truss docs quickstart      # 完整指南；truss explain <RULE-ID> 查规则")
	} else {
		fmt.Printf("已创建项目 %s（workflows: %s；开发模式: %s）\n", abs, strings.Join(append([]string{"default"}, extraWF...), ", "), *mode)
	}
	return 0
}

func runQuickstart(args []string) int {
	return runNewProjectMode(args, true)
}

// findWorkflowsForList 读取项目的 truss.project/workflows 文件名（离线，不要求宿主）。
func findWorkflowsForList(dir string) ([]string, error) {
	pjDir, err := project.FindProjectRoot(dir)
	if err != nil {
		return nil, err
	}
	files, vs := project.ListWorkflowFiles(pjDir)
	if len(vs) > 0 {
		return nil, fmt.Errorf("workflow 非法: %v", vs)
	}
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.ID)
	}
	return out, nil
}

// runWorkflowCommand 处理 `truss workflow list/add`。
func runWorkflowCommand(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(os.Stderr, "用法: truss workflow list [-dir 目录] [--available]\n      truss workflow add <id> [-dir 目录] [-force]")
		return 2
	}
	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("truss workflow list", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		dir := fs.String("dir", ".", "项目目录")
		available := fs.Bool("available", false, "额外列出 exe 内可选内建 workflow")
		if err := fs.Parse(reorderFlagsFor(fs, args[1:])); err != nil {
			return 2
		}
		wfs, err := findWorkflowsForList(*dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss workflow list:", err)
			return 1
		}
		for _, id := range wfs {
			fmt.Println(id)
		}
		if *available {
			fmt.Println("可选内建 workflow:")
			for _, id := range workflowTemplateNames() {
				fmt.Println("  " + id)
			}
		}
		return 0
	case "add":
		fs := flag.NewFlagSet("truss workflow add", flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		dir := fs.String("dir", ".", "项目目录")
		force := fs.Bool("force", false, "覆盖已存在的同名 workflow")
		if err := fs.Parse(reorderFlagsFor(fs, args[1:])); err != nil {
			return 2
		}
		if fs.NArg() != 1 {
			fmt.Fprintln(os.Stderr, "用法: truss workflow add [-dir 目录] [-force] <id>")
			return 2
		}
		id := fs.Arg(0)
		raw, err := workflowTemplateRaw(id)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss workflow add:", err)
			return 1
		}
		if _, err := project.ParseWorkflowDAG(raw); err != nil {
			fmt.Fprintln(os.Stderr, "truss workflow add: 内建 workflow 非法:", err)
			return 1
		}
		pjDir, err := project.FindProjectRoot(*dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "truss workflow add:", err)
			return 1
		}
		path := filepath.Join(pjDir, "workflows", id+".json")
		_, existedErr := os.Stat(path)
		existed := existedErr == nil
		var oldWorkflow []byte
		if existed {
			oldWorkflow, _ = os.ReadFile(path)
		}
		restoreWorkflow := func() {
			if existed {
				_ = os.WriteFile(path, oldWorkflow, 0o644)
			} else {
				_ = os.Remove(path)
			}
		}
		if existed && !*force {
			fmt.Fprintf(os.Stderr, "truss workflow add: %s 已存在（用 -force 覆盖）\n", path)
			return 1
		}
		if err := safeWriteExistingTree(filepath.Dir(pjDir), filepath.Join("truss.project", "workflows", id+".json"), raw, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "truss workflow add:", err)
			return 1
		}
		if rep := project.CheckProjectDir(pjDir); !rep.OK {
			restoreWorkflow()
			fmt.Fprintln(os.Stderr, "truss workflow add: 加入后项目校验失败:", rep.Violations)
			return 1
		}
		if err := addWorkflowToRoadmap(filepath.Dir(pjDir), id); err != nil {
			restoreWorkflow()
			fmt.Fprintln(os.Stderr, "truss workflow add: 更新 ROADMAP 失败:", err)
			return 1
		}
		if err := ensureGovernanceTemplates(filepath.Dir(pjDir)); err != nil {
			fmt.Fprintln(os.Stderr, "truss workflow add: 创建模板失败:", err)
			return 1
		}
		fmt.Printf("已加入 workflow %s: %s\n", id, path)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "truss workflow: 未知子命令 %q\n", args[0])
		return 2
	}
}
