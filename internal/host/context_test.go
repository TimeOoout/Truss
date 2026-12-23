// 本文件（context_test.go）：Host 项目上下文构造、注册文件与审批配置独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/twc/project"
)

func TestNewProjectContextAndRegistration(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	spec, _ := project.ParseProjectSpec([]byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"approvals":{"enabled":true,"approver":"agent"}}`))
	pc := NewProjectContext[*testing.T](pjDir, spec, "tok", capability.NewApprovalManager(true, "agent", time.Minute))
	if pc.Root != CanonicalProjectDir(root) || pc.PjDir != CanonicalProjectDir(pjDir) || pc.ID != ProjectIDFor(pjDir) || pc.Token != "tok" {
		t.Fatalf("project context wrong: %+v", pc)
	}
	if enabled, approver := SpecApprovalConfig(spec); !enabled || approver != "agent" {
		t.Fatalf("approval config wrong: %v %q", enabled, approver)
	}
	if !ApprovalManagerMatches(spec, capability.NewApprovalManager(true, "agent", time.Minute)) {
		t.Fatal("matching approval manager should match")
	}
	data := t.TempDir()
	if err := WriteProjectRegistration(data, pc.ID, pc.Token, pc.Root); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(data, "projects", pc.ID, "project.token"))
	if err != nil || string(raw) != "tok\n" {
		t.Fatalf("project token file wrong: %q err=%v", raw, err)
	}
}
