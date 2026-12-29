// 本文件（recover_test.go）：011 回归——index.json 缺失/为空时从 .plugin 重建注册表。
//
// truss: v2.7.4-alpha

package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// writeRecoverable 在磁盘上构造一个可直接恢复的插件目录（不写 index.json）。
func writeRecoverable(t *testing.T, root string, m *manifest.Manifest, entry []byte) string {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("序列化清单失败: %v", err)
	}
	pub := strings.ToLower(strings.TrimSpace(m.Declared.Publisher))
	dir := pluginDirName(pub, m.Declared.Name, m.Declared.Version)
	pluginDir := filepath.Join(root, pluginsDir, filepath.FromSlash(dir))
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("创建插件目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "manifest.json"), raw, 0o644); err != nil {
		t.Fatalf("写清单失败: %v", err)
	}
	entryName, err := entryPath(m)
	if err != nil {
		t.Fatalf("entryPath: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, entryName), entry, 0o644); err != nil {
		t.Fatalf("写入口失败: %v", err)
	}
	return pluginDir
}

// TestOpenRecoversMissingIndex 验证 index 缺失时从 .plugin 恢复并原子写回。
func TestOpenRecoversMissingIndex(t *testing.T) {
	root := t.TempDir()
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := r.Install([]Package{
		{Manifest: mk("a", "1.0.0"), Entry: []byte("wasm-a")},
		{Manifest: mk("b", "2.0.0"), Entry: []byte("wasm-b")},
	}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if err := os.Remove(filepath.Join(root, indexFile)); err != nil {
		t.Fatalf("移除 index.json: %v", err)
	}

	again, err := Open(root, WithVersion("v9.9.9"))
	if err != nil {
		t.Fatalf("恢复打开失败: %v", err)
	}
	rec := again.Recovery()
	if !rec.Rebuilt || rec.Recovered != 2 || len(rec.Skipped) != 0 {
		t.Fatalf("恢复报告不对: %+v", rec)
	}
	list := again.List()
	if len(list) != 2 {
		t.Fatalf("应恢复 2 个插件，实际 %d", len(list))
	}
	byName := map[string]Record{}
	for _, item := range list {
		byName[item.Name] = item
		if len(item.ID) != 36 || item.ID[14] != '7' {
			t.Fatalf("恢复的 ID 不是 UUIDv7: %q", item.ID)
		}
		if item.Hash == "" || item.FileHashes[item.Entry] == "" || item.FileHashes["manifest.json"] == "" {
			t.Fatalf("恢复记录缺少哈希: %+v", item)
		}
		if item.InstalledAt.IsZero() {
			t.Fatalf("恢复记录缺少 installedAt: %+v", item)
		}
	}
	if got := byName["a"]; got.Hash != hashHex([]byte("wasm-a")) || got.Version != "1.0.0" {
		t.Fatalf("a 的恢复记录不对: %+v", got)
	}
	if got := byName["b"]; got.Hash != hashHex([]byte("wasm-b")) || got.Version != "2.0.0" {
		t.Fatalf("b 的恢复记录不对: %+v", got)
	}

	raw, err := os.ReadFile(filepath.Join(root, indexFile))
	if err != nil {
		t.Fatalf("恢复后应写回 index.json: %v", err)
	}
	var idx index
	if err := json.Unmarshal(raw, &idx); err != nil {
		t.Fatalf("写回的 index.json 非法: %v", err)
	}
	if idx.Version != "v9.9.9" || len(idx.Records) != 2 {
		t.Fatalf("写回的索引不对: version=%q records=%d", idx.Version, len(idx.Records))
	}

	// 再次打开应直接读索引，不重复恢复，ID 保持稳定。
	third, err := Open(root)
	if err != nil {
		t.Fatalf("再次 Open: %v", err)
	}
	if third.Recovery().Rebuilt {
		t.Fatal("已有重建索引时不应再次恢复")
	}
	if got := third.List(); len(got) != 2 || got[0].ID != again.List()[0].ID {
		t.Fatalf("重开后 ID 应保持稳定: %+v", got)
	}
}

// TestOpenRecoversEmptyIndex 验证 records 为空时同样触发恢复，并保留原索引版本。
func TestOpenRecoversEmptyIndex(t *testing.T) {
	root := t.TempDir()
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := r.Install([]Package{{Manifest: mk("a", "1.0.0"), Entry: []byte("x")}}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, indexFile), []byte(`{"version":"v-old","records":[]}`), 0o644); err != nil {
		t.Fatalf("写空索引失败: %v", err)
	}
	again, err := Open(root)
	if err != nil {
		t.Fatalf("恢复打开失败: %v", err)
	}
	if rec := again.Recovery(); !rec.Rebuilt || rec.Recovered != 1 {
		t.Fatalf("空索引应恢复 1 个插件: %+v", rec)
	}
	raw, _ := os.ReadFile(filepath.Join(root, indexFile))
	var idx index
	if err := json.Unmarshal(raw, &idx); err != nil || idx.Version != "v-old" {
		t.Fatalf("恢复应保留原 index 版本 v-old: err=%v version=%q", err, idx.Version)
	}
}

// TestOpenSkipsInvalidPluginDirs 验证半装/损坏目录被跳过且有警告，不影响其它插件。
func TestOpenSkipsInvalidPluginDirs(t *testing.T) {
	root := t.TempDir()
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := r.Install([]Package{{Manifest: mk("good", "1.0.0"), Entry: []byte("ok")}}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	pluginsRoot := filepath.Join(root, pluginsDir)
	// 1) manifest.json 是坏 JSON
	badJSON := filepath.Join(pluginsRoot, "broken-1.0.0")
	if err := os.MkdirAll(badJSON, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badJSON, "manifest.json"), []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 2) 有清单但缺入口产物（半装）
	half := mk("half", "1.0.0")
	halfDir := filepath.Join(pluginsRoot, "half-1.0.0")
	if err := os.MkdirAll(halfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	halfRaw, _ := json.Marshal(half)
	if err := os.WriteFile(filepath.Join(halfDir, "manifest.json"), halfRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	// 3) 目录布局与清单不一致
	wrong := mk("wrong", "1.0.0")
	wrongDir := filepath.Join(pluginsRoot, "not-the-right-dir")
	if err := os.MkdirAll(wrongDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wrongRaw, _ := json.Marshal(wrong)
	if err := os.WriteFile(filepath.Join(wrongDir, "manifest.json"), wrongRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wrongDir, "plugin.wasm"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, indexFile)); err != nil {
		t.Fatal(err)
	}

	again, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	rec := again.Recovery()
	if !rec.Rebuilt || rec.Recovered != 1 || len(rec.Skipped) != 3 {
		t.Fatalf("应恢复 1 个并跳过 3 个目录: %+v", rec)
	}
	if list := again.List(); len(list) != 1 || list[0].Name != "good" {
		t.Fatalf("恢复结果不对: %+v", list)
	}
	for _, issue := range rec.Skipped {
		if issue.Path == "" || issue.Reason == "" {
			t.Fatalf("跳过项应带路径和原因: %+v", issue)
		}
	}
}

// TestOpenKeepsValidIndex 验证已有非空合法索引不被重扫改动。
func TestOpenKeepsValidIndex(t *testing.T) {
	root := t.TempDir()
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	recs, err := r.Install([]Package{{Manifest: mk("a", "1.0.0"), Entry: []byte("x")}})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	again, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if again.Recovery().Rebuilt {
		t.Fatal("合法非空索引不应触发恢复")
	}
	if got := again.List(); len(got) != 1 || got[0].ID != recs[0].ID {
		t.Fatalf("已有索引的 ID 不应变化: %+v", got)
	}
}

// TestOpenRejectsCorruptIndex 验证损坏索引仍报错且不被覆盖（不自动重建）。
func TestOpenRejectsCorruptIndex(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, pluginsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	corrupt := []byte(`{"records":`)
	if err := os.WriteFile(filepath.Join(root, indexFile), corrupt, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root); err == nil || !strings.Contains(err.Error(), "索引损坏") {
		t.Fatalf("损坏索引应报错，实际: %v", err)
	}
	after, _ := os.ReadFile(filepath.Join(root, indexFile))
	if string(after) != string(corrupt) {
		t.Fatal("损坏索引不应被自动覆盖")
	}
}

// TestOpenRecoversHighestVersion 验证同一插件多版本并存时保留最高版本并记录警告。
func TestOpenRecoversHighestVersion(t *testing.T) {
	root := t.TempDir()
	m1 := mk("app", "1.0.0")
	m1.Declared.Publisher = "acme.test"
	writeRecoverable(t, root, m1, []byte("v1"))
	m2 := mk("app", "2.0.0")
	m2.Declared.Publisher = "acme.test"
	writeRecoverable(t, root, m2, []byte("v2"))

	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	rec := r.Recovery()
	if !rec.Rebuilt || rec.Recovered != 1 || len(rec.Skipped) != 1 {
		t.Fatalf("多版本应只保留 1 个并警告: %+v", rec)
	}
	list := r.List()
	if len(list) != 1 || list[0].Version != "2.0.0" || list[0].Publisher != "acme.test" {
		t.Fatalf("应保留最高版本 2.0.0: %+v", list)
	}
}

// TestOpenRecoversPythonAndUIFileHashes 验证附加 .py 与 UI 文件进入 FileHashes，__pycache__ 不纳入。
func TestOpenRecoversPythonAndUIFileHashes(t *testing.T) {
	root := t.TempDir()
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	m := mk("pyplug", "1.0.0")
	m.Declared.Mode = manifest.ModePython
	m.Declared.Runtime = manifest.Runtime{Command: "plugin.py"}
	m.Declared.UI = &manifest.UISpec{Entry: "ui/index.html"}
	if _, err := r.Install([]Package{{
		Manifest: m,
		Entry:    []byte("print('hi')"),
		Files: map[string][]byte{
			"truss_sdk.py":  []byte("# sdk"),
			"ui/index.html": []byte("<html></html>"),
			"ui/app.js":     []byte("console.log(1)"),
		},
	}}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	pluginDir := filepath.Join(root, pluginsDir, "pyplug-1.0.0")
	pycache := filepath.Join(pluginDir, "__pycache__")
	if err := os.MkdirAll(pycache, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pycache, "truss_sdk.cpython-312.pyc"), []byte("bytecode"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, indexFile)); err != nil {
		t.Fatal(err)
	}

	again, err := Open(root)
	if err != nil {
		t.Fatalf("恢复打开失败: %v", err)
	}
	list := again.List()
	if len(list) != 1 {
		t.Fatalf("应恢复 1 个插件: %+v", list)
	}
	fh := list[0].FileHashes
	for _, key := range []string{"plugin.py", "manifest.json", "truss_sdk.py", "ui/index.html", "ui/app.js"} {
		if fh[key] == "" {
			t.Fatalf("FileHashes 缺少 %q: %+v", key, fh)
		}
	}
	if _, ok := fh["__pycache__/truss_sdk.cpython-312.pyc"]; ok {
		t.Fatalf("__pycache__ 不应纳入 FileHashes: %+v", fh)
	}
}
