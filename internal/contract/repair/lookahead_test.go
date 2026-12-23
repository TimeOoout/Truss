package repair

import (
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// TestLookaheadFixesTwoStepCase 验证前瞻能解出「先中性、后改善」的两步修复。
//
// 场景（从随机对照实验里抓出来的真实反例）：
//
//	a 的代码引用 c，b 的代码引用 c，而 c 依赖 b。
//
// 只做一步的贪心：给 a 补 c 声明（+1）没问题；但给 b 补 c 声明会形成
// b→c→b 的环，违规数不降，于是卡死。
// 正确的两步：先给 b 补 c 声明（暂时造环），再删掉 c→b，两条缺陷一起解决。
func TestLookaheadFixesTwoStepCase(t *testing.T) {
	a := mk("a", "1.0.0", nil)
	a.Observed = &manifest.Observed{PluginRefs: []string{"c"}}

	b := mk("b", "1.0.0", nil)
	b.Observed = &manifest.Observed{PluginRefs: []string{"c"}}

	c := mk("c", "1.0.0", []manifest.Dependency{dep("b", "1.0.0")})
	c.Observed = &manifest.Observed{}

	ms := []*manifest.Manifest{a, b, c}

	res, err := Repair(ms, Config{Budget: 100})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if !res.Plan.Feasible() {
		t.Fatalf("前瞻后应能修完，实际 unresolved=%v ops=%v", res.Plan.Unresolved, res.Plan.Ops)
	}

	// 最优代价：a 补 c（1）+ b 补 c（1）+ 删 c→b（5）= 7。
	// 若前瞻选的是「先补 a 再补 b」，总价也应是 7。
	if res.Plan.Total != 7 {
		t.Fatalf("总代价应为 7，实际 %d，计划: %v", res.Plan.Total, res.Plan.Ops)
	}
}
