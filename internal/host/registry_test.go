// 本文件（registry_test.go）：Host ProjectRegistry 项目上下文/token/审批生命周期独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
)

func hostTestSpec(t *testing.T, approver string) *project.ProjectSpec {
	t.Helper()
	raw := []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"approvals":{"enabled":true,"approver":"` + approver + `"}}`)
	spec, vs := project.ParseProjectSpec(raw)
	if spec == nil {
		t.Fatalf("parse spec: %v", vs)
	}
	return spec
}

func TestProjectRegistryEnsureAndAuthorize(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pjDir, "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"approvals":{"enabled":true,"approver":"agent"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := NewProjectRegistry[any]()
	data := t.TempDir()
	spec := hostTestSpec(t, "agent")
	ctx, err := reg.Ensure(pjDir, spec, data, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx2, err := reg.Ensure(pjDir, spec, data, nil)
	if err != nil || ctx2 != ctx {
		t.Fatalf("same project should reuse context: %v", err)
	}
	if ctx.Token == "" || ctx.ID != ProjectIDFor(pjDir) {
		t.Fatalf("context fields wrong: %+v", ctx)
	}
	dir, ok := reg.ProjectDirForToken(ctx.Token)
	if !ok || dir != CanonicalProjectDir(pjDir) {
		t.Fatalf("token lookup wrong: %q %v", dir, ok)
	}
	if !reg.AuthorizeProjectRun(ctx.Token, root) || reg.AuthorizeProjectRun(ctx.Token, t.TempDir()) {
		t.Fatal("project run authorization boundary wrong")
	}
	if !reg.AuthorizeRunProject(ctx.Token, "run-1", func(string) (string, error) { return root, nil }) {
		t.Fatal("run project authorization should pass")
	}
	info, err := reg.EnsureTokenForDir(root, data, nil)
	if err != nil || info["token"] != ctx.Token {
		t.Fatalf("ensure token info wrong: %v %v", info, err)
	}
}

func TestProjectRegistryEnsureApprovalsRefresh(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(approver string) {
		raw := []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"approvals":{"enabled":true,"approver":"` + approver + `"}}`)
		if err := os.WriteFile(filepath.Join(pjDir, "project.json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("agent")
	reg := NewProjectRegistry[any]()
	data := t.TempDir()
	first, err := reg.EnsureApprovals(root, data, nil)
	if err != nil || first.Approver() != "agent" {
		t.Fatalf("initial approvals: %v %v", first, err)
	}
	write("human")
	second, err := reg.EnsureApprovals(root, data, nil)
	if err != nil || second.Approver() != "human" || second == first {
		t.Fatalf("approvals should refresh: %v %v", second, err)
	}
}
