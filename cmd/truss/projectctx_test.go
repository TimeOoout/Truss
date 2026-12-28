// 本文件（projectctx_test.go）：项目 token 无法落盘时的内存 token 回退回归。
//
// truss: v2.7.2-alpha

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureCLIProjectTokenUsesMemoryTokenWhenPersistFails(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "proj", "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "admin.token"), []byte("admin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// 用普通文件占住 projects 路径，使 os.MkdirAll 必然失败（等价于目录不可写/权限拒绝）。
	if err := os.WriteFile(filepath.Join(dataDir, "projects"), []byte("blocker"), 0o600); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Truss-Token") != "admin" {
			http.Error(w, "bad token", http.StatusForbidden)
			return
		}
		if r.URL.Path != "/v1/admin/projects/ensure" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"token": "ptok-memory"})
	}))
	defer ts.Close()
	tok, err := ensureCLIProjectToken(ts.URL, dataDir, filepath.Dir(pjDir))
	if err != nil {
		t.Fatalf("拿到宿主 token 时不应因本地落盘失败而失败: %v", err)
	}
	if tok != "ptok-memory" {
		t.Fatalf("token=%q want ptok-memory", tok)
	}
}
