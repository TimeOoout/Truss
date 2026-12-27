package project

import (
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// Activation must distinguish same-named publishers and resolve a qualified
// dependency to the exact provider, not collapse both onto the short name.
func TestActivationPublisherQualifiedDependency(t *testing.T) {
	spec := &ProjectSpec{SchemaVersion: SchemaVersion, Name: "p", Description: "d", Acceptance: []string{"ok"},
		Plugins: map[string]PluginRef{"acme.test/app": {Version: "1.0.0"}}}
	dag := &WorkflowDAG{SchemaVersion: SchemaVersion, Nodes: []WorkflowNode{
		{ID: "run", Plugin: "acme.test/app", Tool: "Go"},
	}}
	acmeDup := &manifest.Manifest{Declared: manifest.Declared{Name: "dup", Publisher: "acme.test", Version: "1.0.0"}}
	betaDup := &manifest.Manifest{Declared: manifest.Declared{Name: "dup", Publisher: "beta.test", Version: "1.0.0"}}
	app := &manifest.Manifest{Declared: manifest.Declared{
		Name: "app", Publisher: "acme.test", Version: "1.0.0",
		Dependencies: manifest.Dependencies{Hard: []manifest.Dependency{{Name: "beta.test/dup", VersionRange: "1.0.0", OnFailure: "abort"}}},
	}}

	if vs := CheckActivation(spec, dag, []*manifest.Manifest{acmeDup, betaDup, app}); len(vs) != 0 {
		t.Fatalf("qualified same-name dependency should activate: %v", vs)
	}
	vs := CheckActivation(spec, dag, []*manifest.Manifest{acmeDup, app})
	if len(vs) == 0 || !strings.Contains(vs[0].Message, "beta.test/dup") {
		t.Fatalf("missing qualified provider must fail P-018: %v", vs)
	}
}
