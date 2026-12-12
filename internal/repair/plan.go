// Package repair 实现 Truss Repair：带预算的依赖图编辑修复。
//
// 本文件只定义「一次修复长什么样」——操作原语、代价模型、计划结构体。
// 搜索算法（贪心、局部搜索）在后续文件里，这样代价模型可以单独被实验调参，
// 也便于论文里把「代价假设」和「算法效果」分开讨论。
//
// 对应 docs/manifest.md 第 6 节。
//
// 本文件（plan.go）：定义操作原语、代价模型与修复计划结构。
//
// truss: v1.0.9-beta.4
package repair

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// OpKind 是修复原语的种类。
//
// 四种原语对应三种编辑动作加上一类能力补齐：
//
//	删边   —— 声明了但客观上不该有（幻影、过度声明、成环）
//	加边   —— 代码用了但没声明（欠声明 / 隐藏依赖）
//	改版本 —— 插件存在但版本范围不匹配
//	加能力 —— 用了未声明的宿主能力
type OpKind int

const (
	// OpDropHard 删除一条硬依赖边。
	//
	// 最贵的原因：硬依赖缺失会直接导致插件启动失败，删它等于改变插件的
	// 运行前提，必须谨慎——这正是 Gate 在「可修复」判定里最保守的地方。
	OpDropHard OpKind = iota

	// OpDropSoft 删除一条软依赖边。
	//
	// 软依赖缺失只导致功能降级，所以比删硬边便宜得多。
	OpDropSoft

	// OpChangeVersion 调整版本范围的声明值。
	//
	// 比删边便宜：插件之间的依赖关系保持不变，只是把版本约束放宽/收紧到
	// 一个确实可满足的范围。
	OpChangeVersion

	// OpAddEdge 补一条依赖声明。
	//
	// 便宜：只要目标插件存在，补声明几乎不改变任何运行前提，
	// 属于「把已有事实写进清单」。
	OpAddEdge

	// OpAddCapability 补一条能力声明。
	//
	// 与加边同价：同样是「把已有事实写进清单」。
	OpAddCapability
)

// String 返回便于日志与诊断输出的名字。
func (k OpKind) String() string {
	switch k {
	case OpDropHard:
		return "drop-hard"
	case OpDropSoft:
		return "drop-soft"
	case OpChangeVersion:
		return "change-version"
	case OpAddEdge:
		return "add-edge"
	case OpAddCapability:
		return "add-capability"
	default:
		return fmt.Sprintf("unknown(%d)", int(k))
	}
}

// MarshalJSON 让修复原语在 API 里以名字出现（"drop-hard"），
// 而不是枚举数字（0/1/2）。同一个响应，人读起来差别很大。
func (k OpKind) MarshalJSON() ([]byte, error) {
	return json.Marshal(k.String())
}

// UnmarshalJSON 是 MarshalJSON 的逆操作，用于测试与计划回放。
func (k *OpKind) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	for _, c := range []OpKind{OpDropHard, OpDropSoft, OpChangeVersion, OpAddEdge, OpAddCapability} {
		if c.String() == s {
			*k = c
			return nil
		}
	}
	return fmt.Errorf("未知的修复原语 %q", s)
}

// CostModel 是代价表。
//
// 做成结构体而不是常量，是因为实验里需要改变代价假设（例如验证「代价模型
// 变化会不会改变修复结果」）。默认值见 DefaultCost。
type CostModel struct {
	DropHard      int `json:"dropHard"`
	DropSoft      int `json:"dropSoft"`
	ChangeVersion int `json:"changeVersion"`
	AddEdge       int `json:"addEdge"`
	AddCapability int `json:"addCapability"`
}

// DefaultCost 是 v1 的默认代价表。
//
// 次序来自 docs/manifest.md 第 6 节：
//
//	删硬边 > 删软边 > 改版本 > 加边 = 加能力
//
// 数值本身不重要，重要的是**相对大小**——贪心策略只比较单位代价的收益。
// 加边与加能力取同价，因为二者都是「把已有事实写进清单」，没有本质差别。
var DefaultCost = CostModel{
	DropHard:      5,
	DropSoft:      3,
	ChangeVersion: 2,
	AddEdge:       1,
	AddCapability: 1,
}

// Cost 返回某种原语在给定代价表下的代价。
func (m CostModel) Cost(k OpKind) int {
	switch k {
	case OpDropHard:
		return m.DropHard
	case OpDropSoft:
		return m.DropSoft
	case OpChangeVersion:
		return m.ChangeVersion
	case OpAddEdge:
		return m.AddEdge
	case OpAddCapability:
		return m.AddCapability
	default:
		return 0
	}
}

// Op 是一次具体的修复操作。
//
// 字段设计上刻意保留「改之前 / 改之后」两个值：修复计划要能被人读懂、
// 也要能被程序无歧义地执行。只写 To 的话，执行方不知道该从哪里改起。
type Op struct {
	Kind OpKind `json:"kind"`

	// Plugin 是被修复的插件（节点 ID，如 "a@1.0.0"）。
	Plugin string `json:"plugin"`

	// Target 是这条操作涉及的另一个插件名：
	//   - 删边 / 加边：被依赖方
	//   - 改版本：被依赖方
	//   - 加能力：能力名为空，Target 填能力名
	Target string `json:"target,omitempty"`

	// From / To 记录声明值的变化：
	//   - 改版本：From = ">=2.0.0"，To = "1.0.0"
	//   - 其余原语只用其中一个（删边用 From，加边/加能力用 To）
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`

	// Cost 是这条操作在该代价表下的代价。
	Cost int `json:"cost"`

	// Fixes 记录这条操作能消除的违规。
	//
	// 存的是「规则 ID + 定位」的短标识，而不是完整 Violation：
	// 计划要能序列化进 API 响应、也要能喂给 LLM，冗余信息越少越好。
	Fixes []string `json:"fixes,omitempty"`
}

// Key 返回操作的唯一标识，用于去重（同一个操作可能被多条违规重复生成）。
func (o Op) Key() string {
	return fmt.Sprintf("%s|%s|%s|%s|%s", o.Kind, o.Plugin, o.Target, o.From, o.To)
}

// String 便于日志阅读。
func (o Op) String() string {
	var b strings.Builder
	b.WriteString(o.Kind.String())
	b.WriteString(" ")
	b.WriteString(o.Plugin)
	if o.Target != "" {
		b.WriteString(" → ")
		b.WriteString(o.Target)
	}
	if o.From != "" || o.To != "" {
		fmt.Fprintf(&b, " (%s → %s)", o.From, o.To)
	}
	fmt.Fprintf(&b, " cost=%d", o.Cost)
	return b.String()
}

// Plan 是一次完整的修复方案。
type Plan struct {
	Ops []Op `json:"ops"`

	// Budget 是本次修复允许的代价上限。**0 或负数表示不限预算**，
	// 这个语义只在 Feasible() 里解释一次。
	Budget int `json:"budget"`

	// Total 是全部操作的代价之和。
	Total int `json:"total"`

	// Unresolved 是修复结束后仍然存在的阻塞级违规。
	//
	// 它只回答「还剩什么没解决」，不回答「为什么没解决」。要区分原因，
	// 看 BudgetExhausted：为 true 表示是预算不够，否则是客观上修不掉
	// （例如 JSON Schema 非法、模式与运行时配置不匹配）。
	Unresolved []string `json:"unresolved,omitempty"`

	// BudgetExhausted 表示循环是因为「再做任何一条操作都会超预算」而停止的。
	//
	// 没有这个字段，调用方无法判断「加预算还有救」还是「加多少都没救」，
	// 而这恰好是 Gate 三元输出要区分的关键信息。
	BudgetExhausted bool `json:"budgetExhausted,omitempty"`
}

// Feasible 判断方案是否可用。
//
// Budget 的语义只在**这一处**解释：Budget <= 0 表示不限预算，此时只检查
// 是否还有未解决的违规。早期版本写成 `Total <= Budget`，导致「不传 budget」
// 的修复明明已经成功，却返回 feasible:false——同一个 0 在注释和实现里
// 被解释成了两种东西。
func (p Plan) Feasible() bool {
	if len(p.Unresolved) > 0 {
		return false
	}
	if p.Budget <= 0 {
		return true // 不限预算
	}
	return p.Total <= p.Budget
}

// Empty 表示没有任何操作（即原清单已经合规）。
func (p Plan) Empty() bool { return len(p.Ops) == 0 }

// NewPlan 用给定的代价表补齐每条操作的 Cost，并计算总代价。
//
// 统一在这里算总价而不是让调用方自己加，是为了避免「某处忘了更新 Total」
// 这类错误——代价模型一变，只有这一个地方需要改。
func NewPlan(ops []Op, budget int, model CostModel) Plan {
	out := make([]Op, 0, len(ops))
	total := 0
	for _, op := range ops {
		op.Cost = model.Cost(op.Kind)
		total += op.Cost
		out = append(out, op)
	}
	return Plan{Ops: out, Total: total, Budget: budget}
}

// SortOps 按「代价从低到高、再按插件名」排序，保证输出稳定。
//
// 稳定的顺序对测试断言和人工审查都重要：同样的输入必须得到同样的计划。
func SortOps(ops []Op) {
	sort.SliceStable(ops, func(i, j int) bool {
		if ops[i].Cost != ops[j].Cost {
			return ops[i].Cost < ops[j].Cost
		}
		if ops[i].Plugin != ops[j].Plugin {
			return ops[i].Plugin < ops[j].Plugin
		}
		return ops[i].Target < ops[j].Target
	})
}

// Dedup 去掉重复操作，保留首次出现的顺序。
//
// 为什么需要：一条违规可能被多个修复路径命中（例如「a 依赖 ghost」既能删边
// 也能补装），贪心在不同轮次里可能重复生成同一条操作。
func Dedup(ops []Op) []Op {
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
	return out
}
