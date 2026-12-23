// 本文件（build_security_test.go）：CR-361 /v1/build 粘贴源码 publisher 路径校验顺序回归。
//
// truss: v2.5.9-alpha

package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildFilesRejectsUnsafePublisherBeforeRemoveAll(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	victim := filepath.Join(root, "victim", "x")
	if err := os.MkdirAll(victim, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(victim, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("must survive"), 0o644); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(BuildRequest{Files: []SourceFile{{
		Name:    "plugin.json",
		Content: `{"name":"x","publisher":"../../victim"}`,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	h := handleBuild(nil, "tok", false, dataDir)
	req := httptest.NewRequest(http.MethodPost, "/v1/build", bytes.NewReader(body))
	req.Header.Set("X-Truss-Token", "tok")
	w := httptest.NewRecorder()
	h(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("unsafe publisher should be rejected before build: %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("unsafe publisher deleted a path outside data/src: %v", err)
	}
}

func TestCheckPublisherPath(t *testing.T) {
	for _, p := range []string{"github.com/foo", "timeooout"} {
		if err := checkPublisherPath(p); err != nil {
			t.Errorf("valid publisher %q rejected: %v", p, err)
		}
	}
	for _, p := range []string{"", "../x", `a\\b`, "/abs", "a//b", "a/../b", "a/./b"} {
		if err := checkPublisherPath(p); err == nil {
			t.Errorf("unsafe publisher %q accepted", p)
		}
	}
}
