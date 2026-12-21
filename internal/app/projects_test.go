package app

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/TimeOoout/truss/internal/registry"
)

func TestMultiProjectContextsSequentialAndTokens(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.dataDir = filepath.Join(root, ".truss")
	st.workspaceShared = filepath.Join(root, "shared")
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

func TestBuiltinOnlyMultiProjectConcurrentRuns(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.dataDir = filepath.Join(root, ".truss")
	st.workspaceShared = filepath.Join(root, "shared")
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

func mustProjectCtx(t *testing.T, st *stack, proj string) *projectContext {
	t.Helper()
	pjDir := filepath.Join(proj, "truss.project")
	key := canonicalProjectDir(pjDir)
	st.projectsMu.Lock()
	defer st.projectsMu.Unlock()
	ctx := st.projects[key]
	if ctx == nil {
		t.Fatalf("项目上下文不存在: %s", key)
	}
	return ctx
}
