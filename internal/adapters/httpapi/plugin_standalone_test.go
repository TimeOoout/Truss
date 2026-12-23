package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStandalonePluginCallAdminBoundaryAndInput(t *testing.T) {
	var gotPlugin, gotTool, gotInput string
	h := handleStandalonePluginCall(func(ctx context.Context, plugin, tool string, input json.RawMessage) (any, error) {
		gotPlugin, gotTool, gotInput = plugin, tool, string(input)
		return map[string]any{"plugin": "demo", "version": "1.0.0", "data": map[string]any{"sum": 3}}, nil
	}, "admintok", false)

	req := httptest.NewRequest(http.MethodPost, "/v1/plugins/call", strings.NewReader(`{"plugin":"demo@1.0.0","tool":"Sum","input":{"a":1,"b":2}}`))
	req.Header.Set("X-Truss-Token", "admintok")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || gotPlugin != "demo@1.0.0" || gotTool != "Sum" || !strings.Contains(gotInput, `"a":1`) {
		t.Fatalf("standalone 调用未转发正确: code=%d plugin=%q tool=%q input=%s body=%s", rec.Code, gotPlugin, gotTool, gotInput, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out["plugin"] != "demo" || out["version"] != "1.0.0" {
		t.Fatalf("响应应为 {plugin,version,data}: %s (%v)", rec.Body.String(), err)
	}

	for name, body := range map[string]string{
		"非对象 input": `{"plugin":"demo","tool":"T","input":[1,2]}`,
		"缺 plugin":  `{"tool":"T"}`,
		"未知字段":      `{"plugin":"demo","tool":"T","extra":1}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/v1/plugins/call", strings.NewReader(body))
		req.Header.Set("X-Truss-Token", "admintok")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s 应 400，实际 %d: %s", name, rec.Code, rec.Body.String())
		}
	}

	req = httptest.NewRequest(http.MethodPost, "/v1/plugins/call", strings.NewReader(`{"plugin":"demo","tool":"T"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("无管理员令牌应 403，实际 %d", rec.Code)
	}

	gotInput = ""
	req = httptest.NewRequest(http.MethodPost, "/v1/plugins/call", strings.NewReader(`{"plugin":"demo","tool":"T"}`))
	req.Header.Set("X-Truss-Token", "admintok")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || gotInput != "{}" {
		t.Fatalf("省略 input 应按 {} 传递: code=%d input=%s", rec.Code, gotInput)
	}
}
