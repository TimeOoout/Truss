// 本文件（workbench_runs_test.go）：0117 Workflow runs 页面性能修复——工作台快照只带轻量 run 摘要。
//
// 覆盖：摘要字段保留、重字段（result/inputs/步骤输出）不进入快照、按开始时间倒序、完整记录
// 仍由 Get/GET /v1/runs/{id} 提供（不在快照中）。
//
// truss: v2.7.11-alpha
package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/registry"
	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/workflow"
)

func TestWorkbenchRunSummaryOmitsHeavyFields(t *testing.T) {
	started := time.Date(2027, 1, 2, 8, 0, 0, 0, time.UTC)
	finished := started.Add(2 * time.Second)
	rec := RunRecord{
		RunID:       "run-heavy",
		RoundID:     "round-1",
		ProjectRoot: `E:\demo`,
		Status:      "succeeded",
		StartedAt:   started,
		FinishedAt:  &finished,
		Result: &workflow.Result{RunID: "run-heavy", RunDir: `E:\demo\runs\run-heavy`, Steps: []workflow.StepResult{
			{ID: "test", Status: "ok", DurationMS: 1500, Output: json.RawMessage(`{"stdout":"` + strings.Repeat("heavy-output-", 2000) + `"}`)},
		}},
		Inputs:          map[string]json.RawMessage{"payload": json.RawMessage(`{"nested":"` + strings.Repeat("heavy-input-", 2000) + `"}`)},
		PendingDecision: &workflow.DecisionRequest{NodeID: "choose", Actor: "agent", Prompt: "pick one"},
		Error:           "",
	}
	m := workbenchRunSummary(rec)
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{`"runId":"run-heavy"`, `"roundId":"round-1"`, `"projectRoot":"E:\\demo"`, `"status":"succeeded"`, `"startedAt":"2027-01-02T08:00:00Z"`, `"finishedAt":"2027-01-02T08:00:02Z"`, `"pendingDecision"`} {
		if !strings.Contains(text, want) {
			t.Errorf("摘要缺少 %s: %s", want, text)
		}
	}
	for _, forbidden := range []string{`"result"`, `"inputs"`, `"pendingApprovals"`, "heavy-output-", "heavy-input-", "runDir"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("摘要不应包含 %s: %s", forbidden, text)
		}
	}
	if len(raw) > 1024 {
		t.Fatalf("摘要过大（%d bytes），应保持轻量: %s", len(raw), text)
	}
}

func TestWorkbenchSnapshotRunsAreSummaries(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	runsDir := filepath.Join(data, "projects", "p1", "runs", "workflows")
	if err := os.MkdirAll(runsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reg, err := registry.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.dataDir = data
	st.runsDir = runsDir
	defer st.stopAll(context.Background())

	store := runstore.Store{DataDir: data, RunsDir: runsDir}
	now := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	finished := now.Add(time.Second)
	heavy := func(runID, output string) RunRecord {
		return RunRecord{
			RunID: runID, Status: "succeeded", StartedAt: now, FinishedAt: &finished, ProjectRoot: `E:\p`,
			Result: &workflow.Result{RunID: runID, Steps: []workflow.StepResult{{ID: "test", Status: "ok", Output: json.RawMessage(`{"stdout":"` + output + `"}`)}}},
			Inputs: map[string]json.RawMessage{"blob": json.RawMessage(`"` + output + `"`)},
		}
	}
	newer := heavy("run-newer", "newer-heavy-output")
	older := heavy("run-older", "older-heavy-output")
	older.StartedAt = now.Add(-time.Hour)
	older.FinishedAt = nil
	for _, rec := range []RunRecord{older, newer} {
		if err := store.Save(rec); err != nil {
			t.Fatal(err)
		}
	}

	snapAny, err := st.workbenchSnapshot()
	if err != nil {
		t.Fatalf("workbenchSnapshot: %v", err)
	}
	raw, err := json.Marshal(snapAny)
	if err != nil {
		t.Fatal(err)
	}
	var snap struct {
		Runs []map[string]any `json:"runs"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Runs) != 2 {
		t.Fatalf("应返回 2 条 run 摘要，实际 %d: %s", len(snap.Runs), raw)
	}
	if snap.Runs[0]["runId"] != "run-newer" || snap.Runs[1]["runId"] != "run-older" {
		t.Fatalf("run 应按开始时间倒序: %v", snap.Runs)
	}
	for _, key := range []string{"result", "inputs", "pendingApprovals", "runDir"} {
		if _, ok := snap.Runs[0][key]; ok {
			t.Errorf("快照摘要不应包含 %q: %v", key, snap.Runs[0])
		}
	}
	if strings.Contains(string(raw), "heavy-output") {
		t.Fatalf("snapshot 仍包含重步骤输出: %s", raw)
	}
	if len(raw) > 8<<10 {
		t.Fatalf("snapshot 过大（%d bytes），run 摘要应只占少量空间", len(raw))
	}
	// 完整记录仍可从 run store 取回（工作台详情改用 /v1/runs/{id}）。
	full, err := st.getRun("run-newer")
	if err != nil || full.Result == nil || len(full.Result.Steps) != 1 || !strings.Contains(string(full.Result.Steps[0].Output), "newer-heavy-output") {
		t.Fatalf("完整 run 记录应仍可读取: %+v err=%v", full, err)
	}
}
