package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/services/goalservice"
	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/round"
)

func goalTestRoundState(st *stack, root string) (round.State, error) {
	store, err := round.OpenStore(root, st.dataDir)
	if err != nil {
		return round.State{}, err
	}
	return store.State()
}

func TestGoalStateStartStatusContextAbort(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	ctx := context.Background()
	payload := map[string]any{
		"dir": proj, "goal": "make it done", "stages": []any{
			map[string]any{"id": "dev", "workflow": "default", "acceptanceNodes": []any{"check"}},
		},
	}
	raw, err := st.projectGoalAction(ctx, "start", payload)
	if err != nil {
		t.Fatal(err)
	}
	g, ok := raw.(*GoalState)
	if !ok || g.Status != "running" || len(g.Stages) != 1 || g.Budget.MaxRounds != 15 || g.Budget.TimeBudgetMinutes != 240 {
		t.Fatalf("unexpected goal: %#v", raw)
	}
	if g.Stages[0].RoundID == "" || g.Stages[0].RoundFencing == 0 || g.Stages[0].RoundNode != "check" {
		t.Fatalf("stage should auto-start round: %#v", g.Stages[0])
	}
	actPath := filepath.Join(data, "projects", host.ProjectIDFor(filepath.Join(proj, "truss.project")), "activity.json")
	if raw, aerr := os.ReadFile(actPath); aerr != nil || !strings.Contains(string(raw), g.Stages[0].RoundID) {
		t.Fatalf("goal start should publish activity immediately: %v %s", aerr, raw)
	}
	if _, err := os.Stat(st.goalPath(&projectContext{ID: host.ProjectIDFor(filepath.Join(proj, "truss.project"))}, g.ID)); err != nil {
		t.Fatalf("goal file not persisted: %v", err)
	}
	if _, err := st.projectGoalAction(ctx, "start", payload); err == nil {
		t.Fatal("second active goal should be rejected")
	}
	if got, err := st.projectGoalAction(ctx, "context", map[string]any{"dir": proj}); err != nil {
		t.Fatal(err)
	} else if m, ok := got.(map[string]any); !ok || m["goalId"] != g.ID || m["stageId"] != "dev" {
		t.Fatalf("context wrong: %#v", got)
	}
	if got, err := st.projectGoalAction(ctx, "abort", map[string]any{"dir": proj, "reason": "test"}); err != nil {
		t.Fatal(err)
	} else if g2, ok := got.(*GoalState); !ok || g2.Status != "aborted" {
		t.Fatalf("abort wrong: %#v", got)
	}
	if rs, rerr := goalTestRoundState(st, proj); rerr != nil || rs.Round != nil {
		t.Fatalf("abort must close active stage round: %#v err=%v", rs.Round, rerr)
	}
	if got, err := st.projectGoalAction(ctx, "start", payload); err != nil {
		t.Fatalf("new goal after abort should start: %v", err)
	} else if g3 := got.(*GoalState); g3.Status != "running" || g3.Stages[0].RoundID == "" {
		t.Fatalf("new goal after abort wrong: %#v", got)
	}
}

func TestGoalCheckRunsAcceptanceAndCompletes(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	ctx := context.Background()
	payload := map[string]any{
		"dir": proj, "goal": "make it done", "stages": []any{
			map[string]any{"id": "dev", "workflow": "default", "acceptanceNodes": []any{"check"}},
		},
	}
	if _, err := st.projectGoalAction(ctx, "start", payload); err != nil {
		t.Fatal(err)
	}
	raw, err := st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g, ok := raw.(*GoalState)
	if !ok || g.Status != "done" || g.Stages[0].Status != "succeeded" || len(g.Stages[0].Evidence) == 0 {
		t.Fatalf("goal check should complete stage/goal: %#v", raw)
	}
}

func TestGoalTemplateDevStage(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	raw, err := st.projectGoalAction(context.Background(), "start", map[string]any{"dir": proj, "goal": "template dev", "template": "dev"})
	if err != nil {
		t.Fatal(err)
	}
	g, ok := raw.(*GoalState)
	if !ok || len(g.Stages) != 1 || g.Stages[0].ID != "dev" || g.Stages[0].WorkflowID != "default" || g.Stages[0].RoundID == "" {
		t.Fatalf("template dev stage wrong: %#v", raw)
	}
}

func TestGoalTemplateMultipleStages(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	raw, err := st.projectGoalAction(context.Background(), "start", map[string]any{"dir": proj, "goal": "multi template", "template": "dev,test"})
	if err != nil {
		t.Fatal(err)
	}
	g := raw.(*GoalState)
	if len(g.Stages) != 2 || g.Stages[0].ID != "dev" || g.Stages[1].ID != "test" || g.Stages[1].WorkflowID != "default" || g.Stages[0].RoundID == "" {
		t.Fatalf("multi template wrong: %#v", g.Stages)
	}
}

func TestGoalCheckAdvancesAcrossTwoStageRounds(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	for _, id := range []string{"dev", "test"} {
		writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", id+".json"),
			`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	}
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	ctx := context.Background()
	payload := map[string]any{
		"dir": proj, "goal": "two stages", "stages": []any{
			map[string]any{"id": "dev", "workflow": "dev"},
			map[string]any{"id": "test", "workflow": "test"},
		},
	}
	startRaw, err := st.projectGoalAction(ctx, "start", payload)
	if err != nil {
		t.Fatal(err)
	}
	g0 := startRaw.(*GoalState)
	if len(g0.Stages) != 2 || g0.Stages[0].RoundID == "" || g0.Stages[1].RoundID != "" {
		t.Fatalf("initial stage rounds wrong: %#v", g0)
	}
	first, err := st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g1 := first.(*GoalState)
	if g1.CurrentStage != 1 || g1.Stages[0].Status != "succeeded" || g1.Stages[1].Status != "running" || g1.Stages[1].RoundID == "" || g1.Stages[0].RoundID == g1.Stages[1].RoundID || g1.TotalRounds != 2 {
		t.Fatalf("advance to stage 2 wrong: %#v", g1)
	}
	second, err := st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g2 := second.(*GoalState)
	if g2.Status != "done" || g2.Stages[1].Status != "succeeded" {
		t.Fatalf("two-stage goal should be done: %#v", g2)
	}
}

func TestGoalCheckFailureNoProgressBlocks(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"fail","builtin":"no-such-builtin"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	ctx := context.Background()
	payload := map[string]any{"dir": proj, "goal": "fail goal", "stages": []any{map[string]any{"id": "dev", "workflow": "default"}}}
	if _, err := st.projectGoalAction(ctx, "start", payload); err != nil {
		t.Fatal(err)
	}
	raw, err := st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g := raw.(*GoalState)
	if g.NoProgress != 1 || g.Stages[0].LastError == "" {
		t.Fatalf("first failure should count noProgress=1: %#v", g)
	}
	raw, err = st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g = raw.(*GoalState)
	if g.Status != "blocked" || g.NoProgress < 2 {
		t.Fatalf("second no-progress failure should block goal: %#v", g)
	}
}

func TestGoalCheckRejectsChangedWorkflowSnapshot(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	wf := filepath.Join(proj, "truss.project", "workflows", "default.json")
	writeTestFile(t, wf, `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	ctx := context.Background()
	if _, err := st.projectGoalAction(ctx, "start", map[string]any{"dir": proj, "goal": "sha lock", "template": "dev"}); err != nil {
		t.Fatal(err)
	}
	// Change the referenced workflow after goal start; running it would violate the locked snapshot.
	writeTestFile(t, wf, `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"},{"id":"other","builtin":"project-check"}]}`)
	raw, err := st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g := raw.(*GoalState)
	if g.Status != "blocked" || !strings.Contains(g.Stages[0].LastError, "sha256") || len(g.Stages[0].RunIDs) != 0 {
		t.Fatalf("changed workflow should be rejected without running: %#v", g)
	}
}

func TestGoalStartRejectedWhileActiveRun(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	rootStack := st.rootStack()
	rootStack.runState.AddRootRun("goal-active", host.CanonicalProjectDir(proj))
	defer func() {
		rootStack.runState.RemoveRootRun("goal-active", host.CanonicalProjectDir(proj))
	}()
	_, err := st.projectGoalAction(context.Background(), "start", map[string]any{"dir": proj, "goal": "blocked by run", "template": "dev"})
	if err == nil || !strings.Contains(err.Error(), "活动 run") {
		t.Fatalf("goal start must be rejected while a run is active: %v", err)
	}
	if rs, rerr := goalTestRoundState(st, proj); rerr != nil || rs.Round != nil {
		t.Fatalf("rejected goal start must not create a round: %#v err=%v", rs.Round, rerr)
	}
}

func TestGoalCheckSkippedAcceptanceNodeDoesNotAdvance(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"no-such-builtin","onFailure":"skip"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	ctx := context.Background()
	if _, err := st.projectGoalAction(ctx, "start", map[string]any{"dir": proj, "goal": "skip should fail", "template": "dev"}); err != nil {
		t.Fatal(err)
	}
	raw, err := st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g := raw.(*GoalState)
	if g.Status == "done" || g.Stages[0].Status == "succeeded" || !strings.Contains(g.Stages[0].LastError, "验收节点") || len(g.Stages[0].Evidence) != 0 {
		t.Fatalf("skipped acceptance node must not pass goal: %#v", g)
	}
}

func TestGoalTotalRoundsBudgetCountsRetryAttempt(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"no-such-builtin"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	ctx := context.Background()
	if _, err := st.projectGoalAction(ctx, "start", map[string]any{
		"dir": proj, "goal": "budget boundary", "template": "dev",
		"budget": map[string]any{"maxRounds": 1},
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g := raw.(*GoalState)
	if g.Status != "blocked" || !strings.Contains(g.FinishReason, "总轮次预算耗尽") || g.TotalRounds != 1 {
		t.Fatalf("maxRounds=1 retry attempt should block: %#v", g)
	}
}

func TestGoalMaxRoundsBlocksSuccessfulStageAdvance(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	for _, id := range []string{"dev", "test"} {
		writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", id+".json"),
			`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	}
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	ctx := context.Background()
	if _, err := st.projectGoalAction(ctx, "start", map[string]any{
		"dir": proj, "goal": "success cap", "stages": []any{
			map[string]any{"id": "dev", "workflow": "dev"},
			map[string]any{"id": "test", "workflow": "test"},
		},
		"budget": map[string]any{"maxRounds": 1},
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g := raw.(*GoalState)
	if g.Status != "blocked" || !strings.Contains(g.FinishReason, "总轮次预算耗尽") || g.CurrentStage != 0 || g.TotalRounds != 1 || g.Stages[1].RoundID != "" {
		t.Fatalf("successful advance must respect MaxRounds=1: %#v", g)
	}
	if rs, rerr := goalTestRoundState(st, proj); rerr != nil || rs.Round != nil {
		t.Fatalf("no next round should be active after budget block: %#v err=%v", rs.Round, rerr)
	}
}

func TestGoalMaxRoundsExactLastStageCanCompleteDone(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	for _, id := range []string{"dev", "test"} {
		writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", id+".json"),
			`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	}
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	ctx := context.Background()
	if _, err := st.projectGoalAction(ctx, "start", map[string]any{
		"dir": proj, "goal": "exact cap", "stages": []any{
			map[string]any{"id": "dev", "workflow": "dev"},
			map[string]any{"id": "test", "workflow": "test"},
		},
		"budget": map[string]any{"maxRounds": 2},
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g := raw.(*GoalState)
	if g.Status != "running" || g.CurrentStage != 1 || g.TotalRounds != 2 || g.Stages[1].RoundID == "" {
		t.Fatalf("maxRounds=2 should allow stage2 to start: %#v", g)
	}
	raw, err = st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g = raw.(*GoalState)
	if g.Status != "done" || g.TotalRounds != 2 || g.FinishReason != "all stages accepted" {
		t.Fatalf("last stage completing at exact maxRounds should be done: %#v", g)
	}
}

// TestGoalCrashRecoveryReconcilesInterruptedRunAndCheckRetries 模拟宿主在 goal stage run 执行中崩溃：
// runstore 先把中断 run 标 failed，goalservice.RecoverActive 再对账 goal，随后 status/check 行为一致。
func TestGoalCrashRecoveryReconcilesInterruptedRunAndCheckRetries(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	ctx := context.Background()
	startRaw, err := st.projectGoalAction(ctx, "start", map[string]any{
		"dir": proj, "goal": "crash recovery", "stages": []any{
			map[string]any{"id": "dev", "workflow": "default", "acceptanceNodes": []any{"check"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	g0 := startRaw.(*GoalState)
	roundID := g0.Stages[0].RoundID
	if roundID == "" {
		t.Fatal("goal start should auto-start a stage round")
	}
	projectID := host.ProjectIDFor(filepath.Join(proj, "truss.project"))
	// 崩溃前：run 已登记到 round journal 且 run.json 停在 running。
	runID := "run-crash-app"
	rs, err := round.OpenStore(proj, data)
	if err != nil {
		t.Fatal(err)
	}
	if err := rs.RecordRun(runID, "started"); err != nil {
		t.Fatal(err)
	}
	if err := (runstore.Store{RunsDir: runstore.ProjectRunsDir(data, projectID)}).Save(runstore.Record{
		RunID: runID, RoundID: roundID, ProjectRoot: proj, Status: "running", StartedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	// 宿主启动恢复顺序：先 run，再 goal。
	if recovered := runstore.RecoverInterruptedRuns(data); recovered != 1 {
		t.Fatalf("interrupted runs recovered=%d want 1", recovered)
	}
	now := time.Now().UTC()
	rep := goalservice.RecoverActive(data, now.Add(time.Minute))
	if rep.Recovered != 1 || rep.Blocked != 0 || rep.RoundsClosed != 0 || len(rep.Issues) != 0 {
		t.Fatalf("unexpected goal recovery report: %+v", rep)
	}
	// status 显示 running，并带上对账后的 Attempts/RunIDs/LastError。
	statusRaw, err := st.projectGoalAction(ctx, "status", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	statusMap, ok := statusRaw.(map[string]any)
	if !ok || statusMap["active"] != true {
		t.Fatalf("expected active goal status after recovery: %#v", statusRaw)
	}
	g1, ok := statusMap["goal"].(*GoalState)
	if !ok {
		t.Fatalf("unexpected goal payload: %#v", statusMap["goal"])
	}
	stg := g1.Stages[0]
	if g1.Status != "running" || stg.Attempts != 2 || g1.TotalRounds != 1 || g1.NoProgress != 1 || len(stg.RunIDs) != 1 || stg.RunIDs[0] != runID || !strings.Contains(stg.LastError, "宿主重启") {
		t.Fatalf("recovered app goal state wrong: %+v", g1)
	}
	if rsNow, rerr := goalTestRoundState(st, proj); rerr != nil || rsNow.Round == nil || rsNow.Round.ID != roundID {
		t.Fatalf("retryable crash should keep stage round open: %+v err=%v", rsNow.Round, rerr)
	}
	// 再次启动恢复不得重复扣 attempt。
	if rep2 := goalservice.RecoverActive(data, now.Add(2*time.Minute)); rep2.Recovered != 0 || rep2.Blocked != 0 {
		t.Fatalf("second recovery pass should be a no-op: %+v", rep2)
	}
	// 下一次 goal check 在同一 round 内重试并完成 goal。
	checkRaw, err := st.projectGoalAction(ctx, "check", map[string]any{"dir": proj})
	if err != nil {
		t.Fatal(err)
	}
	g2 := checkRaw.(*GoalState)
	if g2.Status != "done" || g2.Stages[0].Status != "succeeded" || len(g2.Stages[0].Evidence) != 1 || g2.TotalRounds != 2 {
		t.Fatalf("goal check after recovery should complete: %+v", g2)
	}
	if rsNow, rerr := goalTestRoundState(st, proj); rerr != nil || rsNow.Round != nil || rsNow.Last == nil || rsNow.Last.ID != roundID || rsNow.Last.Outcome != "ok" {
		t.Fatalf("stage round should finish ok after retry: %+v err=%v", rsNow, rerr)
	}
	j, jerr := rs.Journal(roundID)
	if jerr != nil {
		t.Fatal(jerr)
	}
	actions := map[string]string{}
	for _, a := range j.Actions {
		if a.Kind == "run" {
			actions[a.Ref] = a.Result
		}
	}
	if actions[runID] != "failed" || actions[g2.Stages[0].Evidence[0]] != "ok" {
		t.Fatalf("journal run actions wrong after retry: %+v", actions)
	}
}

// TestGoalCrashRecoveryBlocksExhaustedGoalAndClosesRound 验证重试耗尽时恢复直接 blocked 并以 failed 收口 round。
func TestGoalCrashRecoveryBlocksExhaustedGoalAndClosesRound(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	ctx := context.Background()
	startRaw, err := st.projectGoalAction(ctx, "start", map[string]any{
		"dir": proj, "goal": "exhausted recovery", "budget": map[string]any{"maxRetriesPerRound": 1},
		"stages": []any{map[string]any{"id": "dev", "workflow": "default", "acceptanceNodes": []any{"check"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	g0 := startRaw.(*GoalState)
	roundID := g0.Stages[0].RoundID
	projectID := host.ProjectIDFor(filepath.Join(proj, "truss.project"))
	// 模拟 retry 已在执行中时崩溃：stage 已记过一次失败 attempt。
	goalStore := goalservice.NewStore(data, projectID)
	cur, _, aerr := goalStore.Active()
	if aerr != nil || cur == nil {
		t.Fatalf("active goal missing: %+v err=%v", cur, aerr)
	}
	cur.Stages[0].Attempts = 2
	cur.TotalRounds = 2
	if err := goalStore.Save(cur); err != nil {
		t.Fatal(err)
	}
	runID := "run-retry-crash"
	rs, err := round.OpenStore(proj, data)
	if err != nil {
		t.Fatal(err)
	}
	if err := rs.RecordRun(runID, "started"); err != nil {
		t.Fatal(err)
	}
	if err := (runstore.Store{RunsDir: runstore.ProjectRunsDir(data, projectID)}).Save(runstore.Record{
		RunID: runID, RoundID: roundID, ProjectRoot: proj, Status: "running", StartedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if recovered := runstore.RecoverInterruptedRuns(data); recovered != 1 {
		t.Fatalf("interrupted runs recovered=%d want 1", recovered)
	}
	rep := goalservice.RecoverActive(data, time.Now().UTC().Add(time.Minute))
	if rep.Recovered != 1 || rep.Blocked != 1 || rep.RoundsClosed != 1 || len(rep.Issues) != 0 {
		t.Fatalf("unexpected recovery report: %+v", rep)
	}
	raw, rerr := os.ReadFile(goalStore.Path(cur.ID))
	var persisted GoalState
	if rerr != nil || json.Unmarshal(raw, &persisted) != nil {
		t.Fatalf("cannot read persisted goal: %v", rerr)
	}
	if persisted.Status != "blocked" || !strings.Contains(persisted.FinishReason, "重试耗尽") || persisted.Stages[0].Attempts != 3 || persisted.Stages[0].Status != "stopped" || !strings.Contains(persisted.Stages[0].LastError, "宿主重启") {
		t.Fatalf("exhausted recovery goal state wrong: %+v", persisted)
	}
	if rsNow, rerr := goalTestRoundState(st, proj); rerr != nil || rsNow.Round != nil || rsNow.Last == nil || rsNow.Last.ID != roundID || rsNow.Last.Outcome != "failed" {
		t.Fatalf("blocked recovery should close the bound round as failed: %+v err=%v", rsNow, rerr)
	}
	if statusRaw, err := st.projectGoalAction(ctx, "status", map[string]any{"dir": proj}); err != nil {
		t.Fatal(err)
	} else if m, ok := statusRaw.(map[string]any); !ok || m["active"] != false {
		t.Fatalf("blocked recovered goal should not be active: %#v", statusRaw)
	}
	if _, err := st.projectGoalAction(ctx, "check", map[string]any{"dir": proj}); err == nil || !strings.Contains(err.Error(), "没有 running goal") {
		t.Fatalf("goal check after blocked recovery should report no running goal: %v", err)
	}
}
