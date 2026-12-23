// 本文件（approval_test.go）：Host 审批 manager 与权限白名单纯函数独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"testing"

	"github.com/TimeOoout/truss/twc/project"
)

func TestEffectiveAllowlistProjectOnly(t *testing.T) {
	proj := &project.ProjectSpec{Permissions: []string{"fs.read"}}
	if got := EffectiveAllowlist(proj); len(got) != 1 || got[0] != "fs.read" {
		t.Fatalf("project permissions should be used: %v", got)
	}
	if got := EffectiveAllowlist(nil); got != nil {
		t.Fatalf("nil permissions should be unrestricted: %v", got)
	}
	if got := EffectiveAllowlist(&project.ProjectSpec{}); got != nil {
		t.Fatalf("missing project permissions should be unrestricted: %v", got)
	}
	if got := EffectiveAllowlist(&project.ProjectSpec{Permissions: []string{}}); got == nil || len(got) != 0 {
		t.Fatalf("explicit empty project permissions should deny all: %#v", got)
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
