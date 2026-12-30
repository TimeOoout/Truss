// 本文件（records_test.go）：recordsbuiltins 的标准记录校验/索引重建测试。
//
// truss: v2.7.2-alpha

package recordsbuiltins

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/records"
	"github.com/TimeOoout/truss/twc/workflow"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeStandardProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := records.GovernanceFiles("p", "2026-12-22")
	files["ROADMAP.md"] = records.RoadmapTemplate("p", "2026-12-22")
	for rel, raw := range files {
		writeTestFile(t, filepath.Join(root, filepath.FromSlash(rel)), string(raw))
	}
	writeTestFile(t, filepath.Join(root, ".devnote", "0088-test.md"), `# 0088 测试决策

`+"```truss-meta"+`
{"schema":"truss.devnote/v1","id":"0088","title":"测试决策","date":"2026-12-22","status":"accepted","milestones":["M0"],"roundId":"2026-12-22-01","crIds":["CR-001"],"supersedes":[],"supersededBy":[]}
`+"```"+`

## 背景

test.

## 备选方案

test.

## 决策

test.

## 后果

test.
`)
	writeTestFile(t, filepath.Join(root, ".codereview", "2026-12-22-01", "round.json"), `{
  "schema": "truss.cr-round/v1", "roundId": "2026-12-22-01", "date": "2026-12-22",
  "baseCommit": "abc", "headCommit": "def", "status": "accepted",
  "reviewer": "reviewer", "verifier": "verifier", "notesFile": "README.md",
  "findings": [{"id":"CR-001","severity":"P1","title":"测试 finding","files":["x.go"],"status":"fixed","disposition":"fixed","evidence":"run-1","devnoteId":"0088","milestone":"M0"}],
  "acceptance": {"acceptedByRole":"verifier","outcome":"accepted","evidence":"acceptance.md","date":"2026-12-22"}
}`)
	writeTestFile(t, filepath.Join(root, ".codereview", "2026-12-22-01", "README.md"), "# CR 2026-12-22-01\n\nCR-001 测试 finding.\n")
	writeTestFile(t, filepath.Join(root, ".codereview", "2026-12-22-01", "RESULT.md"), "# CR RESULT 2026-12-22-01\n\nCR-001 fixed.\n")
	writeTestFile(t, filepath.Join(root, ".codereview", "2026-12-22-01", "acceptance.md"), "# 验收\n\n通过.\n")
	return root
}

func TestStandardRecordsValidateAndIndexBuild(t *testing.T) {
	root := writeStandardProject(t)
	// 变更记录可以比最近一次 CR 轮次更新；index-build 不应把 updatedAt 回退成轮次日期。
	roadPath := filepath.Join(root, "ROADMAP.md")
	rawRoad, err := os.ReadFile(roadPath)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, roadPath, string(rawRoad)+"| 2026-12-30 | follow-up |\n")
	env := workflow.Env{ProjectRoot: root}
	tasks := Builtins()
	if _, err := tasks["records-validate"](context.Background(), env); err != nil {
		t.Fatalf("valid standard records rejected: %v", err)
	}
	if _, err := tasks["index-build"](context.Background(), env); err != nil {
		t.Fatalf("index-build failed: %v", err)
	}
	devReadme, _ := os.ReadFile(filepath.Join(root, ".devnote", "README.md"))
	if !strings.Contains(string(devReadme), "[0088](0088-test.md)") {
		t.Fatalf("devnote index not rebuilt: %s", devReadme)
	}
	crReadme, _ := os.ReadFile(filepath.Join(root, ".codereview", "README.md"))
	if !strings.Contains(string(crReadme), "| 2026-12-22-01 |") {
		t.Fatalf("CR round index not rebuilt: %s", crReadme)
	}
	meta, road, err := records.LoadRoadmap(root)
	if err != nil || meta.LatestRound != "2026-12-22-01" || meta.LatestCommit != "def" || meta.UpdatedAt != "2026-12-30" {
		t.Fatalf("roadmap meta not updated: %#v err=%v", meta, err)
	}
	if !strings.Contains(road, "CR-001") || !strings.Contains(road, "| 0088 |") {
		t.Fatalf("roadmap derived tables not rebuilt: %s", road)
	}
}

func TestParseRoadmapMilestonesAcrossStageSubsections(t *testing.T) {
	text := "# ROADMAP\n\n## 里程碑\n\n" +
		"### v2 —— 当前阶段\n\n" +
		"| 里程碑 | 归属 | 状态 | 说明 |\n|---|---|---|---|\n" +
		"| v2-15 | v2.7 | 已完成 | a |\n" +
		"| v2-16 | v2.7 | 已完成 | b |\n\n" +
		"### 尚未开始\n\n" +
		"| 里程碑 | 归属 | 状态 | 说明 |\n|---|---|---|---|\n" +
		"| v3-01 | v3 | 未开始 | c |\n"
	got, err := parseRoadmapMilestones(text)
	if err != nil {
		t.Fatalf("multiple stage tables should parse: %v", err)
	}
	for _, id := range []string{"v2-15", "v2-16", "v3-01"} {
		if !got[id] {
			t.Fatalf("milestone %s missing from %v", id, got)
		}
	}
	if got["里程碑"] {
		t.Fatalf("table header must not be treated as a milestone: %v", got)
	}
}

func TestRecordsValidateRejectsDanglingAndInvalidValues(t *testing.T) {
	root := writeStandardProject(t)
	env := workflow.Env{ProjectRoot: root}
	tasks := Builtins()
	path := filepath.Join(root, ".devnote", "0088-test.md")
	raw, _ := os.ReadFile(path)
	bad := strings.Replace(string(raw), `"milestones":["M0"]`, `"milestones":["M404"]`, 1)
	if err := os.WriteFile(path, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := tasks["records-validate"](context.Background(), env); err == nil || !strings.Contains(err.Error(), "悬空 milestone") {
		t.Fatalf("dangling milestone should fail: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	roundPath := filepath.Join(root, ".codereview", "2026-12-22-01", "round.json")
	rr, _ := os.ReadFile(roundPath)
	if err := os.WriteFile(roundPath, []byte(strings.Replace(string(rr), `"severity":"P1"`, `"severity":"PX"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := tasks["records-validate"](context.Background(), env); err == nil || !strings.Contains(err.Error(), "severity") {
		t.Fatalf("invalid severity should fail: %v", err)
	}
}

func TestRepositoryStandardRecordsBuiltinNamesPresent(t *testing.T) {
	tasks := Builtins()
	for _, name := range []string{"records-validate", "index-build", "cr-result", "cr", "cr-fix"} {
		if tasks[name] == nil {
			t.Fatalf("missing builtin %s", name)
		}
	}
}

func TestCRRecordBuiltinsInspectLatestRound(t *testing.T) {
	root := writeStandardProject(t)
	env := workflow.Env{ProjectRoot: root}
	tasks := Builtins()
	for _, name := range []string{"cr", "cr-fix"} {
		out, err := tasks[name](context.Background(), env)
		if err != nil {
			t.Fatalf("%s failed on standard CR fixture: %v", name, err)
		}
		if !strings.Contains(string(out), "2026-12-22-01") {
			t.Fatalf("%s output missing latest round: %s", name, out)
		}
	}
}
