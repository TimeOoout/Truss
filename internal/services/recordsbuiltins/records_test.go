// 本文件（records_test.go）：recordsbuiltins 的标准记录校验/索引重建测试。
//
// truss: v2.7.11-alpha

package recordsbuiltins

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/records"
	"github.com/TimeOoout/truss/internal/storage/runstore"
	twcround "github.com/TimeOoout/truss/twc/round"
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

func TestIndexCheckDetectsStaleWithoutWriting(t *testing.T) {
	root := writeStandardProject(t)
	env := workflow.Env{ProjectRoot: root}
	tasks := Builtins()
	if _, err := tasks["index-build"](context.Background(), env); err != nil {
		t.Fatalf("index-build failed: %v", err)
	}
	paths := []string{
		filepath.Join(root, ".devnote", "README.md"),
		filepath.Join(root, ".codereview", "README.md"),
		filepath.Join(root, "ROADMAP.md"),
	}
	readAll := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, path := range paths {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			out[path] = string(raw)
		}
		return out
	}
	assertUnchanged := func(before map[string]string) {
		t.Helper()
		for path, want := range before {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != want {
				t.Fatalf("index-check 改写了文件 %s", path)
			}
		}
	}

	before := readAll()
	out, err := tasks["index-check"](context.Background(), env)
	if err != nil {
		t.Fatalf("fresh index-check failed: %v", err)
	}
	if !strings.Contains(string(out), `"check":true`) || !strings.Contains(string(out), `"stale":[]`) {
		t.Fatalf("unexpected index-check output: %s", out)
	}
	assertUnchanged(before)

	writeTestFile(t, filepath.Join(root, ".devnote", "0090-late.md"), `# 0090 追加决策

`+"```truss-meta"+`
{"schema":"truss.devnote/v1","id":"0090","title":"追加决策","date":"2026-12-23","status":"draft","milestones":["M0"],"roundId":"","crIds":[],"supersedes":[],"supersededBy":[]}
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
	_, err = tasks["index-check"](context.Background(), env)
	if err == nil || !strings.Contains(err.Error(), "记录索引过期") ||
		!strings.Contains(err.Error(), ".devnote/README.md") || !strings.Contains(err.Error(), "ROADMAP.md") {
		t.Fatalf("stale indexes should fail with stale paths, got %v", err)
	}
	assertUnchanged(before)

	if _, err := tasks["index-build"](context.Background(), env); err != nil {
		t.Fatalf("index-build rebuild failed: %v", err)
	}
	before = readAll()
	crReadme := paths[1]
	raw, err := os.ReadFile(crReadme)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(raw), "| 2026-12-22-01 |", "| 2026-12-22-01-stale |", 1)
	if tampered == string(raw) {
		t.Fatal("fixture row not found in .codereview/README.md")
	}
	if err := os.WriteFile(crReadme, []byte(tampered), 0o644); err != nil {
		t.Fatal(err)
	}
	before[crReadme] = tampered
	if _, err := tasks["index-check"](context.Background(), env); err == nil || !strings.Contains(err.Error(), ".codereview/README.md") {
		t.Fatalf("stale CR round index should fail, got %v", err)
	}
	assertUnchanged(before)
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
	for _, name := range []string{"records-validate", "index-build", "index-check", "cr-result", "cr", "cr-fix"} {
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

func writeJournalCompatProject(t *testing.T) (root, dataDir string, store *twcround.Store, start twcround.StartResult) {
	t.Helper()
	root = writeStandardProject(t)
	pj := filepath.Join(root, "truss.project")
	writeTestFile(t, filepath.Join(pj, "project.json"), `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(pj, "workflows", "default.json"), `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	dataDir = t.TempDir()
	var err error
	store, err = twcround.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err = store.Start("check")
	if err != nil {
		t.Fatal(err)
	}
	return root, dataDir, store, start
}

func writeJournalCompatRun(t *testing.T, store *twcround.Store, runID, roundID, status string) {
	t.Helper()
	dir := filepath.Join(store.StateDir(), "runs", "workflows", runID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"runId": runID, "roundId": roundID, "status": status})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRecordsValidatePartialRunStatusAndRunAction(t *testing.T) {
	t.Run("partial run with failed action is valid", func(t *testing.T) {
		root, dataDir, store, start := writeJournalCompatProject(t)
		if err := store.AppendRunEvent("r1", "started"); err != nil {
			t.Fatal(err)
		}
		// CR-387：partial run 在 journal 中记 failed action。
		if err := store.AppendRunEvent("r1", "failed"); err != nil {
			t.Fatal(err)
		}
		writeJournalCompatRun(t, store, "r1", start.Round.ID, runstore.StatusSucceededWithSkips)
		if err := RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err != nil {
			t.Fatalf("partial run + failed run action should validate: %v", err)
		}
	})
	t.Run("partial run with ok action is rejected", func(t *testing.T) {
		root, dataDir, store, start := writeJournalCompatProject(t)
		if err := store.AppendRunEvent("r1", "started"); err != nil {
			t.Fatal(err)
		}
		if err := store.AppendRunEvent("r1", "finished"); err != nil {
			t.Fatal(err)
		}
		writeJournalCompatRun(t, store, "r1", start.Round.ID, runstore.StatusSucceededWithSkips)
		if err := RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "不一致") {
			t.Fatalf("partial run with ok action must be rejected: %v", err)
		}
	})
	t.Run("partial run missing action is rejected", func(t *testing.T) {
		root, dataDir, store, start := writeJournalCompatProject(t)
		if err := store.AppendRunEvent("r1", "started"); err != nil {
			t.Fatal(err)
		}
		writeJournalCompatRun(t, store, "r1", start.Round.ID, runstore.StatusSucceededWithSkips)
		if err := RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "终态 run") {
			t.Fatalf("partial run missing run action must be rejected: %v", err)
		}
	})
}
