package registry

import (
	"os"
	"path/filepath"
	"testing"
)

// CR-203 回归：升级后的后续包失败，恢复旧版本目录与索引，不丢旧记录。
func TestInstallFailureRestoresUpgradedPlugin(t *testing.T) {
	r := openTemp(t)
	oldRecs, err := r.Install([]Package{{Manifest: mk("a", "1.0.0"), Entry: []byte("v1")}})
	if err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(r.root, pluginsDir, oldRecs[0].Dir, oldRecs[0].Entry)

	bad := mk("b", "1.0.0")
	_, err = r.Install([]Package{
		{Manifest: mk("a", "2.0.0"), Entry: []byte("v2")},
		{Manifest: bad, Entry: []byte("bad"), Files: map[string][]byte{"../evil": []byte("x")}},
	})
	if err == nil {
		t.Fatal("第二批安装应失败")
	}
	list := r.List()
	if len(list) != 1 || list[0].Version != "1.0.0" || list[0].ID != oldRecs[0].ID {
		t.Fatalf("失败后应恢复旧记录，实际 %+v", list)
	}
	raw, err := os.ReadFile(oldPath)
	if err != nil || string(raw) != "v1" {
		t.Fatalf("失败后应恢复旧产物: %q %v", raw, err)
	}
}
