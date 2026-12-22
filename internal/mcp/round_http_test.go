package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
)

func TestMCPRoundJournalUsesHostHTTP(t *testing.T) {
	root := t.TempDir()
	pj := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pj, "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	found, err := project.FindProjectRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	wantRoot := filepath.Dir(canonicalMCPProjectDir(found))
	sum := sha256.Sum256([]byte(canonicalMCPProjectDir(found)))
	id := hex.EncodeToString(sum[:8])
	dataDir := t.TempDir()
	tf := filepath.Join(dataDir, "projects", id, "project.token")
	if err := os.MkdirAll(filepath.Dir(tf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tf, []byte("ptok"), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotPath, gotToken, gotBody string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotToken = r.URL.Path, r.Header.Get("X-Truss-Token")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		_, _ = w.Write([]byte(`{"ok":true,"result":{"schema":"truss.round-journal/v1","roundId":"r1"}}`))
	}))
	defer ts.Close()
	s := &server{cfg: Config{Addr: ts.URL, DataDir: dataDir}}
	got, err := s.callTool(context.Background(), "round_journal", json.RawMessage(`{"dir":"`+filepath.ToSlash(sub)+`","round":"r1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/project/round/journal" || gotToken != "ptok" || gotBody == "" {
		t.Fatalf("round_journal 必须走 host HTTP/project token: path=%s token=%s body=%s", gotPath, gotToken, gotBody)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(gotBody), &sent); err != nil {
		t.Fatal(err)
	}
	if sent["dir"] != wantRoot {
		t.Fatalf("MCP 应把子目录规范化为项目根: got=%v want=%s body=%s", sent["dir"], wantRoot, gotBody)
	}
	if m, ok := got.(map[string]any); !ok || m["schema"] != "truss.round-journal/v1" {
		t.Fatalf("host result 未解包: %#v", got)
	}
}
