package capability

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

func TestOnceApprovalFileCapabilityConcurrentConsume(t *testing.T) {
	m := NewApprovalManager(true, "agent", time.Minute)
	p := NewPolicy([]*manifest.Manifest{testManifest("a", string(Read))}, WithAllowlist([]string{}), WithApprovals(m))
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "x.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := NewHost(p, func(string) (string, error) { return root, nil })
	h.SetRunID("run-once")
	ap, err := h.RequestApproval("a", "fs.read", "read once")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Decide(ap.ID, "approve", "once", "agent", ""); err != nil {
		t.Fatal(err)
	}
	const n = 32
	start := make(chan struct{})
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, rerr := h.Read("a", "x.txt")
			errs <- rerr
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	successes := 0
	for rerr := range errs {
		switch {
		case rerr == nil:
			successes++
		case errors.Is(rerr, ErrDenied):
		default:
			t.Fatalf("unexpected concurrent read error: %v", rerr)
		}
	}
	if successes != 1 {
		t.Fatalf("once grant allowed %d concurrent reads, want 1", successes)
	}
}

func TestApprovalManagerOnceRunAndPolicyCeiling(t *testing.T) {
	var events []string
	m := NewApprovalManager(true, "agent", time.Minute, WithApprovalAudit(func(event string, fields map[string]any) {
		events = append(events, event)
	}))
	p := NewPolicy([]*manifest.Manifest{testManifest("a", "fs.read")}, WithAllowlist([]string{}), WithApprovals(m))
	h := NewHost(p, func(string) (string, error) { return "", nil })
	if !errors.Is(p.Allow("a", Read), ErrDenied) {
		t.Fatal("empty allowlist 应先拒绝")
	}
	if _, err := h.RequestApproval("a", "fs.write", "need"); !errors.Is(err, ErrDenied) {
		t.Fatalf("未声明能力不能申请: %v", err)
	}
	h.SetRunID("run-1")
	ap, err := h.RequestApproval("a", "fs.read", "need read")
	if err != nil || ap.Status != "pending" {
		t.Fatalf("request: %+v %v", ap, err)
	}
	if ap.RunID != "run-1" {
		t.Fatalf("approval 应带当前 runId: %+v", ap)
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
	if err := h.Allow("a", Read); err != nil {
		t.Fatalf("批准后应允许 once: %v", err)
	}
	if err := h.Allow("a", Read); !errors.Is(err, ErrDenied) {
		t.Fatal("once 授权只能消费一次")
	}
	h.SetRunID("run-2")
	ap2, _ := h.RequestApproval("a", "fs.read", "run read")
	if _, err := m.Decide(ap2.ID, "approve", "run", "agent", ""); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := h.Allow("a", Read); err != nil {
			t.Fatalf("run 授权应持续允许: %v", err)
		}
	}
	if got := m.List("approved"); len(got) != 1 || got[0].Scope != "run" {
		t.Fatalf("list approved 不对: %+v", got)
	}
	m.RevokeRun("run-2")
	if got, _ := m.Get(ap2.ID); got.Status != "expired" {
		t.Fatalf("run 结束应撤销 approval: %+v", got)
	}
	joined := strings.Join(events, ",")
	for _, want := range []string{"permission.request", "permission.approve", "permission.consume", "permission.use", "permission.revoke"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("audit 缺少 %s: %s", want, joined)
		}
	}
}

func TestApprovalAuditFieldsLimitsAndActor(t *testing.T) {
	var events []map[string]any
	m := NewApprovalManager(true, "agent", time.Hour, WithApprovalAudit(func(event string, fields map[string]any) {
		events = append(events, fields)
	}))
	ap, err := m.Request("p", "fs.read", "why", "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Decide(ap.ID, "approve", "run", "", "denyhuman"); err == nil {
		t.Fatal("missing actor must not default to approver")
	}
	if _, err := m.Decide(ap.ID, "approve", "run", "agent", "because"); err != nil {
		t.Fatal(err)
	}
	if len(events) < 2 || events[0]["reason"] != "why" || events[1]["decisionReason"] != "because" || events[1]["approver"] != "agent" {
		t.Fatalf("audit fields missing: %#v", events)
	}
	if _, err := m.Request("p", "fs.read", strings.Repeat("x", maxApprovalReasonBytes+1), "run-2"); err == nil {
		t.Fatal("oversized reason should be rejected")
	}
	for i := 0; i < maxApprovalHistory+5; i++ {
		a, err := m.Request("p", fmt.Sprintf("cap-%d", i), "", "run-x")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.Decide(a.ID, "approve", "run", "agent", ""); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(m.List("")); got > maxApprovalHistory {
		t.Fatalf("approval history not bounded: %d", got)
	}
}

func TestCR306ApprovalIDsUniqueAcrossManagers(t *testing.T) {
	a := NewApprovalManager(true, "agent", time.Minute)
	b := NewApprovalManager(true, "agent", time.Minute)
	x, err := a.Request("p", "fs.read", "", "r")
	if err != nil {
		t.Fatal(err)
	}
	y, err := b.Request("p", "fs.read", "", "r")
	if err != nil {
		t.Fatal(err)
	}
	if x.ID == y.ID {
		t.Fatalf("approval IDs collide across managers: %s", x.ID)
	}
}
