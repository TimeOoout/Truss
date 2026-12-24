// 本文件（async_test.go）：runhost.StartAsync 的 forced run id、后台执行与 run.json 可见性独立测试。
//
// truss: v2.5.9-alpha

package runhost

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/project"
)

func TestStartAsyncUsesForcedRunIDAndReturnsRecord(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	store := runstore.Store{DataDir: data, RunsDir: filepath.Join(data, "runs", "workflows")}
	done := make(chan error, 1)
	svc := &Service{
		DataDir:  data,
		Store:    store,
		NewRunID: func() string { return "run-async" },
		RunWorkflow: func(ctx context.Context, dir, workflowID string) (any, error) {
			if got := ForcedRunIDFromContext(ctx); got != "run-async" {
				done <- fmt.Errorf("forced run id=%q", got)
				return nil, nil
			}
			err := store.Save(runstore.Record{RunID: "run-async", Status: "running", StartedAt: time.Now()})
			done <- err
			return nil, nil
		},
	}
	res, err := svc.StartAsync(context.Background(), "project-dir", "default")
	if err != nil {
		t.Fatal(err)
	}
	m, ok := res.(map[string]any)
	if !ok || m["runId"] != "run-async" || m["status"] != "running" {
		t.Fatalf("unexpected async result: %#v", res)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	rec, err := store.Get("run-async")
	if err != nil || rec.Status != "running" {
		t.Fatalf("run record not visible: %+v err=%v", rec, err)
	}
}

func TestStartAsyncTimeoutReturnsQueryableStartingRunID(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	if err := os.MkdirAll(filepath.Join(proj, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "data")
	store := runstore.Store{DataDir: data, RunsDir: filepath.Join(data, "runs", "workflows")}
	release := make(chan struct{})
	finished := make(chan error, 1)
	svc := &Service{
		DataDir:  data,
		Store:    store,
		NewRunID: func() string { return "run-slow" },
		RunWorkflow: func(context.Context, string, string) (any, error) {
			<-release
			rec, err := store.Get("run-slow")
			if err == nil {
				rec.Status = "running"
				err = store.Save(rec)
			}
			finished <- err
			return nil, err
		},
	}
	oldWait := asyncStartWait
	asyncStartWait = 30 * time.Millisecond
	defer func() { asyncStartWait = oldWait }()

	res, err := svc.StartAsync(context.Background(), proj, "default")
	if err != nil {
		t.Fatalf("timeout should return starting snapshot, got %v", err)
	}
	m, ok := res.(map[string]any)
	if !ok || m["runId"] != "run-slow" || m["status"] != "starting" {
		t.Fatalf("unexpected timeout snapshot: %#v", res)
	}
	rec, err := store.Get("run-slow")
	if err != nil || rec.Status != "starting" {
		t.Fatalf("starting record must be queryable before worker starts: %+v err=%v", rec, err)
	}
	wantRoot := filepath.Dir(project.CanonicalProjectDir(filepath.Join(proj, "truss.project")))
	if filepath.Clean(rec.ProjectRoot) != filepath.Clean(wantRoot) {
		t.Fatalf("starting record project root=%q want canonical %q", rec.ProjectRoot, wantRoot)
	}
	close(release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	rec, err = store.Get("run-slow")
	if err != nil || rec.Status != "running" {
		t.Fatalf("background worker should replace starting with running: %+v err=%v", rec, err)
	}
}

func TestStartAsyncEarlyFailureMarksPlaceholderFailed(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	store := runstore.Store{DataDir: data, RunsDir: filepath.Join(data, "runs", "workflows")}
	svc := &Service{
		DataDir:  data,
		Store:    store,
		NewRunID: func() string { return "run-early-fail" },
		RunWorkflow: func(context.Context, string, string) (any, error) {
			return nil, fmt.Errorf("workflow preflight failed")
		},
	}
	res, err := svc.StartAsync(context.Background(), "project-dir", "default")
	if err == nil || err.Error() != "workflow preflight failed" {
		t.Fatalf("early failure should be returned, got result=%#v err=%v", res, err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		rec, gerr := store.Get("run-early-fail")
		if gerr == nil && rec.Status == "failed" {
			if rec.FinishedAt == nil || rec.Error != "异步启动失败: workflow preflight failed" {
				t.Fatalf("failed placeholder missing audit fields: %+v", rec)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("placeholder was not marked failed: %+v err=%v", rec, gerr)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestStartAsyncEarlyFailureNotMaskedWhenPlaceholderMarkedFirst(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	store := runstore.Store{DataDir: data, RunsDir: filepath.Join(data, "runs", "workflows")}
	svc := &Service{
		DataDir:  data,
		Store:    store,
		NewRunID: func() string { return "run-failed-first" },
		RunWorkflow: func(context.Context, string, string) (any, error) {
			rec, err := store.Get("run-failed-first")
			if err != nil {
				return nil, err
			}
			now := time.Now().UTC()
			rec.Status, rec.FinishedAt, rec.Error = "failed", &now, "异步启动失败: workflow preflight failed"
			if err := store.Save(rec); err != nil {
				return nil, err
			}
			// Leave the placeholder marked failed for several poll periods. The old
			// waiter could observe this before receiving errCh and return (result,nil).
			time.Sleep(80 * time.Millisecond)
			return nil, fmt.Errorf("workflow preflight failed")
		},
	}
	res, err := svc.StartAsync(context.Background(), "project-dir", "default")
	if err == nil || err.Error() != "workflow preflight failed" {
		t.Fatalf("early failure must preserve original error even after placeholder is failed: result=%#v err=%v", res, err)
	}
}

func TestStartAsyncCancelStopsWaitingWorkerAndMarksPlaceholderFailed(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	store := runstore.Store{DataDir: data, RunsDir: filepath.Join(data, "runs", "workflows")}
	oldWait := asyncStartWait
	asyncStartWait = 30 * time.Millisecond
	defer func() { asyncStartWait = oldWait }()
	started := make(chan struct{})
	cancels := make(chan context.CancelFunc, 1)
	svc := &Service{
		DataDir:  data,
		Store:    store,
		NewRunID: func() string { return "run-cancel-wait" },
		RegisterCancel: func(id string, cancel context.CancelFunc) {
			if id == "run-cancel-wait" {
				cancels <- cancel
			}
		},
		UnregisterCancel: func(string) {},
		RunWorkflow: func(ctx context.Context, _, _ string) (any, error) {
			close(started)
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}
	res, err := svc.StartAsync(context.Background(), "project-dir", "default")
	if err != nil {
		t.Fatalf("start should return a starting snapshot before the wait window: %v", err)
	}
	m, ok := res.(map[string]any)
	if !ok || m["status"] != "starting" || m["runId"] != "run-cancel-wait" {
		t.Fatalf("unexpected starting snapshot: %#v", res)
	}
	<-started
	var cancel context.CancelFunc
	select {
	case cancel = <-cancels:
	case <-time.After(time.Second):
		t.Fatal("active run did not register a cancel handle")
	}
	cancel()
	deadline := time.Now().Add(time.Second)
	for {
		rec, gerr := store.Get("run-cancel-wait")
		if gerr == nil && rec.Status == "failed" {
			if !strings.Contains(rec.Error, "context canceled") {
				t.Fatalf("cancel failure should retain the cancellation cause: %+v", rec)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("canceled waiting run was not marked failed: %+v err=%v", rec, gerr)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
