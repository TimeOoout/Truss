package gate

import (
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// TestDuplicateManifests 验证重复的 name@version 会得到可操作的诊断。
//
// 回归用例：早期版本让 graph.Build 报错，HTTP 层变成
// {"ok":false,"violations":[]}——调用方完全不知道哪里错了。
func TestDuplicateManifests(t *testing.T) {
	a := mk("a", nil, nil)
	b := mk("a", nil, nil) // 与 a 同名同版本

	res, err := Check([]*manifest.Manifest{a, b})
	if err != nil {
		t.Fatalf("重复清单不应让 Check 返回错误: %v", err)
	}
	if !hasRule(res, RuleBatch) {
		t.Fatal("重复清单应产生 M-016")
	}
	if !res.Blocking() {
		t.Fatal("重复清单应视为阻塞级问题")
	}
}

// TestNilManifest 验证 nil 元素不会 panic，而是变成一条诊断。
//
// 回归用例：早期版本对 nil 调用 Validate()，直接 panic 到
// recoverMiddleware，HTTP 返回 500 "+ internal error"。
func TestNilManifest(t *testing.T) {
	res, err := Check([]*manifest.Manifest{nil})
	if err != nil {
		t.Fatalf("nil 清单不应让 Check 返回错误: %v", err)
	}
	if !hasRule(res, RuleBatch) {
		t.Fatal("nil 清单应产生 M-016")
	}
}

// TestNilManifestMixedWithValid 验证 nil 不会影响其余清单的校验。
func TestNilManifestMixedWithValid(t *testing.T) {
	a := mk("a", []manifest.Dependency{dep("ghost", "1.0.0")}, nil)

	res, err := Check([]*manifest.Manifest{nil, a})
	if err != nil {
		t.Fatalf("Check 返回错误: %v", err)
	}
	if !hasRule(res, RuleBatch) {
		t.Error("应报出 M-016（nil 清单）")
	}
	if !hasRule(res, RulePhantom) {
		t.Error("应同时报出 G-002（合法清单的幻影依赖）")
	}
}

// TestEmptySet 验证空集合仍然合法。
func TestEmptySet(t *testing.T) {
	res, err := Check(nil)
	if err != nil {
		t.Fatalf("空集合不应报错: %v", err)
	}
	if res.Blocking() {
		t.Fatalf("空集合不应有阻塞问题: %v", res.Violations)
	}
}
