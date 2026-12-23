package gate

import (
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// 这组用例锁定 D1（Kind 权威）与 D3（observed 来源）的语义。

// TestSoftPhantomIsWarning 验证软依赖缺失只报 warning。
func TestSoftPhantomIsWarning(t *testing.T) {
	a := mk("a", nil, []manifest.Dependency{{Name: "ghost", VersionRange: "1.0.0", OnFailure: "degrade"}})

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !hasRule(res, RulePhantom) {
		t.Fatal("软依赖缺失也应报 G-002，便于观测")
	}
	if res.Blocking() {
		t.Fatal("软依赖缺失不应阻塞安装")
	}
	for _, v := range res.Violations {
		if v.RuleID == RulePhantom && v.Severity != manifest.SeverityWarning {
			t.Fatalf("软依赖缺失应为 warning，实际 %v", v.Severity)
		}
	}
}

// TestSoftIgnoreIsSilent 验证 soft + ignore 完全不报。
func TestSoftIgnoreIsSilent(t *testing.T) {
	a := mk("a", nil, []manifest.Dependency{{Name: "ghost", VersionRange: "1.0.0", OnFailure: "ignore"}})

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if hasRule(res, RulePhantom) {
		t.Fatalf("soft+ignore 不应报 G-002，实际: %v", res.Violations)
	}
}

// TestHardPhantomIsError 验证硬依赖缺失仍然是 error。
func TestHardPhantomIsError(t *testing.T) {
	a := mk("a", []manifest.Dependency{dep("ghost", "1.0.0")}, nil)

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !res.Blocking() {
		t.Fatal("硬依赖缺失应阻塞安装")
	}
}

// TestKindOnFailureMismatch 验证 M-017：hard+ignore、soft+abort 都被拒绝。
func TestKindOnFailureMismatch(t *testing.T) {
	cases := []struct {
		name string
		hard []manifest.Dependency
		soft []manifest.Dependency
	}{
		{"硬依赖配 ignore", []manifest.Dependency{{Name: "b", VersionRange: "1.0.0", OnFailure: "ignore"}}, nil},
		{"硬依赖配 degrade", []manifest.Dependency{{Name: "b", VersionRange: "1.0.0", OnFailure: "degrade"}}, nil},
		{"软依赖配 abort", nil, []manifest.Dependency{{Name: "b", VersionRange: "1.0.0", OnFailure: "abort"}}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := mk("a", c.hard, c.soft)
			found := false
			for _, v := range m.Validate() {
				if v.RuleID == "M-017" {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s 应触发 M-017，实际: %v", c.name, m.Validate())
			}
		})
	}
}

// TestKindOnFailureValid 验证合法组合不报 M-017。
func TestKindOnFailureValid(t *testing.T) {
	m := mk("a",
		[]manifest.Dependency{{Name: "b", VersionRange: "1.0.0", OnFailure: "abort"}},
		[]manifest.Dependency{{Name: "c", VersionRange: "1.0.0", OnFailure: "ignore"}},
	)
	for _, v := range m.Validate() {
		if v.RuleID == "M-017" {
			t.Fatalf("合法组合不应触发 M-017: %v", v)
		}
	}
}

// TestObservedSelfReportedIsUnverified 验证自述来源的 observed 会被标为不可信。
func TestObservedSelfReportedIsUnverified(t *testing.T) {
	a := mk("a", nil, nil)
	a.Observed = &manifest.Observed{Source: manifest.ObservedSelfReported}

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !res.Unverified {
		t.Fatal("自述来源的 observed 应标 unverified")
	}
}

// TestObservedBuildIsTrusted 验证构建期来源不标 unverified。
func TestObservedBuildIsTrusted(t *testing.T) {
	a := mk("a", nil, nil)
	a.Observed = &manifest.Observed{Source: manifest.ObservedBuild, PluginRefs: []string{}, CapabilitiesUsed: []string{}}

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if res.Unverified {
		t.Fatal("build 来源不应标 unverified")
	}
}

// TestObservedInvalidSource 验证 M-018。
func TestObservedInvalidSource(t *testing.T) {
	a := mk("a", nil, nil)
	a.Observed = &manifest.Observed{Source: "trust-me"}

	for _, v := range a.Validate() {
		if v.RuleID == "M-018" {
			return
		}
	}
	t.Fatal("非法 source 应触发 M-018")
}
