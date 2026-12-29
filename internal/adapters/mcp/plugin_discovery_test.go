// 本文件（plugin_discovery_test.go）：016 MCP plugin_list / plugin_describe 的在线优先、离线回退与默认只读注册测试。
//
// truss: v2.7.6-alpha

package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const discoveryTestManifest = `{
  "apiVersion": "truss/v1",
  "declared": {
    "name": "demo",
    "version": "1.2.3",
    "publisher": "acme.test",
    "mode": "python",
    "sdk": true,
    "tools": [{
      "name": "home_snapshot",
      "description": "读取小窝快照",
      "inputSchema": {"type":"object","properties":{"root":{"type":"string"}},"required":["root"]},
      "outputSchema": {"type":"object"},
      "capabilities": ["project.read"]
    }],
    "runtime": {"command": "plugin.py", "health": {}},
    "metadata": {}
  }
}`

func writeDiscoveryIndex(t *testing.T, dir string) {
	t.Helper()
	idx := map[string]any{
		"version": "test",
		"records": []map[string]any{{
			"id": "rec-demo", "name": "demo", "version": "1.2.3", "publisher": "acme.test",
			"dir": "acme.test/demo-1.2.3", "entry": "plugin.py", "hash": "hash-demo",
			"installedAt": "2026-12-29T10:00:00Z", "manifest": json.RawMessage(discoveryTestManifest),
		}},
	}
	raw, err := json.Marshal(idx)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMCPPluginDiscoveryDefaultsAreReadOnly(t *testing.T) {
	ro := map[string]bool{}
	for _, d := range toolDefinitions(false) {
		ro[d.Name] = true
	}
	for _, name := range []string{"plugin_list", "plugin_describe"} {
		if !ro[name] {
			t.Fatalf("%s 应在默认只读工具里", name)
		}
	}
	if ro["plugin_call"] {
		t.Fatal("plugin_call 仍应只在 -allow-write 中")
	}
}

func TestMCPPluginListAndDescribeOfflineFallback(t *testing.T) {
	dir := t.TempDir()
	writeDiscoveryIndex(t, dir)
	s := &server{cfg: Config{DataDir: dir, Addr: "127.0.0.1:1"}}
	ctx := context.Background()

	listRaw, err := s.callTool(ctx, "plugin_list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("plugin_list offline: %v", err)
	}
	listJSON, _ := json.Marshal(listRaw)
	var list struct {
		Plugins []struct {
			ID     string `json:"id"`
			Plugin string `json:"plugin"`
			NodeID string `json:"nodeId"`
			Status struct {
				State string `json:"state"`
			} `json:"status"`
			Tools []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"tools"`
		} `json:"plugins"`
		Source string `json:"source"`
		Note   string `json:"note"`
	}
	if err := json.Unmarshal(listJSON, &list); err != nil {
		t.Fatalf("plugin_list 结果不是合法 JSON: %s (%v)", listJSON, err)
	}
	if list.Source != "offline" || list.Note == "" || len(list.Plugins) != 1 {
		t.Fatalf("离线 plugin_list 形状不对: %s", listJSON)
	}
	p := list.Plugins[0]
	if p.ID != "rec-demo" || p.Plugin != "acme.test/demo" || p.NodeID != "acme.test/demo@1.2.3" || p.Status.State != "unknown" {
		t.Fatalf("离线列表身份/状态不对: %+v", p)
	}
	if len(p.Tools) != 1 || p.Tools[0].Name != "home_snapshot" || p.Tools[0].Description != "读取小窝快照" {
		t.Fatalf("离线列表工具简述不对: %+v", p.Tools)
	}

	for _, selector := range []string{"acme.test/demo@1.2.3", "demo", "rec-demo"} {
		descRaw, err := s.callTool(ctx, "plugin_describe", []byte(`{"plugin":"`+selector+`"}`))
		if err != nil {
			t.Fatalf("plugin_describe %q offline: %v", selector, err)
		}
		b, _ := json.Marshal(descRaw)
		var desc struct {
			Plugin struct {
				ID     string `json:"id"`
				Plugin string `json:"plugin"`
				Status struct {
					State string `json:"state"`
				} `json:"status"`
				Tools []struct {
					Name         string          `json:"name"`
					InputSchema  json.RawMessage `json:"inputSchema"`
					Capabilities []string        `json:"capabilities"`
				} `json:"tools"`
			} `json:"plugin"`
			Source string `json:"source"`
		}
		if err := json.Unmarshal(b, &desc); err != nil {
			t.Fatalf("plugin_describe 结果非法: %s (%v)", b, err)
		}
		if desc.Source != "offline" || desc.Plugin.ID != "rec-demo" || desc.Plugin.Plugin != "acme.test/demo" || desc.Plugin.Status.State != "unknown" {
			t.Fatalf("离线 describe %q 身份/来源不对: %s", selector, b)
		}
		if len(desc.Plugin.Tools) != 1 || desc.Plugin.Tools[0].Name != "home_snapshot" ||
			!strings.Contains(string(desc.Plugin.Tools[0].InputSchema), `"root"`) || len(desc.Plugin.Tools[0].Capabilities) != 1 {
			t.Fatalf("离线 describe %q 工具 schema 不对: %s", selector, b)
		}
	}
	if _, err := s.callTool(ctx, "plugin_describe", json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(), "选择器") {
		t.Fatalf("缺少选择器应报错: %v", err)
	}
	if _, err := s.callTool(ctx, "plugin_describe", json.RawMessage(`{"plugin":"missing"}`)); err == nil || !strings.Contains(err.Error(), "未找到已安装插件") {
		t.Fatalf("未知插件应报错: %v", err)
	}
}

func TestMCPPluginDiscoveryPrefersHost(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "admin.token"), []byte("secret-token\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotListPath, gotListToken, gotDescribePath, gotSelector string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/plugins":
			gotListPath, gotListToken = r.URL.Path, r.Header.Get("X-Truss-Token")
			_, _ = w.Write([]byte(`{"plugins":[{"id":"rec-demo","plugin":"acme.test/demo","nodeId":"acme.test/demo@1.2.3","version":"1.2.3","status":{"state":"running"},"tools":[{"name":"home_snapshot","description":"读取小窝快照"}]}]}`))
		case "/v1/plugins/describe":
			gotDescribePath, gotSelector = r.URL.Path, r.URL.Query().Get("plugin")
			_, _ = w.Write([]byte(`{"plugin":{"id":"rec-demo","plugin":"acme.test/demo","nodeId":"acme.test/demo@1.2.3","version":"1.2.3","status":{"state":"running"},"tools":[{"name":"home_snapshot","description":"读取小窝快照","inputSchema":{"type":"object"}}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	s := &server{cfg: Config{DataDir: dir, Addr: strings.TrimPrefix(ts.URL, "http://")}}
	ctx := context.Background()

	listRaw, err := s.callTool(ctx, "plugin_list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("plugin_list live: %v", err)
	}
	b, _ := json.Marshal(listRaw)
	if gotListPath != "/v1/plugins" || gotListToken != "secret-token" || !strings.Contains(string(b), `"source":"host"`) || !strings.Contains(string(b), `"state":"running"`) {
		t.Fatalf("在线 plugin_list 未走宿主或字段不对: path=%q token=%q body=%s", gotListPath, gotListToken, b)
	}

	descRaw, err := s.callTool(ctx, "plugin_describe", json.RawMessage(`{"plugin":"acme.test/demo@1.2.3"}`))
	if err != nil {
		t.Fatalf("plugin_describe live: %v", err)
	}
	db, _ := json.Marshal(descRaw)
	if gotDescribePath != "/v1/plugins/describe" || gotSelector != "acme.test/demo@1.2.3" || !strings.Contains(string(db), `"source":"host"`) || !strings.Contains(string(db), `"inputSchema"`) {
		t.Fatalf("在线 plugin_describe 未走宿主或字段不对: path=%q selector=%q body=%s", gotDescribePath, gotSelector, db)
	}
}
