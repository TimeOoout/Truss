package repair

import (
	"slices"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/gate"
	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// mk 构造一份结构合法的清单，测试只关心依赖与观测段。
func mk(name, version string, hard []manifest.Dependency) *manifest.Manifest {
	return &manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name:    name,
			Version: version,
			Mode:    manifest.ModeWasm, SDK: true,
			Dependencies: manifest.Dependencies{
				Hard: hard,
			},
			Tools: []manifest.Tool{{
				Name:         "Ping",
				InputSchema:  []byte(`{"type":"object"}`),
				OutputSchema: []byte(`{"type":"object"}`),
			}},
			Runtime: manifest.Runtime{Entry: "plugin.wasm"},
		},
	}
}

func dep(name, rng string) manifest.Dependency {
	return manifest.Dependency{Name: name, VersionRange: rng, OnFailure: "abort"}
}

// blocking 统计结果里的阻塞级违规数量。
func blocking(vs []manifest.Violation) int {
	n := 0
	for _, v := range vs {
		if v.Severity == manifest.SeverityError {
			n++
		}
	}
	return n
}

// TestRepairPhantom 验证幻影依赖被删边修复。
func TestRepairPhantom(t *testing.T) {
	ms := []*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")}),
	}

	res, err := Repair(ms, Config{Budget: 10})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if blocking(res.After) != 0 {
		t.Fatalf("修复后仍有阻塞违规: %v", res.After)
	}
	if len(res.Plan.Ops) != 1 || res.Plan.Ops[0].Kind != OpDropHard {
		t.Fatalf("应恰好产生一条删硬边操作，实际: %v", res.Plan.Ops)
	}
	if res.Plan.Total != DefaultCost.DropHard {
		t.Fatalf("总代价 = %d, 期望 %d", res.Plan.Total, DefaultCost.DropHard)
	}
	if !res.Plan.Feasible() {
		t.Fatal("预算充足时应可行")
	}
}

// TestRepairVersion 验证版本不匹配被「改版本」修复，且用的是更便宜的代价。
func TestRepairVersion(t *testing.T) {
	ms := []*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("b", ">=2.0.0")}),
		mk("b", "1.0.0", nil),
	}

	res, err := Repair(ms, Config{Budget: 10})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if blocking(res.After) != 0 {
		t.Fatalf("修复后仍有阻塞违规: %v", res.After)
	}
	if len(res.Plan.Ops) != 1 || res.Plan.Ops[0].Kind != OpChangeVersion {
		t.Fatalf("应优先选「改版本」（代价 2）而不是删边（代价 5），实际: %v", res.Plan.Ops)
	}
	if res.Plan.Ops[0].To != "1.0.0" {
		t.Fatalf("版本应改为 1.0.0，实际 %q", res.Plan.Ops[0].To)
	}
}

// TestRepairCycle 验证成环时删掉一条边即可破环。
func TestRepairCycle(t *testing.T) {
	ms := []*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("b", "1.0.0")}),
		mk("b", "1.0.0", []manifest.Dependency{dep("a", "1.0.0")}),
	}

	res, err := Repair(ms, Config{Budget: 10})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if blocking(res.After) != 0 {
		t.Fatalf("修复后仍有阻塞违规: %v", res.After)
	}
	if len(res.Plan.Ops) != 1 || res.Plan.Ops[0].Kind != OpDropHard {
		t.Fatalf("应恰好删一条边破环，实际: %v", res.Plan.Ops)
	}
}

// TestRepairUnderDeclared 验证隐藏依赖被「加边」修复。
func TestRepairUnderDeclared(t *testing.T) {
	a := mk("a", "1.0.0", nil)
	a.Observed = &manifest.Observed{PluginRefs: []string{"b"}}
	b := mk("b", "1.0.0", nil)
	b.Observed = &manifest.Observed{}

	res, err := Repair([]*manifest.Manifest{a, b}, Config{Budget: 10})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if blocking(res.After) != 0 {
		t.Fatalf("修复后仍有阻塞违规: %v", res.After)
	}
	if len(res.Plan.Ops) != 1 || res.Plan.Ops[0].Kind != OpAddEdge {
		t.Fatalf("应产生一条加边操作，实际: %v", res.Plan.Ops)
	}
	if res.Plan.Ops[0].Target != "b" || res.Plan.Ops[0].To != "1.0.0" {
		t.Fatalf("加边目标不对: %+v", res.Plan.Ops[0])
	}
}

// TestRepairCapability 验证未声明能力被补齐。
func TestRepairCapability(t *testing.T) {
	a := mk("a", "1.0.0", nil)
	a.Observed = &manifest.Observed{CapabilitiesUsed: []string{"fs.read"}}

	res, err := Repair([]*manifest.Manifest{a}, Config{Budget: 10})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if blocking(res.After) != 0 {
		t.Fatalf("修复后仍有阻塞违规: %v", res.After)
	}
	if len(res.Plan.Ops) != 1 || res.Plan.Ops[0].Kind != OpAddCapability {
		t.Fatalf("应产生一条加能力操作，实际: %v", res.Plan.Ops)
	}
}

// TestRepairCapabilityProvidesOnly 验证 provides 不算运行时授权（CR-385）：
// 只写在 provides 里的能力被实际使用时，修复必须提出 addCapability 并补进 requires。
func TestRepairCapabilityProvidesOnly(t *testing.T) {
	a := mk("a", "1.0.0", nil)
	a.Declared.Capabilities = manifest.Capabilities{Provides: []string{"fs.write"}}
	a.Observed = &manifest.Observed{
		Source:           manifest.ObservedBuild,
		PluginRefs:       []string{},
		CapabilitiesUsed: []string{"fs.write"},
	}

	res, err := Repair([]*manifest.Manifest{a}, Config{Budget: 10})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if blocking(res.After) != 0 {
		t.Fatalf("修复后仍有阻塞违规: %v", res.After)
	}
	if len(res.Plan.Ops) != 1 || res.Plan.Ops[0].Kind != OpAddCapability {
		t.Fatalf("应产生一条加能力操作，实际: %v", res.Plan.Ops)
	}
	if res.Plan.Ops[0].Target != "fs.write" {
		t.Fatalf("加能力目标=%q, want fs.write", res.Plan.Ops[0].Target)
	}
	fixed := res.Manifests[0]
	if !slices.Contains(fixed.Declared.Capabilities.Requires, "fs.write") {
		t.Fatalf("修复后 requires 应包含 fs.write: %+v", fixed.Declared.Capabilities)
	}
	if !slices.Contains(fixed.Declared.Capabilities.Provides, "fs.write") {
		t.Fatalf("修复不应移除 provides: %+v", fixed.Declared.Capabilities)
	}
	chk, err := gate.Check(res.Manifests)
	if err != nil {
		t.Fatalf("修复后 Gate 校验失败: %v", err)
	}
	if chk.Blocking() {
		t.Fatalf("修复后不应再有阻塞问题: %v", chk.Violations)
	}
}

// TestRepairOverBudget 验证预算不足时不执行操作，且如实报告遗留问题。
func TestRepairOverBudget(t *testing.T) {
	ms := []*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")}),
	}

	res, err := Repair(ms, Config{Budget: 3}) // 删硬边要 5，不够
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if len(res.Plan.Ops) != 0 {
		t.Fatalf("超预算时不应执行任何操作，实际: %v", res.Plan.Ops)
	}
	if res.Plan.Feasible() {
		t.Fatal("超预算方案不应判为可行")
	}
	if len(res.Plan.Unresolved) == 0 {
		t.Fatal("应如实报告未解决的违规")
	}
	// 关键区分：这次没修完是「钱不够」，不是「修不掉」。
	if !res.Plan.BudgetExhausted {
		t.Fatal("因超预算停止时应标记 BudgetExhausted")
	}
	if blocking(res.After) == 0 {
		t.Fatal("没有执行操作，修复后应仍有违规")
	}
}

// TestRepairUnfixable 验证「客观修不掉」的情况不标记 BudgetExhausted。
//
// 用一份结构非法（名字含空格，违反 M-002）的清单：候选操作里没有任何一条
// 能修它，于是循环因「无进展」退出，而不是因为钱不够。
func TestRepairUnfixable(t *testing.T) {
	a := mk("bad name", "1.0.0", nil)

	res, err := Repair([]*manifest.Manifest{a}, Config{Budget: 100})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if res.Plan.BudgetExhausted {
		t.Fatal("修不掉不等于超预算，不应标记 BudgetExhausted")
	}
	if len(res.Plan.Unresolved) == 0 {
		t.Fatal("应报告未解决的违规")
	}
	if res.Plan.Feasible() {
		t.Fatal("存在未解决违规时不应判为可行")
	}
}

// TestRepairDoesNotMutateInput 验证修复不会改动调用方的清单。
//
// 论文实验需要保留「修复前」的样本做对照，原地修改会把它弄丢。
func TestRepairDoesNotMutateInput(t *testing.T) {
	a := mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")})
	before := len(a.Declared.Dependencies.Hard)

	if _, err := Repair([]*manifest.Manifest{a}, Config{Budget: 10}); err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}

	if len(a.Declared.Dependencies.Hard) != before {
		t.Fatalf("输入被修改了：依赖从 %d 变成 %d", before, len(a.Declared.Dependencies.Hard))
	}
}

// TestRepairDeterministic 验证同样输入产出同样计划（可复现性）。
func TestRepairDeterministic(t *testing.T) {
	build := func() []*manifest.Manifest {
		return []*manifest.Manifest{
			mk("a", "1.0.0", []manifest.Dependency{dep("ghost1", "1.0.0"), dep("ghost2", "1.0.0")}),
			mk("b", "1.0.0", []manifest.Dependency{dep("ghost3", "1.0.0")}),
		}
	}

	r1, err := Repair(build(), Config{Budget: 100})
	if err != nil {
		t.Fatalf("第一次 Repair 失败: %v", err)
	}
	r2, err := Repair(build(), Config{Budget: 100})
	if err != nil {
		t.Fatalf("第二次 Repair 失败: %v", err)
	}

	if len(r1.Plan.Ops) != len(r2.Plan.Ops) {
		t.Fatalf("两次操作数不同: %d vs %d", len(r1.Plan.Ops), len(r2.Plan.Ops))
	}
	for i := range r1.Plan.Ops {
		if r1.Plan.Ops[i].Key() != r2.Plan.Ops[i].Key() {
			t.Fatalf("第 %d 条操作不同: %s vs %s", i, r1.Plan.Ops[i].Key(), r2.Plan.Ops[i].Key())
		}
	}
}

// TestRepairCleanIsNoop 验证本来就合规的集合不产生任何操作。
func TestRepairCleanIsNoop(t *testing.T) {
	ms := []*manifest.Manifest{
		mk("a", "1.0.0", nil),
		mk("b", "1.0.0", nil),
	}
	res, err := Repair(ms, Config{Budget: 10})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	if !res.Plan.Empty() {
		t.Fatalf("合规集合不应有操作，实际: %v", res.Plan.Ops)
	}
	if !res.Plan.Feasible() {
		t.Fatal("空计划应可行")
	}
}

// TestRepairMatchesGate 验证「修复后通过 Gate 校验」这一不变量。
func TestRepairMatchesGate(t *testing.T) {
	ms := []*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("b", ">=2.0.0"), dep("ghost", "1.0.0")}),
		mk("b", "1.0.0", nil),
	}

	res, err := Repair(ms, Config{Budget: 100})
	if err != nil {
		t.Fatalf("Repair 失败: %v", err)
	}
	chk, err := gate.Check(res.Manifests)
	if err != nil {
		t.Fatalf("修复后 Gate 校验失败: %v", err)
	}
	if chk.Blocking() {
		t.Fatalf("修复后不应再有阻塞问题: %v", chk.Violations)
	}
}
