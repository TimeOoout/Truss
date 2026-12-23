// 本文件（service_test.go）：goalservice 阶段推进/预算的独立测试（假 round/run 端口，不启动 Host HTTP）。
//
// truss: v2.5.8-alpha

package goalservice

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/workflow"
)

func writeGoalServiceProject(t *testing.T) (root, pjDir string) {
	t.Helper()
	root = t.TempDir()
	pjDir = filepath.Join(root, "truss.project")
	if err := os.MkdirAll(filepath.Join(pjDir, "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pjDir, "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pjDir, "workflows", "default.json"), []byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, pjDir
}

func newFakeGoalService(root, pjDir string) (*Service, *[]FinishRoundRequest, *int) {
	started := 0
	var mu sync.Mutex
	var finishes []FinishRoundRequest
	finished := map[string]bool{}
	published := 0
	svc := &Service{
		Store:       NewStore(filepath.Join(root, "data"), "p1"),
		ProjectRoot: root,
		ProjectDir:  pjDir,
		ActLock:     &sync.Mutex{},
		StartRound: func(workflow, node string) (RoundRef, error) {
			mu.Lock()
			defer mu.Unlock()
			started++
			return RoundRef{ID: fmt.Sprintf("round-%d", started), Fencing: uint64(started)}, nil
		},
		FinishRound: func(req FinishRoundRequest) error {
			mu.Lock()
			defer mu.Unlock()
			if finished[req.RoundID] {
				return fmt.Errorf("没有进行中的 round")
			}
			finished[req.RoundID] = true
			finishes = append(finishes, req)
			return nil
		},
		RunStage: func(context.Context, RunStageRequest) StageRunResult {
			return StageRunResult{RunID: "run-1", Record: runstore.Record{
				RunID: "run-1", Status: "succeeded", StartedAt: time.Now(),
				Result: &workflow.Result{Steps: []workflow.StepResult{{ID: "check", Status: "ok"}}},
			}}
		},
		PublishActivity: func() { published++ },
	}
	return svc, &finishes, &published
}

func TestServiceStartAndCheckCompletesWithoutHost(t *testing.T) {
	root, pjDir := writeGoalServiceProject(t)
	svc, finishes, published := newFakeGoalService(root, pjDir)
	g, err := svc.Start(map[string]any{"goal": "unit goal", "stages": []any{
		map[string]any{"id": "dev", "workflow": "default", "acceptanceNodes": []any{"check"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if g.Status != "running" || g.Stages[0].RoundID != "round-1" {
		t.Fatalf("unexpected started goal: %#v", g)
	}
	got, err := svc.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "done" || got.Stages[0].Status != "succeeded" || len(got.Stages[0].Evidence) != 1 || got.Stages[0].RunIDs[0] != "run-1" {
		t.Fatalf("unexpected checked goal: %#v", got)
	}
	if len(*finishes) == 0 || (*finishes)[0].Outcome != "ok" {
		t.Fatalf("stage round should finish ok: %#v", *finishes)
	}
	if *published == 0 {
		t.Fatal("PublishActivity port was not called")
	}
}

func TestServiceCheckMaxRoundsBlocksSuccessfulStageAdvance(t *testing.T) {
	root, pjDir := writeGoalServiceProject(t)
	svc, _, _ := newFakeGoalService(root, pjDir)
	g, err := svc.Start(map[string]any{
		"goal": "two stages", "budget": map[string]any{"maxRounds": 1},
		"stages": []any{
			map[string]any{"id": "dev", "workflow": "default"},
			map[string]any{"id": "test", "workflow": "default"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "blocked" || !strings.Contains(got.FinishReason, "总轮次预算耗尽") || got.CurrentStage != 0 || got.TotalRounds != 1 || got.Stages[1].RoundID != "" {
		t.Fatalf("maxRounds=1 should block stage advance: %#v", got)
	}
	if g.Stages[1].RoundID != "" || g.CurrentStage != 0 {
		t.Fatalf("start snapshot mutated unexpectedly: %#v", g)
	}
}
