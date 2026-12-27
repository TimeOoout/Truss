package host

import (
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/capability"
)

// Tokens, reverse caller identity, and capability policy must all be keyed by
// publisher/name so same-named publishers cannot borrow each other's grants.
func TestPublisherQualifiedTokensAndPolicy(t *testing.T) {
	acme := &manifest.Manifest{Declared: manifest.Declared{
		Name: "dup", Version: "1.0.0", Publisher: "acme.test",
		Capabilities: manifest.Capabilities{Requires: []string{"fs.read"}},
	}}
	beta := &manifest.Manifest{Declared: manifest.Declared{
		Name: "dup", Version: "1.0.0", Publisher: "beta.test",
	}}
	ms := []*manifest.Manifest{acme, beta}
	tokens, err := NewPluginTokens(ms)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens.Tokens) != 2 || tokens.Tokens["acme.test/dup"] == "" || tokens.Tokens["beta.test/dup"] == "" || tokens.Tokens["acme.test/dup"] == tokens.Tokens["beta.test/dup"] {
		t.Fatalf("publisher tokens not distinct: %#v", tokens)
	}
	if tokens.CTL[tokens.Tokens["acme.test/dup"]] != "acme.test/dup" || tokens.CTL[tokens.Tokens["beta.test/dup"]] != "beta.test/dup" {
		t.Fatalf("reverse token identity wrong: %#v", tokens.CTL)
	}
	p := capability.NewPolicy(ms)
	if err := p.Allow("acme.test/dup", capability.Read); err != nil {
		t.Fatalf("acme declared fs.read: %v", err)
	}
	if err := p.Allow("beta.test/dup", capability.Read); err == nil {
		t.Fatal("beta must not inherit acme's capability through their shared short name")
	}
}
