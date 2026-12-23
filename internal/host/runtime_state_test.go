// 本文件（runtime_state_test.go）：Host PluginRuntimeState 替换/读取/令牌 map 独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"context"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/runtime"
)

func TestPluginRuntimeStateReplaceAndCTL(t *testing.T) {
	state := NewPluginRuntimeState()
	if state.Scheduler() != nil || state.Host() != nil || state.HasCTL("tok") {
		t.Fatal("new state should be empty")
	}
	factory := func(*manifest.Manifest) (runtime.Runtime, error) { return nil, nil }
	s1, err := NewPluginScheduler(nil, factory, 0)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := NewPluginScheduler(nil, factory, 0)
	if err != nil {
		t.Fatal(err)
	}
	if old := state.Replace(s1, nil, nil, map[string]string{"tok": "a"}); old != nil {
		t.Fatalf("first replace old = %v", old)
	}
	if state.Scheduler() != s1 || !state.HasCTL("tok") || state.CTL()["tok"] != "a" {
		t.Fatal("replace did not install state")
	}
	ctl := state.CTL()
	ctl["tok"] = "changed"
	if state.CTL()["tok"] != "a" {
		t.Fatal("CTL copy mutation leaked into state")
	}
	if old := state.Replace(s2, nil, nil, nil); old != s1 || state.Scheduler() != s2 || state.HasCTL("tok") {
		t.Fatal("second replace did not return old/install new")
	}
	if err := state.Start(context.Background()); err != nil {
		t.Fatalf("empty scheduler start should be safe: %v", err)
	}
}
