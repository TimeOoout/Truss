package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/services/projecttemplates"
	"github.com/TimeOoout/truss/twc/project"
)

func captureStderrCode(fn func() int) (string, int) {
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		return "", -1
	}
	os.Stderr = w
	ch := make(chan string, 1)
	go func() { b, _ := io.ReadAll(r); r.Close(); ch <- string(b) }()
	code := fn()
	w.Close()
	os.Stderr = old
	return <-ch, code
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	return string(raw)
}

func projectJSONMap(t *testing.T, root string) map[string]any {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal([]byte(mustReadFile(t, filepath.Join(root, "truss.project", "project.json"))), &obj); err != nil {
		t.Fatalf("解析 project.json 失败: %v", err)
	}
	return obj
}

// defaultWorkflowBuiltins 读取 default workflow 的 builtin 集合；缺失或非法时测试失败。
func defaultWorkflowBuiltins(t *testing.T, root string) map[string]bool {
	t.Helper()
	raw := mustReadFile(t, filepath.Join(root, "truss.project", "workflows", "default.json"))
	dag, vs := project.ParseWorkflowDAG([]byte(raw))
	if dag == nil || len(vs) != 0 {
		t.Fatalf("default workflow 非法: %v", vs)
	}
	out := map[string]bool{}
	for _, n := range dag.Nodes {
		if n.Builtin != "" {
			out[n.Builtin] = true
		}
	}
	return out
}

func hasViolationRule(rep project.Report, rule string) bool {
	for _, v := range rep.Violations {
		if v.RuleID == rule {
			return true
		}
	}
	return false
}

// splitAgentsBlock 返回托管块之前、块本身、之后的内容（用于验证块外内容保留）。
func splitAgentsBlock(t *testing.T, text string) (before, block, after string) {
	t.Helper()
	begin := strings.Index(text, projecttemplates.AgentsBlockBegin)
	end := strings.Index(text, projecttemplates.AgentsBlockEnd)
	if begin < 0 || end < 0 || end < begin {
		t.Fatalf("AGENTS.md 缺少托管块标记: %q", text)
	}
	end += len(projecttemplates.AgentsBlockEnd)
	return text[:begin], text[begin:end], text[end:]
}

func TestProjectModeUpdatesProjectAndAgentsPreservingCustomContent(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "mode-app")
	if code := runNewProjectMode([]string{dir}, false); code != 0 {
		t.Fatalf("new project exit=%d", code)
	}

	// 给 project.json 加插件与其它字段，验证 project mode 保留它们。
	rawJSON := mustReadFile(t, filepath.Join(dir, "truss.project", "project.json"))
	var obj map[string]any
	if err := json.Unmarshal([]byte(rawJSON), &obj); err != nil {
		t.Fatal(err)
	}
	obj["plugins"] = map[string]any{"acme/demo": map[string]any{"version": "1.0.0"}}
	obj["approvals"] = map[string]any{"enabled": true, "approver": "human"}
	updated, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "truss.project", "project.json"), append(updated, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	description := obj["description"]

	// 已有 AGENTS.md：块外自定义内容 + 旧托管块内容。
	customBefore := "# 团队自定义约定\n\n不要覆盖这一段。\n\n"
	customAfter := "\n## 尾部\n\n保留。\n"
	oldAgents := customBefore + projecttemplates.AgentsBlockBegin + "\nold stale content\n" + projecttemplates.AgentsBlockEnd + customAfter
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(oldAgents), 0o644); err != nil {
		t.Fatal(err)
	}
	workflowBefore := mustReadFile(t, filepath.Join(dir, "truss.project", "workflows", "default.json"))

	out, code := captureStdoutCode(func() int { return runProjectMode([]string{"framework", dir}) })
	if code != 0 {
		t.Fatalf("project mode framework exit=%d out=%s", code, out)
	}
	proj := projectJSONMap(t, dir)
	if proj["developmentMode"] != "framework" {
		t.Fatalf("developmentMode=%v", proj["developmentMode"])
	}
	if proj["description"] != description || proj["failurePolicy"] != "abort" {
		t.Fatalf("project mode 应保留其它字段: %v", proj)
	}
	plugins, _ := proj["plugins"].(map[string]any)
	if _, ok := plugins["acme/demo"]; !ok {
		t.Fatalf("project mode 应保留 plugins: %v", proj["plugins"])
	}
	if approvals, _ := proj["approvals"].(map[string]any); approvals["approver"] != "human" {
		t.Fatalf("project mode 应保留 approvals: %v", proj["approvals"])
	}

	agents := mustReadFile(t, filepath.Join(dir, "AGENTS.md"))
	before, block, after := splitAgentsBlock(t, agents)
	if before != customBefore || after != customAfter {
		t.Fatalf("AGENTS.md 块外内容应逐字节保留: before=%q after=%q", before, after)
	}
	if strings.Contains(block, "old stale content") {
		t.Fatalf("旧托管块内容应被替换: %q", block)
	}
	for _, want := range []string{"# AGENTS.md — mode-app", "开发模式：framework", "decision-gate", "review-gate"} {
		if !strings.Contains(block, want) {
			t.Fatalf("framework 托管块缺少 %q: %q", want, block)
		}
	}
	if got := strings.Count(agents, projecttemplates.AgentsBlockBegin); got != 1 {
		t.Fatalf("应只有一个托管块，实际 %d", got)
	}

	// framework 缺 architecture.json 时写预设。
	archRaw := mustReadFile(t, filepath.Join(dir, "truss.project", "architecture.json"))
	if archRaw != projecttemplates.FrameworkArchitectureJSON {
		t.Fatalf("应写入 framework architecture 预设: %s", archRaw)
	}
	// 已有 minimal default workflow 不应被静默重写。
	if got := mustReadFile(t, filepath.Join(dir, "truss.project", "workflows", "default.json")); got != workflowBefore {
		t.Fatalf("project mode 不应改写已有 default workflow:\n%s", got)
	}
	for _, want := range []string{"需补的 default workflow 门禁节点", "arch-check", "decision-gate", "review-gate", "devnote", "CR", "architecture.json"} {
		if !strings.Contains(out, want) {
			t.Fatalf("project mode 输出缺少提示 %q:\n%s", want, out)
		}
	}
	// 未补 workflow 节点时 project check 应以 MODE-003 报错（提示与检查一致）。
	rep := project.CheckProjectDir(filepath.Join(dir, "truss.project"))
	if rep.OK || !hasViolationRule(rep, "MODE-003") {
		t.Fatalf("未补门禁节点时 project check 应报 MODE-003: ok=%v vs=%v", rep.OK, rep.Violations)
	}

	// 幂等：再次执行不改变任何文件。
	snapshot := func() map[string]string {
		return map[string]string{
			"project":  mustReadFile(t, filepath.Join(dir, "truss.project", "project.json")),
			"agents":   mustReadFile(t, filepath.Join(dir, "AGENTS.md")),
			"arch":     mustReadFile(t, filepath.Join(dir, "truss.project", "architecture.json")),
			"workflow": mustReadFile(t, filepath.Join(dir, "truss.project", "workflows", "default.json")),
			"roadmap":  mustReadFile(t, filepath.Join(dir, "ROADMAP.md")),
		}
	}
	first := snapshot()
	out2, code2 := captureStdoutCode(func() int { return runProjectMode([]string{"framework", dir}) })
	if code2 != 0 {
		t.Fatalf("project mode 第二次 exit=%d out=%s", code2, out2)
	}
	second := snapshot()
	for name, want := range first {
		if second[name] != want {
			t.Fatalf("project mode 重复执行应幂等，%s 发生变化", name)
		}
	}
	if !strings.Contains(out2, "architecture.json 已存在且 mode 一致") {
		t.Fatalf("重复执行应提示 architecture 已存在: %s", out2)
	}
}

func TestProjectModeAppendsBlockAndSwitchesOverlay(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "switch-app")
	if code := runNewProjectMode([]string{dir}, false); code != 0 {
		t.Fatalf("new project exit=%d", code)
	}
	// 无标记的自定义 AGENTS.md：project mode 应追加块而不是覆盖。
	custom := "# 仅在根目录的自定义\n\nkeep this line\n"
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	// 用旧版最小 workflow（仅 project-check）模拟升级前的已有项目：project mode 不应重写它，
	// 而应提示补齐 mode-boundary / framework 门禁节点。
	legacyWorkflow := `{"schemaVersion":"twc/v1","nodes":[{"id":"project-check","builtin":"project-check"}]}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "truss.project", "workflows", "default.json"), []byte(legacyWorkflow), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := captureStdoutCode(func() int { return runProjectMode([]string{"embedded", dir}) })
	if code != 0 {
		t.Fatalf("project mode embedded exit=%d out=%s", code, out)
	}
	if got := projectJSONMap(t, dir)["developmentMode"]; got != "embedded" {
		t.Fatalf("developmentMode=%v", got)
	}
	agents := mustReadFile(t, filepath.Join(dir, "AGENTS.md"))
	if !strings.HasPrefix(agents, custom+"\n"+projecttemplates.AgentsBlockBegin+"\n") {
		t.Fatalf("无标记 AGENTS.md 应保留原内容并追加托管块: %q", agents)
	}
	if !strings.Contains(agents, "开发模式：embedded") {
		t.Fatalf("embedded overlay 缺失: %q", agents)
	}
	if _, err := os.Stat(filepath.Join(dir, "truss.project", "architecture.json")); !os.IsNotExist(err) {
		t.Fatal("embedded 模式不应生成 architecture.json")
	}
	embed := mustReadFile(t, filepath.Join(dir, "truss.project", "embed.json"))
	for _, want := range []string{`"schemaVersion": "twc/v1"`, `"trussVersion": "dev"`, `"runtimeVariant": "cli-only"`, `"dataDir": ".truss"`} {
		if !strings.Contains(embed, want) {
			t.Fatalf("embedded 缺 embed.json 预设时 project mode 应写入: %s", embed)
		}
	}
	if !strings.Contains(out, "已写入 embedded 配置预设") {
		t.Fatalf("project mode embedded 应提示已写 embed.json: %s", out)
	}
	if got := defaultWorkflowBuiltins(t, dir); !got["project-check"] || len(got) != 1 {
		t.Fatalf("embedded 模式 default workflow 应保持最小预设: %v", got)
	}
	if !strings.Contains(out, "需补的 default workflow 节点: mode-boundary") {
		t.Fatalf("project mode embedded 应提示补齐 mode-boundary: %s", out)
	}

	// governance → framework：追加/复用托管块并写 architecture 预设，workflow 仍不重写。
	out, code = captureStdoutCode(func() int { return runProjectMode([]string{"framework", dir}) })
	if code != 0 {
		t.Fatalf("project mode framework exit=%d out=%s", code, out)
	}
	agents = mustReadFile(t, filepath.Join(dir, "AGENTS.md"))
	if !strings.HasPrefix(agents, custom+"\n") || strings.Count(agents, projecttemplates.AgentsBlockBegin) != 1 {
		t.Fatalf("切换模式后应保留自定义前缀且只有一个托管块: %q", agents)
	}
	if !strings.Contains(agents, "开发模式：framework") || strings.Contains(agents, "开发模式：embedded") {
		t.Fatalf("切换模式应替换 overlay: %q", agents)
	}
	if got := projectJSONMap(t, dir)["developmentMode"]; got != "framework" {
		t.Fatalf("developmentMode=%v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "truss.project", "architecture.json")); err != nil {
		t.Fatalf("framework 缺 architecture.json 时应写预设: %v", err)
	}
	if strings.Contains(out, "已为 default workflow 补齐") {
		t.Fatalf("project mode 不应静默重写 workflow: %s", out)
	}
	if !strings.Contains(out, "需补的 default workflow 门禁节点") {
		t.Fatalf("应打印需补门禁节点提示: %s", out)
	}

	// framework → governance：architecture.json 保留不删（由用户/CR 决定同步），并提示。
	archBefore := mustReadFile(t, filepath.Join(dir, "truss.project", "architecture.json"))
	embedBefore := mustReadFile(t, filepath.Join(dir, "truss.project", "embed.json"))
	wfBefore := mustReadFile(t, filepath.Join(dir, "truss.project", "workflows", "default.json"))
	out, code = captureStdoutCode(func() int { return runProjectMode([]string{"governance", dir}) })
	if code != 0 {
		t.Fatalf("project mode governance exit=%d out=%s", code, out)
	}
	if got := projectJSONMap(t, dir)["developmentMode"]; got != "governance" {
		t.Fatalf("developmentMode=%v", got)
	}
	if got := mustReadFile(t, filepath.Join(dir, "truss.project", "architecture.json")); got != archBefore {
		t.Fatal("切回 governance 不应自动修改/删除 architecture.json")
	}
	if got := mustReadFile(t, filepath.Join(dir, "truss.project", "embed.json")); got != embedBefore {
		t.Fatal("切回 governance 不应自动修改/删除 embed.json")
	}
	if !strings.Contains(out, "已保留 architecture.json") {
		t.Fatalf("切换后应提示 architecture.json 已保留: %s", out)
	}
	// 旧版最小 workflow 缺 mode-boundary：只提示、不重写（CR-399）。
	if got := mustReadFile(t, filepath.Join(dir, "truss.project", "workflows", "default.json")); got != wfBefore {
		t.Fatalf("project mode governance 不应改写已有 workflow: %s", got)
	}
	if !strings.Contains(out, "需补的 default workflow 节点: mode-boundary") {
		t.Fatalf("project mode governance 应提示补齐 mode-boundary: %s", out)
	}
	if got := defaultWorkflowBuiltins(t, dir); !got["project-check"] || len(got) != 1 {
		t.Fatalf("project mode governance 不应补齐 workflow 节点: %v", got)
	}
	agents = mustReadFile(t, filepath.Join(dir, "AGENTS.md"))
	if !strings.Contains(agents, "开发模式：governance") || strings.Contains(agents, "开发模式：framework") {
		t.Fatalf("governance overlay 未替换: %q", agents)
	}
	if !strings.HasPrefix(agents, custom+"\n") {
		t.Fatalf("自定义 AGENTS 前缀丢失: %q", agents)
	}
}

func TestProjectModeRejectsMalformedAgentsWithoutPartialWrite(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "bad-agents")
	if code := runNewProjectMode([]string{dir}, false); code != 0 {
		t.Fatalf("new project exit=%d", code)
	}
	beforeProject := mustReadFile(t, filepath.Join(dir, "truss.project", "project.json"))
	beforeAgents := projecttemplates.AgentsBlockBegin + "\na\n" + projecttemplates.AgentsBlockBegin + "\nb\n" + projecttemplates.AgentsBlockEnd + "\n"
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(beforeAgents), 0o644); err != nil {
		t.Fatal(err)
	}
	errOut, code := captureStderrCode(func() int { return runProjectMode([]string{"framework", dir}) })
	if code != 1 {
		t.Fatalf("畸形托管块应退出 1，实际 %d stderr=%s", code, errOut)
	}
	if !strings.Contains(errOut, "托管块") {
		t.Fatalf("应提示托管块畸形: %s", errOut)
	}
	if got := mustReadFile(t, filepath.Join(dir, "truss.project", "project.json")); got != beforeProject {
		t.Fatal("AGENTS 畸形时不应部分写入 project.json")
	}
	if _, err := os.Stat(filepath.Join(dir, "truss.project", "architecture.json")); !os.IsNotExist(err) {
		t.Fatal("AGENTS 畸形时不应写入 architecture.json")
	}
	if got := mustReadFile(t, filepath.Join(dir, "AGENTS.md")); got != beforeAgents {
		t.Fatal("AGENTS.md 应保持原样")
	}
}

func TestProjectModeGovernanceWorkflowHintsAndPreservesConfig(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "gov-mode")
	if code := runNewProjectMode([]string{dir}, false); code != 0 {
		t.Fatalf("new project exit=%d", code)
	}
	// 新 governance 项目预设已含 mode-boundary：project mode governance 幂等且只提示已包含。
	wfBefore := mustReadFile(t, filepath.Join(dir, "truss.project", "workflows", "default.json"))
	out, code := captureStdoutCode(func() int { return runProjectMode([]string{"governance", dir}) })
	if code != 0 {
		t.Fatalf("project mode governance exit=%d out=%s", code, out)
	}
	if got := mustReadFile(t, filepath.Join(dir, "truss.project", "workflows", "default.json")); got != wfBefore {
		t.Fatalf("project mode governance 不应重写已含 mode-boundary 的 workflow: %s", got)
	}
	if !strings.Contains(out, "default workflow 已包含 mode-boundary 节点") {
		t.Fatalf("应提示 workflow 已含 mode-boundary: %s", out)
	}
	if got := defaultWorkflowBuiltins(t, dir); !got["project-check"] || !got["mode-boundary"] || len(got) != 2 {
		t.Fatalf("governance 预设 workflow 应含 project-check + mode-boundary: %v", got)
	}
	for _, rel := range []string{"architecture.json", "embed.json"} {
		if _, err := os.Stat(filepath.Join(dir, "truss.project", rel)); !os.IsNotExist(err) {
			t.Fatalf("project mode governance 不应生成 %s", rel)
		}
	}
	if rep := project.CheckProjectDir(filepath.Join(dir, "truss.project")); !rep.OK {
		t.Fatalf("project mode governance 后项目应通过校验: %v", rep.Violations)
	}

	// 旧项目（缺 developmentMode + 最小 workflow）已有 architecture.json（forbidTrussRuntime=true）
	// 与 embed.json：project mode governance 只更新 mode/AGENTS，workflow/架构/嵌入配置保持原样，
	// 并提示需补 mode-boundary 与 governance 边界语义（CR-399）。
	legacy := filepath.Join(root, "gov-legacy")
	if code := runNewProjectMode([]string{legacy}, false); code != 0 {
		t.Fatalf("new project exit=%d", code)
	}
	legacyWf := `{"schemaVersion":"twc/v1","description":"legacy","nodes":[{"id":"project-check","builtin":"project-check"}]}` + "\n"
	if err := os.WriteFile(filepath.Join(legacy, "truss.project", "workflows", "default.json"), []byte(legacyWf), 0o644); err != nil {
		t.Fatal(err)
	}
	arch := `{"schemaVersion":"twc/v1","governance":{"forbidTrussRuntime":true}}` + "\n"
	if err := os.WriteFile(filepath.Join(legacy, "truss.project", "architecture.json"), []byte(arch), 0o644); err != nil {
		t.Fatal(err)
	}
	embed := `{"schemaVersion":"twc/v1","trussVersion":"v2.7.11-alpha","runtimeVariant":"cli-only","dataDir":".truss","port":0,"lifecycle":"host-managed"}` + "\n"
	if err := os.WriteFile(filepath.Join(legacy, "truss.project", "embed.json"), []byte(embed), 0o644); err != nil {
		t.Fatal(err)
	}
	// 去掉 developmentMode，模拟旧项目缺省字段。
	rawProject := mustReadFile(t, filepath.Join(legacy, "truss.project", "project.json"))
	var obj map[string]any
	if err := json.Unmarshal([]byte(rawProject), &obj); err != nil {
		t.Fatal(err)
	}
	delete(obj, "developmentMode")
	legacyProject, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "truss.project", "project.json"), append(legacyProject, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	out, code = captureStdoutCode(func() int { return runProjectMode([]string{"governance", legacy}) })
	if code != 0 {
		t.Fatalf("project mode governance (legacy) exit=%d out=%s", code, out)
	}
	if got := projectJSONMap(t, legacy)["developmentMode"]; got != "governance" {
		t.Fatalf("旧项目应写入 developmentMode=governance: %v", got)
	}
	if got := mustReadFile(t, filepath.Join(legacy, "truss.project", "workflows", "default.json")); got != legacyWf {
		t.Fatalf("project mode governance 不应改写已有 workflow: %s", got)
	}
	if got := mustReadFile(t, filepath.Join(legacy, "truss.project", "architecture.json")); got != arch {
		t.Fatalf("project mode governance 不应改写 architecture.json: %s", got)
	}
	if got := mustReadFile(t, filepath.Join(legacy, "truss.project", "embed.json")); got != embed {
		t.Fatalf("project mode governance 不应改写 embed.json: %s", got)
	}
	if !strings.Contains(out, "需补的 default workflow 节点: mode-boundary") {
		t.Fatalf("project mode governance 应提示补齐 mode-boundary: %s", out)
	}
	for _, want := range []string{"mode-boundary", "forbidTrussRuntime", "GOV-002"} {
		if !strings.Contains(out, want) {
			t.Fatalf("governance 提示缺少 %q: %s", want, out)
		}
	}
	if got := defaultWorkflowBuiltins(t, legacy); !got["project-check"] || len(got) != 1 {
		t.Fatalf("project mode governance 不应补齐 workflow 节点: %v", got)
	}
	if rep := project.CheckProjectDir(filepath.Join(legacy, "truss.project")); !rep.OK {
		t.Fatalf("旧 governance 项目应仍能通过 project check: %v", rep.Violations)
	}
}

func TestProjectModeArgumentsAndMissingProject(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "args-app")
	if code := runNewProjectMode([]string{dir}, false); code != 0 {
		t.Fatalf("new project exit=%d", code)
	}
	before := mustReadFile(t, filepath.Join(dir, "truss.project", "project.json"))

	// 非法模式：退出码 2，打印可用值，不改文件。
	errOut, code := captureStderrCode(func() int { return runProjectMode([]string{"hybrid", dir}) })
	if code != 2 {
		t.Fatalf("非法模式应退出 2，实际 %d", code)
	}
	for _, want := range []string{"hybrid", "framework", "embedded", "governance"} {
		if !strings.Contains(errOut, want) {
			t.Fatalf("非法模式提示缺少 %q: %s", want, errOut)
		}
	}
	if got := mustReadFile(t, filepath.Join(dir, "truss.project", "project.json")); got != before {
		t.Fatal("非法模式不应修改 project.json")
	}

	// 参数数量不对：退出码 2。
	if _, code := captureStderrCode(func() int { return runProjectMode(nil) }); code != 2 {
		t.Fatalf("缺少参数应退出 2，实际 %d", code)
	}
	if _, code := captureStderrCode(func() int { return runProjectMode([]string{"framework", dir, dir}) }); code != 2 {
		t.Fatalf("参数过多应退出 2，实际 %d", code)
	}

	// 项目缺失：退出码 1。
	if _, code := captureStderrCode(func() int { return runProjectMode([]string{"framework", filepath.Join(root, "missing")}) }); code != 1 {
		t.Fatalf("项目缺失应退出 1，实际 %d", code)
	}

	// 损坏的 project.json：退出码 1，文件不动。
	badDir := filepath.Join(root, "broken")
	if err := os.MkdirAll(filepath.Join(badDir, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "truss.project", "project.json"), []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, code := captureStderrCode(func() int { return runProjectMode([]string{"framework", badDir}) }); code != 1 {
		t.Fatalf("损坏 project.json 应退出 1，实际 %d", code)
	}
	if got := mustReadFile(t, filepath.Join(badDir, "truss.project", "project.json")); got != "{not-json" {
		t.Fatal("损坏的 project.json 不应被改写")
	}
}

func TestProjectModeDoesNotOverwriteMismatchedArchitecture(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "arch-mismatch")
	if code := runNewProjectMode([]string{dir}, false); code != 0 {
		t.Fatalf("new project exit=%d", code)
	}
	arch := `{"schemaVersion":"twc/v1","mode":"governance"}` + "\n"
	archPath := filepath.Join(dir, "truss.project", "architecture.json")
	if err := os.WriteFile(archPath, []byte(arch), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := captureStdoutCode(func() int { return runProjectMode([]string{"framework", dir}) })
	if code != 0 {
		t.Fatalf("project mode exit=%d out=%s", code, out)
	}
	if got := mustReadFile(t, archPath); got != arch {
		t.Fatalf("architecture.json mode 不一致时不应被静默覆盖: %s", got)
	}
	if !strings.Contains(out, "不一致") {
		t.Fatalf("应提示 architecture.json mode 不一致: %s", out)
	}
}

func TestHelpDocumentsDevelopmentModes(t *testing.T) {
	for _, tc := range []struct {
		cmd  string
		want []string
	}{
		{"new", []string{"--mode", "governance", "framework", "embedded", "--agents"}},
		{"quickstart", []string{"--mode", "governance", "framework", "--agents"}},
		{"project", []string{"project mode", "project init", "-mode", "framework", "embedded", "governance", "MODE-003", "architecture.json"}},
	} {
		text, ok := helpFor(tc.cmd)
		if !ok {
			t.Fatalf("helpFor(%q) 缺失", tc.cmd)
		}
		for _, want := range tc.want {
			if !strings.Contains(text, want) {
				t.Fatalf("helpFor(%q) 缺少 %q:\n%s", tc.cmd, want, text)
			}
		}
	}
}
