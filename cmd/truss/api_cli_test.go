package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAPICheckAndRepairCLI(t *testing.T) {
	data := t.TempDir()
	if err := os.MkdirAll(filepath.Join(data, ".truss"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, ".truss", "admin.token"), []byte("tok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var lastPath, lastBody, lastMethod, lastToken string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastPath = r.URL.Path
		lastMethod = r.Method
		lastToken = r.Header.Get("X-Truss-Token")
		raw, _ := io.ReadAll(r.Body)
		lastBody = string(raw)
		switch r.URL.Path {
		case "/v1/check":
			_, _ = w.Write([]byte(`{"ok":false,"violations":[]}`))
		case "/v1/repair":
			_, _ = w.Write([]byte(`{"feasible":true,"status":"verified"}`))
		case "/v1/plugins/a@1.0.0/manifest":
			_, _ = w.Write([]byte(`{"name":"a","version":"1.0.0"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	dataDir := filepath.Join(data, ".truss")
	manifest := filepath.Join(data, "plugin.json")
	if err := os.WriteFile(manifest, []byte(`{"name":"a","version":"1.0.0","publisher":"github.com/timeooout"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runGateCLI("check", []string{"-addr", ts.URL, "-data", dataDir, manifest}); code != 1 {
		t.Fatalf("check ok=false 应退出 1，actual=%d", code)
	}
	if lastPath != "/v1/check" || lastToken != "tok" || !strings.Contains(lastBody, `"manifests"`) {
		t.Fatalf("check 请求不对: %s %s %s", lastPath, lastToken, lastBody)
	}
	if code := runGateCLI("repair", []string{"-addr", ts.URL, "-data", dataDir, "-budget", "50", manifest}); code != 0 {
		t.Fatalf("repair feasible=true 应退出 0，actual=%d", code)
	}
	if lastPath != "/v1/repair" || !strings.Contains(lastBody, `"budget":50`) {
		t.Fatalf("repair 请求不对: %s %s", lastPath, lastBody)
	}
	if code := runPluginManifest([]string{"-addr", ts.URL, "-data", dataDir, "a@1.0.0"}); code != 0 || lastPath != "/v1/plugins/a@1.0.0/manifest" {
		t.Fatalf("plugin manifest: code=%d path=%s", code, lastPath)
	}
	if code := runAPI([]string{"-addr", ts.URL, "-data", dataDir, "-token", "plugin-token", "-body", `{"x":1}`, "POST", "/v1/capability"}); code != 1 {
		// 该 mock 没实现 /v1/capability，应返回非 0，但请求已发出。
		t.Fatalf("api 未知端点应返回 1: %d", code)
	}
	if lastPath != "/v1/capability" || lastMethod != "POST" || lastToken != "plugin-token" || lastBody != `{"x":1}` {
		t.Fatalf("api 请求不对: method=%s path=%s token=%s body=%s", lastMethod, lastPath, lastToken, lastBody)
	}
}
