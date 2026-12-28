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

func TestPluginInstallCLIUploadsZipAndDirectory(t *testing.T) {
	data := t.TempDir()
	dataDir := filepath.Join(data, ".truss")
	if err := os.MkdirAll(filepath.Join(data, ".truss"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, ".truss", "admin.token"), []byte("tok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(data, "pkgs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.zip", "b.zip"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("zip-"+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var bodies []string
	var paths []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.Header.Get("X-Truss-Token") != "tok" {
			http.Error(w, `{"error":"bad headers"}`, 401)
			return
		}
		if r.URL.Path == "/v1/plugins/install" {
			if r.Header.Get("Content-Type") != "application/zip" {
				http.Error(w, `{"error":"bad content type"}`, 400)
				return
			}
			raw, _ := io.ReadAll(r.Body)
			bodies = append(bodies, string(raw))
		}
		if r.URL.Path == "/v1/plugins" {
			_, _ = w.Write([]byte(`{"plugins":[{"id":"a@1.0.0","name":"a","version":"1.0.0","publisher":""}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"installed":[{"id":"a@1.0.0"}]}`))
	}))
	defer ts.Close()
	if code := runPluginInstall([]string{"-addr", ts.URL, "-data", dataDir, dir}); code != 0 {
		t.Fatalf("install exit=%d", code)
	}
	if len(paths) != 2 || paths[0] != "/v1/plugins/install" || bodies[0] != "zip-a.zip" || bodies[1] != "zip-b.zip" {
		t.Fatalf("目录应展开并安装两个 zip: paths=%v bodies=%v", paths, bodies)
	}
	if code := runPluginGet([]string{"-addr", ts.URL, "-data", dataDir}, "list"); code != 0 {
		t.Fatalf("list exit=%d", code)
	}
	if paths[len(paths)-1] != "/v1/plugins" {
		t.Fatalf("list 路径不对: %v", paths)
	}
	if code := runPluginAction("open", []string{"-addr", ts.URL, "-data", dataDir, "a@1.0.0"}); code != 0 {
		t.Fatalf("open exit=%d", code)
	}
	if !strings.HasSuffix(paths[len(paths)-1], "/v1/plugins/a@1.0.0/open") {
		t.Fatalf("open 路径不对: %v", paths)
	}
}
