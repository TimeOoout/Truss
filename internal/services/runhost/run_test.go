// 本文件（run_test.go）：runhost Service.Run 的独立测试（假 builtin/端口 + 真 runstore）。
//
// truss: v2.5.8-alpha

package runhost

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workflow"
)

func testRunDAG(t *testing.T) *project.WorkflowDAG {
	t.Helper()
	dag, vs := project.ParseWorkflowDAG([]byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"echo","builtin":"echo"}]}`))
	if dag == nil || len(vs) > 0 {
		t.Fatalf("bad test dag: %v", vs)
	}
	return dag
}

func TestServiceRunWritesRecordAndUsesPorts(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "data")
	store := runstore.Store{DataDir: data, RunsDir: filepath.Join(data, "runs", "workflows")}
	registered, unregistered, cached := 0, 0, 0
	var gotRunID, gotProject string
	svc := &Service{
		DataDir: data,
		Store:   store,
		Builtins: func() map[string]workflow.Builtin {
			return map[string]workflow.Builtin{"echo": func(context.Context, workflow.Env) (json.RawMessage, error) {
				return json.RawMessage(`{"ok":true}`), nil
			}}
		},
		NewRunID: func() string { return "run-unit" },
		Now:      func() time.Time { return time.Unix(1, 0).UTC() },
		RegisterRun: func(runID, projectRoot, runDir string) error {
			registered++
			gotRunID, gotProject = runID, projectRoot
			return nil
		},
		UnregisterRun: func(string) { unregistered++ },
		MaintainCache: func(*project.ProjectSpec, string) { cached++ },
	}
	res, err := svc.Run(context.Background(), pjDir, nil, testRunDAG(t), map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Steps) != 1 || res.Steps[0].Status != "ok" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if registered != 1 || unregistered != 1 || cached != 1 || gotRunID != "run-unit" || gotProject != root {
		t.Fatalf("ports wrong: reg=%d unreg=%d cache=%d id=%q project=%q", registered, unregistered, cached, gotRunID, gotProject)
	}
	rec, err := store.Get("run-unit")
	if err != nil || rec.Status != "succeeded" || rec.Result == nil {
		t.Fatalf("run record wrong: %+v err=%v", rec, err)
	}
}

func TestServiceRunCancelCallbackStopsActiveWorkflow(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "data")
	store := runstore.Store{DataDir: data, RunsDir: filepath.Join(data, "runs", "workflows")}
	dag, vs := project.ParseWorkflowDAG([]byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"wait","builtin":"wait"}]}`))
	if dag == nil || len(vs) > 0 {
		t.Fatalf("bad wait dag: %v", vs)
	}
	started := make(chan struct{})
	cancels := make(chan context.CancelFunc, 1)
	svc := &Service{
		DataDir:  data,
		Store:    store,
		NewRunID: func() string { return "run-cancel-active" },
		Builtins: func() map[string]workflow.Builtin {
			return map[string]workflow.Builtin{"wait": func(ctx context.Context, _ workflow.Env) (json.RawMessage, error) {
				close(started)
				<-ctx.Done()
				return nil, ctx.Err()
			}}
		},
		RegisterCancel: func(id string, cancel context.CancelFunc) {
			if id == "run-cancel-active" {
				cancels <- cancel
			}
		},
		UnregisterCancel: func(string) {},
	}
	done := make(chan error, 1)
	go func() {
		_, err := svc.Run(context.Background(), pjDir, nil, dag, map[string]string{})
		done <- err
	}()
	<-started
	var cancel context.CancelFunc
	select {
	case cancel = <-cancels:
	case <-time.After(time.Second):
		t.Fatal("Run did not register a cancel callback for an active workflow")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "context canceled") {
			t.Fatalf("canceled Run should return a cancellation error, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after its cancel callback was called")
	}
	rec, err := store.Get("run-cancel-active")
	if err != nil || rec.Status != "failed" || !strings.Contains(rec.Error, "context canceled") {
		t.Fatalf("canceled run record wrong: %+v err=%v", rec, err)
	}
}

func TestServiceRunRecordsBuiltinFailure(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "data")
	store := runstore.Store{DataDir: data, RunsDir: filepath.Join(data, "runs", "workflows")}
	svc := &Service{
		DataDir: data,
		Store:   store,
		Builtins: func() map[string]workflow.Builtin {
			return map[string]workflow.Builtin{"echo": func(context.Context, workflow.Env) (json.RawMessage, error) {
				return nil, errors.New("boom")
			}}
		},
		NewRunID:      func() string { return "run-fail" },
		RegisterRun:   func(string, string, string) error { return nil },
		UnregisterRun: func(string) {},
	}
	res, err := svc.Run(context.Background(), pjDir, nil, testRunDAG(t), map[string]string{})
	if err == nil || !strings.Contains(err.Error(), "boom") || len(res.Steps) != 1 || res.Steps[0].Status != "failed" {
		t.Fatalf("failure not propagated: res=%+v err=%v", res, err)
	}
	rec, gerr := store.Get("run-fail")
	if gerr != nil || rec.Status != "failed" || !strings.Contains(rec.Error, "boom") {
		t.Fatalf("failed run record wrong: %+v err=%v", rec, gerr)
	}
}

func TestServiceValidateRequiredFields(t *testing.T) {
	if err := (&Service{}).Validate(); err == nil {
		t.Fatal("missing DataDir and RunsDir should fail validation")
	}
	if err := (&Service{DataDir: "data"}).Validate(); err == nil {
		t.Fatal("missing Store.RunsDir should fail validation")
	}
	if err := (&Service{DataDir: "data", Store: runstore.Store{RunsDir: "runs"}}).Validate(); err != nil {
		t.Fatalf("minimal host wiring should validate: %v", err)
	}
	if _, err := (&Service{}).Run(context.Background(), t.TempDir(), nil, testRunDAG(t), nil); err == nil || !strings.Contains(err.Error(), "DataDir") {
		t.Fatalf("Run should validate before side effects, got %v", err)
	}
}

func TestServiceRunWritesNodeInputOutputFiles(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "data")
	runsDir := filepath.Join(data, "runs", "workflows")
	store := runstore.Store{DataDir: data, RunsDir: runsDir}
	gotEnvDir := ""
	svc := &Service{
		DataDir: data,
		Store:   store,
		Builtins: func() map[string]workflow.Builtin {
			return map[string]workflow.Builtin{"echo": func(_ context.Context, env workflow.Env) (json.RawMessage, error) {
				gotEnvDir = env.RunDir
				return json.RawMessage(`{"ok":true}`), nil
			}}
		},
		NewRunID: func() string { return "run-files" },
	}
	res, err := svc.Run(context.Background(), pjDir, nil, testRunDAG(t), map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(runsDir, "run-files")
	if res.RunDir != wantDir {
		t.Fatalf("Result.RunDir=%q want %q", res.RunDir, wantDir)
	}
	if gotEnvDir != wantDir {
		t.Fatalf("builtin Env.RunDir=%q want %q", gotEnvDir, wantDir)
	}
	in, err := os.ReadFile(filepath.Join(wantDir, "input", "echo.json"))
	if err != nil || string(in) != "{}" {
		t.Fatalf("input file = %q err=%v", in, err)
	}
	out, err := os.ReadFile(filepath.Join(wantDir, "output", "echo.json"))
	if err != nil || string(out) != `{"ok":true}` {
		t.Fatalf("output file = %q err=%v", out, err)
	}
	rec, err := store.Get("run-files")
	if err != nil || rec.Result == nil || rec.Result.RunDir != wantDir || len(rec.Result.Steps) != 1 || rec.Result.Steps[0].Status != "ok" {
		t.Fatalf("run.json result not wired to same runDir: %+v err=%v", rec, err)
	}
}

func TestServiceRunAbortsWhenRegisterRunFails(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "data")
	store := runstore.Store{DataDir: data, RunsDir: filepath.Join(data, "runs", "workflows")}
	builtinCalled := false
	unregistered := 0
	svc := &Service{
		DataDir: data,
		Store:   store,
		Builtins: func() map[string]workflow.Builtin {
			return map[string]workflow.Builtin{"echo": func(context.Context, workflow.Env) (json.RawMessage, error) {
				builtinCalled = true
				return json.RawMessage(`{"ok":true}`), nil
			}}
		},
		NewRunID:    func() string { return "reg-fail" },
		RegisterRun: func(string, string, string) error { return errors.New("journal lock busy") },
		UnregisterRun: func(string) {
			unregistered++
		},
	}
	_, err := svc.Run(context.Background(), pjDir, nil, testRunDAG(t), map[string]string{})
	if err == nil || !strings.Contains(err.Error(), "RoundJournal 登记 run 失败") {
		t.Fatalf("register failure should abort the run: %v", err)
	}
	if builtinCalled {
		t.Fatal("workflow must not execute after RegisterRun failed")
	}
	if unregistered != 1 {
		t.Fatalf("unregister should clean up the failed registration, got %d", unregistered)
	}
	rec, gerr := store.Get("reg-fail")
	if gerr != nil || rec.Status != "failed" || rec.FinishedAt == nil || !strings.Contains(rec.Error, "journal lock busy") {
		t.Fatalf("failed registration record not persisted correctly: %+v err=%v", rec, gerr)
	}
}
