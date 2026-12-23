package graph

import (
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// mk 构造一个最小可用的清单，测试里只关心名字、版本和依赖。
func mk(name, version string, hard, soft []manifest.Dependency) *manifest.Manifest {
	return &manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name:    name,
			Version: version,
			Mode:    manifest.ModeWasm, SDK: true,
			Dependencies: manifest.Dependencies{
				Hard: hard,
				Soft: soft,
			},
			Runtime: manifest.Runtime{Entry: "plugin.wasm"},
		},
	}
}

func dep(name, rng string) manifest.Dependency {
	return manifest.Dependency{Name: name, VersionRange: rng, OnFailure: "abort"}
}

// layersToString 把分层结果压成 "a,b|c" 便于断言。
func layersToString(ls [][]string) string {
	parts := make([]string, 0, len(ls))
	for _, l := range ls {
		parts = append(parts, strings.Join(l, ","))
	}
	return strings.Join(parts, "|")
}

// TestLayersLinear 验证最简单的链式依赖：C 最先，A 最后。
func TestLayersLinear(t *testing.T) {
	g, err := Build([]*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("b", "1.0.0")}, nil),
		mk("b", "1.0.0", []manifest.Dependency{dep("c", "1.0.0")}, nil),
		mk("c", "1.0.0", nil, nil),
	})
	if err != nil {
		t.Fatalf("Build 失败: %v", err)
	}

	layers, err := g.Layers()
	if err != nil {
		t.Fatalf("Layers 失败: %v", err)
	}
	if got, want := layersToString(layers), "c@1.0.0|b@1.0.0|a@1.0.0"; got != want {
		t.Fatalf("分层结果 = %q, 期望 %q", got, want)
	}
}

// TestLayersDiamond 验证菱形依赖：中间两个插件应在同一层，可以并发启动。
func TestLayersDiamond(t *testing.T) {
	g, err := Build([]*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("b", "1.0.0"), dep("c", "1.0.0")}, nil),
		mk("b", "1.0.0", []manifest.Dependency{dep("d", "1.0.0")}, nil),
		mk("c", "1.0.0", []manifest.Dependency{dep("d", "1.0.0")}, nil),
		mk("d", "1.0.0", nil, nil),
	})
	if err != nil {
		t.Fatalf("Build 失败: %v", err)
	}

	layers, err := g.Layers()
	if err != nil {
		t.Fatalf("Layers 失败: %v", err)
	}
	if got, want := layersToString(layers), "d@1.0.0|b@1.0.0,c@1.0.0|a@1.0.0"; got != want {
		t.Fatalf("分层结果 = %q, 期望 %q", got, want)
	}
}

// TestCycleDetected 验证三元环：Layers 报错，Cycles 找出该分量。
func TestCycleDetected(t *testing.T) {
	g, err := Build([]*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("b", "1.0.0")}, nil),
		mk("b", "1.0.0", []manifest.Dependency{dep("c", "1.0.0")}, nil),
		mk("c", "1.0.0", []manifest.Dependency{dep("a", "1.0.0")}, nil),
	})
	if err != nil {
		t.Fatalf("Build 失败: %v", err)
	}

	layers, err := g.Layers()
	if err == nil {
		t.Fatalf("存在环时 Layers 应报错，实际成功: %v", layers)
	}
	if len(layers) != 0 {
		t.Fatalf("全环图不应分出色层，实际 %v", layers)
	}

	cycles := g.Cycles()
	if len(cycles) != 1 {
		t.Fatalf("应检出 1 个环，实际 %d 个: %v", len(cycles), cycles)
	}
	if len(cycles[0]) != 3 {
		t.Fatalf("环应包含 3 个节点，实际 %v", cycles[0])
	}
}

// TestSelfLoop 验证自依赖被识别为环。
func TestSelfLoop(t *testing.T) {
	g, err := Build([]*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("a", "1.0.0")}, nil),
	})
	if err != nil {
		t.Fatalf("Build 失败: %v", err)
	}

	if _, err := g.Layers(); err == nil {
		t.Fatal("自环时 Layers 应报错")
	}
	cycles := g.Cycles()
	if len(cycles) != 1 || len(cycles[0]) != 1 {
		t.Fatalf("应检出 1 个自环，实际 %v", cycles)
	}
}

// TestPhantom 验证引用不存在的插件时记为幻影，而不是静默丢弃。
func TestPhantom(t *testing.T) {
	g, err := Build([]*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("ghost", "1.0.0")}, nil),
	})
	if err != nil {
		t.Fatalf("Build 失败: %v", err)
	}

	ph := g.Phantoms()
	if len(ph) != 1 {
		t.Fatalf("应检出 1 条幻影边，实际 %d: %v", len(ph), ph)
	}
	if ph[0].Name != "ghost" || ph[0].Kind != Hard {
		t.Fatalf("幻影边内容不对: %+v", ph[0])
	}

	// 幻影不影响分层：a 没有可解析的硬依赖，应在第 0 层。
	layers, err := g.Layers()
	if err != nil {
		t.Fatalf("Layers 失败: %v", err)
	}
	if got, want := layersToString(layers), "a@1.0.0"; got != want {
		t.Fatalf("分层结果 = %q, 期望 %q", got, want)
	}
}

// TestVersionResolution 验证：同名多版本时挑「满足范围的最高版本」。
//
// 注意这里的语义：">=1.2.0" 是**字面下界**，2.0.0 同样满足，所以最终解析到
// 2.0.0 而不是 1.3.0。这是有意的设计（v1 不实现 semver 的兼容升级语义），
// 需要「只在小版本内升级」时应当写精确版本。此处断言的就是这个行为，
// 避免以后有人误以为 >= 隐含了「同一大版本」的约束。
func TestVersionResolution(t *testing.T) {
	g, err := Build([]*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("b", ">=1.2.0")}, nil),
		mk("b", "1.1.0", nil, nil),
		mk("b", "1.3.0", nil, nil),
		mk("b", "2.0.0", nil, nil),
	})
	if err != nil {
		t.Fatalf("Build 失败: %v", err)
	}

	deps := g.Dependencies("a@1.0.0", Hard)
	if len(deps) != 1 || deps[0] != "b@2.0.0" {
		t.Fatalf("应解析到满足 >=1.2.0 的最高版本 b@2.0.0，实际 %v", deps)
	}
}

// TestVersionResolutionExact 验证精确版本只匹配那一个版本。
func TestVersionResolutionExact(t *testing.T) {
	g, err := Build([]*manifest.Manifest{
		mk("a", "1.0.0", []manifest.Dependency{dep("b", "1.3.0")}, nil),
		mk("b", "1.1.0", nil, nil),
		mk("b", "1.3.0", nil, nil),
		mk("b", "2.0.0", nil, nil),
	})
	if err != nil {
		t.Fatalf("Build 失败: %v", err)
	}

	deps := g.Dependencies("a@1.0.0", Hard)
	if len(deps) != 1 || deps[0] != "b@1.3.0" {
		t.Fatalf("精确版本应只匹配 b@1.3.0，实际 %v", deps)
	}
}

// TestSoftDependencyDoesNotBlock 验证软依赖不参与拓扑分层。
func TestSoftDependencyDoesNotBlock(t *testing.T) {
	g, err := Build([]*manifest.Manifest{
		mk("a", "1.0.0", nil, []manifest.Dependency{dep("b", "1.0.0")}),
		mk("b", "1.0.0", nil, nil),
	})
	if err != nil {
		t.Fatalf("Build 失败: %v", err)
	}

	layers, err := g.Layers()
	if err != nil {
		t.Fatalf("Layers 失败: %v", err)
	}
	// 软依赖不作为顺序约束，a 和 b 应同在第 0 层。
	if got, want := layersToString(layers), "a@1.0.0,b@1.0.0"; got != want {
		t.Fatalf("分层结果 = %q, 期望 %q", got, want)
	}
}

// TestBuildRejectsBadVersion 验证非法版本号在构造阶段就报错。
func TestBuildRejectsBadVersion(t *testing.T) {
	if _, err := Build([]*manifest.Manifest{mk("a", "1.0", nil, nil)}); err == nil {
		t.Fatal("版本号非法时 Build 应报错")
	}
}

// TestBuildRejectsDuplicate 验证同名同版本重复出现时报错。
func TestBuildRejectsDuplicate(t *testing.T) {
	_, err := Build([]*manifest.Manifest{
		mk("a", "1.0.0", nil, nil),
		mk("a", "1.0.0", nil, nil),
	})
	if err == nil {
		t.Fatal("重复节点时 Build 应报错")
	}
}
