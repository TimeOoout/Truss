// 本文件（architecture_test.go）：architecture.json 配置错误（缺失/非法 JSON/非法 glob/阈值/关闭开关）与默认值测试。
//
// truss: v2.7.12-alpha

package processgate

import (
	"testing"
)

func TestArchitectureMissingReturnsREV002(t *testing.T) {
	r := newGateRepo(t)
	r.write("truss.project/project.json", defaultProjectJSON)
	r.write("ROADMAP.md", defaultRoadmap())
	r.write("src/app.go", "package src\n")
	r.commit("baseline without architecture config")

	for _, gate := range []string{gateReview, gateDecision} {
		rep, err := r.run(gate)
		requireRuleError(t, rep, err, ruleREV002, "architecture.json", "缺少", "修复：", "§4.1", "truss project check")
		if rep.Triggered {
			t.Fatalf("%s 配置错误时不应标记 triggered: %+v", gate, rep)
		}
	}
}

func TestArchitectureConfigErrors(t *testing.T) {
	cases := []struct {
		name string
		arch string
		gate string
		want []string
	}{
		{
			name: "invalid json",
			arch: "{not json\n",
			gate: gateReview,
			want: []string{"解析", "architecture.json", "修复："},
		},
		{
			name: "absolute sensitive glob",
			arch: archJSON(t, func(m map[string]any) {
				m["sensitivePaths"] = []any{"/abs/**"}
			}),
			gate: gateReview,
			want: []string{"sensitivePaths[0]", "非法 glob", "/abs/**"},
		},
		{
			name: "dotdot decision glob",
			arch: archJSON(t, func(m map[string]any) {
				m["decisionPaths"] = []any{"../escape/**"}
			}),
			gate: gateDecision,
			want: []string{"decisionPaths[0]", "非法 glob", ".."},
		},
		{
			name: "empty sensitive glob",
			arch: archJSON(t, func(m map[string]any) {
				m["sensitivePaths"] = []any{""}
			}),
			gate: gateReview,
			want: []string{"sensitivePaths[0]", "非法 glob"},
		},
		{
			name: "invalid exclude glob",
			arch: archJSON(t, func(m map[string]any) {
				reviewGuardMap(m)["excludePaths"] = []any{"/abs/exclude/**"}
			}),
			gate: gateReview,
			want: []string{"excludePaths[0]", "非法 glob"},
		},
		{
			name: "windows drive sensitive glob",
			arch: archJSON(t, func(m map[string]any) {
				m["sensitivePaths"] = []any{"C:/secret/**"}
			}),
			gate: gateReview,
			want: []string{"sensitivePaths[0]", "非法 glob", "盘符"},
		},
		{
			name: "NUL decision glob",
			arch: archJSON(t, func(m map[string]any) {
				m["decisionPaths"] = []any{"sdk/\x00/**"}
			}),
			gate: gateDecision,
			want: []string{"decisionPaths[0]", "非法 glob", "NUL"},
		},
		{
			name: "maxFiles not positive",
			arch: archJSON(t, func(m map[string]any) {
				reviewGuardMap(m)["maxFiles"] = 0
			}),
			gate: gateReview,
			want: []string{"maxFiles=0", "正整数"},
		},
		{
			name: "maxChangedLines negative",
			arch: archJSON(t, func(m map[string]any) {
				reviewGuardMap(m)["maxChangedLines"] = -5
			}),
			gate: gateReview,
			want: []string{"maxChangedLines=-5", "正整数"},
		},
		{
			name: "decision requireAccepted false",
			arch: archJSON(t, func(m map[string]any) {
				decisionGuardMap(m)["requireAccepted"] = false
			}),
			gate: gateDecision,
			want: []string{"requireAccepted", "固定为 true", "不能关闭"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newGateRepo(t)
			r.baseline(tc.arch)
			rep, err := r.run(tc.gate)
			wants := append([]string{"REV-002", "architecture.json", "修复："}, tc.want...)
			requireRuleError(t, rep, err, ruleREV002, wants...)
		})
	}
}

func TestArchitectureEnabledFlagDoesNotDisableGates(t *testing.T) {
	arch := archJSON(t, func(m map[string]any) {
		reviewGuardMap(m)["enabled"] = false
		decisionGuardMap(m)["enabled"] = false
	})
	r := newGateRepo(t)
	r.baseline(arch)
	r.write("internal/change.go", "package internal\n")
	r.write("sdk/api.go", "package sdk\n")

	rep, err := r.run(gateReview)
	requireRuleError(t, rep, err, ruleREV001, "internal/change.go", "REV-001")

	drep, derr := r.run(gateDecision)
	requireRuleError(t, drep, derr, ruleDEC001, "sdk/api.go", "DEC-001")
}
