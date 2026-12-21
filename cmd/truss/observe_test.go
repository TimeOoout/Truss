package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStatusLogsAndRunHistoryCLI(t *testing.T) {
	data := t.TempDir()
	if err := os.MkdirAll(filepath.Join(data, ".truss"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, ".truss", "admin.token"), []byte("tok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var paths []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		switch {
		case r.URL.Path == "/healthz":
			_, _ = w.Write([]byte(`{"status":"ok","version":"test"}`))
		case r.URL.Path == "/v1/plugins/status":
			_, _ = w.Write([]byte(`{"plugins":[{"id":"a@1.0.0","state":"running","layer":0}]}`))
		case r.URL.Path == "/v1/logs":
			_, _ = w.Write([]byte(`{"events":[{"ts":"2026-12-20T00:00:00Z","level":"info","name":"x","fields":{"a":1}}]}`))
		case r.URL.Path == "/v1/runs":
			_, _ = w.Write([]byte(`{"runs":[{"runId":"r1","status":"succeeded","startedAt":"2026-12-20T00:00:00Z","projectRoot":"D:/x"}]}`))
		case r.URL.Path == "/v1/runs/r1":
			_, _ = w.Write([]byte(`{"run":{"runId":"r1"}}`))
		case r.URL.Path == "/v1/admin/projects/ensure":
			_, _ = w.Write([]byte(`{"projectId":"p","token":"ptok"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	dataDir := filepath.Join(data, ".truss")
	if code := runStatus([]string{"-addr", ts.URL, "-data", dataDir, "-json"}); code != 0 {
		t.Fatalf("status exit=%d", code)
	}
	if code := runLogs([]string{"-addr", ts.URL, "-data", dataDir, "-lines", "5"}); code != 0 {
		t.Fatalf("logs exit=%d", code)
	}
	if code := runWorkflowHistory("list", []string{"-addr", ts.URL, "-data", dataDir}); code != 0 {
		t.Fatalf("run list exit=%d", code)
	}
	if code := runWorkflowHistory("get", []string{"-addr", ts.URL, "-data", dataDir, "-json", "r1"}); code != 0 {
		t.Fatalf("run get exit=%d", code)
	}
	joined := strings.Join(paths, ",")
	for _, want := range []string{"/healthz", "/v1/plugins/status", "/v1/logs?lines=5", "/v1/runs", "/v1/runs/r1"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing request %s in %s", want, joined)
		}
	}
}
