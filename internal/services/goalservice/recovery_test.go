// 本文件（recovery_test.go）：CR-391 启动恢复（running goal × 绑定 round × 中断 run）独立测试。
//
// truss: v2.7.10-alpha

package goalservice

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
)

const recoveryGoalID = "20270101-000000-recover"

func recoveryWorkflowSHA(t *testing.T, pjDir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(pjDir, "workflows", "default.json"))
	if err != nil {
		t.Fatal(err)
	}
	return GoalSHA(raw)
}

func saveRecoveryGoal(t *testing.T, store *Store, root, wfSHA, roundID string, fencing uint64, mutate func(*GoalState)) {
	t.Helper()
	now := time.Now().UTC()
	g := &GoalState{
		SchemaVersion: "twc-goal/v1", ID: recoveryGoalID, Goal: "recover",
		ProjectRoot: root,
		Budget:      GoalBudget{MaxRounds: 5, MaxRetriesPerRound: 3, TimeBudgetMinutes: 240},
		Status:      "running", CurrentStage: 0, TotalRounds: 1,
		CreatedAt: now, UpdatedAt: now, DeadlineAt: now.Add(4 * time.Hour),
		Stages: []GoalStage{{
			ID: "dev", WorkflowID: "default", WorkflowPath: "workflows/default.json", WorkflowSHA256: wfSHA,
			AcceptanceNodes: []string{"check"}, RoundNode: "check", Status: "running",
			Attempts: 1, RoundID: roundID, RoundFencing: fencing, RoundIDs: []string{roundID},
		}},
	}
	digest, err := GoalProjectDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	g.ProgressDigest = digest
	if mutate != nil {
		mutate(g)
	}
	if err := store.Save(g); err != nil {
		t.Fatal(err)
	}
}

func writeRecoveryRun(t *testing.T, dataDir, projectID, runID, roundID, root, status, errText string) {
	t.Helper()
	now := time.Now().UTC()
	store := runstore.Store{RunsDir: runstore.ProjectRunsDir(dataDir, projectID)}
	if err := store.Save(runstore.Record{RunID: runID, RoundID: roundID, ProjectRoot: root, Status: status, StartedAt: now, Error: errText}); err != nil {
		t.Fatal(err)
	}
}

func readRecoveryGoal(t *testing.T, store *Store) GoalState {
	t.Helper()
	raw, err := os.ReadFile(store.Path(recoveryGoalID))
	if err != nil {
		t.Fatal(err)
	}
	var g GoalState
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

func newRecoveryService(store *Store, rs *round.Store, root, pjDir, dataDir, projectID string, runID string, extra map[string]string) *Service {
	return &Service{
		Store: store, ProjectRoot: root, ProjectDir: pjDir, ActLock: &sync.Mutex{},
		StartRound: func(wf, node, ownerSessionID string) (RoundRef, error) {
			res, err := rs.StartWithOptions(wf, node, round.StartOptions{SessionID: ownerSessionID})
			if err != nil {
				return RoundRef{}, err
			}
			return RoundRef{ID: res.Round.ID, Fencing: res.Round.FencingToken}, nil
		},
		FinishRound: func(req FinishRoundRequest) error {
			_, err := rs.FinishWithHandoff(req.RoundID, req.Outcome, req.Summary, req.Fencing, round.Handoff{OpenQuestions: req.OpenQuestions})
			return err
		},
		RunStage: func(ctx context.Context, req RunStageRequest) StageRunResult {
			runsStore := runstore.Store{RunsDir: runstore.ProjectRunsDir(dataDir, projectID)}
			rec := runstore.Record{RunID: runID, RoundID: req.RoundID, ProjectRoot: root, Status: "succeeded", StartedAt: time.Now().UTC(),
				Result: &workflow.Result{Steps: []workflow.StepResult{{ID: "check", Status: "ok"}}}}
			if err := runsStore.Save(rec); err != nil {
				return StageRunResult{RunID: runID, RecordErr: err}
			}
			if err := rs.RecordRun(runID, "started"); err != nil {
				return StageRunResult{RunID: runID, RecordErr: err}
			}
			statuses := map[string]string{runID: "succeeded"}
			for k, v := range extra {
				statuses[k] = v
			}
			if err := rs.ReconcileRuns(statuses); err != nil {
				return StageRunResult{RunID: runID, RecordErr: err}
			}
			if err := rs.RecordRun(runID, "succeeded"); err != nil {
				return StageRunResult{RunID: runID, RecordErr: err}
			}
			return StageRunResult{RunID: runID, Record: rec}
		},
		PublishActivity: func() {},
	}
}

func TestRecoverActiveReconcilesInterruptedRunAndCheckRetries(t *testing.T) {
	root, pjDir := writeGoalServiceProject(t)
	dataDir := t.TempDir() // 生产 dataDir 在项目根之外；放在根内会改变 GoalProjectDigest
	rs, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := rs.StartWithWorkflow("default", "check")
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore(dataDir, "p1")
	saveRecoveryGoal(t, store, root, recoveryWorkflowSHA(t, pjDir), start.Round.ID, start.Round.FencingToken, nil)
	writeRecoveryRun(t, dataDir, "p1", "run-crash", start.Round.ID, root, "running", "")
	if err := rs.RecordRun("run-crash", "started"); err != nil {
		t.Fatal(err)
	}
	if recovered := runstore.RecoverInterruptedRuns(dataDir); recovered != 1 {
		t.Fatalf("runstore recovery should mark 1 interrupted run, got %d", recovered)
	}
	now := time.Now().UTC().Add(time.Minute)
	rep := RecoverActive(dataDir, now)
	if rep.Recovered != 1 || rep.Blocked != 0 || rep.RoundsClosed != 0 || len(rep.Issues) != 0 {
		t.Fatalf("unexpected recovery report: %+v", rep)
	}
	got, _, aerr := store.Active()
	if aerr != nil || got == nil {
		t.Fatalf("goal should remain active after recoverable crash: %+v err=%v", got, aerr)
	}
	st := got.Stages[0]
	if got.Status != "running" || st.Attempts != 2 || got.TotalRounds != 1 || got.NoProgress != 1 || len(st.RunIDs) != 1 || st.RunIDs[0] != "run-crash" || !strings.Contains(st.LastError, "宿主重启") {
		t.Fatalf("recovered goal state wrong: %+v", got)
	}
	if rsNow, rerr := rs.State(); rerr != nil || rsNow.Round == nil || rsNow.Round.ID != start.Round.ID {
		t.Fatalf("retryable recovery must keep the bound round open: %+v err=%v", rsNow.Round, rerr)
	}
	// 幂等：没有新的中断证据时再次恢复不得多扣一次 attempt。
	rep2 := RecoverActive(dataDir, now.Add(time.Minute))
	if rep2.Recovered != 0 || rep2.Blocked != 0 || len(rep2.Issues) != 0 {
		t.Fatalf("second recovery pass should be a no-op: %+v", rep2)
	}
	got2, _, _ := store.Active()
	if got2.Stages[0].Attempts != 2 || len(got2.Stages[0].RunIDs) != 1 || got2.NoProgress != 1 {
		t.Fatalf("recovery must be idempotent: %+v", got2.Stages[0])
	}
	// 下一次 goal check 在同一 round 内重试并完成 goal。
	svc := newRecoveryService(store, rs, root, pjDir, dataDir, "p1", "run-retry", map[string]string{"run-crash": "failed"})
	final, err := svc.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if final.Status != "done" || final.Stages[0].Status != "succeeded" || final.TotalRounds != 2 || len(final.Stages[0].Evidence) != 1 || final.Stages[0].Evidence[0] != "run-retry" {
		t.Fatalf("retry check should complete goal: %+v", final)
	}
	if rsNow, rerr := rs.State(); rerr != nil || rsNow.Round != nil || rsNow.Last == nil || rsNow.Last.ID != start.Round.ID || rsNow.Last.Outcome != "ok" {
		t.Fatalf("stage round should finish ok after retry: %+v err=%v", rsNow, rerr)
	}
	j, jerr := rs.Journal(start.Round.ID)
	if jerr != nil {
		t.Fatal(jerr)
	}
	actions := map[string]string{}
	for _, a := range j.Actions {
		if a.Kind == "run" {
			actions[a.Ref] = a.Result
		}
	}
	if actions["run-crash"] != "failed" || actions["run-retry"] != "ok" {
		t.Fatalf("journal run actions after retry wrong: %+v", actions)
	}
}

func TestRecoverActiveBlocksExhaustedAttemptsAndClosesRound(t *testing.T) {
	root, pjDir := writeGoalServiceProject(t)
	dataDir := t.TempDir() // 生产 dataDir 在项目根之外；放在根内会改变 GoalProjectDigest
	rs, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := rs.StartWithWorkflow("default", "check")
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore(dataDir, "p1")
	saveRecoveryGoal(t, store, root, recoveryWorkflowSHA(t, pjDir), start.Round.ID, start.Round.FencingToken, func(g *GoalState) {
		g.Budget.MaxRetriesPerRound = 1
		g.Stages[0].Attempts = 2
		g.TotalRounds = 2
	})
	writeRecoveryRun(t, dataDir, "p1", "run-crash-retry", start.Round.ID, root, "running", "")
	if err := rs.RecordRun("run-crash-retry", "started"); err != nil {
		t.Fatal(err)
	}
	if recovered := runstore.RecoverInterruptedRuns(dataDir); recovered != 1 {
		t.Fatalf("runstore recovery should mark 1 interrupted run, got %d", recovered)
	}
	rep := RecoverActive(dataDir, time.Now().UTC().Add(time.Minute))
	if rep.Recovered != 1 || rep.Blocked != 1 || rep.RoundsClosed != 1 || len(rep.Issues) != 0 {
		t.Fatalf("unexpected recovery report: %+v", rep)
	}
	got := readRecoveryGoal(t, store)
	if got.Status != "blocked" || !strings.Contains(got.FinishReason, "重试耗尽") || got.Stages[0].Attempts != 3 || got.TotalRounds != 3 || got.NoProgress != 1 || !strings.Contains(got.Stages[0].LastError, "宿主重启") || got.Stages[0].Status != "stopped" {
		t.Fatalf("exhausted goal state wrong: %+v", got)
	}
	if active, _, _ := store.Active(); active != nil {
		t.Fatalf("blocked goal must not be active: %+v", active)
	}
	if rsNow, rerr := rs.State(); rerr != nil || rsNow.Round != nil || rsNow.Last == nil || rsNow.Last.ID != start.Round.ID || rsNow.Last.Outcome != "failed" {
		t.Fatalf("blocked recovery should close bound round as failed: %+v err=%v", rsNow, rerr)
	}
	j, jerr := rs.Journal(start.Round.ID)
	if jerr != nil {
		t.Fatal(jerr)
	}
	foundAction := false
	for _, a := range j.Actions {
		if a.Kind == "run" && a.Ref == "run-crash-retry" {
			foundAction = true
			if a.Result != "failed" {
				t.Fatalf("reconciled run action should be failed: %+v", a)
			}
		}
	}
	if !foundAction {
		t.Fatalf("closing recovery should reconcile the interrupted run action: %+v", j.Actions)
	}
	if _, err := (&Service{Store: store, ProjectRoot: root, ProjectDir: pjDir, ActLock: &sync.Mutex{}}).Check(context.Background()); err == nil || !strings.Contains(err.Error(), "没有 running goal") {
		t.Fatalf("check after blocked recovery should report no running goal: %v", err)
	}
	if rep2 := RecoverActive(dataDir, time.Now().UTC().Add(2*time.Minute)); rep2.Recovered != 0 || rep2.Blocked != 0 {
		t.Fatalf("second recovery pass after block should be a no-op: %+v", rep2)
	}
}

func TestRecoverActiveBlocksExhaustedRoundBudget(t *testing.T) {
	root, pjDir := writeGoalServiceProject(t)
	dataDir := t.TempDir() // 生产 dataDir 在项目根之外；放在根内会改变 GoalProjectDigest
	rs, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := rs.StartWithWorkflow("default", "check")
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore(dataDir, "p1")
	saveRecoveryGoal(t, store, root, recoveryWorkflowSHA(t, pjDir), start.Round.ID, start.Round.FencingToken, func(g *GoalState) {
		g.Budget.MaxRounds = 1
	})
	writeRecoveryRun(t, dataDir, "p1", "run-budget", start.Round.ID, root, "running", "")
	if err := rs.RecordRun("run-budget", "started"); err != nil {
		t.Fatal(err)
	}
	if recovered := runstore.RecoverInterruptedRuns(dataDir); recovered != 1 {
		t.Fatalf("runstore recovery should mark 1 interrupted run, got %d", recovered)
	}
	rep := RecoverActive(dataDir, time.Now().UTC().Add(time.Minute))
	if rep.Recovered != 1 || rep.Blocked != 1 || rep.RoundsClosed != 1 {
		t.Fatalf("unexpected recovery report: %+v", rep)
	}
	got := readRecoveryGoal(t, store)
	if got.Status != "blocked" || !strings.Contains(got.FinishReason, "总轮次预算耗尽") || got.Stages[0].Attempts != 2 || got.TotalRounds != 1 {
		t.Fatalf("budget-exhausted goal state wrong: %+v", got)
	}
	if rsNow, rerr := rs.State(); rerr != nil || rsNow.Round != nil || rsNow.Last == nil || rsNow.Last.Outcome != "failed" {
		t.Fatalf("budget-exhausted recovery should close bound round: %+v err=%v", rsNow, rerr)
	}
}

func TestRecoverActiveBlocksExpiredDeadline(t *testing.T) {
	root, pjDir := writeGoalServiceProject(t)
	dataDir := t.TempDir() // 生产 dataDir 在项目根之外；放在根内会改变 GoalProjectDigest
	rs, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := rs.StartWithWorkflow("default", "check")
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore(dataDir, "p1")
	saveRecoveryGoal(t, store, root, recoveryWorkflowSHA(t, pjDir), start.Round.ID, start.Round.FencingToken, func(g *GoalState) {
		g.DeadlineAt = time.Now().UTC().Add(-time.Minute)
	})
	writeRecoveryRun(t, dataDir, "p1", "run-deadline", start.Round.ID, root, "running", "")
	if err := rs.RecordRun("run-deadline", "started"); err != nil {
		t.Fatal(err)
	}
	if recovered := runstore.RecoverInterruptedRuns(dataDir); recovered != 1 {
		t.Fatalf("runstore recovery should mark 1 interrupted run, got %d", recovered)
	}
	rep := RecoverActive(dataDir, time.Now().UTC())
	if rep.Recovered != 1 || rep.Blocked != 1 || rep.RoundsClosed != 1 {
		t.Fatalf("unexpected recovery report: %+v", rep)
	}
	got := readRecoveryGoal(t, store)
	if got.Status != "blocked" || !strings.Contains(got.FinishReason, "时间预算耗尽") || !strings.Contains(got.Stages[0].LastError, "时间预算耗尽") || !strings.Contains(got.Stages[0].LastError, "宿主重启") {
		t.Fatalf("deadline-expired goal state wrong: %+v", got)
	}
	if rsNow, rerr := rs.State(); rerr != nil || rsNow.Round != nil || rsNow.Last == nil || rsNow.Last.Outcome != "failed" {
		t.Fatalf("deadline-expired recovery should close bound round: %+v err=%v", rsNow, rerr)
	}
}

func TestRecoverActiveClearsStaleClosedRoundForFreshRetry(t *testing.T) {
	root, pjDir := writeGoalServiceProject(t)
	dataDir := t.TempDir() // 生产 dataDir 在项目根之外；放在根内会改变 GoalProjectDigest
	rs, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := rs.StartWithWorkflow("default", "check")
	if err != nil {
		t.Fatal(err)
	}
	// 模拟绑定 round 已被结束（例如人工 abort），但 goal 阶段状态未落盘。
	if _, err := rs.FinishWithHandoff(start.Round.ID, "failed", "manual abort before crash", start.Round.FencingToken, round.Handoff{}); err != nil {
		t.Fatal(err)
	}
	store := NewStore(dataDir, "p1")
	saveRecoveryGoal(t, store, root, recoveryWorkflowSHA(t, pjDir), start.Round.ID, start.Round.FencingToken, nil)
	rep := RecoverActive(dataDir, time.Now().UTC().Add(time.Minute))
	if rep.Recovered != 1 || rep.Blocked != 0 || rep.RoundsClosed != 0 || len(rep.Issues) != 0 {
		t.Fatalf("unexpected recovery report: %+v", rep)
	}
	got, _, _ := store.Active()
	if got == nil || got.Status != "running" || got.Stages[0].RoundID != "" || got.Stages[0].RoundFencing != 0 || got.Stages[0].Attempts != 2 || !strings.Contains(got.Stages[0].LastError, "已结束") {
		t.Fatalf("stale closed round should clear binding for retry: %+v", got)
	}
	// 下一次 goal check 必须先开新 round 再执行，且预算只计一次。
	svc := newRecoveryService(store, rs, root, pjDir, dataDir, "p1", "run-fresh", nil)
	final, err := svc.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if final.Status != "done" || final.Stages[0].Status != "succeeded" || final.Stages[0].RoundID == "" || final.Stages[0].RoundID == start.Round.ID || final.TotalRounds != 2 || len(final.Stages[0].RoundIDs) != 2 {
		t.Fatalf("fresh retry round should complete goal with coherent budget: %+v", final)
	}
	if rsNow, rerr := rs.State(); rerr != nil || rsNow.Round != nil || rsNow.Last == nil || rsNow.Last.ID != final.Stages[0].RoundID || rsNow.Last.Outcome != "ok" {
		t.Fatalf("fresh retry round should finish ok: %+v err=%v", rsNow, rerr)
	}
}

func TestRecoverActiveAccountsMissingRunRecord(t *testing.T) {
	root, pjDir := writeGoalServiceProject(t)
	dataDir := t.TempDir() // 生产 dataDir 在项目根之外；放在根内会改变 GoalProjectDigest
	rs, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := rs.StartWithWorkflow("default", "check")
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore(dataDir, "p1")
	saveRecoveryGoal(t, store, root, recoveryWorkflowSHA(t, pjDir), start.Round.ID, start.Round.FencingToken, nil)
	// journal 登记了 run，但 run.json 缺失（崩溃窗口/缓存淘汰）：按中断失败对账。
	if err := rs.RecordRun("run-ghost", "started"); err != nil {
		t.Fatal(err)
	}
	rep := RecoverActive(dataDir, time.Now().UTC().Add(time.Minute))
	if rep.Recovered != 1 || rep.Blocked != 0 || rep.RoundsClosed != 0 || len(rep.Issues) != 0 {
		t.Fatalf("unexpected recovery report: %+v", rep)
	}
	got, _, _ := store.Active()
	if got == nil {
		t.Fatal("missing run should not block a retryable goal")
	}
	st := got.Stages[0]
	if st.Attempts != 2 || len(st.RunIDs) != 1 || st.RunIDs[0] != "run-ghost" || !strings.Contains(st.LastError, "缺失") || !strings.Contains(st.LastError, "宿主重启") {
		t.Fatalf("missing run should be accounted as interrupted: %+v", st)
	}
}

func TestRecoverActiveNoRunningGoalIsIdempotent(t *testing.T) {
	dataDir := t.TempDir()
	rep := RecoverActive(dataDir, time.Now().UTC())
	if rep.Recovered != 0 || rep.Blocked != 0 || rep.Scanned != 0 || len(rep.Issues) != 0 {
		t.Fatalf("empty dataDir should be a clean no-op: %+v", rep)
	}
	store := NewStore(dataDir, "p1")
	now := time.Now().UTC()
	if err := store.Save(&GoalState{SchemaVersion: "twc-goal/v1", ID: "done-goal", Goal: "done", Status: "done", UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	// waiting_human 没有写入方，已从 active 查询移除；残留文件不得被当成 active 或触发恢复。
	if err := store.Save(&GoalState{SchemaVersion: "twc-goal/v1", ID: "waiting-legacy", Goal: "legacy", Status: "waiting_human", UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if active, _, err := store.Active(); err != nil || active != nil {
		t.Fatalf("terminal/waiting_human goals must not be active: %+v err=%v", active, err)
	}
	beforeDone, _ := os.ReadFile(store.Path("done-goal"))
	beforeWaiting, _ := os.ReadFile(store.Path("waiting-legacy"))
	rep = RecoverActive(dataDir, now.Add(time.Minute))
	if rep.Recovered != 0 || rep.Blocked != 0 || rep.Scanned != 0 || len(rep.Issues) != 0 {
		t.Fatalf("no running goal should be a clean no-op: %+v", rep)
	}
	if after, _ := os.ReadFile(store.Path("done-goal")); string(after) != string(beforeDone) {
		t.Fatal("terminal goal file must not be rewritten by recovery")
	}
	if after, _ := os.ReadFile(store.Path("waiting-legacy")); string(after) != string(beforeWaiting) {
		t.Fatal("legacy waiting_human goal file must not be rewritten by recovery")
	}
}

func TestRecoverActiveScansMultipleProjectsIndependently(t *testing.T) {
	dataDir := t.TempDir()
	rootA, pjA := writeGoalServiceProject(t)
	rootB, pjB := writeGoalServiceProject(t)
	rsA, err := round.OpenStore(rootA, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	startA, err := rsA.StartWithWorkflow("default", "check")
	if err != nil {
		t.Fatal(err)
	}
	rsB, err := round.OpenStore(rootB, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	startB, err := rsB.StartWithWorkflow("default", "check")
	if err != nil {
		t.Fatal(err)
	}
	storeA, storeB := NewStore(dataDir, "p1"), NewStore(dataDir, "p2")
	saveRecoveryGoal(t, storeA, rootA, recoveryWorkflowSHA(t, pjA), startA.Round.ID, startA.Round.FencingToken, nil)
	saveRecoveryGoal(t, storeB, rootB, recoveryWorkflowSHA(t, pjB), startB.Round.ID, startB.Round.FencingToken, nil)
	// 只有 p1 有中断 run；p2 只是正常进行中的 goal（例如刚 start 还没跑 run），不应被恢复改动。
	writeRecoveryRun(t, dataDir, "p1", "run-crash-a", startA.Round.ID, rootA, "running", "")
	if err := rsA.RecordRun("run-crash-a", "started"); err != nil {
		t.Fatal(err)
	}
	if recovered := runstore.RecoverInterruptedRuns(dataDir); recovered != 1 {
		t.Fatalf("runstore recovery should mark 1 interrupted run, got %d", recovered)
	}
	rep := RecoverActive(dataDir, time.Now().UTC().Add(time.Minute))
	if rep.Scanned != 2 || rep.Recovered != 1 || rep.Blocked != 0 || rep.RoundsClosed != 0 || len(rep.Issues) != 0 {
		t.Fatalf("multi-project recovery report wrong: %+v", rep)
	}
	gotA, _, _ := storeA.Active()
	if gotA == nil || gotA.Stages[0].Attempts != 2 || len(gotA.Stages[0].RunIDs) != 1 || !strings.Contains(gotA.Stages[0].LastError, "宿主重启") {
		t.Fatalf("p1 goal should be reconciled: %+v", gotA)
	}
	gotB, _, _ := storeB.Active()
	if gotB == nil || gotB.Stages[0].Attempts != 1 || len(gotB.Stages[0].RunIDs) != 0 || gotB.Stages[0].LastError != "" || gotB.NoProgress != 0 || gotB.TotalRounds != 1 {
		t.Fatalf("p2 goal must stay untouched: %+v", gotB)
	}
	if rsNow, rerr := rsB.State(); rerr != nil || rsNow.Round == nil || rsNow.Round.ID != startB.Round.ID {
		t.Fatalf("p2 active round must stay open: %+v err=%v", rsNow.Round, rerr)
	}
	rep2 := RecoverActive(dataDir, time.Now().UTC().Add(2*time.Minute))
	if rep2.Recovered != 0 || rep2.Blocked != 0 || rep2.Scanned != 2 {
		t.Fatalf("second multi-project recovery pass should be a no-op: %+v", rep2)
	}
}
