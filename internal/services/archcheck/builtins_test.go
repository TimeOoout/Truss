// 本文件（builtins_test.go）：arch-check builtin 的注册、JSON 输出、失败错误与 workflow 引擎集成测试。
//
// truss: v2.7.12-alpha

package archcheck

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workflow"
)

const archcheckArchitectureJSON = `{
  "schemaVersion": "twc/v1",
  "mode": "framework",
  "sourceRoots": ["app/**"],
  "layers": [
    {"id": "app", "paths": ["app/**"]}
  ],
  "importRules": [
    {
      "from": ["plugins/**", "sdk/**"],
      "forbid": ["github.com/TimeOoout/truss/internal/**"],
      "message": "插件/SDK 只能依赖公开契约，不能 import Truss internal"
    }
  ],
  "sensitivePaths": ["truss.project/architecture.json"],
  "decisionPaths": ["truss.project/architecture.json"],
  "guards": {
    "review": {"baselineRef": "", "maxFiles": 10, "maxChangedLines": 500},
    "decision": {"requireOnMilestone": true}
  }
}`

const archcheckGateWorkflow = `{
  "schemaVersion": "twc/v1",
  "nodes": [
    {"id": "check", "builtin": "project-check"},
    {"id": "arch", "builtin": "arch-check", "after": ["check"]},
    {"id": "decision", "builtin": "decision-gate", "after": ["arch"]},
    {"id": "review", "builtin": "review-gate", "after": ["decision"]}
  ]
}`

func writeArchFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newArchcheckProject 创建临时项目根：mode 为空表示旧项目；archJSON 为空表示不写 architecture.json；
// defaultWorkflow 为空表示使用含三门禁节点的标准 workflow。
func newArchcheckProject(t *testing.T, mode, archJSON, defaultWorkflow string) string {
	t.Helper()
	root := t.TempDir()
	spec := `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]`
	if mode != "" {
		spec += `,"developmentMode":"` + mode + `"`
	}
	spec += "}"
	writeArchFile(t, filepath.Join(root, project.DirName, "project.json"), spec)
	if archJSON != "" {
		writeArchFile(t, filepath.Join(root, project.DirName, project.ArchitectureFileName), archJSON)
	}
	if defaultWorkflow == "" {
		defaultWorkflow = archcheckGateWorkflow
	}
	writeArchFile(t, filepath.Join(root, project.DirName, "workflows", "default.json"), defaultWorkflow)
	return root
}

func callArchCheck(t *testing.T, root string) (json.RawMessage, error) {
	t.Helper()
	fn, ok := Builtins()[BuiltinName]
	if !ok || fn == nil {
		t.Fatalf("Builtins() 未注册 %q", BuiltinName)
	}
	return fn(context.Background(), workflow.Env{ProjectRoot: root})
}

func TestBuiltinsRegistersArchCheck(t *testing.T) {
	b := Builtins()
	if len(b) != 1 {
		t.Fatalf("Builtins() 应只含 arch-check，实际: %v", b)
	}
	if fn, ok := b[BuiltinName]; !ok || fn == nil {
		t.Fatalf("Builtins() 缺少 %q", BuiltinName)
	}
	if BuiltinName != "arch-check" {
		t.Fatalf("BuiltinName 应为 arch-check，实际 %q", BuiltinName)
	}
}

func TestArchCheckSuccessJSON(t *testing.T) {
	root := newArchcheckProject(t, "framework", archcheckArchitectureJSON, "")
	writeArchFile(t, filepath.Join(root, "app", "main.go"), "package app\n")
	writeArchFile(t, filepath.Join(root, "plugins", "p", "main.go"), "package p\n\nimport \"github.com/TimeOoout/truss/sdk\"\n")

	out, err := callArchCheck(t, root)
	if err != nil {
		t.Fatalf("合法 framework 项目 arch-check 应通过: %v", err)
	}
	var res project.ArchitectureCheckResult
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("arch-check 输出应为合法 JSON: %v (%s)", err, out)
	}
	if !res.OK || res.Mode != project.DevelopmentModeFramework || !res.ArchitecturePresent {
		t.Fatalf("成功结果字段错误: %+v", res)
	}
	if res.FilesScanned == 0 {
		t.Fatalf("FilesScanned 应大于 0: %+v", res)
	}
	if len(res.Violations) != 0 {
		t.Fatalf("成功结果不应有违规: %+v", res.Violations)
	}
	if strings.Contains(string(out), `"violations"`) {
		t.Errorf("无违规时 JSON 不应输出 violations 字段: %s", out)
	}
}

func TestArchCheckFailureContainsRuleIDsAndFix(t *testing.T) {
	root := newArchcheckProject(t, "framework", archcheckArchitectureJSON, "")
	writeArchFile(t, filepath.Join(root, "app", "main.go"), "package app\n")
	writeArchFile(t, filepath.Join(root, "plugins", "p", "main.go"),
		"package p\n\nimport \"github.com/TimeOoout/truss/internal/host\"\n")

	out, err := callArchCheck(t, root)
	if err == nil {
		t.Fatal("插件 import Truss internal 时 arch-check 应失败")
	}
	if out != nil {
		t.Errorf("失败时不应返回成功输出: %s", out)
	}
	msg := err.Error()
	for _, want := range []string{
		"ARCH-001",
		"plugins/p/main.go",
		"github.com/TimeOoout/truss/internal/host",
		"importRules[0]",
		"github.com/TimeOoout/truss/internal/**",
		"修复",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("arch-check 错误应含 %q，实际: %s", want, msg)
		}
	}
	if !strings.Contains(msg, "truss run -workflow default .") {
		t.Errorf("arch-check 错误应提示重跑命令: %s", msg)
	}

	// 与共享检查结果一致。
	res := Check(root)
	if res.OK || len(res.Violations) != 1 || res.Violations[0].RuleID != "ARCH-001" {
		t.Fatalf("共享 Check 结果应与 builtin 一致: %+v", res)
	}
}

func TestArchCheckFrameworkMissingArchitecture(t *testing.T) {
	root := newArchcheckProject(t, "framework", "", "")
	_, err := callArchCheck(t, root)
	if err == nil {
		t.Fatal("framework 缺 architecture.json 时 arch-check 应失败")
	}
	for _, want := range []string{"MODE-002", "architecture.json", "修复"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("错误应含 %q，实际: %s", want, err.Error())
		}
	}
}

func TestArchCheckMissingGateNode(t *testing.T) {
	root := newArchcheckProject(t, "framework", archcheckArchitectureJSON,
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	_, err := callArchCheck(t, root)
	if err == nil {
		t.Fatal("framework default workflow 缺门禁节点时 arch-check 应失败")
	}
	for _, want := range []string{"MODE-003", "arch-check", "decision-gate", "review-gate", "修复"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("错误应含 %q，实际: %s", want, err.Error())
		}
	}
}

func TestArchCheckNonFrameworkWithoutArchitecturePasses(t *testing.T) {
	for _, mode := range []string{"governance", "embedded", ""} {
		t.Run("mode="+mode, func(t *testing.T) {
			root := newArchcheckProject(t, mode, "",
				`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
			out, err := callArchCheck(t, root)
			if err != nil {
				t.Fatalf("非 framework（%q）缺 architecture.json 时 arch-check 应通过: %v", mode, err)
			}
			var res project.ArchitectureCheckResult
			if err := json.Unmarshal(out, &res); err != nil {
				t.Fatalf("输出应为合法 JSON: %v (%s)", err, out)
			}
			if !res.OK || res.ArchitecturePresent {
				t.Fatalf("非 framework 结果应为 ok 且 architecturePresent=false: %+v", res)
			}
			wantMode := mode
			if wantMode == "" {
				wantMode = project.DevelopmentModeGovernance
			}
			if res.Mode != wantMode {
				t.Fatalf("mode=%q，期望 %q", res.Mode, wantMode)
			}
		})
	}
}

func TestArchCheckEmptyProjectRoot(t *testing.T) {
	out, err := callArchCheck(t, "   ")
	if err == nil {
		t.Fatal("ProjectRoot 为空时 arch-check 应失败")
	}
	if out != nil {
		t.Errorf("ProjectRoot 为空时不应返回输出: %s", out)
	}
	for _, want := range []string{"ProjectRoot", "修复"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("错误应含 %q，实际: %s", want, err.Error())
		}
	}
}

func TestArchCheckRunsThroughWorkflowEngine(t *testing.T) {
	root := newArchcheckProject(t, "framework", archcheckArchitectureJSON, "")
	writeArchFile(t, filepath.Join(root, "app", "main.go"), "package app\n")

	dag := &project.WorkflowDAG{
		SchemaVersion: project.SchemaVersion,
		Nodes:         []project.WorkflowNode{{ID: "arch", Builtin: BuiltinName}},
	}
	runDir := t.TempDir()
	res, err := workflow.Run(context.Background(), dag, workflow.Options{
		ProjectRoot: root,
		RunDir:      runDir,
		Builtins:    Builtins(),
	})
	if err != nil {
		t.Fatalf("workflow 引擎中运行 arch-check 失败: %v", err)
	}
	if len(res.Steps) != 1 || res.Steps[0].Status != "ok" {
		t.Fatalf("arch-check 节点应成功: %+v", res.Steps)
	}
	raw, err := os.ReadFile(filepath.Join(runDir, "output", "arch.json"))
	if err != nil {
		t.Fatalf("应写出节点输出 %s: %v", filepath.Join(runDir, "output", "arch.json"), err)
	}
	var out project.ArchitectureCheckResult
	if err := json.Unmarshal(raw, &out); err != nil || !out.OK {
		t.Fatalf("节点输出应为 ok 的结果 JSON: %v (%s)", err, raw)
	}
}

func TestFailureMessageFallback(t *testing.T) {
	msg := FailureMessage(project.ArchitectureCheckResult{OK: false})
	for _, want := range []string{"arch-check 失败", "truss project check", "修复"} {
		if !strings.Contains(msg, want) {
			t.Errorf("兜底错误应含 %q，实际: %s", want, msg)
		}
	}
	// 同一规则多条违规只列一次规则 ID，warning 不进入失败文本。
	msg = FailureMessage(project.ArchitectureCheckResult{OK: false, Violations: []project.Violation{
		{RuleID: "ARCH-001", Severity: project.SeverityError, Path: "a.go", Message: "x；修复：改 a"},
		{RuleID: "ARCH-001", Severity: project.SeverityError, Path: "b.go", Message: "y；修复：改 b"},
		{RuleID: "ARCH-999", Severity: project.SeverityWarning, Path: "c.go", Message: "警告"},
	}})
	if strings.Count(msg, "ARCH-001") < 1 || strings.Contains(msg, "ARCH-999") || !strings.Contains(msg, "a.go") || !strings.Contains(msg, "b.go") {
		t.Errorf("FailureMessage 规则去重/过滤错误: %s", msg)
	}
}
