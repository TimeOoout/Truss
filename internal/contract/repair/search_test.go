package repair

import (
	"math/rand"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// randomSet 生成一个小规模随机插件集合，用于对照实验。
//
// 刻意用固定种子：测试必须可复现，否则「昨天能过今天不过」这种问题
// 在算法代码里极难排查。
func randomSet(r *rand.Rand, n int) []*manifest.Manifest {
	names := make([]string, n)
	for i := range names {
		names[i] = string(rune('a' + i))
	}

	out := make([]*manifest.Manifest, 0, n)
	for _, name := range names {
		m := mk(name, "1.0.0", nil)

		// 30% 概率新增一条硬依赖；10% 概率指向不存在的插件（制造幻影）
		if r.Float64() < 0.3 {
			target := names[r.Intn(len(names))]
			if r.Float64() < 0.2 {
				target = "ghost"
			}
			// 自己依赖自己也是合法输入——Gate 会把它判成环。
			m.Declared.Dependencies.Hard = append(m.Declared.Dependencies.Hard,
				dep(target, "1.0.0"))
		}

		// 25% 概率再加一条「版本要求过高」的依赖：
		// 目标存在但已装版本是 1.0.0，于是产生 G-003，
		// 对应「改版本」这条便宜的修复路径。这条规则让候选类型更丰富，
		// 也更接近真实生成物（LLM 很爱写 >= 一个大版本号）。
		if r.Float64() < 0.25 {
			target := names[r.Intn(len(names))]
			m.Declared.Dependencies.Hard = append(m.Declared.Dependencies.Hard,
				dep(target, ">=2.0.0"))
		}

		// 观测段：模拟「代码里引用了别的插件 / 用了宿主能力」
		obs := &manifest.Observed{}
		if r.Float64() < 0.4 {
			obs.PluginRefs = []string{names[r.Intn(len(names))]}
		}
		if r.Float64() < 0.2 {
			obs.CapabilitiesUsed = []string{"fs.read"}
		}
		m.Observed = obs
		out = append(out, m)
	}
	return out
}

// TestImproveNotWorse 验证局部搜索不会比贪心更差。
//
// 这是局部搜索的基本不变量：它只接受「更便宜且仍可行」的方案，
// 所以结果要么更好、要么原样返回。
func TestImproveNotWorse(t *testing.T) {
	r := rand.New(rand.NewSource(20261210))

	for i := 0; i < 200; i++ {
		ms := randomSet(r, 3+r.Intn(4)) // 3~6 个插件
		g, err := Repair(ms, Config{Budget: 100})
		if err != nil {
			continue
		}
		im, err := Improve(ms, Config{Budget: 100})
		if err != nil {
			t.Fatalf("第 %d 组 Improve 失败: %v", i, err)
		}

		if g.Plan.Feasible() && !im.Plan.Feasible() {
			t.Fatalf("第 %d 组：贪心可行但局部搜索不可行（greedy=%s improved=%s）", i, g, im)
		}
		if im.Plan.Total > g.Plan.Total {
			t.Fatalf("第 %d 组：局部搜索更贵（greedy=%d improved=%d）", i, g.Plan.Total, im.Plan.Total)
		}
	}
}

// TestOptimalIsLowerBound 验证穷举解不劣于贪心解与局部搜索解。
//
// 穷举是「在候选操作组合里找最小代价」，天然是另外两者的下界；
// 这个测试同时检查它确实被算出来了（ok=true）。
func TestOptimalIsLowerBound(t *testing.T) {
	r := rand.New(rand.NewSource(7))

	comparable, sumGreedy, sumImproved, sumOptimal := 0, 0, 0, 0
	worseGreedy, worseImproved, greedyGap := 0, 0, 0
	var maxRatio float64

	for i := 0; i < 200; i++ {
		ms := randomSet(r, 2+r.Intn(3)) // 2~4 个插件，保证候选数不超上限
		cfg := Config{Budget: 100}

		g, err := Repair(ms, cfg)
		if err != nil {
			continue
		}
		im, err := Improve(ms, cfg)
		if err != nil {
			continue
		}
		opt, ok, computed := Optimal(ms, cfg, 8)
		if !computed {
			continue // 规模太大，跳过
		}
		if !ok {
			// 穷举认为无解时，贪心若声称可行就是 bug。
			if g.Plan.Feasible() {
				t.Fatalf("第 %d 组：穷举无解，但贪心认为可行（%s）", i, g)
			}
			continue
		}

		comparable++
		sumGreedy += g.Plan.Total

		// 贪心不可行但穷举可行：这是启发式的覆盖缺口（greedy 看不到
		// 「先变差再变好」的两步解），属于已知局限，记录下来而不是判失败。
		if !g.Plan.Feasible() {
			greedyGap++
			continue
		}

		sumImproved += im.Plan.Total
		sumOptimal += opt.Plan.Total

		if g.Plan.Total < opt.Plan.Total {
			t.Fatalf("第 %d 组：贪心（total=%d）比穷举最优（%d）还便宜，说明穷举有漏\n贪心计划: %v",
				i, g.Plan.Total, opt.Plan.Total, g.Plan.Ops)
		}
		if im.Plan.Total < opt.Plan.Total {
			t.Fatalf("第 %d 组：局部搜索（%d）比穷举最优（%d）还便宜",
				i, im.Plan.Total, opt.Plan.Total)
		}

		// 记录贪心与最优的差距，用于观察近似质量。
		if opt.Plan.Total > 0 {
			if ratio := float64(g.Plan.Total) / float64(opt.Plan.Total); ratio > maxRatio {
				maxRatio = ratio
			}
		}
		if g.Plan.Total > opt.Plan.Total {
			worseGreedy++
		}
		if im.Plan.Total > opt.Plan.Total {
			worseImproved++
		}
	}

	if comparable == 0 {
		t.Fatal("没有可比样本，测试无效")
	}
	t.Logf("可比样本 %d 组：贪心均值 %.2f，局部搜索均值 %.2f，最优均值 %.2f",
		comparable,
		float64(sumGreedy)/float64(comparable),
		float64(sumImproved)/float64(comparable),
		float64(sumOptimal)/float64(comparable))
	t.Logf("劣于最优：贪心 %d 组，局部搜索 %d 组；最大近似比 %.2f；贪心不可行（覆盖缺口）%d 组",
		worseGreedy, worseImproved, maxRatio, greedyGap)
}

// TestOptimalTooLarge 验证候选过多时穷举主动放弃，而不是把测试跑死。
func TestOptimalTooLarge(t *testing.T) {
	// 临时把状态上限调到很低，模拟「搜索空间爆炸」。
	// 这样既验证了放弃逻辑，又不必真的跑两万次校验（否则单测要 1.7 秒）。
	old := maxOptimalStates
	maxOptimalStates = 200
	defer func() { maxOptimalStates = old }()

	// 8 个插件、每个两条幻影依赖 → 组合空间远超上限。
	ms := make([]*manifest.Manifest, 0, 8)
	for i := 0; i < 8; i++ {
		name := string(rune('a' + i))
		m := mk(name, "1.0.0", []manifest.Dependency{
			dep("ghost1", "1.0.0"),
			dep("ghost2", "1.0.0"),
		})
		ms = append(ms, m)
	}

	if _, ok, computed := Optimal(ms, Config{Budget: 100}, 8); computed {
		t.Fatalf("状态数超过上限时应放弃计算，实际算了（ok=%v）", ok)
	}
}

// TestCompare 验证 Compare 三个返回值的一致性。
func TestCompare(t *testing.T) {
	ms := []*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")}),
	}
	greedy, improved, optimal := Compare(ms, Config{Budget: 100})

	if greedy != 5 || improved != 5 || optimal != 5 {
		t.Fatalf("单个幻影的最低代价应是删硬边 5，实际 greedy=%d improved=%d optimal=%d",
			greedy, improved, optimal)
	}
	if improved > greedy || optimal > improved {
		t.Fatalf("应满足 optimal ≤ improved ≤ greedy，实际 %d/%d/%d", optimal, improved, greedy)
	}
}
