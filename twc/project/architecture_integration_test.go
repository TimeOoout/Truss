// 本文件（architecture_integration_test.go）：CheckProjectDir 与共享 CheckArchitecture 的集成测试。
//
// 覆盖 framework 合法项目、ARCH-000/001/002、MODE-002（缺失/模式/必需路径/guards/阈值）、
// MODE-003（default workflow 缺门禁 builtin）、非 framework 下 architecture.json 可选，
// 以及 spec/dags 重新加载路径。夹具全部使用临时目录。
//
// truss: v2.7.12-alpha

package project

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// frameworkDefaultWorkflowJSON 是含三个门禁 builtin 的 framework default workflow 骨架。
const frameworkDefaultWorkflowJSON = `{
  "schemaVersion": "twc/v1",
  "nodes": [
    {"id": "check", "builtin": "project-check"},
    {"id": "arch", "builtin": "arch-check", "after": ["check"]},
    {"id": "decision", "builtin": "decision-gate", "after": ["arch"]},
    {"id": "review", "builtin": "review-gate", "after": ["decision"]}
  ]
}`

// newArchFixture 创建临时项目（workspace 根），返回 workspace 根路径。
// mode 为空表示旧项目（不写 developmentMode）；archJSON 为空表示不写 architecture.json；
// workflows 为 nil 时写默认的 frameworkDefaultWorkflowJSON；非 nil 时按 id -> 原文写入。
func newArchFixture(t *testing.T, mode, archJSON string, workflows map[string]string) string {
	t.Helper()
	root := t.TempDir()
	spec := `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]`
	if mode != "" {
		spec += fmt.Sprintf(`,"developmentMode":%q`, mode)
	}
	spec += "}"
	writeFile(t, filepath.Join(root, DirName, "project.json"), spec)
	if archJSON != "" {
		writeFile(t, filepath.Join(root, DirName, ArchitectureFileName), archJSON)
	}
	if workflows == nil {
		workflows = map[string]string{"default": frameworkDefaultWorkflowJSON}
	}
	for id, raw := range workflows {
		writeFile(t, filepath.Join(root, DirName, "workflows", id+".json"), raw)
	}
	return root
}

// checkArchFixture 对 newArchFixture 创建的项目执行 CheckProjectDir。
func checkArchFixture(t *testing.T, root string) Report {
	t.Helper()
	return CheckProjectDir(filepath.Join(root, DirName))
}

// workflowWithBuiltins 生成只含指定 builtin 节点的 workflow（节点 id 与 builtin 同名）。
func workflowWithBuiltins(builtins ...string) string {
	nodes := make([]string, 0, len(builtins))
	for _, b := range builtins {
		nodes = append(nodes, fmt.Sprintf(`{"id":%q,"builtin":%q}`, b, b))
	}
	return fmt.Sprintf(`{"schemaVersion":"twc/v1","nodes":[%s]}`, strings.Join(nodes, ","))
}

func archRuleVs(vs []Violation, rule string) []Violation {
	var out []Violation
	for _, v := range vs {
		if v.RuleID == rule {
			out = append(out, v)
		}
	}
	return out
}

func archRuleMsg(vs []Violation, rule string) string {
	var b strings.Builder
	for _, v := range vs {
		if v.RuleID == rule {
			b.WriteString(v.String())
			b.WriteString("\n")
		}
	}
	return b.String()
}

// withoutArchMode 从 validArchitectureJSON 去掉 mode 字段。
func withoutArchMode(arch string) string {
	return strings.Replace(arch, "\"mode\": \"framework\",\n", "", 1)
}

// withArchMode 把 validArchitectureJSON 的 mode 字段替换为指定值。
func withArchMode(arch, mode string) string {
	return strings.Replace(arch, `"mode": "framework"`, fmt.Sprintf(`"mode": %q`, mode), 1)
}

func TestCheckProjectDirFrameworkValid(t *testing.T) {
	root := newArchFixture(t, "framework", validArchitectureJSON, nil)
	writeFile(t, filepath.Join(root, "cmd", "main.go"), "package main\n")
	writeFile(t, filepath.Join(root, "internal", "a.go"), "package internal\n")
	writeFile(t, filepath.Join(root, "twc", "x.go"), "package x\n")
	writeFile(t, filepath.Join(root, "sdk", "sdk.go"), "package sdk\n")
	writeFile(t, filepath.Join(root, "plugins", "p", "main.go"), "package p\n")
	writeFile(t, filepath.Join(root, "docs", "note.md"), "docs\n")     // 不在 sourceRoots/layers，不报
	writeFile(t, filepath.Join(root, "truss-plugins", "x.json"), "{}") // 不在 sourceRoots/layers，不报

	rep := checkArchFixture(t, root)
	if !rep.OK {
		t.Fatalf("framework 合法项目应通过 project check: %v", rep.Violations)
	}
	for _, rule := range []string{"ARCH-000", "ARCH-001", "ARCH-002", "MODE-001", "MODE-002", "MODE-003"} {
		if hasRule(rep.Violations, rule) {
			t.Errorf("合法项目不应报 %s: %v", rule, rep.Violations)
		}
	}
	foundArch := false
	for _, f := range rep.Files {
		if f == ArchitectureRelPath {
			foundArch = true
		}
	}
	if !foundArch {
		t.Errorf("Report.Files 应包含 %s，实际 %v", ArchitectureRelPath, rep.Files)
	}
}

func TestCheckProjectDirFrameworkArchitectureMissing(t *testing.T) {
	root := newArchFixture(t, "framework", "", nil)
	rep := checkArchFixture(t, root)
	if rep.OK {
		t.Fatal("framework 缺 architecture.json 应失败")
	}
	vs := archRuleVs(rep.Violations, "MODE-002")
	if len(vs) != 1 {
		t.Fatalf("应报 1 条 MODE-002，实际: %v", rep.Violations)
	}
	if vs[0].Path != ArchitectureRelPath || vs[0].Severity != SeverityError {
		t.Fatalf("MODE-002 路径/级别错误: %+v", vs[0])
	}
	for _, want := range []string{"framework", "architecture.json", "修复：", "truss project init -mode framework"} {
		if !strings.Contains(vs[0].Message, want) {
			t.Errorf("MODE-002 信息应含 %q，实际 %q", want, vs[0].Message)
		}
	}
	if hasRule(rep.Violations, "ARCH-000") {
		t.Errorf("framework 缺 architecture.json 应由 MODE-002 报，而非 ARCH-000: %v", rep.Violations)
	}
	if hasRule(rep.Violations, "MODE-003") {
		t.Errorf("default workflow 已含门禁节点，不应报 MODE-003: %v", rep.Violations)
	}
}

func TestCheckProjectDirFrameworkModeConsistency(t *testing.T) {
	// architecture.json#mode 与 framework 不一致。
	root := newArchFixture(t, "framework", withArchMode(validArchitectureJSON, "governance"), nil)
	rep := checkArchFixture(t, root)
	if rep.OK {
		t.Fatal("mode 不一致应失败")
	}
	vs := archRuleVs(rep.Violations, "MODE-002")
	if len(vs) != 1 || vs[0].Path != ArchitectureRelPath+"#mode" {
		t.Fatalf("应报 1 条 MODE-002 #mode，实际: %v", rep.Violations)
	}
	for _, want := range []string{"governance", "framework", "不一致", "修复："} {
		if !strings.Contains(vs[0].Message, want) {
			t.Errorf("MODE-002 信息应含 %q，实际 %q", want, vs[0].Message)
		}
	}

	// architecture.json 未声明 mode。
	root = newArchFixture(t, "framework", withoutArchMode(validArchitectureJSON), nil)
	rep = checkArchFixture(t, root)
	vs = archRuleVs(rep.Violations, "MODE-002")
	if len(vs) != 1 || vs[0].Path != ArchitectureRelPath+"#mode" {
		t.Fatalf("缺 mode 应报 1 条 MODE-002 #mode，实际: %v", rep.Violations)
	}
	if !strings.Contains(vs[0].Message, "必须声明") || !strings.Contains(vs[0].Message, `"mode": "framework"`) {
		t.Errorf("缺 mode 的 MODE-002 信息应给出修复方式: %q", vs[0].Message)
	}

	// 非 framework：architecture.json 写别的/不写 mode 都不报 MODE-002（schema 合法即可）。
	for _, mode := range []string{"governance", "embedded", ""} {
		root = newArchFixture(t, mode, withArchMode(validArchitectureJSON, "governance"), map[string]string{
			"default": workflowWithBuiltins("project-check"),
		})
		rep = checkArchFixture(t, root)
		if !rep.OK || hasRule(rep.Violations, "MODE-002") {
			t.Fatalf("非 framework（%q）不应要求 MODE-002: %v", mode, rep.Violations)
		}
		root = newArchFixture(t, mode, withoutArchMode(validArchitectureJSON), map[string]string{
			"default": workflowWithBuiltins("project-check"),
		})
		rep = checkArchFixture(t, root)
		if !rep.OK || hasRule(rep.Violations, "MODE-002") {
			t.Fatalf("非 framework（%q）architecture.json 缺 mode 不应报 MODE-002: %v", mode, rep.Violations)
		}
	}
}

func TestCheckProjectDirFrameworkRequiredPathCoverage(t *testing.T) {
	t.Run("sensitivePaths 缺 architecture.json", func(t *testing.T) {
		arch := strings.Replace(validArchitectureJSON,
			"\"truss.project/architecture.json\",\n    \"truss.project/project.json\",",
			"\"truss.project/project.json\",", 1)
		if arch == validArchitectureJSON {
			t.Fatal("fixture 替换未生效")
		}
		root := newArchFixture(t, "framework", arch, nil)
		rep := checkArchFixture(t, root)
		vs := archRuleVs(rep.Violations, "MODE-002")
		if len(vs) != 1 || vs[0].Path != ArchitectureRelPath+"#sensitivePaths" {
			t.Fatalf("应报 1 条 MODE-002 #sensitivePaths，实际: %v", rep.Violations)
		}
		for _, want := range []string{"sensitivePaths", ArchitectureRelPath, "review-gate", "修复："} {
			if !strings.Contains(vs[0].Message, want) {
				t.Errorf("MODE-002 信息应含 %q，实际 %q", want, vs[0].Message)
			}
		}
	})

	t.Run("decisionPaths 缺 architecture.json", func(t *testing.T) {
		arch := strings.Replace(validArchitectureJSON,
			"\"decisionPaths\": [\n    \"truss.project/architecture.json\",\n",
			"\"decisionPaths\": [\n", 1)
		if arch == validArchitectureJSON {
			t.Fatal("fixture 替换未生效")
		}
		root := newArchFixture(t, "framework", arch, nil)
		rep := checkArchFixture(t, root)
		vs := archRuleVs(rep.Violations, "MODE-002")
		if len(vs) != 1 || vs[0].Path != ArchitectureRelPath+"#decisionPaths" {
			t.Fatalf("应报 1 条 MODE-002 #decisionPaths，实际: %v", rep.Violations)
		}
		for _, want := range []string{"decisionPaths", ArchitectureRelPath, "decision-gate", "修复："} {
			if !strings.Contains(vs[0].Message, want) {
				t.Errorf("MODE-002 信息应含 %q，实际 %q", want, vs[0].Message)
			}
		}
	})

	t.Run("宽泛模式覆盖也算包含", func(t *testing.T) {
		arch := strings.Replace(validArchitectureJSON,
			"\"sensitivePaths\": [\n    \"truss.project/architecture.json\",",
			"\"sensitivePaths\": [\n    \"truss.project/**\",", 1)
		arch = strings.Replace(arch,
			"\"decisionPaths\": [\n    \"truss.project/architecture.json\",",
			"\"decisionPaths\": [\n    \"truss.project/**\",", 1)
		root := newArchFixture(t, "framework", arch, nil)
		rep := checkArchFixture(t, root)
		if !rep.OK || hasRule(rep.Violations, "MODE-002") {
			t.Fatalf("truss.project/** 覆盖 architecture.json 时应通过: %v", rep.Violations)
		}
	})
}

func TestCheckProjectDirFrameworkGuards(t *testing.T) {
	const base = `{"schemaVersion":"twc/v1","mode":"framework","sensitivePaths":["truss.project/architecture.json"],"decisionPaths":["truss.project/architecture.json"]`

	cases := []struct {
		name       string
		arch       string
		wantRules  []string
		wantPaths  []string
		ok         bool
		ruleAbsent []string
	}{
		{
			name:       "缺 guards",
			arch:       base + `}`,
			wantRules:  []string{"MODE-002"},
			wantPaths:  []string{ArchitectureRelPath + "#guards"},
			ruleAbsent: []string{"ARCH-000", "MODE-003"},
		},
		{
			name:       "缺 guards.review",
			arch:       base + `,"guards":{"decision":{"requireOnMilestone":true}}}`,
			wantRules:  []string{"MODE-002"},
			wantPaths:  []string{ArchitectureRelPath + "#guards.review"},
			ruleAbsent: []string{"ARCH-000"},
		},
		{
			name:       "缺 guards.decision",
			arch:       base + `,"guards":{"review":{"maxFiles":10,"maxChangedLines":500}}}`,
			wantRules:  []string{"MODE-002"},
			wantPaths:  []string{ArchitectureRelPath + "#guards.decision"},
			ruleAbsent: []string{"ARCH-000"},
		},
		{
			name:       "guards 为空对象",
			arch:       base + `,"guards":{}}`,
			wantRules:  []string{"MODE-002"},
			wantPaths:  []string{ArchitectureRelPath + "#guards.review", ArchitectureRelPath + "#guards.decision"},
			ruleAbsent: []string{"ARCH-000"},
		},
		{
			name:       "阈值非正同时报 ARCH-000 与 MODE-002",
			arch:       base + `,"guards":{"review":{"maxFiles":0,"maxChangedLines":-2},"decision":{}}}`,
			wantRules:  []string{"ARCH-000", "MODE-002"},
			wantPaths:  []string{ArchitectureRelPath + "#guards.review.maxFiles", ArchitectureRelPath + "#guards.review.maxChangedLines"},
			ruleAbsent: []string{"MODE-003"},
		},
		{
			name:      "阈值省略使用默认 10/500",
			arch:      base + `,"guards":{"review":{},"decision":{}}}`,
			ok:        true,
			wantRules: []string{},
		},
		{
			name:      "显式 10/500 合法",
			arch:      base + `,"guards":{"review":{"maxFiles":10,"maxChangedLines":500},"decision":{}}}`,
			ok:        true,
			wantRules: []string{},
		},
		{
			name:      "requireOnMilestone 可显式 false",
			arch:      base + `,"guards":{"review":{"requireOnMilestone":false},"decision":{"requireOnMilestone":false}}}`,
			ok:        true,
			wantRules: []string{},
		},
		{
			name:       "guards.enabled 关闭开关被拒绝",
			arch:       base + `,"guards":{"enabled":false,"review":{},"decision":{}}}`,
			wantRules:  []string{"ARCH-000"},
			wantPaths:  []string{ArchitectureRelPath},
			ruleAbsent: []string{"MODE-002"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newArchFixture(t, "framework", tc.arch, nil)
			rep := checkArchFixture(t, root)
			if rep.OK != tc.ok {
				t.Fatalf("OK=%v，期望 %v；诊断: %v", rep.OK, tc.ok, rep.Violations)
			}
			got := map[string]bool{}
			for _, v := range rep.Violations {
				got[v.RuleID+"|"+v.Path] = true
			}
			for _, rule := range tc.wantRules {
				found := false
				for key := range got {
					if strings.HasPrefix(key, rule+"|") {
						found = true
					}
				}
				if !found {
					t.Errorf("应报 %s，实际: %v", rule, rep.Violations)
				}
			}
			for _, wantPath := range tc.wantPaths {
				found := false
				for key := range got {
					if strings.HasSuffix(key, "|"+wantPath) {
						found = true
					}
				}
				if !found {
					t.Errorf("应报路径 %s，实际: %v", wantPath, rep.Violations)
				}
			}
			for _, absent := range tc.ruleAbsent {
				if hasRule(rep.Violations, absent) {
					t.Errorf("不应报 %s: %v", absent, rep.Violations)
				}
			}
			for _, v := range rep.Violations {
				if !strings.Contains(v.Message, "修复") {
					t.Errorf("%s 的 error 应含修复建议: %q", v.RuleID, v.Message)
				}
			}
		})
	}
}

func TestCheckProjectDirMode003DefaultWorkflow(t *testing.T) {
	cases := []struct {
		name     string
		wf       string
		missing  []string
		notThere []string
	}{
		{
			name:     "缺 arch-check",
			wf:       workflowWithBuiltins("project-check", "decision-gate", "review-gate"),
			missing:  []string{"arch-check"},
			notThere: []string{"decision-gate", "review-gate"},
		},
		{
			name:     "缺 decision-gate",
			wf:       workflowWithBuiltins("project-check", "arch-check", "review-gate"),
			missing:  []string{"decision-gate"},
			notThere: []string{"arch-check", "review-gate"},
		},
		{
			name:     "缺 review-gate",
			wf:       workflowWithBuiltins("project-check", "arch-check", "decision-gate"),
			missing:  []string{"review-gate"},
			notThere: []string{"arch-check", "decision-gate"},
		},
		{
			name:    "三个门禁全缺",
			wf:      workflowWithBuiltins("project-check"),
			missing: []string{"arch-check", "decision-gate", "review-gate"},
		},
		{
			name: "节点 id 复用但 builtin 不是门禁不算",
			wf: `{"schemaVersion":"twc/v1","nodes":[
				{"id":"arch-check","builtin":"go-test"},
				{"id":"decision-gate","builtin":"decision-gate"},
				{"id":"review-gate","builtin":"review-gate"}]}`,
			missing:  []string{"arch-check"},
			notThere: []string{"decision-gate", "review-gate"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newArchFixture(t, "framework", validArchitectureJSON, map[string]string{"default": tc.wf})
			rep := checkArchFixture(t, root)
			vs := archRuleVs(rep.Violations, "MODE-003")
			if len(vs) != len(tc.missing) {
				t.Fatalf("应报 %d 条 MODE-003，实际 %d: %v", len(tc.missing), len(vs), rep.Violations)
			}
			msg := archRuleMsg(rep.Violations, "MODE-003")
			for _, name := range tc.missing {
				if !strings.Contains(msg, `"`+name+`"`) {
					t.Errorf("MODE-003 应点名缺失的 builtin %q: %s", name, msg)
				}
			}
			for _, name := range tc.notThere {
				if strings.Contains(msg, `"`+name+`"`) {
					t.Errorf("已存在的 builtin %q 不应被 MODE-003 点名: %s", name, msg)
				}
			}
			for _, v := range vs {
				if v.Path != "workflows/default.json" || v.Severity != SeverityError {
					t.Errorf("MODE-003 路径/级别错误: %+v", v)
				}
				for _, want := range []string{"framework", "default workflow", "builtin", "修复：", "不要删除"} {
					if !strings.Contains(v.Message, want) {
						t.Errorf("MODE-003 信息应含 %q，实际 %q", want, v.Message)
					}
				}
			}
		})
	}

	t.Run("缺 default workflow 文件", func(t *testing.T) {
		root := newArchFixture(t, "framework", validArchitectureJSON, map[string]string{
			"cr": workflowWithBuiltins("project-check"),
		})
		rep := checkArchFixture(t, root)
		vs := archRuleVs(rep.Violations, "MODE-003")
		if len(vs) != 3 {
			t.Fatalf("缺 default workflow 应报 3 条 MODE-003，实际: %v", rep.Violations)
		}
		if !strings.Contains(archRuleMsg(rep.Violations, "MODE-003"), "缺失或无法解析") {
			t.Errorf("应说明 default workflow 缺失或无法解析: %s", archRuleMsg(rep.Violations, "MODE-003"))
		}
	})

	t.Run("default workflow 无法解析", func(t *testing.T) {
		root := newArchFixture(t, "framework", validArchitectureJSON, map[string]string{"default": `{`})
		rep := checkArchFixture(t, root)
		if hasRule(rep.Violations, "P-000") == false {
			t.Errorf("坏 workflow JSON 应同时报 P-000: %v", rep.Violations)
		}
		if len(archRuleVs(rep.Violations, "MODE-003")) != 3 {
			t.Fatalf("无法解析的 default workflow 应报 3 条 MODE-003: %v", rep.Violations)
		}
	})
}

func TestCheckProjectDirImportRuleViolation(t *testing.T) {
	root := newArchFixture(t, "framework", validArchitectureJSON, nil)
	writeFile(t, filepath.Join(root, "plugins", "p", "main.go"),
		"package p\n\nimport (\n\t\"fmt\"\n\t\"github.com/TimeOoout/truss/internal/host\"\n)\n")
	writeFile(t, filepath.Join(root, "sdk", "sdk.go"), "package sdk\n")
	writeFile(t, filepath.Join(root, "sdk", "capability_e2e_test.go"),
		"package sdk\n\nimport \"github.com/TimeOoout/truss/internal/adapters/httpapi\"\n")
	writeFile(t, filepath.Join(root, "cmd", "main.go"),
		"package main\n\nimport \"github.com/TimeOoout/truss/internal/host\"\n")

	rep := checkArchFixture(t, root)
	if rep.OK {
		t.Fatal("插件 import Truss internal 应失败")
	}
	vs := archRuleVs(rep.Violations, "ARCH-001")
	if len(vs) != 1 {
		t.Fatalf("应报 1 条 ARCH-001（仅 plugins/p/main.go），实际: %v", rep.Violations)
	}
	if vs[0].Path != "plugins/p/main.go" {
		t.Fatalf("ARCH-001 路径应为文件路径，实际 %q", vs[0].Path)
	}
	for _, want := range []string{
		"github.com/TimeOoout/truss/internal/host",
		"importRules[0]",
		"github.com/TimeOoout/truss/internal/**",
		"插件/SDK 只能依赖公开契约，不能 import Truss internal",
		"修复：",
	} {
		if !strings.Contains(vs[0].Message, want) {
			t.Errorf("ARCH-001 信息应含 %q，实际 %q", want, vs[0].Message)
		}
	}
	if hasRule(rep.Violations, "ARCH-002") {
		t.Errorf("文件均归属正确 layer，不应报 ARCH-002: %v", rep.Violations)
	}
	if hasRule(rep.Violations, "MODE-002") || hasRule(rep.Violations, "MODE-003") {
		t.Errorf("合法 framework 不应报 MODE-002/003: %v", rep.Violations)
	}
}

func TestCheckProjectDirLayerViolations(t *testing.T) {
	arch := `{
	  "schemaVersion": "twc/v1",
	  "mode": "framework",
	  "sourceRoots": ["cmd/**", "sdk/**", "orphan/**"],
	  "layers": [
	    {"id": "core", "paths": ["cmd/**", "overlap/**"]},
	    {"id": "sdk", "paths": ["sdk/**", "overlap/**"]}
	  ],
	  "sensitivePaths": ["truss.project/architecture.json"],
	  "decisionPaths": ["truss.project/architecture.json"],
	  "guards": {"review": {}, "decision": {}}
	}`
	root := newArchFixture(t, "framework", arch, nil)
	writeFile(t, filepath.Join(root, "cmd", "main.go"), "package main\n")
	writeFile(t, filepath.Join(root, "sdk", "sdk.go"), "package sdk\n")
	writeFile(t, filepath.Join(root, "orphan", "x.go"), "package orphan\n")
	writeFile(t, filepath.Join(root, "overlap", "x.go"), "package overlap\n")

	rep := checkArchFixture(t, root)
	if rep.OK {
		t.Fatal("layer 重叠/未归属应失败")
	}
	vs := archRuleVs(rep.Violations, "ARCH-002")
	if len(vs) != 2 {
		t.Fatalf("应报 2 条 ARCH-002，实际 %d: %v", len(vs), rep.Violations)
	}
	byPath := map[string]Violation{}
	for _, v := range vs {
		byPath[v.Path] = v
	}
	overlap, ok := byPath["overlap/x.go"]
	if !ok {
		t.Fatalf("缺少 overlap/x.go 的重叠违规: %v", vs)
	}
	for _, want := range []string{"多个 layer", "core", "sdk", "修复：", "layers[].paths"} {
		if !strings.Contains(overlap.Message, want) {
			t.Errorf("重叠违规信息应含 %q，实际 %q", want, overlap.Message)
		}
	}
	orphan, ok := byPath["orphan/x.go"]
	if !ok {
		t.Fatalf("缺少 orphan/x.go 的未归属违规: %v", vs)
	}
	for _, want := range []string{"sourceRoots", "未归属任何 layer", "修复："} {
		if !strings.Contains(orphan.Message, want) {
			t.Errorf("未归属违规信息应含 %q，实际 %q", want, orphan.Message)
		}
	}
	if hasRule(rep.Violations, "MODE-002") {
		t.Errorf("该 fixture 的 framework 必需项齐全，不应报 MODE-002: %v", rep.Violations)
	}
}

func TestCheckProjectDirNonFrameworkArchitectureOptional(t *testing.T) {
	t.Run("governance/embedded/旧项目缺 architecture.json 与门禁节点仍通过", func(t *testing.T) {
		for _, mode := range []string{"governance", "embedded", ""} {
			root := newArchFixture(t, mode, "", map[string]string{
				"default": workflowWithBuiltins("project-check"),
			})
			rep := checkArchFixture(t, root)
			if !rep.OK {
				t.Fatalf("非 framework（%q）不应要求 architecture.json/门禁节点: %v", mode, rep.Violations)
			}
			for _, rule := range []string{"ARCH-000", "ARCH-001", "ARCH-002", "MODE-002", "MODE-003"} {
				if hasRule(rep.Violations, rule) {
					t.Errorf("非 framework（%q）不应报 %s: %v", mode, rule, rep.Violations)
				}
			}
		}
	})

	t.Run("governance 可选 architecture.json 自定义规则生效", func(t *testing.T) {
		arch := `{
		  "schemaVersion": "twc/v1",
		  "mode": "governance",
		  "sourceRoots": ["app/**"],
		  "layers": [{"id": "main", "paths": ["app/**"]}],
		  "importRules": [{"from": ["app/**"], "forbid": ["example.com/internal/**"], "message": "不得依赖内部实现"}],
		  "governance": {"forbidTrussRuntime": true}
		}`
		root := newArchFixture(t, "governance", arch, map[string]string{
			"default": workflowWithBuiltins("project-check"),
		})
		writeFile(t, filepath.Join(root, "app", "main.go"), "package app\n\nimport \"example.com/public\"\n")
		rep := checkArchFixture(t, root)
		if !rep.OK {
			t.Fatalf("governance 自定义 architecture.json 合法时应通过: %v", rep.Violations)
		}
		if hasRule(rep.Violations, "MODE-002") || hasRule(rep.Violations, "MODE-003") {
			t.Errorf("非 framework 不应报 MODE-002/003: %v", rep.Violations)
		}

		// 同一份自定义规则下的 import 违规仍报 ARCH-001。
		writeFile(t, filepath.Join(root, "app", "bad.go"), "package app\n\nimport \"example.com/internal/x\"\n")
		rep = checkArchFixture(t, root)
		if rep.OK || len(archRuleVs(rep.Violations, "ARCH-001")) != 1 {
			t.Fatalf("governance 自定义 import 规则应报 ARCH-001: %v", rep.Violations)
		}
		if hasRule(rep.Violations, "MODE-002") || hasRule(rep.Violations, "MODE-003") {
			t.Errorf("ARCH-001 不应伴随 MODE-002/003: %v", rep.Violations)
		}
	})

	t.Run("governance 下 framework 形状的 architecture.json 不强制 MODE-002", func(t *testing.T) {
		// 有 mode 但 non-framework 项目：不检查 mode 一致、必需路径或 guards。
		arch := `{"schemaVersion":"twc/v1","mode":"framework","sensitivePaths":[],"decisionPaths":[]}`
		root := newArchFixture(t, "governance", arch, map[string]string{
			"default": workflowWithBuiltins("project-check"),
		})
		rep := checkArchFixture(t, root)
		if !rep.OK || hasRule(rep.Violations, "MODE-002") || hasRule(rep.Violations, "MODE-003") {
			t.Fatalf("非 framework 不应强制 MODE-002/003: %v", rep.Violations)
		}
	})

	t.Run("governance 坏 architecture.json 仍报 ARCH-000", func(t *testing.T) {
		for _, bad := range []string{`{`, `{"schemaVersion":"twc/v2"}`, `{"schemaVersion":"twc/v1","extra":1}`, `{"schemaVersion":"twc/v1","guards":{"review":{"maxFiles":0}}}`} {
			root := newArchFixture(t, "governance", bad, map[string]string{
				"default": workflowWithBuiltins("project-check"),
			})
			rep := checkArchFixture(t, root)
			if rep.OK || !hasRule(rep.Violations, "ARCH-000") {
				t.Fatalf("非 framework 下坏的 architecture.json 也应报 ARCH-000（%s）: %v", bad, rep.Violations)
			}
			if hasRule(rep.Violations, "MODE-002") {
				t.Errorf("非 framework 不应报 MODE-002: %v", rep.Violations)
			}
		}
	})
}

func TestCheckArchitectureReloadsSpecAndWorkflows(t *testing.T) {
	// nil spec / nil dags：从 workspace 重新加载 project.json 与 default workflow。
	root := newArchFixture(t, "framework", validArchitectureJSON, nil)
	writeFile(t, filepath.Join(root, "cmd", "main.go"), "package main\n")
	res := CheckArchitecture(root, nil, nil)
	if !res.OK || res.Mode != DevelopmentModeFramework || !res.ArchitecturePresent || res.FilesScanned == 0 {
		t.Fatalf("重新加载的 framework 项目应通过: %+v", res)
	}

	// 重新加载时同样能报 MODE-003。
	root = newArchFixture(t, "framework", validArchitectureJSON, map[string]string{
		"default": workflowWithBuiltins("project-check"),
	})
	res = CheckArchitecture(root, nil, nil)
	if res.OK || len(archRuleVs(res.Violations, "MODE-003")) != 3 {
		t.Fatalf("重新加载 default workflow 应报 3 条 MODE-003: %+v", res)
	}

	// 非 framework 且无 architecture.json：OK、present=false、无 MODE-003。
	root = newArchFixture(t, "", "", nil)
	res = CheckArchitecture(root, nil, nil)
	if !res.OK || res.Mode != DevelopmentModeGovernance || res.ArchitecturePresent || len(res.Violations) != 0 {
		t.Fatalf("旧项目重新加载应通过且不要求 architecture.json: %+v", res)
	}

	// 传入已解析 spec/dags 时不重复加载：显式传入空 dags 能报 MODE-003。
	spec, vs := ParseProjectSpec([]byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"developmentMode":"framework"}`))
	if len(vs) != 0 {
		t.Fatalf("spec fixture 应合法: %v", vs)
	}
	root = newArchFixture(t, "framework", validArchitectureJSON, nil)
	res = CheckArchitecture(root, spec, map[string]*WorkflowDAG{})
	if res.OK || len(archRuleVs(res.Violations, "MODE-003")) != 3 {
		t.Fatalf("传入空 dags 时应按显式入参报 3 条 MODE-003: %+v", res)
	}
}
