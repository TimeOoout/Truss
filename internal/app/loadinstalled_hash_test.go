package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

// CR-206 回归：FileHashes 覆盖 Python 附加文件，篡改后 loadInstalled 拒绝加载。
func TestLoadInstalledRejectsTamperedExtraFile(t *testing.T) {
	reg, err := registry.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{APIVersion: manifest.APIVersionV1, Declared: manifest.Declared{
		Name: "a", Version: "1.0.0", Mode: manifest.ModeWasm, SDK: true,
		Runtime: manifest.Runtime{Entry: "plugin.wasm"},
	}}
	recs, err := reg.Install([]registry.Package{{Manifest: m, Entry: []byte("wasm"), Files: map[string][]byte{"plugin.py": []byte("ok")}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := host.LoadInstalled(reg); err != nil {
		t.Fatalf("原始文件应通过: %v", err)
	}
	if err := os.WriteFile(filepath.Join(reg.Root(), ".plugin", recs[0].Dir, "plugin.py"), []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := host.LoadInstalled(reg); err == nil {
		t.Fatal("篡改附加 .py 后 loadInstalled 应报错")
	}
}
