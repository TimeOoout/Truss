package gate

import (
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// TestBuildObservedWithoutRefsIsUnverified 验证「构建期只写了产物信息、没扫引用」
// 不能被当作「扫描过且没有引用」。
//
// 判定依据是 nil 与空切片的区别：nil = 没扫描过，[] = 扫描了但没有。
func TestBuildObservedWithoutRefsIsUnverified(t *testing.T) {
	a := mk("a", []manifest.Dependency{dep("b", "1.0.0")}, nil)
	a.Observed = &manifest.Observed{Source: manifest.ObservedBuild} // refs 为 nil
	b := mk("b", nil, nil)
	b.Observed = &manifest.Observed{Source: manifest.ObservedBuild}

	res, err := Check([]*manifest.Manifest{a, b})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !res.Unverified {
		t.Fatal("没有引用证据时应标 unverified")
	}
	if hasRule(res, RuleOverDeclare) {
		t.Fatal("没扫描过引用时不应报 G-005（会把所有声明依赖都误报成过度声明）")
	}
}

// TestScannedEmptyRefsStillChecks 验证「扫描过、确实没有引用」时正常报 G-005。
func TestScannedEmptyRefsStillChecks(t *testing.T) {
	a := mk("a", []manifest.Dependency{dep("b", "1.0.0")}, nil)
	a.Observed = &manifest.Observed{Source: manifest.ObservedBuild, PluginRefs: []string{}}
	b := mk("b", nil, nil)
	b.Observed = &manifest.Observed{Source: manifest.ObservedBuild, PluginRefs: []string{}}

	res, err := Check([]*manifest.Manifest{a, b})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !hasRule(res, RuleOverDeclare) {
		t.Fatal("显式扫描为空时应报 G-005")
	}
}
