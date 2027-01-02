package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/services/projecttemplates"
	"github.com/TimeOoout/truss/twc/project"
)

func TestProjectInitWithoutModeKeepsTemplateBehavior(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "plain-init")
	out, code := captureStdoutCode(func() int { return runProjectInit([]string{"-template", "minimal", dir}) })
	if code != 0 {
		t.Fatalf("project init exit=%d out=%s", code, out)
	}
	proj := projectJSONMap(t, dir)
	if _, ok := proj["developmentMode"]; ok {
		t.Fatalf("不传 -mode 时不应写 developmentMode: %v", proj)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal("不传 -mode 时不应创建根 AGENTS.md")
	}
	if _, err := os.Stat(filepath.Join(dir, "truss.project", "architecture.json")); !os.IsNotExist(err) {
		t.Fatal("不传 -mode 时不应创建 architecture.json")
	}
	if got := defaultWorkflowBuiltins(t, dir); !got["project-check"] || len(got) != 1 {
		t.Fatalf("minimal 模板 workflow 应保持原样: %v", got)
	}
	if rep := project.CheckProjectDir(filepath.Join(dir, "truss.project")); !rep.OK {
		t.Fatalf("project init 项目应通过校验: %v", rep.Violations)
	}
}

func TestProjectInitFrameworkMode(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "fw-init")
	out, code := captureStdoutCode(func() int { return runProjectInit([]string{"-template", "minimal", "-mode", "framework", dir}) })
	if code != 0 {
		t.Fatalf("project init -mode framework exit=%d out=%s", code, out)
	}
	if !strings.Contains(out, "framework") {
		t.Fatalf("输出应说明开发模式: %s", out)
	}
	proj := projectJSONMap(t, dir)
	if proj["developmentMode"] != "framework" {
		t.Fatalf("developmentMode=%v", proj["developmentMode"])
	}
	for _, field := range []string{"name", "description", "acceptance", "failurePolicy"} {
		if _, ok := proj[field]; !ok {
			t.Fatalf("模板 project.json 字段 %s 丢失: %v", field, proj)
		}
	}
	agents := mustReadFile(t, filepath.Join(dir, "AGENTS.md"))
	if !strings.HasPrefix(agents, projecttemplates.AgentsBlockBegin+"\n") || !strings.HasSuffix(agents, projecttemplates.AgentsBlockEnd+"\n") {
		t.Fatalf("-mode 应确保根 AGENTS.md 托管块: %q", agents)
	}
	for _, want := range []string{"# AGENTS.md — " + filepath.Base(dir), "开发模式：framework"} {
		if !strings.Contains(agents, want) {
			t.Fatalf("framework AGENTS.md 缺少 %q: %q", want, agents)
		}
	}
	if got := mustReadFile(t, filepath.Join(dir, "truss.project", "architecture.json")); got != projecttemplates.FrameworkArchitectureJSON {
		t.Fatalf("framework 应写 architecture.json 预设: %s", got)
	}
	builtins := defaultWorkflowBuiltins(t, dir)
	for _, want := range []string{"project-check", "arch-check", "records-validate", "index-check", "decision-gate", "review-gate"} {
		if !builtins[want] {
			t.Fatalf("framework default workflow 缺少 builtin %q: %v", want, builtins)
		}
	}
	// 模板原有的 check 节点应保留，只追加缺失的门禁节点。
	if raw := mustReadFile(t, filepath.Join(dir, "truss.project", "workflows", "default.json")); !strings.Contains(raw, `"id": "check"`) {
		t.Fatalf("模板原有节点应保留: %s", raw)
	}
	if rep := project.CheckProjectDir(filepath.Join(dir, "truss.project")); !rep.OK {
		t.Fatalf("project init -mode framework 生成后应通过 project check: %v", rep.Violations)
	}
}

func TestProjectInitFrameworkModeDevWorkflowTemplate(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "fw-dev")
	if _, code := captureStdoutCode(func() int { return runProjectInit([]string{"-template", "dev-workflow", "-mode", "framework", dir}) }); code != 0 {
		t.Fatalf("project init dev-workflow exit=%d", code)
	}
	raw := mustReadFile(t, filepath.Join(dir, "truss.project", "workflows", "default.json"))
	for _, want := range []string{`"id": "check"`, `"id": "fix"`, `"id": "test"`} {
		if !strings.Contains(raw, want) {
			t.Fatalf("dev-workflow 原有节点 %s 应保留: %s", want, raw)
		}
	}
	builtins := defaultWorkflowBuiltins(t, dir)
	for _, want := range []string{"project-check", "go-test", "arch-check", "records-validate", "index-check", "decision-gate", "review-gate"} {
		if !builtins[want] {
			t.Fatalf("dev-workflow + framework 缺少 builtin %q: %v", want, builtins)
		}
	}
	if rep := project.CheckProjectDir(filepath.Join(dir, "truss.project")); !rep.OK {
		t.Fatalf("dev-workflow + framework 应通过 project check: %v", rep.Violations)
	}
}

func TestProjectInitEmbeddedModeNormalizesAndScaffolds(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "emb-init")
	// flags 放在位置参数之后也应可用。
	if _, code := captureStdoutCode(func() int { return runProjectInit([]string{dir, "-mode", " Embedded ", "-template", "minimal"}) }); code != 0 {
		t.Fatalf("project init embedded exit=%d", code)
	}
	if got := projectJSONMap(t, dir)["developmentMode"]; got != "embedded" {
		t.Fatalf("developmentMode 应规范化为 embedded: %v", got)
	}
	agents := mustReadFile(t, filepath.Join(dir, "AGENTS.md"))
	if !strings.Contains(agents, "开发模式：embedded") {
		t.Fatalf("embedded overlay 缺失: %q", agents)
	}
	if _, err := os.Stat(filepath.Join(dir, "truss.project", "architecture.json")); !os.IsNotExist(err) {
		t.Fatal("embedded 不应生成 architecture.json")
	}
	embed := mustReadFile(t, filepath.Join(dir, "truss.project", "embed.json"))
	for _, want := range []string{`"schemaVersion": "twc/v1"`, `"trussVersion": "dev"`, `"runtimeVariant": "cli-only"`, `"dataDir": ".truss"`, `"port": 0`, `"lifecycle": "host-managed"`} {
		if !strings.Contains(embed, want) {
			t.Fatalf("embedded embed.json 缺少 %s: %s", want, embed)
		}
	}
	if got := defaultWorkflowBuiltins(t, dir); !got["project-check"] || !got["mode-boundary"] || len(got) != 2 {
		t.Fatalf("embedded 应在模板 workflow 基础上补齐 mode-boundary: %v", got)
	}
	if rep := project.CheckProjectDir(filepath.Join(dir, "truss.project")); !rep.OK {
		t.Fatalf("embedded 项目应通过校验: %v", rep.Violations)
	}
}

func TestProjectInitModeOverridesTemplateModeAndPreservesExistingAgents(t *testing.T) {
	root := newProjectTestTemp(t)
	tplDir := filepath.Join(root, "custom-tpl")
	if err := os.MkdirAll(filepath.Join(tplDir, "truss.project", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	tplProject := `{
  "schemaVersion": "twc/v1",
  "name": "{{name}}",
  "description": "custom template {{name}}",
  "acceptance": ["custom acceptance"],
  "failurePolicy": "abort",
  "developmentMode": "framework"
}
`
	if err := os.WriteFile(filepath.Join(tplDir, "truss.project", "project.json"), []byte(tplProject), 0o644); err != nil {
		t.Fatal(err)
	}
	tplWorkflow := `{"schemaVersion":"twc/v1","description":"custom","nodes":[{"id":"check","builtin":"project-check"}]}`
	if err := os.WriteFile(filepath.Join(tplDir, "truss.project", "workflows", "default.json"), []byte(tplWorkflow), 0o644); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(root, "custom-init")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	customAgents := "# 已有项目约定\n\n请保留我。\n"
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(customAgents), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code := captureStdoutCode(func() int { return runProjectInit([]string{"-template", tplDir, "-mode", "governance", dir}) })
	if code != 0 {
		t.Fatalf("project init custom template exit=%d out=%s", code, out)
	}
	proj := projectJSONMap(t, dir)
	if proj["developmentMode"] != "governance" {
		t.Fatalf("模板自带的 developmentMode 应被 -mode 覆盖: %v", proj["developmentMode"])
	}
	if proj["description"] != "custom template custom-init" || proj["name"] != "custom-init" {
		t.Fatalf("模板渲染字段应保留: %v", proj)
	}
	agents := mustReadFile(t, filepath.Join(dir, "AGENTS.md"))
	before, block, after := splitAgentsBlock(t, agents)
	if before != customAgents+"\n" || after != "\n" {
		t.Fatalf("已有 AGENTS.md 块外内容应保留: before=%q after=%q", before, after)
	}
	if !strings.Contains(block, "开发模式：governance") || strings.Contains(block, "开发模式：framework") {
		t.Fatalf("应写入 governance overlay: %q", block)
	}
	if _, err := os.Stat(filepath.Join(dir, "truss.project", "architecture.json")); !os.IsNotExist(err) {
		t.Fatal("governance 覆盖后不应生成 architecture.json")
	}
	if _, err := os.Stat(filepath.Join(dir, "truss.project", "embed.json")); !os.IsNotExist(err) {
		t.Fatal("governance 覆盖后不应生成 embed.json")
	}
	// governance 初始化应在保留模板原有节点/description 的前提下末尾串接 mode-boundary（CR-399）。
	wfRaw := mustReadFile(t, filepath.Join(dir, "truss.project", "workflows", "default.json"))
	wfDag, wfVs := project.ParseWorkflowDAG([]byte(wfRaw))
	if wfDag == nil || len(wfVs) != 0 {
		t.Fatalf("补齐 mode-boundary 后的 default workflow 应合法: %v", wfVs)
	}
	if wfDag.Description != "custom" {
		t.Fatalf("模板 workflow description 应保留: %q", wfDag.Description)
	}
	if len(wfDag.Nodes) != 2 || wfDag.Nodes[0].ID != "check" || wfDag.Nodes[0].Builtin != "project-check" {
		t.Fatalf("模板原有节点应保留: %+v", wfDag.Nodes)
	}
	last := wfDag.Nodes[1]
	if last.ID != "mode-boundary" || last.Builtin != "mode-boundary" || len(last.After) != 1 || last.After[0] != "check" {
		t.Fatalf("governance 应在模板 workflow 末尾串接 mode-boundary: %+v", last)
	}
	if rep := project.CheckProjectDir(filepath.Join(dir, "truss.project")); !rep.OK {
		t.Fatalf("生成项目应通过校验: %v", rep.Violations)
	}
}

func TestProjectInitGovernanceModeScaffoldsModeBoundary(t *testing.T) {
	root := newProjectTestTemp(t)

	// 内置 minimal 模板 + -mode governance：保留模板节点，末尾补齐 mode-boundary。
	minDir := filepath.Join(root, "gov-init")
	out, code := captureStdoutCode(func() int { return runProjectInit([]string{"-template", "minimal", "-mode", "governance", minDir}) })
	if code != 0 {
		t.Fatalf("project init -mode governance exit=%d out=%s", code, out)
	}
	if got := projectJSONMap(t, minDir)["developmentMode"]; got != "governance" {
		t.Fatalf("developmentMode=%v", got)
	}
	agents := mustReadFile(t, filepath.Join(minDir, "AGENTS.md"))
	if !strings.Contains(agents, "开发模式：governance") || !strings.HasPrefix(agents, projecttemplates.AgentsBlockBegin+"\n") {
		t.Fatalf("governance overlay/托管块缺失: %q", agents)
	}
	for _, rel := range []string{"architecture.json", "embed.json"} {
		if _, err := os.Stat(filepath.Join(minDir, "truss.project", rel)); !os.IsNotExist(err) {
			t.Fatalf("governance 不应生成 %s", rel)
		}
	}
	builtins := defaultWorkflowBuiltins(t, minDir)
	if !builtins["project-check"] || !builtins["mode-boundary"] || len(builtins) != 2 {
		t.Fatalf("governance 应补齐 project-check + mode-boundary: %v", builtins)
	}
	minWf := mustReadFile(t, filepath.Join(minDir, "truss.project", "workflows", "default.json"))
	if !strings.Contains(minWf, `"id": "check"`) || !strings.Contains(minWf, `"builtin": "project-check"`) {
		t.Fatalf("minimal 模板原有节点应保留: %s", minWf)
	}
	if rep := project.CheckProjectDir(filepath.Join(minDir, "truss.project")); !rep.OK {
		t.Fatalf("governance 项目应通过校验: %v", rep.Violations)
	}

	// 内置 dev-workflow 模板 + -mode governance：check→fix→test 保留，末尾串接 mode-boundary。
	devDir := filepath.Join(root, "gov-dev-init")
	if _, code := captureStdoutCode(func() int {
		return runProjectInit([]string{"-template", "dev-workflow", "-mode", "governance", devDir})
	}); code != 0 {
		t.Fatalf("project init dev-workflow -mode governance exit=%d", code)
	}
	devWf := mustReadFile(t, filepath.Join(devDir, "truss.project", "workflows", "default.json"))
	for _, want := range []string{`"id": "check"`, `"id": "fix"`, `"id": "test"`, `"id": "mode-boundary"`} {
		if !strings.Contains(devWf, want) {
			t.Fatalf("dev-workflow + governance 缺少 %s: %s", want, devWf)
		}
	}
	devBuiltins := defaultWorkflowBuiltins(t, devDir)
	for _, want := range []string{"project-check", "go-test", "mode-boundary"} {
		if !devBuiltins[want] {
			t.Fatalf("dev-workflow + governance 缺少 builtin %q: %v", want, devBuiltins)
		}
	}
	if rep := project.CheckProjectDir(filepath.Join(devDir, "truss.project")); !rep.OK {
		t.Fatalf("dev-workflow + governance 应通过校验: %v", rep.Violations)
	}
}

func TestProjectInitInvalidModeExitsTwoWithoutWriting(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "bad-mode-init")
	errOut, code := captureStderrCode(func() int { return runProjectInit([]string{"-template", "minimal", "-mode", "bogus", dir}) })
	if code != 2 {
		t.Fatalf("非法 -mode 应退出 2，实际 %d", code)
	}
	for _, want := range []string{"bogus", "framework", "embedded", "governance"} {
		if !strings.Contains(errOut, want) {
			t.Fatalf("非法 -mode 提示缺少 %q: %s", want, errOut)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "truss.project")); !os.IsNotExist(err) {
		t.Fatal("非法 -mode 不应写入项目文件")
	}
}
