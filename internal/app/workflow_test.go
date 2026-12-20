// 本文件（workflow_test.go）：runProject 与 builtin 任务的集成测试（M21）。
//
// truss: v2.0.0-alpha

package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/manifest"
	"github.com/TimeOoout/truss/internal/registry"
	"github.com/TimeOoout/truss/internal/runtime"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workflow"
	"github.com/TimeOoout/truss/twc/workspace"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestRunProjectBuiltinOnly 验证 runProject 能跑只含 builtin 节点的工作流（无需插件/运行时）。
func TestRunProjectBuiltinOnly(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.workspaceShared = filepath.Join(root, "shared")

	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows/default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)

	res, err := st.runProject(context.Background(), proj)
	if err != nil {
		t.Fatalf("runProject: %v", err)
	}
	if res == nil {
		t.Fatal("应返回运行结果")
	}
	runs := st.listRuns()
	if len(runs) != 1 || runs[0].Status != "succeeded" {
		t.Fatalf("应有一条 succeeded 运行记录，实际 %+v", runs)
	}
	if _, err := st.getRun(runs[0].RunID); err != nil {
		t.Fatalf("getRun: %v", err)
	}
}

// TestRunProjectActivationFails 验证项目引用的插件未安装时激活检查（P-018）会先失败。
func TestRunProjectActivationFails(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"plugins":{"github.com/timeooout/ghost":{"version":"1.0.0"}}}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows/default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"x","plugin":"github.com/timeooout/ghost","tool":"T"}]}`)

	if _, err := st.runProject(context.Background(), proj); err == nil || !strings.Contains(err.Error(), "P-018") {
		t.Fatalf("缺插件应被 P-018 拦截，实际: %v", err)
	}
}

// TestDocSyncBuiltin 验证 doc-sync builtin 会在仓库根跑 repocheck 并成功返回。
func TestDocSyncBuiltin(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	fn := builtinTasks()["doc-sync"]
	if fn == nil {
		t.Fatal("doc-sync builtin 未注册")
	}
	out, err := fn(context.Background(), workflow.Env{ProjectRoot: root})
	if err != nil {
		t.Fatalf("doc-sync builtin 失败: %v", err)
	}
	if !strings.Contains(string(out), "\"ok\":true") {
		t.Fatalf("doc-sync 应返回 ok:true: %s", out)
	}
}

// callRuntime 是插件节点测试用的运行时：记录调用方法并返回固定 JSON。
type callRuntime struct {
	calls  []string
	starts int
	stops  int
}

func (c *callRuntime) Start(context.Context) error  { c.starts++; return nil }
func (c *callRuntime) Health(context.Context) error { return nil }
func (c *callRuntime) Stop(context.Context) error   { c.stops++; return nil }
func (c *callRuntime) Call(_ context.Context, method string, _ json.RawMessage) (json.RawMessage, error) {
	c.calls = append(c.calls, method)
	return json.RawMessage(`{"ok":true}`), nil
}

// TestRunProjectPluginNode 验证带插件节点的工作流：P-018 通过 → 按需打开插件 → scheduler.Call → 运行历史落盘。
func TestRunProjectPluginNode(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
		Name: "itest", Version: "1.0.0", Publisher: "github.com/timeooout", Mode: manifest.ModeExec,
		Runtime: manifest.Runtime{Command: "plugin.exe"},
	}}
	if _, err := reg.Install([]registry.Package{{Manifest: m, Entry: []byte("bin")}}); err != nil {
		t.Fatal(err)
	}
	rt := &callRuntime{}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.newRuntime = func(*manifest.Manifest) (runtime.Runtime, error) { return rt, nil }
	st.workspaceShared = filepath.Join(root, "shared")
	if err := st.load(context.Background()); err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"plugins":{"github.com/timeooout/itest":{"version":"1.0.0"}}}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows/default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"work","plugin":"github.com/timeooout/itest","tool":"Echo"}]}`)
	res, err := st.runProject(context.Background(), proj)
	if err != nil {
		t.Fatalf("runProject: %v", err)
	}
	result, ok := res.(workflow.Result)
	if !ok || len(result.Steps) != 1 || result.Steps[0].Status != "ok" {
		t.Fatalf("工作流结果不对: %#v", res)
	}
	if len(rt.calls) != 1 || rt.calls[0] != "Echo" {
		t.Fatalf("插件工具应被调用一次 Echo: %v", rt.calls)
	}
	states := st.statuses()
	if len(states) != 1 || string(states[0].State) != "running" {
		t.Fatalf("工作流运行后插件应为 running: %+v", states)
	}
	runs := st.listRuns()
	if len(runs) != 1 || runs[0].Status != "succeeded" {
		t.Fatalf("应有一条 succeeded 运行记录: %+v", runs)
	}
	if runs[0].Result == nil || len(runs[0].Result.Steps) != 1 {
		t.Fatalf("运行记录应含步骤结果: %+v", runs[0])
	}
}

// TestRunProjectConcurrentRuns 验证两个 run 可以并行（不再被 runMu 串行化）且各自有独立 runId/目录/记录。
func TestRunProjectConcurrentRuns(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.workspaceShared = filepath.Join(root, "shared")
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows/default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)

	start := make(chan struct{})
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			_, err := st.runProject(context.Background(), proj)
			errs <- err
		}()
	}
	close(start)
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("并发 runProject 失败: %v", err)
		}
	}
	runs := st.listRuns()
	if len(runs) != 2 || runs[0].RunID == runs[1].RunID {
		t.Fatalf("应有两条不同的运行记录: %+v", runs)
	}
	for _, r := range runs {
		if r.Status != "succeeded" {
			t.Fatalf("运行状态应为 succeeded: %+v", r)
		}
		if _, err := os.Stat(filepath.Join(root, "runs", "workflows", r.RunID, "run.json")); err != nil {
			t.Fatalf("缺少运行记录文件: %v", err)
		}
	}
}

// TestEffectiveAllowlist 验证权限白名单优先级：项目 permissions > 工作区 permissions。
func TestEffectiveAllowlist(t *testing.T) {
	ws := &workspace.Workspace{Permissions: []string{"workspace.read"}}
	proj := &project.ProjectSpec{Permissions: []string{"fs.read"}}
	if got := effectiveAllowlist(ws, proj); len(got) != 1 || got[0] != "fs.read" {
		t.Fatalf("项目 permissions 应优先: %v", got)
	}
	if got := effectiveAllowlist(ws, &project.ProjectSpec{}); len(got) != 1 || got[0] != "workspace.read" {
		t.Fatalf("项目未配置时应用工作区 permissions: %v", got)
	}
	if got := effectiveAllowlist(nil, nil); got != nil {
		t.Fatalf("都未配置应为 nil: %v", got)
	}
}

// TestRunProjectPublisherlessPlugin 验证无 publisher 的插件（裸名 id）经 runProject 节点能解析并调用（CR-099）。
func TestRunProjectPublisherlessPlugin(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
		Name: "bare", Version: "1.0.0", Mode: manifest.ModeExec,
		Runtime: manifest.Runtime{Command: "plugin.exe"},
	}}
	if _, err := reg.Install([]registry.Package{{Manifest: m, Entry: []byte("bin")}}); err != nil {
		t.Fatal(err)
	}
	rt := &callRuntime{}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.newRuntime = func(*manifest.Manifest) (runtime.Runtime, error) { return rt, nil }
	st.workspaceShared = filepath.Join(root, "shared")
	if err := st.load(context.Background()); err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"plugins":{"bare":{"version":"1.0.0"}}}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows/default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"work","plugin":"bare","tool":"Echo"}]}`)
	if _, err := st.runProject(context.Background(), proj); err != nil {
		t.Fatalf("无 publisher 插件应能被 runProject 解析: %v", err)
	}
	if len(rt.calls) != 1 || rt.calls[0] != "Echo" {
		t.Fatalf("插件工具应被调用: %v", rt.calls)
	}
}

// TestLoadReappliesActiveRunRoots 验证活动 run 期间 stack.load 重建 Host 后 project:/run: 根仍可用（CR-101）。
func TestLoadReappliesActiveRunRoots(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
		Name: "reader", Version: "1.0.0", Mode: manifest.ModeExec,
		Runtime:      manifest.Runtime{Command: "plugin.exe"},
		Capabilities: manifest.Capabilities{Requires: []string{"run.read"}},
	}}
	if _, err := reg.Install([]registry.Package{{Manifest: m, Entry: []byte("bin")}}); err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.workspaceShared = filepath.Join(root, "shared")
	ctx := context.Background()
	if err := st.load(ctx); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(root, "runs", "r1")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "r.txt"), []byte("run-root-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	st.registerRun("r1", root, runDir)
	defer st.unregisterRun("r1")
	if err := st.load(ctx); err != nil { // 模拟安装/卸载后的重建
		t.Fatal(err)
	}
	got, err := st.hostNow().Read("reader", "run:r.txt")
	if err != nil || string(got) != "run-root-ok" {
		t.Fatalf("reload 后 run: 根应仍指向活动 run: %q %v", got, err)
	}
}

// TestEmptyProjectPermissionsDenyAll 验证显式 [] 与未写的区别（CR-103）。
func TestEmptyProjectPermissionsDenyAll(t *testing.T) {
	ws := &workspace.Workspace{Permissions: []string{"fs.read"}}
	proj := &project.ProjectSpec{Permissions: []string{}}
	got := effectiveAllowlist(ws, proj)
	if got == nil || len(got) != 0 {
		t.Fatalf("显式 [] 应为非 nil 空列表（全拒绝），实际 %#v", got)
	}
}
