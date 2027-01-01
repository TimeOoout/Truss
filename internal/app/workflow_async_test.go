package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/twc/project"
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
	ctx := httpapi.WithRoundCredentials(context.Background(), httpapi.RoundCredentials{RoundID: start.Round.ID, Fencing: start.Round.FencingToken, Workflow: "default"})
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

func TestCR371AsyncStartPersistsStartingPlaceholderWithMainStackWiring(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	data := filepath.Join(root, "data")
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data // production main stack: runsDir intentionally left empty
	rawSpec, err := os.ReadFile(filepath.Join(proj, "truss.project", "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	spec, vs := project.ParseProjectSpec(rawSpec)
	if spec == nil {
		t.Fatalf("parse spec: %v", vs)
	}
	pc, err := st.ensureProjectContext(filepath.Join(proj, "truss.project"), spec)
	if err != nil {
		t.Fatal(err)
	}
	store, err := round.OpenStore(proj, data)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.Start("check")
	if err != nil {
		t.Fatal(err)
	}
	ctx := httpapi.WithRoundCredentials(context.Background(), httpapi.RoundCredentials{RoundID: start.Round.ID, Fencing: start.Round.FencingToken, Workflow: "default"})
	pc.RunMu.Lock()
	locked := true
	defer func() {
		if locked {
			pc.RunMu.Unlock()
		}
	}()
	type outcome struct {
		res any
		err error
	}
	ch := make(chan outcome, 1)
	go func() {
		res, err := st.startProjectWorkflowAsync(ctx, proj, "default")
		ch <- outcome{res: res, err: err}
	}()
	var out outcome
	select {
	case out = <-ch:
	case <-time.After(15 * time.Second):
		t.Fatal("async start did not return within timeout while RunMu held")
	}
	if out.err != nil {
		t.Fatalf("busy project async start must return a queryable starting snapshot, got error: %v", out.err)
	}
	m, ok := out.res.(map[string]any)
	if !ok || m["status"] != "starting" {
		t.Fatalf("expected status=starting snapshot, got %#v", out.res)
	}
	runID, _ := m["runId"].(string)
	if runID == "" {
		t.Fatalf("missing runId: %#v", m)
	}
	rec, err := st.getRun(runID)
	if err != nil || rec.Status != "starting" {
		t.Fatalf("starting placeholder must be visible before worker enters Run: rec=%+v err=%v", rec, err)
	}
	if _, err := os.Stat(filepath.Join(data, "projects", pc.ID, "runs", "workflows", runID, "run.json")); err != nil {
		t.Fatalf("placeholder not written to project runs directory: %v", err)
	}
	pc.RunMu.Unlock()
	locked = false
	deadline := time.Now().Add(10 * time.Second)
	for {
		rec, err = st.getRun(runID)
		if err == nil && rec.Status == "succeeded" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("worker did not finish after RunMu release: rec=%+v err=%v", rec, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	for len(st.preserveRunIDs()) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("async workflow run did not unregister before cleanup")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
