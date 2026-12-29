// 本文件（plugin_describe_test.go）：016 插件发现 HTTP 合约测试（列表摘要 / selector 与 id 详情 / 错误码 / 鉴权）。
//
// truss: v2.7.6-alpha

package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/registry"
)

const describeTestManifest = `{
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
      "outputSchema": {"type":"object"}
    }],
    "runtime": {"command": "plugin.py", "health": {}},
    "metadata": {}
  }
}`

func describeTestRecord(id, publisher string) registry.Record {
	return registry.Record{
		ID: id, Name: "demo", Version: "1.2.3", Publisher: publisher,
		Hash: "hash", InstalledAt: time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC),
		Manifest: json.RawMessage(describeTestManifest),
	}
}

func TestPluginListIncludesDiscoveryFields(t *testing.T) {
	rec := describeTestRecord("rec-demo", "acme.test")
	h := NewRouter("test", WithInsecureNoAuth(),
		WithPluginLister(func() []registry.Record { return []registry.Record{rec} }),
		WithPluginStatus(func() []PluginStatus {
			return []PluginStatus{{ID: "acme.test/demo@1.2.3", State: "running", Layer: 0, Note: "ready"}}
		}))
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/plugins", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("状态码=%d", recorder.Code)
	}
	var resp struct {
		Plugins []struct {
			ID     string `json:"id"`
			Plugin string `json:"plugin"`
			NodeID string `json:"nodeId"`
			Status struct {
				State string `json:"state"`
				Note  string `json:"note"`
			} `json:"status"`
			Tools []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"tools"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Plugins) != 1 || resp.Plugins[0].ID != "rec-demo" || resp.Plugins[0].Plugin != "acme.test/demo" || resp.Plugins[0].NodeID != "acme.test/demo@1.2.3" {
		t.Fatalf("列表身份字段不对: %+v", resp.Plugins)
	}
	if resp.Plugins[0].Status.State != "running" || resp.Plugins[0].Status.Note != "ready" {
		t.Fatalf("列表状态不对: %+v", resp.Plugins[0].Status)
	}
	if len(resp.Plugins[0].Tools) != 1 || resp.Plugins[0].Tools[0].Name != "home_snapshot" || resp.Plugins[0].Tools[0].Description != "读取小窝快照" {
		t.Fatalf("列表工具摘要不对: %+v", resp.Plugins[0].Tools)
	}
}

func TestPluginDescribeRoutes(t *testing.T) {
	rec := describeTestRecord("rec-demo", "acme.test")
	other := describeTestRecord("rec-other", "other.test")
	records := []registry.Record{rec}
	h := NewRouter("test", WithInsecureNoAuth(),
		WithPluginLister(func() []registry.Record { return records }),
		WithPluginStatus(func() []PluginStatus {
			return []PluginStatus{{ID: "acme.test/demo@1.2.3", State: "running", Layer: 2}}
		}))
	get := func(target string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		h.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		return recorder
	}
	var detail struct {
		Plugin struct {
			ID     string `json:"id"`
			Plugin string `json:"plugin"`
			Status struct {
				State string `json:"state"`
				Layer int    `json:"layer"`
			} `json:"status"`
			Tools []struct {
				Name        string          `json:"name"`
				Description string          `json:"description"`
				InputSchema json.RawMessage `json:"inputSchema"`
			} `json:"tools"`
		} `json:"plugin"`
	}
	for _, target := range []string{
		"/v1/plugins/describe?plugin=" + url.QueryEscape("acme.test/demo@1.2.3"),
		"/v1/plugins/describe?plugin=" + url.QueryEscape("rec-demo"),
		"/v1/plugins/rec-demo/describe",
	} {
		r := get(target)
		if r.Code != http.StatusOK {
			t.Fatalf("%s 状态码=%d body=%s", target, r.Code, r.Body.String())
		}
		if err := json.Unmarshal(r.Body.Bytes(), &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Plugin.ID != "rec-demo" || detail.Plugin.Plugin != "acme.test/demo" || detail.Plugin.Status.State != "running" || detail.Plugin.Status.Layer != 2 {
			t.Fatalf("%s 详情身份/状态不对: %+v", target, detail.Plugin)
		}
		if len(detail.Plugin.Tools) != 1 || detail.Plugin.Tools[0].Name != "home_snapshot" ||
			!strings.Contains(string(detail.Plugin.Tools[0].InputSchema), `"root"`) {
			t.Fatalf("%s 工具 schema 不对: %+v", target, detail.Plugin.Tools)
		}
	}
	if r := get("/v1/plugins/describe?plugin=missing"); r.Code != http.StatusNotFound || !strings.Contains(r.Body.String(), "未找到已安装插件") {
		t.Fatalf("未知插件应为 404: %d %s", r.Code, r.Body.String())
	}
	if r := get("/v1/plugins/describe"); r.Code != http.StatusBadRequest {
		t.Fatalf("缺少选择器应为 400: %d", r.Code)
	}
	if r := get("/v1/plugins/missing/describe"); r.Code != http.StatusNotFound {
		t.Fatalf("未知 id 路径应为 404: %d", r.Code)
	}
	records = []registry.Record{rec, other}
	if r := get("/v1/plugins/describe?plugin=demo"); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "匹配到多条") {
		t.Fatalf("短名歧义应为 400: %d %s", r.Code, r.Body.String())
	}
}

func TestPluginDescribeRequiresAdminToken(t *testing.T) {
	rec := describeTestRecord("rec-demo", "acme.test")
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}),
		WithPluginLister(func() []registry.Record { return []registry.Record{rec} }))
	req := httptest.NewRequest(http.MethodGet, "/v1/plugins/describe?plugin=rec-demo", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("无 admin token 应 403: %d", w.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/v1/plugins/describe?plugin=rec-demo", nil)
	req.Header.Set("X-Truss-Token", "admin")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("admin token 应 200: %d %s", w.Code, w.Body.String())
	}
}
