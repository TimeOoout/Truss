// 本文件（search.go）：局部搜索与穷举最优对照。
//
// 局部搜索用“禁掉一条操作重跑”的方式探索；穷举用状态空间 DFS + 状态哈希去重，只用于小图对照，不进入生产路径。
//
// truss: v1.0.9-beta.2

package repair

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/TimeOoout/truss/internal/contract/gate"
	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// maxImproveRounds 限制局部搜索的轮数。
//
// 每一轮至少要改进一次代价，代价是整数且单调下降，所以天然会终止；
// 这个上限只是兜底，防止代价模型被改成负数之类的意外情况。
const maxImproveRounds = 32

// maxOptimalStates 是穷举搜索访问状态数的上限。
//
// 超过就放弃并返回 computed=false：对照组宁可「不算」，也不能把测试跑成几分钟。
// 声明成变量而不是常量，是为了让测试能临时调小它，快速验证「放弃」这条路径。
var maxOptimalStates = 20000

// Optimal 探索状态空间，返回代价最低的可行方案。
//
// 这是**实验对照**用的，不是生产路径。
//
// 为什么不能只枚举「初始候选操作」的子集：候选集合本身会随状态变化。
// 例如先补一条 b→a 的声明，原本不在任何环上的 a→b 才会成为环边，
// 「删掉 a→b」这条候选也才出现。只枚举初始候选会漏掉这一类解，
// 从而误判「无解」——早期版本正是这么错的，被随机对照测试抓了出来。
//
// 返回 (结果, 是否有可行解, 是否算完)：
//   - 第三个返回值为 false 表示搜索被状态数上限截断，结论不可信。
func Optimal(ms []*manifest.Manifest, cfg Config, maxOps int) (Result, bool, bool) {
	if cfg.Cost == (CostModel{}) {
		cfg.Cost = DefaultCost
	}

	initial := cloneForEdit(ms)
	beforeRes, err := gate.Check(initial)
	if err != nil {
		return Result{}, false, false
	}

	var best Result
	found := false
	complete := true
	explored := 0

	// 同一个状态可能被不同路径到达；只保留「到达它的最小代价」，
	// 更贵的路径直接剪掉，否则搜索会被重复状态撑爆。
	visited := make(map[string]int, 1024)

	var dfs func(cur []*manifest.Manifest, ops []Op, cost int)
	dfs = func(cur []*manifest.Manifest, ops []Op, cost int) {
		if explored > maxOptimalStates {
			complete = false
			return
		}

		key := stateKey(cur)
		if prev, ok := visited[key]; ok && prev <= cost {
			return
		}
		visited[key] = cost
		explored++

		res, err := gate.Check(cur)
		if err != nil {
			return
		}

		// 到达可行状态：记录并回溯（继续加操作只会更贵）。
		if len(blockingViolations(res.Violations)) == 0 {
			if !found || cost < best.Plan.Total {
				best = Result{
					Plan: Plan{
						Ops:    append([]Op(nil), ops...),
						Budget: cfg.Budget,
						Total:  cost,
					},
					Manifests: cur,
					Before:    beforeRes.Violations,
					After:     res.Violations,
				}
				found = true
			}
			return
		}

		if len(ops) >= maxOps {
			return
		}
		if found && cost >= best.Plan.Total {
			return
		}

		for _, op := range candidates(cur, cfg.Cost) {
			op.Cost = cfg.Cost.Cost(op.Kind) + stagePenalty(cur, op)
			if cfg.Budget > 0 && cost+op.Cost > cfg.Budget {
				continue
			}
			trial := cloneForEdit(cur)
			if err := applyOp(trial, op); err != nil {
				continue
			}
			dfs(trial, append(ops, op), cost+op.Cost)
		}
	}

	dfs(initial, nil, 0)
	return best, found, complete
}

// stateKey 把一组清单压成可比较的字符串，用于状态去重。
//
// 必须做归一化：依赖切片的顺序不携带语义，两种操作顺序可能产生同样的集合，
// 不排序的话同一个状态会被当成两个，搜索空间成倍膨胀。
func stateKey(ms []*manifest.Manifest) string {
	type depKey struct {
		Name  string `json:"n"`
		Range string `json:"r"`
	}
	type pluginKey struct {
		ID       string   `json:"id"`
		Hard     []depKey `json:"h"`
		Soft     []depKey `json:"s"`
		Requires []string `json:"q"`
	}

	out := make([]pluginKey, 0, len(ms))
	for _, m := range ms {
		pk := pluginKey{ID: nodeIDOf(m)}
		for _, d := range m.Declared.Dependencies.Hard {
			pk.Hard = append(pk.Hard, depKey{d.Name, d.VersionRange})
		}
		for _, d := range m.Declared.Dependencies.Soft {
			pk.Soft = append(pk.Soft, depKey{d.Name, d.VersionRange})
		}
		pk.Requires = append(pk.Requires, m.Declared.Capabilities.Requires...)

		sort.Slice(pk.Hard, func(i, j int) bool {
			if pk.Hard[i].Name != pk.Hard[j].Name {
				return pk.Hard[i].Name < pk.Hard[j].Name
			}
			return pk.Hard[i].Range < pk.Hard[j].Range
		})
		sort.Slice(pk.Soft, func(i, j int) bool {
			if pk.Soft[i].Name != pk.Soft[j].Name {
				return pk.Soft[i].Name < pk.Soft[j].Name
			}
			return pk.Soft[i].Range < pk.Soft[j].Range
		})
		sort.Strings(pk.Requires)
		out = append(out, pk)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })

	b, _ := json.Marshal(out)
	return string(b)
}

// forbid 过滤掉被禁止的操作。
//
// 返回新切片而不是原地修改：candidates 的结果可能被调用方复用。
func forbid(ops []Op, forbidden map[string]bool) []Op {
	if len(forbidden) == 0 {
		return ops
	}
	out := make([]Op, 0, len(ops))
	for _, op := range ops {
		if forbidden[op.Key()] {
			continue
		}
		out = append(out, op)
	}
	return out
}

// Improve 在贪心结果的基础上做局部搜索，尝试用更低代价修完同样的问题。
//
// 用的是「破坏—重建」策略（破坏-重建式局部搜索，也叫 LNS）：
//
//  1. 从最贵的操作开始，逐条禁止它；
//  2. 禁止之后重新跑一遍贪心；
//  3. 如果新的方案可行且总代价更低，接受它，回到第 1 步。
//
// 为什么禁「最贵的」：贪心倾向于用便宜操作凑，真正的浪费通常出在那一条
// 昂贵操作上（比如为了破环删掉一条硬边，其实有更便宜的组合路径）。
//
// 这个策略不保证最优——它只是一个更好的上界。最优解由 Optimal 在小图上
// 穷举得到，两者一起构成实验五的对照。
func Improve(ms []*manifest.Manifest, cfg Config) (Result, error) {
	best, err := Repair(ms, cfg)
	if err != nil {
		return Result{}, err
	}
	if !best.Plan.Feasible() || len(best.Plan.Ops) == 0 {
		return best, nil
	}

	for round := 0; round < maxImproveRounds; round++ {
		improved := false

		ordered := append([]Op(nil), best.Plan.Ops...)
		sort.SliceStable(ordered, func(i, j int) bool {
			if ordered[i].Cost != ordered[j].Cost {
				return ordered[i].Cost > ordered[j].Cost // 贵的优先
			}
			return ordered[i].Key() < ordered[j].Key()
		})

		for _, op := range ordered {
			cand, err := repairWith(ms, cfg, map[string]bool{op.Key(): true})
			if err != nil {
				// 禁掉某条操作后可能连图都建不起来（清单本身有问题），
				// 这种情况直接跳过这条，换下一条试。
				continue
			}
			if !cand.Plan.Feasible() {
				continue
			}
			if cand.Plan.Total < best.Plan.Total {
				best = cand
				improved = true
				break
			}
		}

		if !improved {
			break
		}
	}

	return best, nil
}

// Compare 是实验用的便捷函数：同一输入分别跑贪心、局部搜索与穷举，
// 返回三者的总代价（不可行时用 -1 表示）。
//
// 放在这里而不是测试里，是因为论文的数据表也需要同一套口径。
func Compare(ms []*manifest.Manifest, cfg Config) (greedy, improved, optimal int) {
	g, err := Repair(ms, cfg)
	if err != nil || !g.Plan.Feasible() {
		greedy = -1
	} else {
		greedy = g.Plan.Total
	}

	im, err := Improve(ms, cfg)
	if err != nil || !im.Plan.Feasible() {
		improved = -1
	} else {
		improved = im.Plan.Total
	}

	op, ok, _ := Optimal(ms, cfg, 8)
	if !ok {
		optimal = -1
	} else {
		optimal = op.Plan.Total
	}
	return greedy, improved, optimal
}

// String 便于日志输出的紧凑摘要。
func (r Result) String() string {
	return fmt.Sprintf("feasible=%v ops=%d total=%d", r.Plan.Feasible(), len(r.Plan.Ops), r.Plan.Total)
}
