package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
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
