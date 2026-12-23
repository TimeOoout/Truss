// 本文件（lazy_test.go）：pythonenv 懒启动 runtime 的独立行为测试。
//
// truss: v2.5.8-alpha

package pythonenv

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/TimeOoout/truss/internal/platform/runtime"
)

type fakeLazyTarget struct {
	starts int
	stops  int
}

func (f *fakeLazyTarget) Start(context.Context) error  { f.starts++; return nil }
func (f *fakeLazyTarget) Health(context.Context) error { return nil }
func (f *fakeLazyTarget) Call(context.Context, string, json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(`{"ok":true}`), nil
}
func (f *fakeLazyTarget) Stop(context.Context) error { f.stops++; return nil }

func TestLazyRuntimePreparesOnFirstStartOnly(t *testing.T) {
	target := &fakeLazyTarget{}
	calls := 0
	rt := NewLazyRuntime("demo", func(context.Context) (runtime.Runtime, error) {
		calls++
		return target, nil
	})
	if _, err := rt.Call(context.Background(), "demo", nil); !errors.Is(err, runtime.ErrNotStarted) {
		t.Fatalf("Call before Start should return ErrNotStarted, got %v", err)
	}
	if err := rt.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || target.starts != 2 {
		t.Fatalf("prepare calls=%d target starts=%d, want 1/2", calls, target.starts)
	}
	if _, err := rt.Call(context.Background(), "demo", nil); err != nil {
		t.Fatalf("Call after Start: %v", err)
	}
	if err := rt.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if target.stops != 1 {
		t.Fatalf("target stops=%d, want 1", target.stops)
	}
}
