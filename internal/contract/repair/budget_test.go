package repair

import (
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// TestUnlimitedBudgetIsFeasible 验证「不传 budget」时修复结果是可行的。
//
// 回归用例：Budget 的 0 曾经被 Feasible() 解释成「预算为零」，
// 于是修复明明成功了（ops 已执行、afterViolations 为空），
// 却返回 feasible:false。
func TestUnlimitedBudgetIsFeasible(t *testing.T) {
	a := mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")})

	res, err := Repair([]*manifest.Manifest{a}, Config{})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if !res.Plan.Feasible() {
		t.Fatalf("不限预算时应可行，实际 total=%d budget=%d unresolved=%v",
			res.Plan.Total, res.Plan.Budget, res.Plan.Unresolved)
	}
	if res.Plan.Total != 5 {
		t.Fatalf("删硬边代价应为 5，实际 %d", res.Plan.Total)
	}
	if res.Plan.BudgetExhausted {
		t.Fatal("不限预算时不应标记预算耗尽")
	}
}

// TestZeroBudgetExplicit 验证显式传 budget:0 与省略等价。
func TestZeroBudgetExplicit(t *testing.T) {
	a := mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")})

	res, err := Repair([]*manifest.Manifest{a}, Config{Budget: 0})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if !res.Plan.Feasible() {
		t.Fatal("budget=0 应表示不限预算")
	}
}

// TestBudgetTooSmall 验证预算不足时仍不可行，并标记预算耗尽。
func TestBudgetTooSmall(t *testing.T) {
	a := mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")})

	res, err := Repair([]*manifest.Manifest{a}, Config{Budget: 1})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if res.Plan.Feasible() {
		t.Fatal("预算 1 不足以删硬边，应判不可行")
	}
	if !res.Plan.BudgetExhausted {
		t.Fatal("应标记预算耗尽")
	}
}

// TestBudgetExact 验证预算刚好够时可行。
func TestBudgetExact(t *testing.T) {
	a := mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")})

	res, err := Repair([]*manifest.Manifest{a}, Config{Budget: 5})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if !res.Plan.Feasible() {
		t.Fatalf("预算 5 刚好够，应可行（total=%d）", res.Plan.Total)
	}
}
