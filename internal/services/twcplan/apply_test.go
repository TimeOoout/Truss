// 本文件（apply_test.go）：twcplan 候选写回（备份+写后校验+拒绝非法候选）独立测试。
//
// truss: v2.5.8-alpha
package twcplan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/planner"
	"github.com/TimeOoout/truss/twc/project"
)

func TestApplyTWCCandidateWritesAndBacksUp(t *testing.T) {
	root := t.TempDir()
	pj := filepath.Join(root, project.DirName)
	writeTestFile(t, filepath.Join(pj, "project.json"), `{"schemaVersion":"twc/v1","name":"old","description":"old","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(pj, "workflows/default.json"), `{"schemaVersion":"twc/v1","nodes":[{"id":"old","builtin":"project-check"}]}`)
	s := &Service{}
	c := planner.Candidate{
		Project:  jsonRaw(`{"schemaVersion":"twc/v1","name":"new","description":"new desc","acceptance":["ok"]}`),
		Workflow: jsonRaw(`{"schemaVersion":"twc/v1","nodes":[{"id":"new","builtin":"project-check"}]}`),
	}
	info, err := s.Apply(root, c)
	if err != nil {
		t.Fatalf("applyTWCCandidate: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(pj, "project.json"))
	if !strings.Contains(string(got), `"name":"new"`) {
		t.Fatalf("project.json 未被覆盖: %s", got)
	}
	backup, _ := info["backupDir"].(string)
	if backup == "" {
		t.Fatal("应返回备份目录")
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("备份目录不存在: %v", err)
	}
	if rep := project.CheckProjectDir(pj); !rep.OK {
		t.Fatalf("写回后项目应通过 CheckProjectDir: %v", rep.Violations)
	}
}

func TestApplyTWCCandidateRejectsInvalidWithoutWrite(t *testing.T) {
	root := t.TempDir()
	pj := filepath.Join(root, project.DirName)
	old := `{"schemaVersion":"twc/v1","name":"old","description":"old","acceptance":["ok"]}`
	writeTestFile(t, filepath.Join(pj, "project.json"), old)
	writeTestFile(t, filepath.Join(pj, "workflows/default.json"), `{"schemaVersion":"twc/v1","nodes":[{"id":"x","builtin":"project-check"}]}`)
	s := &Service{}
	_, err := s.Apply(root, planner.Candidate{
		Project:  jsonRaw(`{"schemaVersion":"bad"}`),
		Workflow: jsonRaw(`{"schemaVersion":"twc/v1","nodes":[]}`),
	})
	if err == nil {
		t.Fatal("非法候选应被拒绝")
	}
	got, _ := os.ReadFile(filepath.Join(pj, "project.json"))
	if string(got) != old {
		t.Fatalf("非法候选不应改写项目: %s", got)
	}
}

func TestApplyTWCCandidateUpdatesUniqueNonDefaultWorkflow(t *testing.T) {
	root := t.TempDir()
	pj := filepath.Join(root, project.DirName)
	writeTestFile(t, filepath.Join(pj, "project.json"), `{"schemaVersion":"twc/v1","name":"old","description":"old","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(pj, "workflows/page.json"), `{"schemaVersion":"twc/v1","nodes":[{"id":"old","builtin":"project-check"}]}`)
	s := &Service{}
	c := planner.Candidate{
		Project:  jsonRaw(`{"schemaVersion":"twc/v1","name":"new","description":"new desc","acceptance":["ok"]}`),
		Workflow: jsonRaw(`{"schemaVersion":"twc/v1","nodes":[{"id":"new","builtin":"project-check"}]}`),
	}
	if _, err := s.Apply(root, c); err != nil {
		t.Fatalf("applyTWCCandidate: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(pj, "workflows/page.json"))
	if !strings.Contains(string(got), `"id":"new"`) {
		t.Fatalf("唯一非 default workflow 应被更新: %s", got)
	}
	if _, err := os.Stat(filepath.Join(pj, "workflows/default.json")); !os.IsNotExist(err) {
		t.Fatalf("不应新建 default.json: %v", err)
	}
}

func jsonRaw(s string) []byte { return []byte(s) }

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
