package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

func newProjectTestTemp(t *testing.T) string {
	t.Helper()
	base := os.Getenv("TEMP")
	if base == "" {
		base = os.Getenv("TMP")
	}
	if base == "" {
		base = os.TempDir()
	}
	dir, err := os.MkdirTemp(base, "truss-new-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestNewProjectStandaloneAndCustomAgents(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "hello")
	agents := filepath.Join(root, "MY_AGENTS.md")
	custom := "# custom agents\nuse my workflow\n"
	if err := os.WriteFile(agents, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runNewProjectMode([]string{"-agents", agents, dir}, false); code != 0 {
		t.Fatalf("new project exit=%d", code)
	}
	if rep := project.CheckProjectDir(filepath.Join(dir, "truss.project")); !rep.OK {
		t.Fatalf("new project check: %v", rep.Violations)
	}
	if _, err := os.Stat(filepath.Join(dir, "truss.workspace")); !os.IsNotExist(err) {
		t.Fatal("standalone quickstart should not generate truss.workspace (workspace unbind)")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md")); string(got) != custom {
		t.Fatalf("--agents 应原样复制，got %q", got)
	}
	roadmap, _ := os.ReadFile(filepath.Join(dir, "ROADMAP.md"))
	if !strings.Contains(string(roadmap), "唯一事实来源") || !strings.Contains(string(roadmap), "hello") {
		t.Fatalf("ROADMAP 模板不对: %s", roadmap)
	}
	for _, unexpected := range []string{"go.mod", "main.go", "package.json"} {
		if _, err := os.Stat(filepath.Join(dir, unexpected)); !os.IsNotExist(err) {
			t.Fatalf("不应生成语言文件 %s", unexpected)
		}
	}
}

func TestNewProjectRegistersIntoExistingWorkspaceAndWorkflowAdd(t *testing.T) {
	root := newProjectTestTemp(t)
	ws := filepath.Join(root, "ws")
	if code := runNewWorkspace([]string{ws}); code != 0 {
		t.Fatalf("new workspace exit=%d", code)
	}
	app := filepath.Join(ws, "app")
	if code := runNewProjectMode([]string{app}, false); code != 0 {
		t.Fatalf("new project in workspace exit=%d", code)
	}
	if _, err := os.Stat(filepath.Join(app, "truss.workspace")); !os.IsNotExist(err) {
		t.Fatal("已有 workspace 时项目内不应再生成 truss.workspace")
	}
	if rep := workspace.CheckDir(filepath.Join(ws, "truss.workspace")); !rep.OK {
		t.Fatalf("workspace check: %v", rep.Violations)
	}
	if code := runWorkflowCommand([]string{"add", "-dir", app, "devnote"}); code != 0 {
		t.Fatalf("workflow add exit=%d", code)
	}
	if _, err := os.Stat(filepath.Join(app, "truss.project", "workflows", "devnote.json")); err != nil {
		t.Fatalf("devnote workflow 未加入: %v", err)
	}
	if wfs, err := findWorkflowsForList(app); err != nil || strings.Join(wfs, ",") != "default,devnote" {
		t.Fatalf("workflow list = %v %v", wfs, err)
	}
	if rerrs := checkRoadmapDir(app); len(rerrs) > 0 {
		t.Fatalf("workflow add 后 ROADMAP 应同步并通过校验: %v", rerrs)
	}
	if raw, _ := os.ReadFile(filepath.Join(app, "ROADMAP.md")); !strings.Contains(string(raw), "workflows/devnote.json") {
		t.Fatal("ROADMAP Workflows 表应包含 devnote")
	}
	if code := runNewProjectMode([]string{"-agents", filepath.Join(root, "missing.md"), filepath.Join(root, "bad")}, false); code == 0 {
		t.Fatal("缺失 --agents 文件应失败")
	}
}

func TestHelpListsTopLevelCommands(t *testing.T) {
	if code := runHelp(nil); code != 0 {
		t.Fatalf("help exit=%d", code)
	}
	if code := runHelp([]string{"new"}); code != 0 {
		t.Fatalf("help new exit=%d", code)
	}
	if code := runHelp([]string{"no-such"}); code != 2 {
		t.Fatalf("unknown help exit=%d", code)
	}
}

func TestRoadmapCheck(t *testing.T) {
	root := newProjectTestTemp(t)
	dir := filepath.Join(root, "roadmap-check")
	if code := runNewProjectMode([]string{dir}, false); code != 0 {
		t.Fatalf("new project exit=%d", code)
	}
	if errs := checkRoadmapDir(dir); len(errs) != 0 {
		t.Fatalf("新项目 ROADMAP 应通过: %v", errs)
	}
	path := filepath.Join(dir, "ROADMAP.md")
	raw, _ := os.ReadFile(path)
	_ = os.WriteFile(path, []byte(strings.Replace(string(raw), "## 里程碑", "## milestones", 1)), 0o644)
	if errs := checkRoadmapDir(dir); len(errs) == 0 {
		t.Fatal("缺少里程碑章节应校验失败")
	}
}
