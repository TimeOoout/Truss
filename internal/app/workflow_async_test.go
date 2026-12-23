package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/twc/round"
)

// CR-321: a millisecond-fast builtin workflow must not race errCh(nil) against getRun.
func TestCR321AsyncFastWorkflowReturnsRunID(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	store, err := round.OpenStore(proj, data)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.Start("check")
	if err != nil {
		t.Fatal(err)
	}
	ctx := httpapi.WithRoundCredentials(context.Background(), httpapi.RoundCredentials{RoundID: start.Round.ID, Fencing: start.Round.FencingToken})
	for i := 0; i < 20; i++ {
		res, err := st.startProjectWorkflowAsync(ctx, proj, "default")
		if err != nil {
			t.Fatalf("iteration %d: async fast workflow returned error: %v", i, err)
		}
		m, ok := res.(map[string]any)
		if !ok {
			t.Fatalf("unexpected result %#v", res)
		}
		runID, _ := m["runId"].(string)
		if runID == "" {
			t.Fatalf("missing runId: %#v", m)
		}
		if _, err := st.getRun(runID); err != nil {
			t.Fatalf("run %s missing: %v", runID, err)
		}
	}
	// startProjectWorkflowAsync returns as soon as the first run.json is visible;
	// wait for all background runs to unregister before TempDir cleanup removes data.
	deadline := time.Now().Add(10 * time.Second)
	for len(st.preserveRunIDs()) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("async workflow runs did not settle before test cleanup")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
