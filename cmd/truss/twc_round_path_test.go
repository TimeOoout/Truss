// 本文件（twc_round_path_test.go）：CR-348 CLI 在子目录调用 round journal 时发送 canonical 项目根。
//
// truss: v2.5.8-alpha
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestHostRoundCallSendsCanonicalProjectRoot(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	if err := os.MkdirAll(filepath.Join(proj, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(proj, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	wantRoot, pjDir, err := cliProjectContext(sub)
	if err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	tokenPath := filepath.Join(dataDir, "projects", CLIProjectID(pjDir), "project.token")
	if err := os.MkdirAll(filepath.Dir(tokenPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tokenPath, []byte("ptok"), 0o644); err != nil {
		t.Fatal(err)
	}
	var sent map[string]any
	var projectHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		projectHeader = r.Header.Get("X-Truss-Project")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &sent)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"roundId":"r1"}}`))
	}))
	defer srv.Close()
	if code := hostRoundCall(srv.Listener.Addr().String(), dataDir, sub, "journal", map[string]any{"dir": sub, "round": "r1"}); code != 0 {
		t.Fatalf("hostRoundCall exit=%d", code)
	}
	if sent["dir"] != wantRoot || projectHeader != wantRoot {
		t.Fatalf("CLI 应发送 canonical 项目根: dir=%v header=%q want=%q", sent["dir"], projectHeader, wantRoot)
	}
	if sent["round"] != "r1" {
		t.Fatalf("journal payload 丢字段: %#v", sent)
	}
}
