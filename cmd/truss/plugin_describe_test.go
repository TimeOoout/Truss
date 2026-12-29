// 本文件（plugin_describe_test.go）：`truss plugin describe` 走宿主发现端点（016）。
//
// truss: v2.7.6-alpha

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPluginDescribeCLIUsesDescribeEndpoint(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "admin.token"), []byte("tok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotMethod, gotPath, gotSelector, gotToken string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		gotSelector, gotToken = r.URL.Query().Get("plugin"), r.Header.Get("X-Truss-Token")
		_, _ = w.Write([]byte(`{"plugin":{"id":"rec-demo","plugin":"acme.test/demo","version":"1.2.3","tools":[{"name":"home_snapshot","inputSchema":{"type":"object"}}]}}`))
	}))
	defer ts.Close()
	code := runPlugin([]string{"describe", "-addr", ts.URL, "-data", dataDir, "acme.test/demo@1.2.3"})
	if code != 0 {
		t.Fatalf("plugin describe 退出码=%d", code)
	}
	if gotMethod != http.MethodGet || gotPath != "/v1/plugins/describe" || gotSelector != "acme.test/demo@1.2.3" || gotToken != "tok" {
		t.Fatalf("plugin describe 请求不对: method=%q path=%q selector=%q token=%q", gotMethod, gotPath, gotSelector, gotToken)
	}
	if code := runPluginDescribe([]string{"-data", dataDir}); code != 2 {
		t.Fatalf("缺少选择器应退出 2: %d", code)
	}
}
