// 本文件（installed_recovery_test.go）：011 回归——恢复出的记录能被 LoadInstalled 正常加载校验。
//
// truss: v2.7.4-alpha

package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

func TestLoadInstalledAfterIndexRecovery(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	m := &manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name: "recovered", Version: "1.0.0", Mode: manifest.ModeWasm, SDK: true,
			Tools: []manifest.Tool{{
				Name: "Ping", InputSchema: []byte(`{"type":"object"}`), OutputSchema: []byte(`{"type":"object"}`),
			}},
			Runtime: manifest.Runtime{Entry: "plugin.wasm"},
		},
	}
	if _, err := reg.Install([]registry.Package{{Manifest: m, Entry: []byte("wasm-body")}}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "index.json")); err != nil {
		t.Fatalf("移除 index.json: %v", err)
	}

	recovered, err := registry.Open(root)
	if err != nil {
		t.Fatalf("恢复 Open: %v", err)
	}
	if rec := recovered.Recovery(); !rec.Rebuilt || rec.Recovered != 1 {
		t.Fatalf("应恢复 1 个插件: %+v", rec)
	}
	manifests, dirs, pluginDirs, err := LoadInstalled(recovered)
	if err != nil {
		t.Fatalf("LoadInstalled 应接受恢复记录: %v", err)
	}
	if len(manifests) != 1 || manifests[0].Declared.Name != "recovered" {
		t.Fatalf("加载结果不对: %+v", manifests)
	}
	key := manifest.PluginID(m)
	if dirs[key] == "" || pluginDirs[key] == "" {
		t.Fatalf("恢复后的目录映射缺失: dirs=%v pluginDirs=%v", dirs, pluginDirs)
	}
}
