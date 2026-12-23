package registry

import (
	"errors"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// TestRejectedCarriesViolations 验证 Gate 拒绝时携带结构化诊断（CR-028）。
func TestRejectedCarriesViolations(t *testing.T) {
	a := mk("a", "1.0.0")
	a.Declared.Dependencies.Hard = []manifest.Dependency{
		{Name: "b", VersionRange: "1.0.0", OnFailure: "abort"},
	}
	b := mk("b", "1.0.0")
	b.Declared.Dependencies.Hard = []manifest.Dependency{
		{Name: "a", VersionRange: "1.0.0", OnFailure: "abort"},
	}

	r := openTemp(t)
	_, err := r.Install([]Package{{Manifest: a, Entry: []byte("x")}, {Manifest: b, Entry: []byte("y")}})
	if err == nil {
		t.Fatal("应拒绝安装")
	}
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("应为 ErrRejected，实际 %v", err)
	}

	var rejected *RejectedError
	if !errors.As(err, &rejected) {
		t.Fatalf("应为 *RejectedError，实际 %T", err)
	}
	if len(rejected.Violations) == 0 {
		t.Fatal("应携带 violations")
	}
	if rejected.Violations[0].RuleID == "" {
		t.Fatal("violation 应带规则 ID")
	}
}
