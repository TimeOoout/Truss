package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/round"
)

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
	round.SetDataDir(data)
	defer round.SetDataDir("")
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
	actPath := filepath.Join(data, "projects", projectIDFor(filepath.Join(proj, "truss.project")), "activity.json")
	if raw, aerr := os.ReadFile(actPath); aerr != nil || !strings.Contains(string(raw), g.Stages[0].RoundID) {
		t.Fatalf("goal start should publish activity immediately: %v %s", aerr, raw)
	}
	if _, err := os.Stat(st.goalPath(&projectContext{ID: projectIDFor(filepath.Join(proj, "truss.project"))}, g.ID)); err != nil {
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
	if rs, rerr := round.ReadState(proj); rerr != nil || rs.Round != nil {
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
	round.SetDataDir(data)
	defer round.SetDataDir("")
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

func TestGoalProjectDigestChangesAndExcludesTruss(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	d1 := goalProjectDigest(root)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	d2 := goalProjectDigest(root)
	if d1 == d2 {
		t.Fatal("digest should change when project file changes")
	}
	if err := os.MkdirAll(filepath.Join(root, ".truss"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".truss", "state"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if d3 := goalProjectDigest(root); d3 != d2 {
		t.Fatal(".truss should be excluded from project digest")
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
	round.SetDataDir(data)
	defer round.SetDataDir("")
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
	round.SetDataDir(data)
	defer round.SetDataDir("")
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
	round.SetDataDir(data)
	defer round.SetDataDir("")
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
	round.SetDataDir(data)
	defer round.SetDataDir("")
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
	round.SetDataDir(data)
	defer round.SetDataDir("")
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
	round.SetDataDir(data)
	defer round.SetDataDir("")
	rootStack := st.rootStack()
	rootStack.activeIDsMu.Lock()
	rootStack.activeProjects = map[string]int{canonicalProjectDir(proj): 1}
	rootStack.activeIDsMu.Unlock()
	defer func() {
		rootStack.activeIDsMu.Lock()
		delete(rootStack.activeProjects, canonicalProjectDir(proj))
		rootStack.activeIDsMu.Unlock()
	}()
	_, err := st.projectGoalAction(context.Background(), "start", map[string]any{"dir": proj, "goal": "blocked by run", "template": "dev"})
	if err == nil || !strings.Contains(err.Error(), "活动 run") {
		t.Fatalf("goal start must be rejected while a run is active: %v", err)
	}
	if rs, rerr := round.ReadState(proj); rerr != nil || rs.Round != nil {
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
	round.SetDataDir(data)
	defer round.SetDataDir("")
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
	round.SetDataDir(data)
	defer round.SetDataDir("")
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
	round.SetDataDir(data)
	defer round.SetDataDir("")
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
	if rs, rerr := round.ReadState(proj); rerr != nil || rs.Round != nil {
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
	round.SetDataDir(data)
	defer round.SetDataDir("")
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
