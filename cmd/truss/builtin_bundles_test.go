package main

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestBuiltinBundlesBuildZip(t *testing.T) {
	if len(builtinBundleIDs()) != 2 {
		t.Fatalf("unexpected builtin IDs: %v", builtinBundleIDs())
	}
	for _, id := range builtinBundleIDs() {
		if id == "site-workflow" {
			t.Fatalf("site-workflow 不应再出现在内嵌 bundle 列表: %v", builtinBundleIDs())
		}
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
	if _, err := builtinBundleZip("site-workflow"); err == nil {
		t.Fatal("site-workflow 已移出内嵌 bundle，--builtin site-workflow 应报错")
	}
}
