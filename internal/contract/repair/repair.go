// 本文件（repair.go）：修复主循环（贪心 + 一步前瞻）。
//
// 先试算再选：图上的违规互相影响，估算收益容易高估；前瞻用于解决“先变差再变好”的两步解，纯贪心会误判为不可修复。
//
// truss: v2.7.10-alpha

package repair

import (
	"fmt"
	"sort"

	"github.com/TimeOoout/truss/internal/contract/gate"
	"github.com/TimeOoout/truss/internal/contract/graph"
	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// maxIterations 是贪心循环的硬上限，防止任何意外情况下死循环。
//
// 取值依据：每次迭代至少消除一条违规，而违规数不会超过「插件数 × 依赖数」，
// 乘以 4 已经足够宽松。设上限本身比「相信不会出 bug」更可靠。
const maxIterations = 400

// Config 是修复的输入配置。
type Config struct {
	// Budget 是允许的最大总代价。0 表示不限制（仅用于实验对照）。
	Budget int

	// Cost 是代价表，零值表示使用 DefaultCost。
	Cost CostModel

	// NoLookahead 关闭一步前瞻，退回纯贪心。
	//
	// 只用于实验对照（论文里的消融表）：比较「纯贪心」与「贪心 + 前瞻」
	// 在同一批样本上的表现。生产路径不要打开它。
	NoLookahead bool
}

// Result 是一次修复的完整结果。
type Result struct {
	// Plan 是修复计划（可能为空，表示原本就合规）。
	Plan Plan `json:"plan"`

	// Manifests 是修复后的清单，与输入顺序一致。
	//
	// 返回新切片而不是原地修改：调用方通常需要保留原始清单做对照
	// （论文实验要比较修复前后，原地改会把「修复前」弄丢）。
	Manifests []*manifest.Manifest `json:"-"`

	// Before / After 是修复前后各自的校验结果，便于计算可修复率。
	Before []manifest.Violation `json:"beforeViolations"`
	After  []manifest.Violation `json:"afterViolations"`

	// Unverified 表示有清单缺少 observed 段，G-004/G-005/G-006 没有执行。
	//
	// 必须往外传：否则调用方看到的 "afterViolations 为空" 会被理解成
	// 「全部校验都通过了」，而实际上有几条规则根本没跑。
	Unverified bool `json:"unverified"`
}

// Repair 对一组插件执行带预算的贪心修复。
//
// 算法（两阶段中的第一阶段）：
//
//	loop:
//	  1. 找出当前所有阻塞级违规
//	  2. 针对每条违规生成候选操作（删边 / 加边 / 改版本 / 加能力）
//	  3. 对每个候选试算：应用后能消除几条违规，算「单位代价收益」
//	  4. 选收益最高的一条真正应用
//	  5. 直到无违规、无候选、无进展或超预算
//
// 「试算」而不是「估算」是这里最重要的实现选择：图的违规之间会互相影响
// （删掉一条边可能同时解开一个环并消除一条幻影），估算很容易高估收益。
// 插件图规模是几十个节点，试算的代价完全可以接受。
func Repair(ms []*manifest.Manifest, cfg Config) (Result, error) {
	return repairWith(ms, cfg, nil)
}

// repairWith 是 Repair 的内部实现。
//
// forbidden 是「禁止使用」的操作集合（按 Op.Key() 匹配）。
// 存在的意义是给局部搜索用：想验证「不用某条操作能不能修得更好」时，
// 把它禁掉再跑一遍贪心即可，不必重写一套算法。
func repairWith(ms []*manifest.Manifest, cfg Config, forbidden map[string]bool) (Result, error) {
	if cfg.Cost == (CostModel{}) {
		cfg.Cost = DefaultCost
	}

	cur := cloneForEdit(ms)
	beforeRes, err := gate.Check(cur)
	if err != nil {
		return Result{}, fmt.Errorf("repair: 初始校验失败: %w", err)
	}

	plan := Plan{Budget: cfg.Budget}
	var ops []Op
	total := 0
	budgetExhausted := false

	current := beforeRes.Violations
	for iter := 0; iter < maxIterations; iter++ {
		blocking := blockingViolations(current)
		if len(blocking) == 0 {
			break
		}

		cands := forbid(candidates(cur, cfg.Cost), forbidden)
		if len(cands) == 0 {
			break
		}

		best, bestGain, ok := pickBest(cur, cands, blocking, cfg)
		if !ok || bestGain <= 0 {
			if cfg.NoLookahead {
				break // 消融对照：纯贪心到此为止
			}
			// 没有正收益的候选，不代表无解：有些缺陷需要「先变差/不变、
			// 再变好」的两步操作（补一条声明先造出环，再删另一条边破环）。
			// 贪心只看一步，会在这里误判为不可修复——这正是前瞻要补的洞。
			pair, foundPair := pickLookahead(cur, cands, blocking, cfg)
			if !foundPair {
				break
			}

			pairCost := 0
			for _, p := range pair {
				pairCost += p.Cost
			}
			if cfg.Budget > 0 && total+pairCost > cfg.Budget {
				budgetExhausted = true
				break
			}

			for _, p := range pair {
				if err := applyOp(cur, p); err != nil {
					return Result{}, fmt.Errorf("repair: 前瞻成对操作失败: %w", err)
				}
				total += p.Cost
				ops = append(ops, p)
			}

			nextRes, err := gate.Check(cur)
			if err != nil {
				return Result{}, fmt.Errorf("repair: 前瞻后校验失败: %w", err)
			}
			current = nextRes.Violations
			continue
		}

		// pickBest 只负责挑，不负责标价——代价要在这里写回操作本身。
		// 少了这一步，plan.Total 会永远为 0，预算判定也随之失灵
		// （早期版本正是在这里出过 bug，被 TestRepairOverBudget 抓住）。
		op := best
		op.Cost = cfg.Cost.Cost(op.Kind) + stagePenalty(cur, op)

		// 超预算就停：这里不再尝试更便宜的候选，因为 pickBest 已经按
		// 「收益/代价」选过了，更便宜的候选要么收益更低、要么不存在。
		if cfg.Budget > 0 && total+op.Cost > cfg.Budget {
			budgetExhausted = true
			break
		}

		if err := applyOp(cur, op); err != nil {
			return Result{}, fmt.Errorf("repair: 应用 %s 失败: %w", op.String(), err)
		}
		total += op.Cost
		ops = append(ops, op)

		nextRes, err := gate.Check(cur)
		if err != nil {
			return Result{}, fmt.Errorf("repair: 应用 %s 后校验失败: %w", op.String(), err)
		}
		current = nextRes.Violations
	}

	afterRes, _ := gate.Check(cur)

	// 空计划也返回 [] 而不是 null：调用方可以直接遍历，不必判空。
	if ops == nil {
		ops = []Op{}
	}
	plan.Ops = ops
	plan.Total = total
	plan.BudgetExhausted = budgetExhausted
	plan.Unresolved = violationKeys(blockingViolations(afterRes.Violations))

	return Result{
		Plan:       plan,
		Manifests:  cur,
		Before:     beforeRes.Violations,
		After:      afterRes.Violations,
		Unverified: beforeRes.Unverified || afterRes.Unverified,
	}, nil
}

// stagePenalty 返回删边操作因插件发布阶段而增加的代价。
//
// release 阶段的插件已有用户依赖，删掉它的依赖比删 alpha 的更贵。
func stagePenalty(ms []*manifest.Manifest, op Op) int {
	if op.Kind != OpDropHard && op.Kind != OpDropSoft {
		return 0
	}
	if m := findByID(ms, op.Plugin); m != nil {
		return m.Declared.Stage.Penalty()
	}
	return 0
}

// pickBest 试算每个候选，返回收益/代价最高的一条。
//
// 返回的 gain 是「应用后减少的阻塞级违规数」，用于判断是否还有进展。
func pickBest(ms []*manifest.Manifest, cands []Op, before []manifest.Violation, cfg Config) (Op, int, bool) {
	beforeCount := len(before)
	bestGain := 0
	bestScore := 0.0
	var best Op
	found := false

	for _, op := range cands {
		trial := cloneForEdit(ms)
		if err := applyOp(trial, op); err != nil {
			continue // 目标节点不存在：这条候选本来就不成立
		}

		res, err := gate.Check(trial)
		if err != nil {
			continue
		}
		after := len(blockingViolations(res.Violations))
		gain := beforeCount - after
		if gain <= 0 {
			continue
		}

		cost := cfg.Cost.Cost(op.Kind) + stagePenalty(ms, op)
		if cost <= 0 {
			cost = 1
		}
		score := float64(gain) / float64(cost)

		// 并列时用固定规则打破：代价低者优先，再按 Key 字典序。
		// 没有这条规则，同样的输入可能产出不同的计划，测试和论文实验都不可复现。
		if !found || score > bestScore ||
			(score == bestScore && cost < cfg.Cost.Cost(best.Kind)+stagePenalty(ms, best)) ||
			(score == bestScore && cost == cfg.Cost.Cost(best.Kind)+stagePenalty(ms, best) && op.Key() < best.Key()) {
			best, bestGain, bestScore, found = op, gain, score, true
		}
	}
	return best, bestGain, found
}

// pickLookahead 在两步范围内寻找「中性 + 改善」的组合。
//
// 存在的原因：有些修复必须先做一步「不改善也不恶化」的操作。
// 典型场景是补声明：给 b 补上对 c 的依赖，会先和 c→b 形成环（违规数不变），
// 然后再删掉 c→b 才把两条缺陷一起解决。只做一步的贪心在这里必然卡死。
//
// 策略：先尝试所有「不增加违规数」的第一步，再看从那个状态出发有没有
// 能减少违规的第二步。找到就返回这对操作。
//
// 搜索是 O(C²) 次校验，C 是候选数——几十的量级，完全可以接受。
func pickLookahead(ms []*manifest.Manifest, cands []Op, before []manifest.Violation, cfg Config) ([]Op, bool) {
	beforeCount := len(before)

	// 排序保证同样的输入产出同样的前瞻结果（可复现性是硬要求）。
	firsts := append([]Op(nil), cands...)
	sort.SliceStable(firsts, func(i, j int) bool { return firsts[i].Key() < firsts[j].Key() })

	for _, first := range firsts {
		first.Cost = cfg.Cost.Cost(first.Kind) + stagePenalty(ms, first)
		if cfg.Budget > 0 && first.Cost > cfg.Budget {
			continue
		}

		mid := cloneForEdit(ms)
		if err := applyOp(mid, first); err != nil {
			continue
		}

		midRes, err := gate.Check(mid)
		if err != nil {
			continue
		}
		midCount := len(blockingViolations(midRes.Violations))
		if midCount > beforeCount {
			continue // 不允许第一步就变差
		}
		if midCount < beforeCount {
			// 其实第一步就有收益（正常路径应已处理），直接用它。
			return []Op{first}, true
		}

		seconds := candidates(mid, cfg.Cost)
		sort.SliceStable(seconds, func(i, j int) bool { return seconds[i].Key() < seconds[j].Key() })

		for _, second := range seconds {
			second.Cost = cfg.Cost.Cost(second.Kind) + stagePenalty(mid, second)
			if cfg.Budget > 0 && first.Cost+second.Cost > cfg.Budget {
				continue
			}

			trial := cloneForEdit(mid)
			if err := applyOp(trial, second); err != nil {
				continue
			}

			res, err := gate.Check(trial)
			if err != nil {
				continue
			}
			if len(blockingViolations(res.Violations)) < beforeCount {
				return []Op{first, second}, true
			}
		}
	}

	return nil, false
}

// candidates 从当前状态生成全部候选操作。
//
// 候选直接来自「图的结构」而不是「违规消息文本」：解析消息字符串既脆弱
// 又会把 repair 和 gate 的输出格式绑死。
func candidates(ms []*manifest.Manifest, cost CostModel) []Op {
	var out []Op

	g, err := graph.Build(ms)
	if err != nil {
		return out
	}

	// 已安装插件的版本索引：加边和改版本都要用到。
	versions := indexVersions(ms)

	// ① 幻影 / 版本不匹配（G-002 / G-003）
	for _, ph := range g.Phantoms() {
		kind := OpDropHard
		if ph.Kind == graph.Soft {
			kind = OpDropSoft
		}
		out = append(out, Op{Kind: kind, Plugin: ph.From, Target: ph.Name, From: ph.Range})

		// 插件存在只是版本不对时，还可以把版本声明改到某个已装版本上。
		if ph.NameExists {
			if v, ok := highestVersion(versions[ph.Name]); ok {
				out = append(out, Op{
					Kind: OpChangeVersion, Plugin: ph.From, Target: ph.Name,
					From: ph.Range, To: v.String(),
				})
			}
		}
	}

	// ② 环（G-001）：取分量内部**真实存在**的边作为破环切口。
	//
	// 这里必须用 InnerEdges 而不是按节点顺序去猜边：
	//   - SCC 只保证点集互相可达，不保证 sorted 顺序里相邻两点之间有边；
	//   - 自环（a→a）若和别的环落在同一个分量里，会被节点顺序彻底漏掉。
	// 早期版本正是按 cyc[i]→cyc[i+1] 生成的，导致「修不掉的环」被误判为不可修复。
	for _, cyc := range g.Cycles() {
		for _, e := range g.InnerEdges(cyc) {
			kind := OpDropHard
			if e.Kind == graph.Soft {
				kind = OpDropSoft
			}
			out = append(out, Op{Kind: kind, Plugin: e.From, Target: nodeName(e.To)})
		}
	}

	// ③ 欠声明（G-004）与能力越权（G-006）：需要 observed 才可见。
	for _, m := range ms {
		if m.Observed == nil {
			continue
		}
		id := nodeIDOf(m)

		declared := declaredNames(m)
		for _, ref := range m.Observed.PluginRefs {
			if ref == m.Declared.Name || declared[ref] {
				continue
			}
			v, ok := highestVersion(versions[ref])
			if !ok {
				// 引用的插件根本没安装：加边会制造新的幻影，所以不给这个候选。
				continue
			}
			out = append(out, Op{
				Kind: OpAddEdge, Plugin: id, Target: ref, To: v.String(),
			})
		}

		allowed := declaredCapabilities(m)
		for _, c := range m.Observed.CapabilitiesUsed {
			if allowed[c] {
				continue
			}
			out = append(out, Op{Kind: OpAddCapability, Plugin: id, Target: c})
		}
	}

	return dedupOps(out)
}

// applyOp 把一条操作作用到清单上（原地修改）。
// applyOp 把一条操作应用到清单上。
//
// 找不到目标节点时返回错误，不再静默 return：静默失败会让调用方以为
// 「操作生效了但没有效果」，最后表现为「修不掉」，而真正的原因是 ID 对不上。
func applyOp(ms []*manifest.Manifest, op Op) error {
	m := findByID(ms, op.Plugin)
	if m == nil {
		return fmt.Errorf("找不到插件 %q", op.Plugin)
	}

	switch op.Kind {
	case OpDropHard:
		m.Declared.Dependencies.Hard = dropDep(m.Declared.Dependencies.Hard, op.Target)
	case OpDropSoft:
		m.Declared.Dependencies.Soft = dropDep(m.Declared.Dependencies.Soft, op.Target)
	case OpChangeVersion:
		if !changeRange(m.Declared.Dependencies.Hard, op.Target, op.To) {
			changeRange(m.Declared.Dependencies.Soft, op.Target, op.To)
		}
	case OpAddEdge:
		m.Declared.Dependencies.Hard = append(m.Declared.Dependencies.Hard, manifest.Dependency{
			Name:         op.Target,
			VersionRange: op.To,
			OnFailure:    "abort",
		})
	case OpAddCapability:
		// 补进 requires：provides 只是对外提供，运行时授权只认 requires。
		m.Declared.Capabilities.Requires = append(m.Declared.Capabilities.Requires, op.Target)
	}
	return nil
}

func dropDep(deps []manifest.Dependency, name string) []manifest.Dependency {
	out := deps[:0]
	for _, d := range deps {
		if d.Name == name {
			continue
		}
		out = append(out, d)
	}
	return out
}

func changeRange(deps []manifest.Dependency, name, to string) bool {
	for i := range deps {
		if deps[i].Name == name {
			deps[i].VersionRange = to
			return true
		}
	}
	return false
}

// blockingViolations 只保留 error 级违规。
//
// 修复的目标是「能装上」，warning（过度声明）不阻塞安装，不进入修复循环。
// 若以后要连 warning 一起修，加一个 Config 开关即可，不必改算法。
func blockingViolations(vs []manifest.Violation) []manifest.Violation {
	out := make([]manifest.Violation, 0, len(vs))
	for _, v := range vs {
		if v.Severity == manifest.SeverityError {
			out = append(out, v)
		}
	}
	return out
}

// cloneForEdit 做一次「足够深」的拷贝。
//
// 只深拷贝会被修改的切片（依赖、能力），其余字段（Tools、Observed）是只读的，
// 共享即可。比整体 JSON 往返快一个数量级，而修复循环里要拷贝成千上万次。
func cloneForEdit(ms []*manifest.Manifest) []*manifest.Manifest {
	out := make([]*manifest.Manifest, len(ms))
	for i, m := range ms {
		c := *m
		c.Declared.Dependencies.Hard = append([]manifest.Dependency(nil), m.Declared.Dependencies.Hard...)
		c.Declared.Dependencies.Soft = append([]manifest.Dependency(nil), m.Declared.Dependencies.Soft...)
		c.Declared.Capabilities.Provides = append([]string(nil), m.Declared.Capabilities.Provides...)
		c.Declared.Capabilities.Requires = append([]string(nil), m.Declared.Capabilities.Requires...)
		out[i] = &c
	}
	return out
}

func findByID(ms []*manifest.Manifest, id string) *manifest.Manifest {
	for _, m := range ms {
		if nodeIDOf(m) == id {
			return m
		}
	}
	return nil
}

// nodeIDOf 返回清单的规范节点 ID，与 graph 层保持一致。
func nodeIDOf(m *manifest.Manifest) string {
	return manifest.NodeIDFor(m)
}

// nodeName 从 publisher/name@version 取出依赖声明里的短名。
func nodeName(id string) string {
	for i := len(id) - 1; i >= 0; i-- {
		if id[i] == '@' {
			id = id[:i]
			break
		}
	}
	for i := len(id) - 1; i >= 0; i-- {
		if id[i] == '/' {
			return id[i+1:]
		}
	}
	return id
}

func indexVersions(ms []*manifest.Manifest) map[string][]manifest.Version {
	out := make(map[string][]manifest.Version, len(ms))
	for _, m := range ms {
		v, err := manifest.ParseVersion(m.Declared.Version)
		if err != nil {
			continue
		}
		out[m.Declared.Name] = append(out[m.Declared.Name], v)
	}
	return out
}

func highestVersion(vs []manifest.Version) (manifest.Version, bool) {
	if len(vs) == 0 {
		return manifest.Version{}, false
	}
	best := vs[0]
	for _, v := range vs[1:] {
		if v.Compare(best) > 0 {
			best = v
		}
	}
	return best, true
}

func declaredNames(m *manifest.Manifest) map[string]bool {
	out := make(map[string]bool, len(m.Declared.Dependencies.Hard)+len(m.Declared.Dependencies.Soft))
	for _, d := range m.Declared.Dependencies.Hard {
		out[d.Name] = true
	}
	for _, d := range m.Declared.Dependencies.Soft {
		out[d.Name] = true
	}
	return out
}

// declaredCapabilities 返回运行时已授权的能力集合：只有 requires（CR-385）。
//
// provides 只表示本插件对外提供的能力，NewPolicy 不把它算作调用权限；若把它也当成已声明，
// 只写在 provides 里的能力被实际使用时，repair 就不会提出 addCapability 把能力补进 requires。
func declaredCapabilities(m *manifest.Manifest) map[string]bool {
	out := make(map[string]bool, len(m.Declared.Capabilities.Requires))
	for _, c := range m.Declared.Capabilities.Requires {
		out[c] = true
	}
	return out
}

func dedupOps(ops []Op) []Op {
	seen := make(map[string]bool, len(ops))
	out := make([]Op, 0, len(ops))
	for _, op := range ops {
		k := op.Key()
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, op)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out
}

// violationKeys 把违规压成可读的短字符串，用于 Plan.Unresolved。
func violationKeys(vs []manifest.Violation) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, v.RuleID+" "+v.Message)
	}
	sort.Strings(out)
	return out
}
