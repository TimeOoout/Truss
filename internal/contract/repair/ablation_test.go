//go:build eval

// 消融实验体积较大（上百组随机样本 + 穷举对照），放在 eval 构建标签后面：
//
//	go test -tags eval -run TestAblation -v ./internal/contract/repair
//
// 日常 `go test ./...` 不会跑它，保证普通开发循环保持秒级。
package repair

import (
	"math/rand"
	"testing"
)

// TestAblation 是论文用的消融对照：在同一批样本上比较四种策略。
//
//	纯贪心（一步） / 贪心 + 前瞻 / 贪心 + 前瞻 + 局部搜索 / 状态空间最优
//
// 关键点：**四种策略必须跑同一批样本**。如果某种策略修不出来的样本被排除在
// 均值之外，它的均值会显得更小——那是统计口径错误，不是算法更好。
// 早期版本踩过这个坑（只对可行样本算均值），这里显式避免。
func TestAblation(t *testing.T) {
	r := rand.New(rand.NewSource(20261210))

	type row struct {
		noLA     int // 纯贪心
		pureLA   int // 贪心 + 前瞻
		improved int // + 局部搜索
		optimal  int
	}

	var rows []row
	skipped := 0

	for i := 0; i < 200; i++ {
		ms := randomSet(r, 2+r.Intn(3))
		cfg := Config{Budget: 100}

		opt, ok, computed := Optimal(ms, cfg, 8)
		if !computed {
			skipped++
			continue
		}

		noLA, err := Repair(ms, Config{Budget: 100, NoLookahead: true})
		if err != nil {
			continue
		}
		pure, err := Repair(ms, cfg)
		if err != nil {
			continue
		}
		improved, err := Improve(ms, cfg)
		if err != nil {
			continue
		}

		rw := row{
			noLA:     costOf(noLA),
			pureLA:   costOf(pure),
			improved: costOf(improved),
			optimal:  -1,
		}
		if ok {
			rw.optimal = opt.Plan.Total
		}
		rows = append(rows, rw)
	}

	n := 0
	common := 0 // 三种策略都可行的样本，均值只在这个交集上算
	sumNoLA, sumLA, sumImp := 0, 0, 0
	missNoLA, missLA, missImp := 0, 0, 0
	worseNoLA, worseLA, worseImp := 0, 0, 0

	for _, rw := range rows {
		// 只在「最优有解」的样本上统计，保证分母一致。
		if rw.optimal < 0 {
			continue
		}
		n++

		if rw.noLA < 0 {
			missNoLA++
		}
		if rw.pureLA < 0 {
			missLA++
		}
		if rw.improved < 0 {
			missImp++
		}

		// 均值只在三者都可行的交集上算：否则「修不出来的被排除」会让
		// 更弱的策略反而显得均值更低——这是典型的统计口径错误。
		if rw.noLA < 0 || rw.pureLA < 0 || rw.improved < 0 {
			continue
		}
		common++
		sumNoLA += rw.noLA
		sumLA += rw.pureLA
		sumImp += rw.improved

		if rw.noLA > rw.optimal {
			worseNoLA++
		}
		if rw.pureLA > rw.optimal {
			worseLA++
		}
		if rw.improved > rw.optimal {
			worseImp++
		}
	}

	if n == 0 {
		t.Skip("没有可比样本")
	}

	t.Logf("样本 %d 组；三种策略都可行的交集 %d 组（均值在交集上计算）", n, common)
	t.Logf("纯贪心          : 不可行 %2d 组，交集均值 %.3f，劣于最优 %d 组",
		missNoLA, avgOf(sumNoLA, common), worseNoLA)
	t.Logf("贪心 + 前瞻     : 不可行 %2d 组，交集均值 %.3f，劣于最优 %d 组",
		missLA, avgOf(sumLA, common), worseLA)
	t.Logf("+ 局部搜索      : 不可行 %2d 组，交集均值 %.3f，劣于最优 %d 组",
		missImp, avgOf(sumImp, common), worseImp)

	// 前瞻必须让「不可行」的样本数下降——这是它存在的理由。
	if missLA > missNoLA {
		t.Fatalf("前瞻后不可行样本反而变多：%d → %d", missNoLA, missLA)
	}
	// 局部搜索必须在同一批样本上不劣于前瞻版贪心。
	if missImp > missLA {
		t.Fatalf("局部搜索后不可行样本变多：%d → %d", missLA, missImp)
	}
}

// costOf 把结果折算成代价，不可行记为 -1。
func costOf(r Result) int {
	if !r.Plan.Feasible() {
		return -1
	}
	return r.Plan.Total
}

// avgOf 是安全求均值：n 为 0 时返回 0，避免除零。
func avgOf(sum, n int) float64 {
	if n == 0 {
		return 0
	}
	return float64(sum) / float64(n)
}
