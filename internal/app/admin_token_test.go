// 本文件（admin_token_test.go）：CR-372 admin.token 跨重启复用、显式替换才轮换。
//
// truss: v2.7.0-alpha

package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEnsureAdminTokenPersistsAcrossStarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin.token")
	first, err := ensureAdminToken(path)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	second, err := ensureAdminToken(path)
	if err != nil {
		t.Fatal(err)
	}
	if first == "" || first != second {
		t.Fatalf("existing admin.token must be reused across starts: first=%q second=%q", first, second)
	}
	if info, err := os.Stat(path); err != nil || !info.ModTime().After(old) {
		t.Fatalf("reused token startup must refresh mtime for CLI/MCP project-token re-ensure: info=%v err=%v", info, err)
	}
	if err := os.WriteFile(path, []byte("rotated-by-operator\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rotated, err := ensureAdminToken(path)
	if err != nil {
		t.Fatal(err)
	}
	if rotated != "rotated-by-operator" {
		t.Fatalf("explicit replacement should rotate token, got %q", rotated)
	}
}
