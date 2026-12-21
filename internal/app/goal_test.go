package app

import (
	"context"
	"os"
	"path/filepath"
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
