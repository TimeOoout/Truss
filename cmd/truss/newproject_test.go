package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/support/contractdocs"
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

func captureStdoutCode(fn func() int) (string, int) {
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		return "", -1
	}
	os.Stdout = w
	ch := make(chan string, 1)
	go func() { b, _ := io.ReadAll(r); r.Close(); ch <- string(b) }()
	code := fn()
	w.Close()
	os.Stdout = old
	return <-ch, code
}

func TestCR382VersionMainHelper(t *testing.T) {
	if os.Getenv("TRUSS_CR382_MAIN_HELPER") != "1" {
		return
	}
	idx := -1
	for i, a := range os.Args {
		if a == "--" {
			idx = i
			break
		}
	}
	if idx < 0 {
		os.Exit(99)
	}
	version = "v2.7.0-beta-testinjected"
	os.Args = append([]string{"truss"}, os.Args[idx+1:]...)
	main()
	os.Exit(0)
}

func TestCR382VersionCLIFlagsAndHelp(t *testing.T) {
	for _, arg := range []string{"version", "--version", "-version"} {
		work := t.TempDir()
		cmd := exec.Command(os.Args[0], "-test.run=TestCR382VersionMainHelper", "--", arg)
		cmd.Dir = work
		env := append([]string{}, os.Environ()...)
		env = append(env, "TRUSS_CR382_MAIN_HELPER=1", "TRUSS_DATA="+filepath.Join(work, "should-not-create-data"))
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s must exit 0, got err=%v out=%s", arg, err, string(out))
		}
		if !strings.Contains(string(out), "truss version v2.7.0-beta-testinjected") {
			t.Fatalf("%s did not print injected version: %q", arg, string(out))
		}
		entries, _ := os.ReadDir(work)
		if len(entries) != 0 {
			t.Fatalf("%s must not initialize dataDir or write files in cwd, found %v", arg, entries)
		}
	}
	// 不支持 -v（保留给未来 verbose），不能静默当作 version。
	cmdV := exec.Command(os.Args[0], "-test.run=TestCR382VersionMainHelper", "--", "-v")
	cmdV.Env = append(os.Environ(), "TRUSS_CR382_MAIN_HELPER=1")
	if out, err := cmdV.CombinedOutput(); err == nil {
		t.Fatalf("-v must not be accepted as version: %s", string(out))
	}

	if txt, ok := helpFor("version"); !ok || !strings.Contains(txt, "--version") || !strings.Contains(txt, "-version") {
		t.Fatalf("helpFor(version) missing: %q %v", txt, ok)
	}
	outList, codeList := captureStdoutCode(func() int { return runHelp(nil) })
	if codeList != 0 || !strings.Contains(outList, "version") {
		t.Fatalf("top-level help must list version: code=%d", codeList)
	}
	outHelpV, codeHelpV := captureStdoutCode(func() int { return runHelp([]string{"version"}) })
	if codeHelpV != 0 || !strings.Contains(outHelpV, "truss version") {
		t.Fatalf("truss help version failed: code=%d out=%s", codeHelpV, outHelpV)
	}
}

func TestCR383QuickstartAgentFirstAndDocsConsistent(t *testing.T) {
	root := newProjectTestTemp(t)
	app := filepath.Join(root, "my-app")
	out, code := captureStdoutCode(func() int { return runQuickstart([]string{app}) })
	if code != 0 {
		t.Fatalf("quickstart exit=%d out=%s", code, out)
	}
	if strings.Contains(out, "终端 A") || strings.Contains(out, "终端 B") {
		t.Fatalf("quickstart output must not contain 终端 A/B:\n%s", out)
	}
	for _, want := range []string{"AGENTS.md", "ROADMAP.md", "truss serve -daemon", "truss status", "truss run -workflow default ."} {
		if !strings.Contains(out, want) {
			t.Fatalf("quickstart output missing %q:\n%s", want, out)
		}
	}
	// agent 主路径应出现在手动参考命令之前。
	agentIdx := strings.Index(out, "AGENTS.md")
	manualIdx := strings.Index(out, "truss run -workflow default .")
	if agentIdx < 0 || manualIdx < 0 || agentIdx > manualIdx {
		t.Fatalf("agent handoff must be primary path before manual run reference:\n%s", out)
	}
	// 生成的 AGENTS.md 与 ROADMAP.md 必须存在。
	for _, name := range []string{"AGENTS.md", "ROADMAP.md"} {
		if _, err := os.Stat(filepath.Join(app, name)); err != nil {
			t.Fatalf("generated %s missing: %v", name, err)
		}
	}

	repoRoot := filepath.Join("..", "..")
	readmeRaw, err := os.ReadFile(filepath.Join(repoRoot, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := strings.ReplaceAll(string(readmeRaw), "\r\n", "\n")
	readmeSection := func(title string) string {
		t.Helper()
		start := strings.Index(readme, title)
		if start < 0 {
			t.Fatalf("README missing %s section", title)
		}
		rest := readme[start:]
		end := strings.Index(rest[len(title):], "\n## ")
		if end < 0 {
			t.Fatalf("README %s section has no end marker", title)
		}
		return rest[:len(title)+end]
	}
	readmeQS := readmeSection("## 快速开始")
	readmeAdvanced := readmeSection("## 进阶开发")
	if strings.Index(readme, "## 快速开始") > strings.Index(readme, "## 进阶开发") {
		t.Fatal("README 进阶开发 must follow 快速开始")
	}
	if strings.Contains(readmeQS, "终端 A") || strings.Contains(readmeQS, "终端 B") {
		t.Fatalf("README quickstart must not contain 终端 A/B:\n%s", readmeQS)
	}
	// 快速开始是“把项目交给 agent，并叮嘱先装 Hook”的短路径；手动命令细节放进阶开发。
	for _, want := range []string{"AGENTS.md", "ROADMAP.md", "Hook", "agent"} {
		if !strings.Contains(readmeQS, want) {
			t.Fatalf("README quickstart missing %q", want)
		}
	}
	if strings.Contains(readmeQS, "truss serve -daemon") {
		t.Fatalf("README quickstart should leave manual host commands to 进阶使用:\n%s", readmeQS)
	}
	if got := strings.Count(strings.TrimSpace(readmeQS), "\n") + 1; got > 40 {
		t.Fatalf("README quickstart should stay short (got %d lines); move details to 进阶使用", got)
	}
	for _, want := range []string{"truss quickstart", "truss serve -daemon", "truss hook install --host claude-code", "truss hook install --host dsh", "AGENTS.md", "ROADMAP.md"} {
		if !strings.Contains(readmeAdvanced, want) {
			t.Fatalf("README 进阶开发 missing %q", want)
		}
	}
	// 反馈 010–014：README 要写清插件 UI 打开方式与数据目录权限排查。
	for _, want := range []string{"truss plugin ui", "Access is denied", "TRUSS_DATA"} {
		if !strings.Contains(readmeAdvanced, want) {
			t.Fatalf("README 进阶开发 missing %q", want)
		}
	}

	embedded, err := contractdocs.ReadTopic("quickstart")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(embedded, "终端 A") || strings.Contains(embedded, "终端 B") {
		t.Fatal("embedded docs quickstart still has 终端 A/B")
	}
	if !strings.Contains(embedded, "AGENTS.md") || !strings.Contains(embedded, "ROADMAP.md") || !strings.Contains(embedded, "truss serve -daemon") {
		t.Fatal("embedded docs quickstart must describe agent handoff and daemon host")
	}
	// 内嵌文档必须说清 Hook 的职责/DSH 多实例限制，以及 agent 主动提示打开插件 UI。
	hooksDoc, err := contractdocs.ReadTopic("agent-hooks")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"不会启动插件", "多项目与多实例", "实例注册表", "按 Agent 会话路由", "route-by-project", "truss instance"} {
		if !strings.Contains(hooksDoc, want) {
			t.Fatalf("embedded docs agent-hooks missing %q", want)
		}
	}
	dshPluginDoc, err := contractdocs.ReadTopic("dsh-plugin")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"dsh.bundle.patch", "cordis.patch.yml", "inject", "agent/created", "plugin_manager", "install_bundle", "truss-session-router-bundle", "assets/dsh-router/index.js", "writeDshRouterBundle", "truss docs dsh-plugin"} {
		if !strings.Contains(dshPluginDoc, want) {
			t.Fatalf("embedded docs dsh-plugin missing %q", want)
		}
	}
	uiDoc, err := contractdocs.ReadTopic("plugin-ui")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"truss plugin ui", "-no-open", "主动告诉用户"} {
		if !strings.Contains(uiDoc, want) {
			t.Fatalf("embedded docs plugin-ui missing %q", want)
		}
	}
	cliDocOut, cliDocCode := captureStdoutCode(func() int { return runDocs([]string{"quickstart"}) })
	if cliDocCode != 0 || cliDocOut == "" || strings.Contains(cliDocOut, "终端 A") || !strings.Contains(cliDocOut, "truss serve -daemon") {
		t.Fatalf("truss docs quickstart output mismatch: code=%d", cliDocCode)
	}
}
