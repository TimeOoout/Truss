// 本文件（plugin_lifecycle_test.go）：Host scheduler 状态合并与空集合辅助测试。
//
// truss: v2.5.8-alpha

package host

import (
	"context"
	"testing"

	"github.com/TimeOoout/truss/internal/platform/scheduler"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

func TestMergePluginStatusesRunningWins(t *testing.T) {
	got := MergePluginStatuses([][]scheduler.Status{
		{{ID: "a", State: scheduler.StateRunning}, {ID: "b", State: scheduler.StateStopped}},
		{{ID: "a", State: scheduler.StateStopped}, {ID: "b", State: scheduler.StateRunning}, {ID: "c", State: scheduler.StateFailed}},
	})
	if len(got) != 3 || got[0].ID != "a" || got[0].State != scheduler.StateRunning ||
		got[1].ID != "b" || got[1].State != scheduler.StateRunning || got[2].ID != "c" {
		t.Fatalf("merged statuses wrong: %#v", got)
	}
}

func TestEmptySchedulerLifecycleHelpers(t *testing.T) {
	if got := RunningPluginIDs(nil); got != nil {
		t.Fatalf("nil scheduler running IDs = %v", got)
	}
	if got := ReapIdleSchedulers(context.Background(), nil); len(got) != 0 {
		t.Fatalf("empty reap = %v", got)
	}
	StopAllSchedulers(context.Background(), nil)
	ReopenRunningPlugins(context.Background(), nil, []string{"x"}, nil)
}

func TestFindInstalledPluginMissing(t *testing.T) {
	reg, err := registry.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := FindInstalledPlugin(reg, "missing"); err == nil {
		t.Fatal("missing record should error")
	}
	if err := OpenInstalledPlugin(context.Background(), NewPluginRuntimeState(), reg, "missing"); err == nil {
		t.Fatal("opening missing record should error")
	}
}
