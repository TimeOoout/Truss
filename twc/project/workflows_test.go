package project

import (
	"path/filepath"
	"strings"
	"testing"
)

func writeWorkflowProject(t *testing.T, legacy string, extra map[string]string) string {
	t.Helper()
	root := t.TempDir()
	pj := filepath.Join(root, "truss.project")
	writeFile(t, filepath.Join(pj, "project.json"), `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	if legacy != "" {
		writeFile(t, filepath.Join(pj, "workflows/default.json"), legacy)
	}
	for name, raw := range extra {
		writeFile(t, filepath.Join(pj, "workflows", name), raw)
	}
	return pj
}

func TestMultiWorkflowResolveAndCheck(t *testing.T) {
	const wf = `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`
	pj := writeWorkflowProject(t, "", map[string]string{
		"default.json": wf,
		"cr.json":      `{"schemaVersion":"twc/v1","nodes":[{"id":"cr-check","builtin":"project-check"}]}`,
		"page.json":    `{"schemaVersion":"twc/v1","nodes":[{"id":"page-check","builtin":"project-check"}]}`,
	})
	rep := CheckProjectDir(pj)
	if !rep.OK {
		t.Fatalf("多 workflow 项目应通过 check: %v", rep.Violations)
	}
	if _, err := ResolveWorkflow(pj, ""); err == nil || !strings.Contains(err.Error(), "workflow") {
		t.Fatalf("多个 workflow 未指定应报错（不再有 legacy 默认）: %v", err)
	}
	wfDef, err := ResolveWorkflow(pj, "default")
	if err != nil || wfDef.Path != "workflows/default.json" {
		t.Fatalf("应显式选 default: %+v %v", wfDef, err)
	}
	wfCR, err := ResolveWorkflow(pj, "cr")
	if err != nil || wfCR.Path != "workflows/cr.json" {
		t.Fatalf("应选 cr workflow: %+v %v", wfCR, err)
	}
	if _, raw, err := ReadWorkflow(pj, "page"); err != nil || !strings.Contains(string(raw), "page-check") {
		t.Fatalf("读取 page workflow 失败: %s %v", raw, err)
	}
}

func TestSingleWorkflowAutoSelected(t *testing.T) {
	const wf = `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`
	pj := writeWorkflowProject(t, "", map[string]string{"page.json": wf})
	if rep := CheckProjectDir(pj); !rep.OK {
		t.Fatalf("唯一 workflow 应通过 check: %v", rep.Violations)
	}
	if got, err := ResolveWorkflow(pj, ""); err != nil || got.ID != "page" {
		t.Fatalf("唯一 workflow 应自动选中: %+v %v", got, err)
	}
}

func TestResolveWorkflowForWriteAllowsFirstWorkflow(t *testing.T) {
	root := t.TempDir()
	pj := filepath.Join(root, "truss.project")
	writeFile(t, filepath.Join(pj, "project.json"), `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	wf, err := ResolveWorkflowForWrite(pj, "")
	if err != nil || wf.ID != "default" || wf.Path != "workflows/default.json" {
		t.Fatalf("空项目 planner 写回目标应为 default: %+v %v", wf, err)
	}
}

func TestLegacyWorkflowFileNoLongerAccepted(t *testing.T) {
	root := t.TempDir()
	pj := filepath.Join(root, "truss.project")
	writeFile(t, filepath.Join(pj, "project.json"), `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeFile(t, filepath.Join(pj, "workflow.dag.json"), `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	if rep := CheckProjectDir(pj); rep.OK {
		t.Fatal("旧 workflow.dag.json 不再兼容，应报缺少 workflows/<id>.json")
	}
	if _, err := ResolveWorkflow(pj, ""); err == nil {
		t.Fatal("旧 workflow.dag.json 不应能解析")
	}
}

func TestInvalidWorkflowIDUsesDedicatedRule(t *testing.T) {
	const wf = `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`
	pj := writeWorkflowProject(t, "", map[string]string{"Bad_Name.json": wf})
	rep := CheckProjectDir(pj)
	if rep.OK {
		t.Fatal("非法 workflow id 应报错")
	}
	has := false
	for _, v := range rep.Violations {
		if v.RuleID == "P-023" {
			has = true
		}
		if v.RuleID == "P-000" && v.Path == "workflows" {
			t.Fatalf("非法 id 不应同时报缺少 workflow: %v", rep.Violations)
		}
	}
	if !has {
		t.Fatalf("应使用独立规则号 P-023: %v", rep.Violations)
	}
}

func TestActivationViolationUsesWorkflowPath(t *testing.T) {
	spec := &ProjectSpec{SchemaVersion: SchemaVersion, Name: "p", Description: "d", Acceptance: []string{"ok"}}
	dag := &WorkflowDAG{SchemaVersion: SchemaVersion, Nodes: []WorkflowNode{{ID: "x", Plugin: "missing.plugin", Tool: "T"}}}
	vs := CheckActivationAt(spec, dag, nil, "workflows/cr.json")
	if len(vs) == 0 || vs[0].Path != "workflows/cr.json#nodes[0].plugin" {
		t.Fatalf("P-018 path 应带实际 workflow 文件: %v", vs)
	}
}

func TestRunsCacheMaxBytesRejectsNegative(t *testing.T) {
	root := t.TempDir()
	pj := filepath.Join(root, "truss.project")
	writeFile(t, filepath.Join(pj, "project.json"), `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"runsCacheMaxBytes":-1}`)
	writeFile(t, filepath.Join(pj, "workflows/default.json"), `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	rep := CheckProjectDir(pj)
	if rep.OK {
		t.Fatal("负数 runsCacheMaxBytes 应报错")
	}
	found := false
	for _, v := range rep.Violations {
		if v.RuleID == "P-025" {
			found = true
		}
	}
	if !found {
		t.Fatalf("应报 P-025: %v", rep.Violations)
	}
}

func TestDecisionNodeValidation(t *testing.T) {
	valid := `{"schemaVersion":"twc/v1","nodes":[{"id":"ask","decision":{"actor":"agent","prompt":"选哪个？","options":["A","B"]}}]}`
	pj := writeWorkflowProject(t, "", map[string]string{"default.json": valid})
	if rep := CheckProjectDir(pj); !rep.OK {
		t.Fatalf("合法 decision 节点应通过: %v", rep.Violations)
	}
	for _, wf := range []string{
		`{"schemaVersion":"twc/v1","nodes":[{"id":"ask","decision":{"actor":"other","prompt":"p"}}]}`,
		`{"schemaVersion":"twc/v1","nodes":[{"id":"ask","decision":{"actor":"human","prompt":""}}]}`,
		`{"schemaVersion":"twc/v1","nodes":[{"id":"ask","builtin":"go-test","decision":{"actor":"human","prompt":"p"}}]}`,
		`{"schemaVersion":"twc/v1","nodes":[{"id":"ask","decision":{"actor":"human","prompt":"p","options":["A","A"]}}]}`,
	} {
		pj := writeWorkflowProject(t, "", map[string]string{"default.json": wf})
		rep := CheckProjectDir(pj)
		if rep.OK {
			t.Fatalf("非法 decision 配置应失败: %s", wf)
		}
		found := false
		for _, v := range rep.Violations {
			if v.RuleID == "P-026" {
				found = true
			}
		}
		if !found {
			t.Fatalf("应报 P-026: %v", rep.Violations)
		}
	}
}

func TestMultiWorkflowNeedsExplicitSelection(t *testing.T) {
	const wf = `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`
	pj := writeWorkflowProject(t, "", map[string]string{"cr.json": wf, "page.json": wf})
	if rep := CheckProjectDir(pj); !rep.OK {
		t.Fatalf("只有 workflows/*.json 也应通过 check: %v", rep.Violations)
	}
	if _, err := ResolveWorkflow(pj, ""); err == nil || !strings.Contains(err.Error(), "workflow") {
		t.Fatalf("多个 workflow 未指定应报错: %v", err)
	}
	if wf, err := ResolveWorkflow(pj, "cr"); err != nil || wf.ID != "cr" {
		t.Fatalf("显式 cr 应成功: %+v %v", wf, err)
	}
}

func TestMultiWorkflowCheckReportsPath(t *testing.T) {
	bad := `{"schemaVersion":"twc/v1","nodes":[{"id":"x","plugin":"missing.plugin","tool":"T"}]}`
	pj := writeWorkflowProject(t, `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`, map[string]string{"cr.json": bad})
	if rep := CheckProjectDir(pj); rep.OK || !strings.Contains(strings.Join(violationStrings(rep.Violations), "\n"), "workflows/cr.json#nodes[0].plugin") {
		t.Fatalf("workflow 内跨文件违规应带实际路径: %v", rep.Violations)
	}
}

func violationStrings(vs []Violation) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, v.String())
	}
	return out
}
