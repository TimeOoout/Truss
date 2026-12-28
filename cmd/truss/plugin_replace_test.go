// 本文件（plugin_replace_test.go）：插件生命周期标识解析与 --replace 同版本重装回归。
//
// truss: v2.7.2-alpha

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/platform/build"
)

func TestResolvePluginSelector(t *testing.T) {
	plugins := []pluginListEntry{
		{ID: "u1", Publisher: "github.com/alice", Name: "dup", Version: "1.0.0"},
		{ID: "u2", Publisher: "github.com/bob", Name: "dup", Version: "1.0.0"},
		{ID: "u3", Publisher: "github.com/alice", Name: "solo", Version: "2.0.0"},
	}
	cases := []struct {
		arg, want string
	}{
		{"u2", "u2"},
		{"github.com/alice/dup", "u1"},
		{"SOLO", "u3"},
		{"github.com/bob/dup@1.0.0", "u2"},
	}
	for _, tc := range cases {
		got, err := resolvePluginSelector(plugins, tc.arg)
		if err != nil || got != tc.want {
			t.Fatalf("resolve(%q)=%q,%v want %q", tc.arg, got, err, tc.want)
		}
	}
	if _, err := resolvePluginSelector(plugins, "dup"); err == nil || !strings.Contains(err.Error(), "多个已安装记录") {
		t.Fatalf("ambiguous short name must fail with hint: %v", err)
	}
	if _, err := resolvePluginSelector(plugins, "missing"); err == nil || !strings.Contains(err.Error(), "未找到已安装插件") {
		t.Fatalf("missing plugin must fail clearly: %v", err)
	}
}

func TestPluginInstallCLIReplaceSameVersion(t *testing.T) {
	meta := []byte(`{"name":"text-tools","version":"1.0.0","publisher":"github.com/TimeOoout","tools":[{"name":"Ping","description":"p","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"capabilities":[]}]}`)
	_, archive, err := build.Assemble(meta, []byte("print('ok')"), build.TargetPython, "python")
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	dataDir := filepath.Join(data, ".truss")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "admin.token"), []byte("tok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(data, "text-tools.zip")
	if err := os.WriteFile(zipPath, archive, 0o644); err != nil {
		t.Fatal(err)
	}
	installs := 0
	var methods []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Truss-Token") != "tok" {
			http.Error(w, `{"error":"bad token"}`, 401)
			return
		}
		methods = append(methods, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/plugins":
			_, _ = w.Write([]byte(`{"plugins":[{"id":"uuid-old","name":"text-tools","version":"1.0.0","publisher":"github.com/timeooout"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/plugins/install":
			installs++
			if installs == 1 {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"registry: 安装被拒绝: [M-016] 清单 github.com/timeooout/text-tools@1.0.0 与 manifests[0] 重复"}`))
				return
			}
			_, _ = w.Write([]byte(`{"activated":true,"installed":[{"id":"uuid-new","name":"text-tools","version":"1.0.0"}]}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/plugins/uuid-old":
			_, _ = w.Write([]byte(`{"removed":"uuid-old"}`))
		default:
			http.Error(w, `{"error":"unexpected"}`, 500)
		}
	}))
	defer ts.Close()
	if code := runPluginInstall([]string{"-addr", ts.URL, "-data", dataDir, "--replace", zipPath}); code != 0 {
		t.Fatalf("--replace install exit=%d, methods=%v", code, methods)
	}
	if installs != 2 {
		t.Fatalf("replace should retry install once, got %d", installs)
	}
	joined := strings.Join(methods, " | ")
	if !strings.Contains(joined, "DELETE /v1/plugins/uuid-old") {
		t.Fatalf("replace did not uninstall the matching record: %s", joined)
	}
}
