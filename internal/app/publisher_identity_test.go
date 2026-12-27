package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/internal/platform/runtime"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

type identityRuntime struct {
	id     string
	starts int
	stops  int
	calls  int
}

func (r *identityRuntime) Start(context.Context) error  { r.starts++; return nil }
func (r *identityRuntime) Health(context.Context) error { return nil }
func (r *identityRuntime) Call(context.Context, string, json.RawMessage) (json.RawMessage, error) {
	r.calls++
	return json.RawMessage(`{}`), nil
}
func (r *identityRuntime) Stop(context.Context) error { r.stops++; return nil }

// Full app stack path: registry artifacts, load/tokens/policy, open and close
// must all address the two same-named publishers as distinct plugins.
func TestStackPublisherIdentitiesStayIsolated(t *testing.T) {
	reg, err := registry.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mkP := func(publisher string, read bool) *manifest.Manifest {
		m := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
			Name: "dup", Version: "1.0.0", Publisher: publisher,
			Mode:    manifest.ModeExec,
			Runtime: manifest.Runtime{Command: "plugin.exe"},
			Tools: []manifest.Tool{{
				Name: "Ping", InputSchema: []byte(`{"type":"object"}`), OutputSchema: []byte(`{"type":"object"}`),
			}},
		}}
		if read {
			m.Declared.Capabilities.Requires = []string{"fs.read"}
		}
		return m
	}
	acme, beta := mkP("acme.test", true), mkP("beta.test", false)
	recs, err := reg.Install([]registry.Package{{Manifest: acme, Entry: []byte("acme")}, {Manifest: beta, Entry: []byte("beta")}})
	if err != nil {
		t.Fatalf("install same name from two publishers: %v", err)
	}
	recByPub := map[string]registry.Record{}
	for _, rec := range recs {
		recByPub[rec.Publisher] = rec
	}

	rts := map[string]*identityRuntime{}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.newRuntime = func(m *manifest.Manifest) (runtime.Runtime, error) {
		id := manifest.PluginID(m)
		rt := &identityRuntime{id: id}
		rts[id] = rt
		return rt, nil
	}
	ctx := context.Background()
	if err := st.reload(ctx); err != nil {
		t.Fatalf("reload two same-name publishers: %v", err)
	}
	defer st.stop(ctx)

	seen := map[string]bool{}
	for _, s := range st.statuses() {
		seen[s.ID] = true
	}
	if !seen["acme.test/dup@1.0.0"] || !seen["beta.test/dup@1.0.0"] || len(seen) != 2 {
		t.Fatalf("scheduler ids = %v", seen)
	}
	callers := map[string]bool{}
	for _, who := range st.pluginsNow() {
		callers[who] = true
	}
	if !callers["acme.test/dup"] || !callers["beta.test/dup"] || len(callers) != 2 {
		t.Fatalf("token identities = %v", callers)
	}
	h := st.hostNow()
	if err := h.Allow("acme.test/dup", capability.Read); err != nil {
		t.Fatalf("acme should own fs.read: %v", err)
	}
	if err := h.Allow("beta.test/dup", capability.Read); err == nil {
		t.Fatal("beta must not inherit acme's fs.read via shared short name")
	}

	if err := st.open(ctx, recByPub["acme.test"].ID); err != nil {
		t.Fatalf("open acme by record: %v", err)
	}
	if err := st.open(ctx, recByPub["beta.test"].ID); err != nil {
		t.Fatalf("open beta by record: %v", err)
	}
	if rts["acme.test/dup"].starts != 1 || rts["beta.test/dup"].starts != 1 {
		t.Fatalf("both runtimes should start once: %+v", rts)
	}
	if _, err := st.callDirectPlugin(ctx, "acme.test/dup", "Ping", json.RawMessage(`{}`), "test"); err != nil {
		t.Fatalf("publisher-qualified direct call: %v", err)
	}
	if rts["acme.test/dup"].calls != 1 || rts["beta.test/dup"].calls != 0 {
		t.Fatalf("direct call should hit only acme: acme=%+v beta=%+v", rts["acme.test/dup"], rts["beta.test/dup"])
	}
	if err := st.close(ctx, recByPub["acme.test"].ID); err != nil {
		t.Fatalf("close acme by record: %v", err)
	}
	if rts["acme.test/dup"].stops != 1 || rts["beta.test/dup"].stops != 0 {
		t.Fatalf("closing acme must not stop beta: acme=%+v beta=%+v", rts["acme.test/dup"], rts["beta.test/dup"])
	}
}
