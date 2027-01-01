// Package gate 是 TrussGate 的校验层：对一组插件执行结构规则与图规则，
// 产出结构化的违规清单。
//
// 本包只做**判定**，不做修复。修复（Truss Repair）是独立的一层（internal/contract/repair），
// 因为它需要代价模型和搜索算法，混在一起会让这里的每个测试都变慢。
//
// 判定分两类，都在本包里按同一套 Violation 结构输出：
//   - 批次级（M-016）：重复清单、null 元素——它们不属于任何单个插件；
//   - 图规则（G-001..G-006）：环、幻影、版本、隐藏依赖、过度声明、能力越权。
//
// 规则编号与 docs/manifest.md 第 4 节一一对应：
//
//	M-xxx  结构规则，看单个清单   → 委托 manifest.Validate 完成
//	G-xxx  图规则，看整体依赖图   → 本包实现
//
// 设计上最重要的一个决定：**输出是结构化的 Violation 切片，而不是一串错误字符串**。
// 因为下游有两类使用者：
//   - 人：需要知道哪条规则、哪个字段错了；
//   - LLM：需要拿到规则 ID 和路径，才能精确地改对应字段，而不是重写整份清单。
//
// 这也是「结构化反馈驱动收敛」这个辅助创新点的技术基础。
// 本文件（gate.go）：在图上执行 G-001~G-006 与批次规则 M-016，产出结构化诊断。
//
// truss: v2.7.10-alpha
package gate

import (
	"fmt"
	"sort"
	"strings"

	"github.com/TimeOoout/truss/internal/contract/graph"
	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// 图规则编号。定义成常量而不是散落的字符串字面量，是为了让测试和下游
// 都能引用同一个来源，改名字时不会漏改。
const (
	RuleCycle        = "G-001" // 依赖图存在环
	RulePhantom      = "G-002" // 依赖指向不存在的插件
	RuleVersionMiss  = "G-003" // 插件存在但版本范围不满足
	RuleUnderDeclare = "G-004" // 代码里用了、清单里没声明（隐藏依赖）
	RuleOverDeclare  = "G-005" // 清单里声明了、代码里没用（过度声明）
	RuleCapability   = "G-006" // 代码用到的能力没有在 requires 中声明

	// RuleBatch 是「批次级」问题：重复清单、nil 清单。
	//
	// 这类问题不属于任何一个插件自己，但又必须给出可操作的诊断——
	// 早期版本直接让 graph.Build 报错，调用方拿到 {"ok":false,"violations":[]}，
	// 等于什么都没说。
	RuleBatch = "M-016"
)

// Result 是一次校验的完整结果。
type Result struct {
	// Violations 是全部违规项，按规则编号、路径排序，保证输出稳定。
	Violations []manifest.Violation `json:"violations"`

	// Unverified 表示有插件缺少 observed 段，导致 G-004/G-005/G-006 无法执行。
	//
	// 不把这种情况当作违规：第三方 exec 插件没有构建步骤，天然没有观测数据。
	// 但必须如实标注「这几条我没法校验」，而不是假装通过。
	Unverified bool `json:"unverified"`
}

// Blocking 返回是否存在必须修复才能安装的问题（error 级）。
func (r Result) Blocking() bool {
	for _, v := range r.Violations {
		if v.Severity == manifest.SeverityError {
			return true
		}
	}
	return false
}

// Rules 返回命中的规则编号（去重、排序），便于快速断言与日志输出。
func (r Result) Rules() []string {
	seen := make(map[string]bool, len(r.Violations))
	var out []string
	for _, v := range r.Violations {
		if seen[v.RuleID] {
			continue
		}
		seen[v.RuleID] = true
		out = append(out, v.RuleID)
	}
	sort.Strings(out)
	return out
}

// Check 对一组插件执行完整校验（结构规则 + 图规则）。
//
// 集合的语义是「即将共存的全部插件」，通常等于「已安装 + 待安装」。
// 顺序无关：建图会自己建立索引。
func Check(ms []*manifest.Manifest) (Result, error) {
	var res Result

	// 第一步：批次级问题（null、重复），顺带过滤出可用的清单。
	//
	// 重复项不能进图：graph.Build 会因为节点重名直接报错，而那个错误
	// 对调用方没有任何可操作信息。这里提前转成带 path 的诊断。
	valid := make([]*manifest.Manifest, 0, len(ms))
	seen := make(map[string]int, len(ms))

	for i, m := range ms {
		if m == nil {
			res.Violations = append(res.Violations, manifest.Violation{
				RuleID:   RuleBatch,
				Severity: manifest.SeverityError,
				Path:     fmt.Sprintf("manifests[%d]", i),
				Message:  "清单为 null，无法校验",
			})
			continue
		}

		key := manifest.NodeIDFor(m)
		if first, dup := seen[key]; dup {
			res.Violations = append(res.Violations, manifest.Violation{
				RuleID:   RuleBatch,
				Severity: manifest.SeverityError,
				Path:     fmt.Sprintf("manifests[%d]", i),
				Message:  fmt.Sprintf("清单 %s 与 manifests[%d] 重复", key, first),
			})
			continue
		}
		seen[key] = i
		valid = append(valid, m)

		// 第二步：结构规则。先做这一步，是因为图规则依赖清单里的版本号、
		// 依赖范围等字段都是合法的——脏数据进去只会让后面的报错难以理解。
		res.Violations = append(res.Violations, m.Validate()...)
	}

	g, err := graph.Build(valid)
	if err != nil {
		// 建图失败说明清单本身有问题（如版本号非法），此时结构规则
		// 已经在上面报出来了，这里把底层错误返回给调用方用于日志。
		// 如果连结构规则都没报出东西，补一条批次级诊断——
		// 绝不能让调用方拿到「ok:false 但 violations 为空」这种无信息的结果。
		if len(res.Violations) == 0 {
			res.Violations = append(res.Violations, manifest.Violation{
				RuleID:   RuleBatch,
				Severity: manifest.SeverityError,
				Path:     "manifests",
				Message:  "依赖图构建失败: " + err.Error(),
			})
		}
		sortViolations(res.Violations)
		return res, fmt.Errorf("gate: 构建依赖图失败: %w", err)
	}

	// G-001 环
	for _, cyc := range g.Cycles() {
		res.Violations = append(res.Violations, manifest.Violation{
			RuleID:   RuleCycle,
			Severity: manifest.SeverityError,
			Path:     "declared.dependencies",
			Message:  "依赖成环: " + strings.Join(cyc, " → "),
		})
	}

	// G-002 / G-003 解析不了的依赖边
	//
	// 严重级别由「依赖强度 + 降级策略」决定（D1：Kind 权威）：
	//   - 硬依赖缺失 → error（缺了启动不了）
	//   - 软依赖 + degrade → warning（可以降级，但要让人看见）
	//   - 软依赖 + ignore → 不报（作者已明确表示缺失也不在意）
	for _, ph := range g.Phantoms() {
		sev, skip := dependencySeverity(ph)
		if skip {
			continue
		}

		rule, msg := RulePhantom, fmt.Sprintf("%s 依赖的插件 %q 不存在", ph.From, ph.Name)
		if ph.NameExists {
			rule = RuleVersionMiss
			msg = fmt.Sprintf("%s 依赖 %q 的版本 %q 无法满足（该插件存在，但已装版本都不匹配）",
				ph.From, ph.Name, ph.Range)
		}
		if sev == manifest.SeverityWarning {
			msg += "（软依赖，可降级）"
		}
		res.Violations = append(res.Violations, manifest.Violation{
			RuleID:   rule,
			Severity: sev,
			Path:     "declared.dependencies." + strings.ToLower(ph.Kind.String()),
			Message:  msg,
		})
	}

	// G-004 / G-005 / G-006：需要 observed 段才能判断
	for _, m := range valid {
		obs := m.Observed
		if obs == nil {
			res.Unverified = true
			continue
		}
		// 引用或能力证据缺失都意味着"没查全"，如实标注。
		if obs.PluginRefs == nil || obs.CapabilitiesUsed == nil {
			res.Unverified = true
		}
		if !obs.Trusted() {
			res.Unverified = true
		}
		res.Violations = append(res.Violations, checkObserved(m)...)
	}

	sortViolations(res.Violations)
	return res, nil
}

// CheckInstall 是安装期校验：允许缺硬依赖（G-002/G-003 的阻塞级诊断不参与安装拒绝），
// 依赖闭包改为激活（启动）时检查（v2 M21）。软依赖的 warning 仍保留。
func CheckInstall(ms []*manifest.Manifest) (Result, error) {
	res, err := Check(ms)
	if err != nil {
		return res, err
	}
	kept := res.Violations[:0]
	for _, v := range res.Violations {
		if v.Severity == manifest.SeverityError && (v.RuleID == RulePhantom || v.RuleID == RuleVersionMiss) {
			continue
		}
		kept = append(kept, v)
	}
	res.Violations = kept
	return res, nil
}

// dependencySeverity 按「依赖强度 + 降级策略」决定严重级别，返回是否跳过。
//
// D1 的结论是 Kind 权威：调度只按 Kind 分层、代价模型只按 Kind 定价。
// 如果让 onFailure 反过来决定「这条依赖是否必需」，就会出现
// 「Gate 报 warning、调度却在等它」的割裂。
func dependencySeverity(ph graph.Phantom) (manifest.Severity, bool) {
	if ph.Kind == graph.Hard {
		return manifest.SeverityError, false
	}
	if ph.OnFailure == "ignore" {
		return "", true // 作者明确表示缺失也不在意
	}
	return manifest.SeverityWarning, false
}

// checkObserved 比对「声明」与「观测」，找出欠声明、过度声明与越权能力。
func checkObserved(m *manifest.Manifest) []manifest.Violation {
	// 没有引用证据时，把「声明了的所有依赖」当成「被引用」：
	// 这样 G-004/G-005 都不会误报，但 G-006（能力）仍然照常检查。
	unscannedRefs := m.Observed.PluginRefs == nil

	var out []manifest.Violation
	d := &m.Declared
	self := d.Name

	// 声明侧的插件名集合（硬 + 软）。
	declared := make(map[string]bool, len(d.Dependencies.Hard)+len(d.Dependencies.Soft))
	for _, dep := range d.Dependencies.Hard {
		declared[dep.Name] = true
	}
	for _, dep := range d.Dependencies.Soft {
		declared[dep.Name] = true
	}

	// 观测侧的插件引用集合。
	var refs map[string]bool
	if unscannedRefs {
		// 没扫描过引用：把声明集合当作引用集合，G-004/G-005 自然全部通过。
		refs = declared
	} else {
		refs = make(map[string]bool, len(m.Observed.PluginRefs))
		for _, r := range m.Observed.PluginRefs {
			if r == self {
				// 自引用已经由 M-010 报过，这里不重复计。
				continue
			}
			refs[r] = true
		}
	}

	// G-004 欠声明：代码里调用了某个插件，清单却没声明这条依赖。
	// 这是 SDK 无法保证的部分，也是「隐藏依赖」的主要形态。
	var missing []string
	for name := range refs {
		if !declared[name] {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	for _, name := range missing {
		out = append(out, manifest.Violation{
			RuleID:   RuleUnderDeclare,
			Severity: manifest.SeverityError,
			Path:     "declared.dependencies",
			Message:  fmt.Sprintf("代码中引用了插件 %q，但清单未声明该依赖", name),
		})
	}

	// G-005 过度声明：清单声明了，静态观测却没发现引用。
	// 只给 warning 而不是 error：静态分析看不到运行期的动态调用
	// （比如通过字符串拼出来的插件名），误报的代价比漏报高。
	var extra []string
	for name := range declared {
		if !refs[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	for _, name := range extra {
		out = append(out, manifest.Violation{
			RuleID:   RuleOverDeclare,
			Severity: manifest.SeverityWarning,
			Path:     "declared.dependencies",
			Message:  fmt.Sprintf("清单声明了依赖 %q，但代码中未见引用（可能是动态调用，也可能是过度声明）", name),
		})
	}

	// G-006 能力越权：代码用了 requires 没声明的宿主能力（CR-385）。
	// 运行时只有 requires 授予调用权限（internal/platform/capability.NewPolicy 只看 Requires）；
	// provides 只是本插件对外提供的能力，供其他插件 requires，不能当作本插件的运行时授权。
	allowed := make(map[string]bool, len(d.Capabilities.Requires))
	for _, c := range d.Capabilities.Requires {
		allowed[c] = true
	}
	provides := make(map[string]bool, len(d.Capabilities.Provides))
	for _, c := range d.Capabilities.Provides {
		provides[c] = true
	}
	var undeclared []string
	for _, c := range m.Observed.CapabilitiesUsed {
		if !allowed[c] {
			undeclared = append(undeclared, c)
		}
	}
	sort.Strings(undeclared)
	for _, c := range undeclared {
		msg := fmt.Sprintf("代码使用了未在 requires 中声明的能力 %q", c)
		if provides[c] {
			msg += "（该能力只在 provides 中；provides 仅对外提供，不是运行时授权，请补进 requires）"
		}
		out = append(out, manifest.Violation{
			RuleID:   RuleCapability,
			Severity: manifest.SeverityError,
			Path:     "declared.capabilities",
			Message:  msg,
		})
	}

	return out
}

// sortViolations 让输出顺序稳定：先按规则编号，再按路径，最后按消息。
// 稳定的顺序让测试可以做精确断言，也让 CLI 输出可读。
func sortViolations(vs []manifest.Violation) {
	sort.SliceStable(vs, func(i, j int) bool {
		if vs[i].RuleID != vs[j].RuleID {
			return vs[i].RuleID < vs[j].RuleID
		}
		if vs[i].Path != vs[j].Path {
			return vs[i].Path < vs[j].Path
		}
		return vs[i].Message < vs[j].Message
	})
}
