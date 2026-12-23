package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPWriteToolsRequireAllowAndCallHost(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".truss"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".truss", "admin.token"), []byte("secret-token\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(root, "proj")
	if err := os.MkdirAll(filepath.Join(projDir, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "truss.project", "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotPath, gotToken, gotBody string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotToken = r.Header.Get("X-Truss-Token")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		if r.URL.Path == "/v1/admin/projects/ensure" {
			_, _ = w.Write([]byte(`{"projectId":"p","token":"ptok"}`))
			return
		}
		if r.URL.Path == "/v1/project/run" {
			_, _ = w.Write([]byte(`{"ok":true,"result":{"runId":"r1"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer ts.Close()

	if got := toolDefinitions(false); len(got) != 13 {
		t.Fatalf("read-only tools=%d, want 13", len(got))
	}
	if got := toolDefinitions(true); len(got) != 27 {
		t.Fatalf("allow-write tools=%d, want 27", len(got))
	}
	ro := &server{cfg: Config{DataDir: filepath.Join(root, ".truss")}}
	if _, err := ro.callTool(context.Background(), "workflow_run", json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(), "-allow-write") {
		t.Fatalf("未授权写工具应被拒绝: %v", err)
	}
	s := &server{cfg: Config{DataDir: filepath.Join(root, ".truss"), Addr: strings.TrimPrefix(ts.URL, "http://"), AllowWrite: true}}
	runRaw, _ := json.Marshal(map[string]string{"dir": projDir, "workflow": "default"})
	raw, _ := s.callTool(context.Background(), "workflow_run", json.RawMessage(runRaw))
	if raw == nil || gotPath != "/v1/project/run/async" || gotToken != "ptok" || !strings.Contains(gotBody, `"workflow":"default"`) {
		t.Fatalf("workflow_run 调宿主不对: path=%q token=%q body=%q", gotPath, gotToken, gotBody)
	}
	if _, err := s.callTool(context.Background(), "run_answer", json.RawMessage(`{"run":"r1","node":"choose","answer":"A"}`)); err != nil {
		t.Fatalf("run_answer: %v", err)
	}
	if gotPath != "/v1/runs/r1/answer" || !strings.Contains(gotBody, `"node":"choose"`) {
		t.Fatalf("run_answer 调宿主不对: path=%q body=%q", gotPath, gotBody)
	}
}
