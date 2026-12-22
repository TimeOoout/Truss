// 本文件（approval_test.go）：Host 审批 manager 与权限白名单纯函数独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"testing"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

func TestEffectiveAllowlistPrecedence(t *testing.T) {
	ws := &workspace.Workspace{Permissions: []string{"workspace.read"}}
	proj := &project.ProjectSpec{Permissions: []string{"fs.read"}}
	if got := EffectiveAllowlist(ws, proj); len(got) != 1 || got[0] != "fs.read" {
		t.Fatalf("project permissions should win: %v", got)
	}
	if got := EffectiveAllowlist(ws, &project.ProjectSpec{}); len(got) != 1 || got[0] != "workspace.read" {
		t.Fatalf("workspace fallback wrong: %v", got)
	}
	if got := EffectiveAllowlist(nil, nil); got != nil {
		t.Fatalf("nil permissions should be unrestricted: %v", got)
	}
}

func TestNewProjectApprovalManagerUsesSpecAndAudit(t *testing.T) {
	spec, _ := project.ParseProjectSpec([]byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"approvals":{"enabled":true,"approver":"agent"}}`))
	events := 0
	m := NewProjectApprovalManager("/root", "p1", spec, func(event string, fields map[string]any) {
		events++
		if fields["projectId"] != "p1" || fields["projectRoot"] != "/root" {
			t.Errorf("audit fields wrong: %v", fields)
		}
	})
	if m == nil || !m.Enabled() || m.Approver() != "agent" {
		t.Fatalf("approval manager wrong")
	}
	_ = events
}
