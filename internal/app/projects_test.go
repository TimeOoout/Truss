package app

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/platform/runtime"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

func TestMultiProjectContextsSequentialAndTokens(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.dataDir = filepath.Join(root, ".truss")
	st.dataDir = root
	makeProject := func(name, approver string) string {
		proj := filepath.Join(root, name)
		writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
			`{"schemaVersion":"twc/v1","name":"`+name+`","description":"d","acceptance":["ok"],"approvals":{"enabled":true,"approver":"`+approver+`"}}`)
		writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
			`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
		return proj
	}
	a := makeProject("a", "agent")
	b := makeProject("b", "human")
	if _, err := st.ensureProjectApprovals(a); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ensureProjectApprovals(b); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{a, b, a} {
		if _, err := st.runProjectWorkflow(context.Background(), p, "default"); err != nil {
			t.Fatalf("run %s: %v", p, err)
		}
		if _, err := st.ensureProjectApprovals(p); err != nil {
			t.Fatalf("approvals %s: %v", p, err)
		}
		ma := mustProjectCtx(t, st, a)
		mb := mustProjectCtx(t, st, b)
		if ma.Token == mb.Token || ma.ID == mb.ID {
			t.Fatal("两个项目应有独立 token/id")
		}
		if ma.Approvals.Approver() != "agent" || mb.Approvals.Approver() != "human" {
			t.Fatalf("approver 隔离不对: a=%s b=%s", ma.Approvals.Approver(), mb.Approvals.Approver())
		}
		if !st.authorizeProjectRun(ma.Token, a) || st.authorizeProjectRun(ma.Token, b) {
			t.Fatal("项目 token 只能运行自己的项目")
		}
		for _, ctx := range []*projectContext{ma, mb} {
			if _, err := os.Stat(filepath.Join(st.dataDir, "projects", ctx.ID, "project.token")); err != nil {
				t.Fatalf("项目 token 文件缺失: %v", err)
			}
		}
	}
}

type blockingRuntime struct {
	name    string
	entered chan<- string
	release <-chan struct{}
}

func (b *blockingRuntime) Start(context.Context) error  { return nil }
func (b *blockingRuntime) Health(context.Context) error { return nil }
func (b *blockingRuntime) Stop(context.Context) error   { return nil }
func (b *blockingRuntime) Call(ctx context.Context, _ string, _ json.RawMessage) (json.RawMessage, error) {
	select {
	case b.entered <- b.name:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-b.release:
		return json.RawMessage(`{"ok":true}`), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestPluginWorkflowsAcrossProjectsCanOverlap(t *testing.T) {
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
	entered := make(chan string, 2)
	release := make(chan struct{})
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.newRuntime = func(*manifest.Manifest) (runtime.Runtime, error) {
		return &blockingRuntime{name: "itest", entered: entered, release: release}, nil
	}
	st.dataDir = root
	var projects []string
	for _, name := range []string{"a", "b"} {
		proj := filepath.Join(root, name)
		writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
			`{"schemaVersion":"twc/v1","name":"`+name+`","description":"d","acceptance":["ok"],"plugins":{"github.com/timeooout/itest":{"version":"1.0.0"}}}`)
		writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
			`{"schemaVersion":"twc/v1","nodes":[{"id":"work","plugin":"github.com/timeooout/itest","tool":"Echo"}]}`)
		projects = append(projects, proj)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, p := range projects {
		p := p
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := st.runProjectWorkflow(context.Background(), p, "default")
			errs <- err
		}()
	}
	got := 0
	deadline := time.After(2 * time.Second)
	for got < 2 {
		select {
		case <-entered:
			got++
		case <-deadline:
			close(release)
			wg.Wait()
			t.Fatalf("两个项目的插件 workflow 没有并发进入 Call（只进入 %d 个）", got)
		}
	}
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("plugin workflow run: %v", err)
		}
	}
	old := mustProjectCtx(t, st, projects[0]).Runtime
	if old == nil {
		t.Fatal("项目 runtime 应已缓存")
	}
	if err := st.reload(context.Background()); err != nil {
		t.Fatalf("reload: %v", err)
	}
	pc := mustProjectCtx(t, st, projects[0])
	if pc.Runtime != old || pc.Runtime.runtimeGen == pc.RuntimeGen {
		t.Fatal("插件安装/卸载 reload 后项目 runtime 应成为 pending generation")
	}
	if _, err := st.runProjectWorkflow(context.Background(), projects[0], "default"); err != nil {
		t.Fatalf("stale runtime 重新构建后的 run: %v", err)
	}
	if pc.Runtime == nil || pc.Runtime == old || pc.Runtime.runtimeGen != pc.RuntimeGen {
		t.Fatal("下一次 run 应重建项目 runtime")
	}
}

func TestBuiltinOnlyMultiProjectConcurrentRuns(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.dataDir = filepath.Join(root, ".truss")
	st.dataDir = root
	var projects []string
	for _, name := range []string{"a", "b"} {
		proj := filepath.Join(root, name)
		writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
			`{"schemaVersion":"twc/v1","name":"`+name+`","description":"d","acceptance":["ok"]}`)
		writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
			`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
		projects = append(projects, proj)
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(projects))
	for _, p := range projects {
		p := p
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := st.runProjectWorkflow(context.Background(), p, "default")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent builtin run: %v", err)
		}
	}
	if got := len(st.listRuns()); got != 2 {
		t.Fatalf("应记录两个并发 run，实际 %d", got)
	}
}

func TestPreserveRunIDsAcrossFork(t *testing.T) {
	root := newStack(nil, "127.0.0.1:1", nil)
	fork := newStack(nil, "127.0.0.1:1", nil)
	fork.root = root
	fork.registerRun("run-a", "/p", "")
	if !root.preserveRunIDs()["run-a"] {
		t.Fatal("fork active run id should be in host preserve set")
	}
	fork.unregisterRun("run-a")
	if root.preserveRunIDs()["run-a"] {
		t.Fatal("unregistered run id should be removed")
	}
}

func TestListenFallbackReturnsDialableActualAddr(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer ln.Close()
	occupied := ln.Addr().String()
	gotLn, got, err := host.ListenWithFallback(occupied)
	if err != nil {
		t.Fatal(err)
	}
	defer gotLn.Close()
	if got == occupied {
		t.Fatalf("fallback should return actual different addr, got occupied %s", got)
	}
	c, err := net.DialTimeout("tcp", got, time.Second)
	if err != nil {
		t.Fatalf("reported addr not dialable: %v", err)
	}
	_ = c.Close()
}

func TestCR298ActiveRuntimeStaysRoutableWhileStale(t *testing.T) {
	st := newStack(nil, "127.0.0.1:1", nil)
	rt := newStack(nil, "127.0.0.1:1", nil)
	rt.pluginState.Replace(nil, nil, nil, map[string]string{"tok": "p"})
	rt.runState.Register("run-1", "", "", nil, "")
	pc := &projectContext{Runtime: rt, RuntimeGen: 1}
	st.projectReg().Lock()
	st.projectReg().ProjectsLocked()["p"] = pc
	st.projectReg().Unlock()
	if got := st.stackForPluginToken("tok"); got != rt {
		t.Fatalf("active run runtime token not routable while stale: %v", got)
	}
	rt.runState.Unregister("run-1", nil, "")
	if got := st.stackForPluginToken("tok"); got != nil {
		t.Fatalf("stale inactive runtime token should be rejected: %v", got)
	}
}

func TestInvalidateProjectRuntimesBumpsGeneration(t *testing.T) {
	st := newStack(nil, "127.0.0.1:1", nil)
	pc := &projectContext{Runtime: &stack{}}
	st.projectReg().Lock()
	st.projectReg().ProjectsLocked()["p"] = pc
	st.projectReg().Unlock()
	st.invalidateProjectRuntimes()
	if pc.RuntimeGen != 1 || pc.Runtime.runtimeGen == pc.RuntimeGen {
		t.Fatalf("invalidate: desired=%d runtime=%d", pc.RuntimeGen, pc.Runtime.runtimeGen)
	}
}

func TestCR235CR265ApprovalSpecRefresh(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "p")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"approvals":{"enabled":true,"approver":"agent"}}`)
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = filepath.Join(root, "data")
	st.dataDir = root
	first, err := st.ensureProjectApprovals(proj)
	if err != nil {
		t.Fatal(err)
	}
	if first.Approver() != "agent" || !first.Enabled() {
		t.Fatalf("initial approvals wrong: %v %s", first.Enabled(), first.Approver())
	}
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"changed","acceptance":["ok"],"approvals":{"enabled":true,"approver":"human"}}`)
	second, err := st.ensureProjectApprovals(proj)
	if err != nil {
		t.Fatal(err)
	}
	if second == first || second.Approver() != "human" {
		t.Fatalf("approval manager should refresh on approver change: %s", second.Approver())
	}
}

func mustProjectCtx(t *testing.T, st *stack, proj string) *projectContext {
	t.Helper()
	pjDir := filepath.Join(proj, "truss.project")
	key := host.CanonicalProjectDir(pjDir)
	st.projectReg().Lock()
	defer st.projectReg().Unlock()
	ctx := st.projectReg().ProjectsLocked()[key]
	if ctx == nil {
		t.Fatalf("项目上下文不存在: %s", key)
	}
	return ctx
}
