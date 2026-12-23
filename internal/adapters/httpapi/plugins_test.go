package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/registry"
)

// TestPluginListEndpoint 验证 /v1/plugins 返回注入的安装记录。
func TestPluginListEndpoint(t *testing.T) {
	installed := []registry.Record{{
		ID:          "018f4c2a-7b3e-7c9a-9f21-3d5e8a6b0c11",
		Name:        "text-tools",
		Version:     "1.0.0",
		Publisher:   "github.com/TimeOoout",
		Hash:        "abc",
		InstalledAt: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
	}}

	h := NewRouter("test", WithInsecureNoAuth(), WithPluginLister(func() []registry.Record { return installed }))

	req := httptest.NewRequest(http.MethodGet, "/v1/plugins", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("状态码 = %d", w.Code)
	}

	var resp struct {
		Plugins []pluginEntry `json:"plugins"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(resp.Plugins) != 1 {
		t.Fatalf("应返回 1 个插件，实际 %d", len(resp.Plugins))
	}
	if resp.Plugins[0].ID != installed[0].ID || resp.Plugins[0].Name != "text-tools" {
		t.Fatalf("条目内容不对: %+v", resp.Plugins[0])
	}
}

// TestPluginListEmpty 验证没有注入来源时返回空数组而不是 null。
func TestPluginListEmpty(t *testing.T) {
	h := NewRouter("test", WithInsecureNoAuth())

	req := httptest.NewRequest(http.MethodGet, "/v1/plugins", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("状态码 = %d", w.Code)
	}
	if got := w.Body.String(); got != `{"plugins":[]}`+"\n" {
		t.Fatalf("空列表应序列化为 []，实际 %q", got)
	}
}
