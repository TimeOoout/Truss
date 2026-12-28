// 本文件（bom_test.go）：构建源 plugin.json 的 UTF-8 BOM 兼容回归。

package build

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildSourceAcceptsUTF8BOMMeta(t *testing.T) {
	bomMeta := append([]byte{0xEF, 0xBB, 0xBF}, []byte(testMeta)...)
	if _, _, err := Assemble(bomMeta, []byte("x"), TargetWASM, "go"); err != nil {
		t.Fatalf("Assemble should accept BOM metadata: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), bomMeta, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.py"), []byte("print('ok')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	res, err := Build(t.Context(), Options{Dir: dir, Target: TargetPython, OutDir: out})
	if err != nil {
		t.Fatalf("Python build should accept BOM plugin.json: %v", err)
	}
	if _, err := os.Stat(res.ArchivePath); err != nil {
		t.Fatalf("archive missing: %v", err)
	}
	raw, err := os.ReadFile(res.ManifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("generated manifest must not contain BOM")
	}
}
