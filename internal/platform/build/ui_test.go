// 本文件（ui_test.go）：0096 UI 静态文件只收入口目录、拒绝路径穿越的构建回归。
//
// truss: v2.6.2-alpha

package build

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCollectUIFilesOnlyEntryDirectory(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"plugin.json":     `{"ui":{"entry":"ui/index.html","tools":[]}}`,
		"ui/index.html":   "index",
		"ui/app.js":       "js",
		"ui/nested/a.css": "css",
		"plugin.py":       "secret",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := collectUIFiles(dir, []byte(`{"ui":{"entry":"ui/index.html"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || string(files["ui/index.html"]) != "index" || string(files["ui/app.js"]) != "js" || string(files["ui/nested/a.css"]) != "css" {
		t.Fatalf("UI files wrong: %#v", files)
	}
	if _, ok := files["plugin.py"]; ok {
		t.Fatal("UI directory must not include plugin source")
	}
	if _, err := collectUIFiles(dir, []byte(`{"ui":{"entry":"ui/../plugin.py"}}`)); err == nil {
		t.Fatal("traversal entry must fail")
	}
}
