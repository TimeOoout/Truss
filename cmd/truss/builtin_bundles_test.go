package main

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestBuiltinBundlesBuildZip(t *testing.T) {
	if len(builtinBundleIDs()) != 3 {
		t.Fatalf("unexpected builtin IDs: %v", builtinBundleIDs())
	}
	for _, id := range builtinBundleIDs() {
		raw, err := builtinBundleZip(id)
		if err != nil {
			t.Fatalf("builtin %s: %v", id, err)
		}
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatalf("builtin %s zip: %v", id, err)
		}
		names := map[string]bool{}
		for _, f := range zr.File {
			names[f.Name] = true
		}
		for _, want := range []string{"manifest.json", "plugin.py", "truss_sdk.py"} {
			if !names[want] {
				t.Fatalf("builtin %s zip missing %s", id, want)
			}
		}
	}
	if _, err := builtinBundleZip("no-such"); err == nil {
		t.Fatal("unknown builtin should fail")
	}
}
