package app

import (
	"github.com/TimeOoout/truss/internal/host"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// CR-202 回归：刚创建的空锁不删除（防双实例），mtime 超过 5 秒的残锁才清理。
func TestEmptyLockRecentIsNotRemoved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".lock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := host.LockDataDir(dir); err == nil {
		t.Fatal("刚创建的空 .lock 不应被清理并抢锁")
	}
	old := time.Now().Add(-10 * time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	unlock, err := host.LockDataDir(dir)
	if err != nil {
		t.Fatalf("过期空 .lock 应清理后可锁: %v", err)
	}
	defer unlock()
}
