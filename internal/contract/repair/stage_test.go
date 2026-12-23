package repair

import (
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// TestStagePenaltyRaisesDropCost 验证稳定阶段插件的删边代价更高。
func TestStagePenaltyRaisesDropCost(t *testing.T) {
	base := mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")})

	// 未声明阶段：基础代价 5
	res, err := Repair([]*manifest.Manifest{base}, Config{})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if res.Plan.Total != 5 {
		t.Fatalf("基础删边代价应为 5，实际 %d", res.Plan.Total)
	}

	// release 阶段：5 + 3 = 8
	stable := mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")})
	stable.Declared.Stage = manifest.StageRelease

	res, err = Repair([]*manifest.Manifest{stable}, Config{})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if res.Plan.Total != 8 {
		t.Fatalf("release 阶段删边代价应为 8，实际 %d", res.Plan.Total)
	}
}

// TestStagePenaltyDoesNotAffectAddEdge 验证惩罚只作用于删边类操作。
func TestStagePenaltyDoesNotAffectAddEdge(t *testing.T) {
	// 需要补一条依赖（add-edge 代价 1），不涉及删边。
	a := mk("a", "1.0.0", nil)
	a.Observed = &manifest.Observed{PluginRefs: []string{"b"}}
	a.Declared.Stage = manifest.StageRelease

	b := mk("b", "1.0.0", nil)
	b.Observed = &manifest.Observed{}

	res, err := Repair([]*manifest.Manifest{a, b}, Config{})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if res.Plan.Total != 1 {
		t.Fatalf("补边代价应为 1，实际 %d（阶段惩罚不应作用于 add-edge）", res.Plan.Total)
	}
}

// TestStagePenaltyInOptimal 验证穷举对照也计算阶段惩罚（CR-030）。
func TestStagePenaltyInOptimal(t *testing.T) {
	stable := mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")})
	stable.Declared.Stage = manifest.StageRelease

	res, ok, computed := Optimal([]*manifest.Manifest{stable}, Config{}, 4)
	if !computed || !ok {
		t.Fatalf("Optimal 未算出结果: computed=%v ok=%v", computed, ok)
	}
	if res.Plan.Total != 8 {
		t.Fatalf("release 删边在穷举里也应为 8，实际 %d", res.Plan.Total)
	}
}

// TestStagePenaltyInLookahead 验证前瞻路径的代价包含阶段惩罚。
func TestStagePenaltyInLookahead(t *testing.T) {
	a := mk("a", "1.0.0", nil)
	a.Observed = &manifest.Observed{PluginRefs: []string{"c"}}
	b := mk("b", "1.0.0", nil)
	b.Observed = &manifest.Observed{PluginRefs: []string{"c"}}
	c := mk("c", "1.0.0", []manifest.Dependency{dep("b", "1.0.0")})
	c.Observed = &manifest.Observed{}
	c.Declared.Stage = manifest.StageRelease

	res, err := Repair([]*manifest.Manifest{a, b, c}, Config{Budget: 100})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	// 补两条边 2 + 删 c→b（5 + 3 惩罚）
	if res.Plan.Total != 10 {
		t.Fatalf("前瞻路径总代价应为 10，实际 %d（ops=%v）", res.Plan.Total, res.Plan.Ops)
	}
}
