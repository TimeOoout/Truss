package scheduler

import (
	"context"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/runtime"
)

// Two manifests with the same name/version but different publishers must have
// distinct scheduler nodes, and a qualified dependency must pick the right one.
func TestPublisherQualifiedCoexistenceAndDependency(t *testing.T) {
	a := mk("dup", "beta.test/dup")
	a.Declared.Publisher = "acme.test"
	b := mk("dup")
	b.Declared.Publisher = "beta.test"

	rec := &recorder{}
	s, err := New([]*manifest.Manifest{a, b}, func(m *manifest.Manifest) (runtime.Runtime, error) {
		return &fake{id: manifest.PluginID(m), rec: rec}, nil
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = s.Stop(context.Background()) }()

	states := map[string]State{}
	for _, st := range s.Status() {
		states[st.ID] = st.State
	}
	if len(states) != 2 || states["acme.test/dup@1.0.0"] != StatePending || states["beta.test/dup@1.0.0"] != StatePending {
		t.Fatalf("qualified scheduler status = %+v", states)
	}

	ctx := context.Background()
	if err := s.Open(ctx, "acme.test/dup@1.0.0"); err != nil {
		t.Fatalf("open qualified node: %v", err)
	}
	if got := rec.list(); len(got) != 2 || got[0] != "beta.test/dup:start" || got[1] != "acme.test/dup:start" {
		t.Fatalf("qualified dependency start order = %v", got)
	}

	out, err := s.CallDependency(ctx, "acme.test/dup", "beta.test/dup", "Ping", []byte(`{"x":1}`))
	if err != nil || string(out) != `{"x":1}` {
		t.Fatalf("qualified CallDependency = %q, %v", out, err)
	}
	if err := s.Close(ctx, "acme.test/dup@1.0.0"); err != nil {
		t.Fatalf("close only acme: %v", err)
	}
	states = map[string]State{}
	for _, st := range s.Status() {
		states[st.ID] = st.State
	}
	if states["acme.test/dup@1.0.0"] != StateStopped || states["beta.test/dup@1.0.0"] != StateRunning {
		t.Fatalf("close must affect only the publisher-qualified node: %+v", states)
	}
}
