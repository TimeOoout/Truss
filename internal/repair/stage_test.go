package repair

import (
	"testing"

	"github.com/TimeOoout/truss/internal/manifest"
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
