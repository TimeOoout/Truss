package repair

import (
	"encoding/json"
	"testing"
)

// TestCostOrdering 钉住代价模型的相对次序。
//
// 这个测试的价值不在于「验证数字」，而在于把 docs/manifest.md 第 6 节的
// 次序约束变成可执行断言：以后谁改了数值导致次序翻转，测试立刻报错。
func TestCostOrdering(t *testing.T) {
	m := DefaultCost
	if !(m.Cost(OpDropHard) > m.Cost(OpDropSoft)) {
		t.Fatalf("删硬边必须比删软边贵: %d vs %d", m.Cost(OpDropHard), m.Cost(OpDropSoft))
	}
	if !(m.Cost(OpDropSoft) > m.Cost(OpChangeVersion)) {
		t.Fatalf("删软边必须比改版本贵: %d vs %d", m.Cost(OpDropSoft), m.Cost(OpChangeVersion))
	}
	if !(m.Cost(OpChangeVersion) > m.Cost(OpAddEdge)) {
		t.Fatalf("改版本必须比加边贵: %d vs %d", m.Cost(OpChangeVersion), m.Cost(OpAddEdge))
	}
	if m.Cost(OpAddEdge) != m.Cost(OpAddCapability) {
		t.Fatalf("加边与加能力应同价: %d vs %d", m.Cost(OpAddEdge), m.Cost(OpAddCapability))
	}
}

// TestNewPlanComputesTotal 验证总代价与预算判定。
func TestNewPlanComputesTotal(t *testing.T) {
	ops := []Op{
		{Kind: OpDropHard, Plugin: "a@1.0.0", Target: "ghost"},
		{Kind: OpAddEdge, Plugin: "b@1.0.0", Target: "storage"},
		{Kind: OpAddCapability, Plugin: "b@1.0.0", Target: "fs.read"},
	}

	p := NewPlan(ops, 10, DefaultCost)
	// 5 + 1 + 1 = 7
	if p.Total != 7 {
		t.Fatalf("总代价 = %d, 期望 7", p.Total)
	}
	if !p.Feasible() {
		t.Fatal("7 <= 10 应该可行")
	}
	if p.Empty() {
		t.Fatal("有 3 条操作不应视为空计划")
	}

	// 收紧预算后应判为不可行，但 Unresolved 仍为空——
	// 这区分了「有解但超预算」与「根本修不掉」。
	p.Budget = 5
	if p.Feasible() {
		t.Fatal("7 > 5 应判为不可行")
	}
	if len(p.Unresolved) != 0 {
		t.Fatal("超预算不等于修不掉，Unresolved 应为空")
	}
}

// TestDedup 验证重复操作被去掉且保留首次出现的顺序。
func TestDedup(t *testing.T) {
	ops := []Op{
		{Kind: OpAddEdge, Plugin: "a@1.0.0", Target: "b"},
		{Kind: OpDropSoft, Plugin: "c@1.0.0", Target: "d"},
		{Kind: OpAddEdge, Plugin: "a@1.0.0", Target: "b"}, // 重复
	}

	got := Dedup(ops)
	if len(got) != 2 {
		t.Fatalf("去重后应有 2 条，实际 %d: %v", len(got), got)
	}
	if got[0].Target != "b" || got[1].Target != "d" {
		t.Fatalf("去重应保留首次出现的顺序，实际 %v", got)
	}
}

// TestSortOps 验证排序：代价升序，其次按插件名。
func TestSortOps(t *testing.T) {
	ops := []Op{
		{Kind: OpDropHard, Plugin: "z@1.0.0", Cost: 5},
		{Kind: OpAddEdge, Plugin: "m@1.0.0", Cost: 1},
		{Kind: OpAddEdge, Plugin: "a@1.0.0", Cost: 1},
	}
	SortOps(ops)

	if ops[0].Plugin != "a@1.0.0" || ops[1].Plugin != "m@1.0.0" || ops[2].Plugin != "z@1.0.0" {
		t.Fatalf("排序结果不对: %v", ops)
	}
}

// TestOpJSON 验证计划可以序列化成 API 响应（字段名与省略规则正确）。
func TestOpJSON(t *testing.T) {
	p := NewPlan([]Op{
		{Kind: OpChangeVersion, Plugin: "a@1.0.0", Target: "b", From: ">=2.0.0", To: "1.0.0"},
	}, 10, DefaultCost)

	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}

	var back Plan
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}
	if len(back.Ops) != 1 || back.Ops[0].From != ">=2.0.0" || back.Ops[0].To != "1.0.0" {
		t.Fatalf("往返后内容不一致: %+v", back)
	}
	if back.Total != 2 {
		t.Fatalf("改版本代价应为 2，实际 %d", back.Total)
	}
}
