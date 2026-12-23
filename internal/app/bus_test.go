// 本文件（bus_test.go）：宿主事件总线 app 层测试（能力检查 → broker → __truss_event 投递）。
//
// truss: v2.1.0-alpha
package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/runtime"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

type eventRuntime struct {
	name    string
	methods []string
	inputs  []json.RawMessage
}

func (e *eventRuntime) Start(context.Context) error  { return nil }
func (e *eventRuntime) Health(context.Context) error { return nil }
func (e *eventRuntime) Stop(context.Context) error   { return nil }
func (e *eventRuntime) Call(_ context.Context, method string, in json.RawMessage) (json.RawMessage, error) {
	e.methods = append(e.methods, method)
	e.inputs = append(e.inputs, append(json.RawMessage(nil), in...))
	return json.RawMessage(`{"ok":true}`), nil
}

func TestBusPublishDeliversToSubscriber(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	// 通过 ProjectSpec 的类型检查不是这里的目标；只构造能力字段让 Policy 认可。
	for _, spec := range []struct {
		name string
		caps []string
	}{
		{"pub", []string{"bus.publish"}},
		{"sub", []string{"bus.subscribe"}},
	} {
		m := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
			Name: spec.name, Version: "1.0.0", Mode: manifest.ModeExec,
			Runtime:      manifest.Runtime{Command: "plugin.exe"},
			Capabilities: manifest.Capabilities{Requires: spec.caps},
		}}
		if _, err := reg.Install([]registry.Package{{Manifest: m, Entry: []byte("bin")}}); err != nil {
			t.Fatal(err)
		}
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	rts := map[string]*eventRuntime{}
	st.newRuntime = func(m *manifest.Manifest) (runtime.Runtime, error) {
		rt := &eventRuntime{name: m.Declared.Name}
		rts[m.Declared.Name] = rt
		return rt, nil
	}
	ctx := context.Background()
	if err := st.load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.busSubscribe(ctx, "sub", "word.added"); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	if err := st.busPublish(ctx, "pub", "word.added", json.RawMessage(`{"word":"hi"}`)); err != nil {
		t.Fatalf("publish: %v", err)
	}
	sub := rts["sub"]
	if len(sub.methods) != 1 || sub.methods[0] != "__truss_event" {
		t.Fatalf("订阅者应收到 __truss_event 调用: %v", sub.methods)
	}
	var ev struct {
		Topic string          `json:"topic"`
		Data  json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(sub.inputs[0], &ev)
	if ev.Topic != "word.added" || !strings.Contains(string(ev.Data), "hi") {
		t.Fatalf("事件载荷不对: %s", sub.inputs[0])
	}
	if err := st.busPublish(ctx, "sub", "word.added", json.RawMessage(`{}`)); err == nil {
		t.Fatal("无 bus.publish 能力的插件发布应被拒")
	}
	if err := st.busSubscribe(ctx, "pub", "word.added"); err == nil {
		t.Fatal("无 bus.subscribe 能力的插件订阅应被拒")
	}
}
