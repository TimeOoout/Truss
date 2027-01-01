package gate

import (
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// mk 构造一个结构合法的清单，测试只关注依赖与观测段。
// 用 wasm + sdk 入口是为了让 M-005 通过，避免结构规则干扰图规则的断言。
func mk(name string, hard, soft []manifest.Dependency) *manifest.Manifest {
	return &manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name:    name,
			Version: "1.0.0",
			Mode:    manifest.ModeWasm, SDK: true,
			Dependencies: manifest.Dependencies{
				Hard: hard,
				Soft: soft,
			},
			Tools: []manifest.Tool{{
				Name:         "Ping",
				InputSchema:  []byte(`{"type":"object"}`),
				OutputSchema: []byte(`{"type":"object"}`),
			}},
			Runtime: manifest.Runtime{
				Entry:  "plugin.wasm",
				Health: manifest.Health{Type: "call", Tool: "Ping"},
			},
		},
	}
}

func dep(name, rng string) manifest.Dependency {
	return manifest.Dependency{Name: name, VersionRange: rng, OnFailure: "abort"}
}

// hasRule 判断结果里是否出现了某条规则。
func hasRule(r Result, id string) bool {
	for _, v := range r.Violations {
		if v.RuleID == id {
			return true
		}
	}
	return false
}

// TestCheckClean 验证一个健康的插件集合没有任何违规。
func TestCheckClean(t *testing.T) {
	a := mk("a", []manifest.Dependency{dep("b", "1.0.0")}, nil)
	b := mk("b", nil, nil)
	a.Observed = &manifest.Observed{Source: manifest.ObservedBuild, PluginRefs: []string{"b"}, CapabilitiesUsed: []string{}}
	b.Observed = &manifest.Observed{Source: manifest.ObservedBuild, PluginRefs: []string{}, CapabilitiesUsed: []string{}}

	res, err := Check([]*manifest.Manifest{a, b})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if len(res.Violations) != 0 {
		t.Fatalf("干净集合不应有违规，实际: %v", res.Violations)
	}
	if res.Unverified {
		t.Fatal("两个插件都有 observed，不应标 unverified")
	}
	if res.Blocking() {
		t.Fatal("不应有阻塞项")
	}
}

// TestCheckCycle 验证 G-001。
func TestCheckCycle(t *testing.T) {
	a := mk("a", []manifest.Dependency{dep("b", "1.0.0")}, nil)
	b := mk("b", []manifest.Dependency{dep("a", "1.0.0")}, nil)

	res, err := Check([]*manifest.Manifest{a, b})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !hasRule(res, RuleCycle) {
		t.Fatalf("应报 G-001 环，实际命中: %v", res.Rules())
	}
	if !res.Blocking() {
		t.Fatal("成环应阻塞安装")
	}
}

// TestCheckPhantom 验证 G-002：依赖一个不存在的插件。
func TestCheckPhantom(t *testing.T) {
	a := mk("a", []manifest.Dependency{dep("ghost", "1.0.0")}, nil)

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !hasRule(res, RulePhantom) {
		t.Fatalf("应报 G-002 幻影节点，实际命中: %v", res.Rules())
	}
	if hasRule(res, RuleVersionMiss) {
		t.Fatal("插件完全不存在时不应报 G-003")
	}
}

// TestCheckVersionMiss 验证 G-003：插件在，但版本不满足。
func TestCheckVersionMiss(t *testing.T) {
	a := mk("a", []manifest.Dependency{dep("b", ">=2.0.0")}, nil)
	b := mk("b", nil, nil) // b 是 1.0.0，不满足 >=2.0.0

	res, err := Check([]*manifest.Manifest{a, b})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !hasRule(res, RuleVersionMiss) {
		t.Fatalf("应报 G-003 版本不匹配，实际命中: %v", res.Rules())
	}
	if hasRule(res, RulePhantom) {
		t.Fatal("插件存在时不应报 G-002")
	}
}

// TestCheckUnderDeclared 验证 G-004：代码引用了未声明的插件（隐藏依赖）。
func TestCheckUnderDeclared(t *testing.T) {
	a := mk("a", nil, nil)
	a.Observed = &manifest.Observed{PluginRefs: []string{"secret"}}

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !hasRule(res, RuleUnderDeclare) {
		t.Fatalf("应报 G-004 欠声明，实际命中: %v", res.Rules())
	}
}

// TestCheckOverDeclared 验证 G-005：声明了但代码没引用，只给 warning。
func TestCheckOverDeclared(t *testing.T) {
	a := mk("a", []manifest.Dependency{dep("b", "1.0.0")}, nil)
	b := mk("b", nil, nil)
	a.Observed = &manifest.Observed{PluginRefs: []string{}} // 代码里没引用 b
	b.Observed = &manifest.Observed{}

	res, err := Check([]*manifest.Manifest{a, b})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !hasRule(res, RuleOverDeclare) {
		t.Fatalf("应报 G-005 过度声明，实际命中: %v", res.Rules())
	}
	if res.Blocking() {
		t.Fatal("过度声明是 warning，不应阻塞安装")
	}
}

// TestCheckCapability 验证 G-006：使用了未声明的能力。
func TestCheckCapability(t *testing.T) {
	a := mk("a", nil, nil)
	a.Observed = &manifest.Observed{CapabilitiesUsed: []string{"fs.write"}}

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !hasRule(res, RuleCapability) {
		t.Fatalf("应报 G-006 能力越权，实际命中: %v", res.Rules())
	}
}

// TestCheckCapabilityProvidesIsNotRuntimeAuth 验证 G-006 只认 requires（CR-385）：
// 能力只写在 provides、但 observed 实际使用了它，仍要报越权——运行时 NewPolicy 只看 requires。
func TestCheckCapabilityProvidesIsNotRuntimeAuth(t *testing.T) {
	a := mk("a", nil, nil)
	a.Declared.Capabilities = manifest.Capabilities{Provides: []string{"fs.write"}}
	a.Observed = &manifest.Observed{
		Source:           manifest.ObservedBuild,
		PluginRefs:       []string{},
		CapabilitiesUsed: []string{"fs.write"},
	}

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !hasRule(res, RuleCapability) {
		t.Fatalf("provides 不是运行时授权，应报 G-006，实际命中: %v", res.Rules())
	}
	if !res.Blocking() {
		t.Fatalf("G-006 应为阻塞级 error: %v", res.Violations)
	}
}

// TestCheckCapabilityRequiresDeclaredPasses 验证能力写进 requires 后 G-006 通过。
func TestCheckCapabilityRequiresDeclaredPasses(t *testing.T) {
	a := mk("a", nil, nil)
	a.Declared.Capabilities = manifest.Capabilities{Requires: []string{"fs.read"}}
	a.Observed = &manifest.Observed{
		Source:           manifest.ObservedBuild,
		PluginRefs:       []string{},
		CapabilitiesUsed: []string{"fs.read"},
	}

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if hasRule(res, RuleCapability) {
		t.Fatalf("requires 已声明，不应报 G-006，实际: %v", res.Violations)
	}
	if res.Blocking() {
		t.Fatalf("不应有阻塞项: %v", res.Violations)
	}
}

// TestCheckUnverified 验证缺少 observed 时标记 unverified，而不是报违规。
func TestCheckUnverified(t *testing.T) {
	a := mk("a", nil, nil)
	// 不设置 Observed：模拟 第三方 exec 插件没有构建步骤的情况。

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !res.Unverified {
		t.Fatal("缺少 observed 时应标记 unverified")
	}
	if len(res.Violations) != 0 {
		t.Fatalf("不应凭空报违规，实际: %v", res.Violations)
	}
}

// TestCheckIncludesStructural 验证结构规则也会被一并报出。
func TestCheckIncludesStructural(t *testing.T) {
	a := mk("a", nil, nil)
	a.Declared.Name = "Bad Name" // 违反 M-002

	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	if !hasRule(res, "M-002") {
		t.Fatalf("应顺带报出 M-002，实际命中: %v", res.Rules())
	}
}

// TestRulesStable 验证 Rules() 输出有序且去重。
func TestRulesStable(t *testing.T) {
	a := mk("a", []manifest.Dependency{dep("ghost", "1.0.0")}, nil)
	res, err := Check([]*manifest.Manifest{a})
	if err != nil {
		t.Fatalf("Check 失败: %v", err)
	}
	got := strings.Join(res.Rules(), ",")
	if got != RulePhantom {
		t.Fatalf("规则列表 = %q, 期望只有 %q", got, RulePhantom)
	}
}
