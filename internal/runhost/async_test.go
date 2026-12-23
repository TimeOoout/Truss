// 本文件（async_test.go）：runhost.StartAsync 的 forced run id、后台执行与 run.json 可见性独立测试。
//
// truss: v2.5.8-alpha

package runhost

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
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
