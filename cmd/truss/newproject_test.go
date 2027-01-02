package main

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/services/projecttemplates"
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

func TestQuickstartAndNewProjectModes(t *testing.T) {
	root := newProjectTestTemp(t)
	readAgents := func(dir string) string { return mustReadFile(t, filepath.Join(dir, "AGENTS.md")) }

	// 默认 quickstart：governance，带托管块与 governance overlay。
	gov := filepath.Join(root, "gov-app")
	out, code := captureStdoutCode(func() int { return runQuickstart([]string{gov}) })
	if code != 0 {
		t.Fatalf("quickstart exit=%d out=%s", code, out)
	}
	if !strings.Contains(out, "governance") {
		t.Fatalf("quickstart 输出应说明开发模式: %s", out)
	}
	if got := projectJSONMap(t, gov)["developmentMode"]; got != "governance" {
		t.Fatalf("默认 quickstart developmentMode=%v", got)
	}
	agents := readAgents(gov)
	if !strings.HasPrefix(agents, projecttemplates.AgentsBlockBegin+"\n") || !strings.HasSuffix(agents, projecttemplates.AgentsBlockEnd+"\n") {
		t.Fatalf("新项目 AGENTS.md 应带托管块: %q", agents)
	}
	for _, want := range []string{"# AGENTS.md — gov-app", "开发模式：governance"} {
		if !strings.Contains(agents, want) {
			t.Fatalf("默认 AGENTS.md 缺少 %q", want)
		}
	}
	if _, err := os.Stat(filepath.Join(gov, "truss.project", "architecture.json")); !os.IsNotExist(err) {
		t.Fatal("governance 不应生成 architecture.json")
	}
	if got := defaultWorkflowBuiltins(t, gov); !got["project-check"] || !got["mode-boundary"] || len(got) != 2 {
		t.Fatalf("governance default workflow 应含 project-check 与 mode-boundary: %v", got)
	}
	if rep := project.CheckProjectDir(filepath.Join(gov, "truss.project")); !rep.OK {
		t.Fatalf("governance 新项目应通过校验: %v", rep.Violations)
	}
	// CR-399：governance 配置 governance.forbidTrussRuntime=true 时，default workflow 已含
	// mode-boundary，GOV-002 才能在 default workflow 中执行（未配置时 mode-boundary 直接通过）。
	if err := os.WriteFile(filepath.Join(gov, "truss.project", "architecture.json"),
		[]byte(`{"schemaVersion":"twc/v1","governance":{"forbidTrussRuntime":true}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := defaultWorkflowBuiltins(t, gov); !got["mode-boundary"] {
		t.Fatalf("forbidTrussRuntime=true 的 governance 新项目 default workflow 必须包含 mode-boundary: %v", got)
	}
	if rep := project.CheckProjectDir(filepath.Join(gov, "truss.project")); !rep.OK {
		t.Fatalf("带 governance.forbidTrussRuntime 配置的 governance 新项目应通过校验: %v", rep.Violations)
	}

	// --mode framework：architecture 预设 + 门禁 workflow + framework overlay。
	fw := filepath.Join(root, "fw-app")
	out, code = captureStdoutCode(func() int { return runQuickstart([]string{"--mode", "framework", fw}) })
	if code != 0 {
		t.Fatalf("quickstart --mode framework exit=%d out=%s", code, out)
	}
	if got := projectJSONMap(t, fw)["developmentMode"]; got != "framework" {
		t.Fatalf("framework developmentMode=%v", got)
	}
	agents = readAgents(fw)
	for _, want := range []string{"# AGENTS.md — fw-app", "开发模式：framework", "决策记录", "独立 CR", "DEC-001", "REV-001"} {
		if !strings.Contains(agents, want) {
			t.Fatalf("framework AGENTS.md 缺少 %q", want)
		}
	}
	archPath := filepath.Join(fw, "truss.project", "architecture.json")
	if got := mustReadFile(t, archPath); got != projecttemplates.FrameworkArchitectureJSON {
		t.Fatalf("framework 应生成 architecture 预设: %s", got)
	}
	builtins := defaultWorkflowBuiltins(t, fw)
	for _, want := range []string{"project-check", "arch-check", "records-validate", "index-check", "decision-gate", "review-gate"} {
		if !builtins[want] {
			t.Fatalf("framework default workflow 缺少 builtin %q: %v", want, builtins)
		}
	}
	if rep := project.CheckProjectDir(filepath.Join(fw, "truss.project")); !rep.OK {
		t.Fatalf("framework quickstart 生成后应通过 project check: %v", rep.Violations)
	}

	// new project --mode embedded。
	emb := filepath.Join(root, "emb-app")
	if _, code := captureStdoutCode(func() int { return runNewProjectMode([]string{"--mode", "embedded", emb}, false) }); code != 0 {
		t.Fatalf("new project --mode embedded exit=%d", code)
	}
	if got := projectJSONMap(t, emb)["developmentMode"]; got != "embedded" {
		t.Fatalf("embedded developmentMode=%v", got)
	}
	agents = readAgents(emb)
	for _, want := range []string{"开发模式：embedded", "宿主是主体", "internal/"} {
		if !strings.Contains(agents, want) {
			t.Fatalf("embedded AGENTS.md 缺少 %q", want)
		}
	}
	if _, err := os.Stat(filepath.Join(emb, "truss.project", "architecture.json")); !os.IsNotExist(err) {
		t.Fatal("embedded 不应生成 architecture.json")
	}
	embedPath := filepath.Join(emb, "truss.project", "embed.json")
	embedRaw := mustReadFile(t, embedPath)
	var embedSpec map[string]any
	if err := json.Unmarshal([]byte(embedRaw), &embedSpec); err != nil {
		t.Fatalf("embedded embed.json 非法: %v", err)
	}
	if embedSpec["schemaVersion"] != "twc/v1" || embedSpec["runtimeVariant"] != "cli-only" || embedSpec["dataDir"] != ".truss" {
		t.Fatalf("embedded embed.json 预设字段不对: %v", embedSpec)
	}
	if embedSpec["trussVersion"] != "dev" {
		t.Fatalf("embedded embed.json 应写入 CLI 版本 pin: %v", embedSpec["trussVersion"])
	}
	if got := defaultWorkflowBuiltins(t, emb); !got["project-check"] || !got["mode-boundary"] || len(got) != 2 {
		t.Fatalf("embedded default workflow 应含 project-check 与 mode-boundary: %v", got)
	}
	if rep := project.CheckProjectDir(filepath.Join(emb, "truss.project")); !rep.OK {
		t.Fatalf("embedded 新项目应通过校验: %v", rep.Violations)
	}

	// --agents 与 --mode 同用：自定义 AGENTS 原样复制，不追加托管块；mode/预设仍按 --mode。
	customAgents := filepath.Join(root, "CUSTOM_AGENTS.md")
	custom := "# custom agents\nuse my workflow\n"
	if err := os.WriteFile(customAgents, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	customApp := filepath.Join(root, "custom-app")
	if _, code := captureStdoutCode(func() int {
		return runNewProjectMode([]string{"--mode", "framework", "--agents", customAgents, customApp}, false)
	}); code != 0 {
		t.Fatalf("new project --mode framework --agents exit=%d", code)
	}
	if got := mustReadFile(t, filepath.Join(customApp, "AGENTS.md")); got != custom {
		t.Fatalf("--agents 自定义文件应原样复制: %q", got)
	}
	if strings.Contains(mustReadFile(t, filepath.Join(customApp, "AGENTS.md")), projecttemplates.AgentsBlockBegin) {
		t.Fatal("--agents 自定义文件不应追加托管块")
	}
	if got := projectJSONMap(t, customApp)["developmentMode"]; got != "framework" {
		t.Fatalf("--agents + --mode 仍应写 developmentMode: %v", got)
	}
	if _, err := os.Stat(filepath.Join(customApp, "truss.project", "architecture.json")); err != nil {
		t.Fatalf("--agents + --mode framework 仍应生成 architecture.json: %v", err)
	}
	if rep := project.CheckProjectDir(filepath.Join(customApp, "truss.project")); !rep.OK {
		t.Fatalf("--agents + --mode framework 项目应通过校验: %v", rep.Violations)
	}

	// 非法 --mode：退出码 2，打印可用值，不创建目录。
	bad := filepath.Join(root, "bad-mode")
	errOut, badCode := captureStderrCode(func() int { return runQuickstart([]string{"--mode", "bogus", bad}) })
	if badCode != 2 {
		t.Fatalf("非法 --mode 应退出 2，实际 %d", badCode)
	}
	for _, want := range []string{"bogus", "framework", "embedded", "governance"} {
		if !strings.Contains(errOut, want) {
			t.Fatalf("非法 --mode 提示缺少 %q: %s", want, errOut)
		}
	}
	if _, err := os.Stat(bad); !os.IsNotExist(err) {
		t.Fatal("非法 --mode 不应创建目标目录")
	}

	// flags 放在目录之后也应可解析。
	tail := filepath.Join(root, "tail-app")
	if _, code := captureStdoutCode(func() int { return runQuickstart([]string{tail, "--mode", "framework"}) }); code != 0 {
		t.Fatalf("quickstart <dir> --mode framework exit=%d", code)
	}
	if got := projectJSONMap(t, tail)["developmentMode"]; got != "framework" {
		t.Fatalf("位置参数后的 --mode 未生效: %v", got)
	}
}

func TestNewProjectFromExternalTemplateWithMode(t *testing.T) {
	root := newProjectTestTemp(t)
	src := filepath.Join(root, "src")
	if _, code := captureStdoutCode(func() int { return runNewProjectMode([]string{src}, false) }); code != 0 {
		t.Fatalf("new project exit=%d", code)
	}
	// 把模板源项目的 workflow 换成旧版最小形态（仅 project-check），验证模板导入 + --mode 时
	// 在保留模板节点/description 的前提下补齐各模式必需节点。
	legacyWf := `{"schemaVersion":"twc/v1","description":"legacy tpl","nodes":[{"id":"project-check","builtin":"project-check"}]}` + "\n"
	if err := os.WriteFile(filepath.Join(src, "truss.project", "workflows", "default.json"), []byte(legacyWf), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "demo.truss-template.zip")
	if _, code := captureStdoutCode(func() int { return runTemplateExport([]string{"-o", archive, src}) }); code != 0 {
		t.Fatalf("template export exit=%d", code)
	}

	// 不传 --mode：保留模板自带模式与内容（旧模板导入行为）。
	plain := filepath.Join(root, "plain-from-tpl")
	if _, code := captureStdoutCode(func() int { return runNewProjectMode([]string{"--template", archive, plain}, false) }); code != 0 {
		t.Fatalf("new project from template exit=%d", code)
	}
	if got := projectJSONMap(t, plain)["developmentMode"]; got != "governance" {
		t.Fatalf("不传 --mode 时应保留模板自带的 developmentMode: %v", got)
	}
	if got := mustReadFile(t, filepath.Join(plain, "AGENTS.md")); !strings.Contains(got, "开发模式：governance") || strings.Contains(got, "src") {
		t.Fatalf("模板导入后 AGENTS 应按目标名渲染并保留托管块: %q", got)
	}
	if _, err := os.Stat(filepath.Join(plain, "truss.project", "architecture.json")); !os.IsNotExist(err) {
		t.Fatal("不传 --mode 时不应补 architecture.json")
	}
	if got := defaultWorkflowBuiltins(t, plain); !got["project-check"] || got["mode-boundary"] || len(got) != 1 {
		t.Fatalf("不传 --mode 时应保持模板 workflow 原样: %v", got)
	}

	// 显式 --mode governance：保留模板节点/description，末尾补齐 mode-boundary；不生成架构/嵌入配置。
	gov := filepath.Join(root, "gov-from-tpl")
	if _, code := captureStdoutCode(func() int {
		return runNewProjectMode([]string{"--template", archive, "--mode", "governance", gov}, false)
	}); code != 0 {
		t.Fatalf("new project from template --mode governance exit=%d", code)
	}
	if got := projectJSONMap(t, gov)["developmentMode"]; got != "governance" {
		t.Fatalf("--mode governance 应写入模板项目: %v", got)
	}
	govWf := mustReadFile(t, filepath.Join(gov, "truss.project", "workflows", "default.json"))
	for _, want := range []string{`"id": "project-check"`, `"id": "mode-boundary"`, `"description": "legacy tpl"`} {
		if !strings.Contains(govWf, want) {
			t.Fatalf("外部模板 + --mode governance 的 workflow 缺少 %s: %s", want, govWf)
		}
	}
	if got := defaultWorkflowBuiltins(t, gov); !got["project-check"] || !got["mode-boundary"] || len(got) != 2 {
		t.Fatalf("外部模板 + --mode governance 应补齐 mode-boundary: %v", got)
	}
	for _, rel := range []string{"architecture.json", "embed.json"} {
		if _, err := os.Stat(filepath.Join(gov, "truss.project", rel)); !os.IsNotExist(err) {
			t.Fatalf("governance 不应生成 %s", rel)
		}
	}
	if rep := project.CheckProjectDir(filepath.Join(gov, "truss.project")); !rep.OK {
		t.Fatalf("外部模板 + --mode governance 应通过 project check: %v", rep.Violations)
	}

	// 显式 --mode framework：覆盖模式、写架构预设并补齐 default workflow 门禁节点。
	fw := filepath.Join(root, "fw-from-tpl")
	if _, code := captureStdoutCode(func() int {
		return runNewProjectMode([]string{"--template", archive, "--mode", "framework", fw}, false)
	}); code != 0 {
		t.Fatalf("new project from template --mode framework exit=%d", code)
	}
	if got := projectJSONMap(t, fw)["developmentMode"]; got != "framework" {
		t.Fatalf("--mode framework 应覆盖模板模式: %v", got)
	}
	agents := mustReadFile(t, filepath.Join(fw, "AGENTS.md"))
	if !strings.HasPrefix(agents, projecttemplates.AgentsBlockBegin+"\n") || !strings.Contains(agents, "# AGENTS.md — fw-from-tpl") || !strings.Contains(agents, "开发模式：framework") {
		t.Fatalf("模板导入 + framework overlay 不对: %q", agents)
	}
	if strings.Contains(agents, "开发模式：governance") {
		t.Fatalf("切到 framework 后不应残留 governance overlay: %q", agents)
	}
	if got := mustReadFile(t, filepath.Join(fw, "truss.project", "architecture.json")); got != projecttemplates.FrameworkArchitectureJSON {
		t.Fatalf("framework 应写 architecture 预设: %s", got)
	}
	builtins := defaultWorkflowBuiltins(t, fw)
	for _, want := range []string{"project-check", "arch-check", "records-validate", "index-check", "decision-gate", "review-gate"} {
		if !builtins[want] {
			t.Fatalf("模板导入 + framework 缺少 builtin %q: %v", want, builtins)
		}
	}
	if rep := project.CheckProjectDir(filepath.Join(fw, "truss.project")); !rep.OK {
		t.Fatalf("模板导入 + framework 应通过 project check: %v", rep.Violations)
	}
}
