// 本文件（cache_test.go）：runstore runs 缓存淘汰策略测试。
//
// truss: v2.5.8-alpha

package runstore

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanRunCacheRemovesOldestAndPreservesActive(t *testing.T) {
	root := t.TempDir()
	mk := func(name string, size int, at time.Time) {
		t.Helper()
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "data.bin"), make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, at, at); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	mk("old", 100, now.Add(-2*time.Hour))
	mk("mid", 100, now.Add(-time.Hour))
	mk("active", 100, now)
	if _, _, err := CleanRunCache(root, 150, map[string]bool{"active": true}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"old", "mid"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("最旧目录 %s 应被清理: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "active")); err != nil {
		t.Fatalf("活动目录应保留: %v", err)
	}
	// maxBytes<=0 禁用清理。
	if n, _, err := CleanRunCache(root, 0, nil); err != nil || n != 0 {
		t.Fatalf("禁用清理不应删除: n=%d err=%v", n, err)
	}
}
