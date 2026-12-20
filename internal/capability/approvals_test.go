package capability

import (
	"errors"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/manifest"
)

func TestApprovalManagerOnceRunAndPolicyCeiling(t *testing.T) {
	m := NewApprovalManager(true, "agent", time.Minute)
	p := NewPolicy([]*manifest.Manifest{testManifest("a", "fs.read")}, WithAllowlist([]string{}), WithApprovals(m))
	h := NewHost(p, func(string) (string, error) { return "", nil })
	if !errors.Is(p.Allow("a", Read), ErrDenied) {
		t.Fatal("empty allowlist 应先拒绝")
	}
	if _, err := h.RequestApproval("a", "fs.write", "need"); !errors.Is(err, ErrDenied) {
		t.Fatalf("未声明能力不能申请: %v", err)
	}
	ap, err := h.RequestApproval("a", "fs.read", "need read")
	if err != nil || ap.Status != "pending" {
		t.Fatalf("request: %+v %v", ap, err)
	}
	if err := p.Allow("a", Read); !errors.Is(err, ErrDenied) {
		t.Fatal("pending 不应自动允许")
	}
	if _, err := m.Decide(ap.ID, "approve", "once", "human", ""); err == nil {
		t.Fatal("approver=agent 时 human 不应能审批")
	}
	if _, err := m.Decide(ap.ID, "approve", "once", "agent", "ok"); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if err := p.Allow("a", Read); err != nil {
		t.Fatalf("批准后应允许 once: %v", err)
	}
	if err := p.Allow("a", Read); !errors.Is(err, ErrDenied) {
		t.Fatal("once 授权只能消费一次")
	}
	ap2, _ := h.RequestApproval("a", "fs.read", "run read")
	if _, err := m.Decide(ap2.ID, "approve", "run", "agent", ""); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := p.Allow("a", Read); err != nil {
			t.Fatalf("run 授权应持续允许: %v", err)
		}
	}
	if got := m.List("approved"); len(got) != 1 || got[0].Scope != "run" {
		t.Fatalf("list approved 不对: %+v", got)
	}
}
