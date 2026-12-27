package graph

import (
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// Same short name/version from different publishers must be distinct graph
// nodes, and a publisher/name dependency must resolve to that exact provider.
func TestPublisherQualifiedNodesAndDependency(t *testing.T) {
	acmeDup := mk("dup", "1.0.0", nil, nil)
	acmeDup.Declared.Publisher = "acme.test"
	betaDup := mk("dup", "1.0.0", nil, nil)
	betaDup.Declared.Publisher = "beta.test"
	app := mk("app", "1.0.0", []manifest.Dependency{dep("beta.test/dup", "1.0.0")}, nil)
	app.Declared.Publisher = "acme.test"

	g, err := Build([]*manifest.Manifest{acmeDup, betaDup, app})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	nodes := g.Nodes()
	if len(nodes) != 3 || nodes[0].ID != "acme.test/app@1.0.0" || nodes[1].ID != "acme.test/dup@1.0.0" || nodes[2].ID != "beta.test/dup@1.0.0" {
		t.Fatalf("qualified nodes = %+v", nodes)
	}
	got := g.Dependencies("acme.test/app@1.0.0", Hard)
	if len(got) != 1 || got[0] != "beta.test/dup@1.0.0" {
		t.Fatalf("qualified dependency should select beta.test provider, got %v", got)
	}
	layers, err := g.Layers()
	if err != nil {
		t.Fatalf("Layers: %v", err)
	}
	if text := layersToString(layers); text != "acme.test/dup@1.0.0,beta.test/dup@1.0.0|acme.test/app@1.0.0" {
		t.Fatalf("layers = %q", text)
	}
}
