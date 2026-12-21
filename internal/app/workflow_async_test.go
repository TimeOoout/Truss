package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/httpapi"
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
	id := projectIDFor(filepath.Join(proj, "truss.project"))
	roundDir := filepath.Join(data, "projects", id)
	if err := os.MkdirAll(roundDir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"round":{"id":"r1","status":"started","fencingToken":7,"leaseExpiresAt":"` +
		time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano) + `"}}`
	if err := os.WriteFile(filepath.Join(roundDir, "rounds.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := httpapi.WithRoundCredentials(context.Background(), httpapi.RoundCredentials{RoundID: "r1", Fencing: 7})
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
}
