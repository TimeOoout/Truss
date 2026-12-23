package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/internal/platform/runtime"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

type depthRuntime struct{ depths []int }

func (d *depthRuntime) Start(context.Context) error  { return nil }
func (d *depthRuntime) Health(context.Context) error { return nil }
func (d *depthRuntime) Stop(context.Context) error   { return nil }
func (d *depthRuntime) Call(ctx context.Context, _ string, _ json.RawMessage) (json.RawMessage, error) {
	d.depths = append(d.depths, runtime.CallDepth(ctx))
	return json.RawMessage(`{"ok":true}`), nil
}

// CR-200 回归：宿主投递 +1 并拒绝达到 MaxPluginCallDepth 的发布。
func TestBusDeliveryDepthAndLimit(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range []struct {
		name string
		caps []string
	}{{"pub", []string{"bus.publish"}}, {"sub", []string{"bus.subscribe"}}} {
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
	rts := map[string]*depthRuntime{}
	st.newRuntime = func(m *manifest.Manifest) (runtime.Runtime, error) {
		rt := &depthRuntime{}
		rts[m.Declared.Name] = rt
		return rt, nil
	}
	ctx := context.Background()
	if err := st.load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.busSubscribe(ctx, "sub", "t"); err != nil {
		t.Fatal(err)
	}
	if err := st.busPublish(ctx, "pub", "t", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if d := rts["sub"].depths; len(d) != 1 || d[0] != 1 {
		t.Fatalf("subscriber depth = %v, want [1]", d)
	}
	if err := st.busPublish(runtime.WithCallDepth(ctx, capability.MaxPluginCallDepth), "pub", "t", json.RawMessage(`{}`)); err == nil {
		t.Fatal("达到 MaxPluginCallDepth 的 publish 应被拒")
	}
}
