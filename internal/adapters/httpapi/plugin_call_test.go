// 本文件（plugin_call_test.go）：/v1/plugin/call 的 HTTP handler 边界测试（CR-108 残留）。
//
// truss: v2.1.0-alpha
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPluginCallHandler(t *testing.T) {
	calls := 0
	var gotCaller, gotTarget, gotTool string
	var gotDepth int
	var gotInput json.RawMessage
	deps := CapabilityDeps{
		Plugins: map[string]string{"tok": "b"},
		Log:     func(string, map[string]any) {},
		CallPlugin: func(_ context.Context, caller, target, tool string, depth int, input json.RawMessage) (json.RawMessage, error) {
			calls++
			gotCaller, gotTarget, gotTool, gotDepth, gotInput = caller, target, tool, depth, input
			return json.RawMessage(`{"ok":true}`), nil
		},
	}
	h := handlePluginCall(deps)
	do := func(body, token string, depth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/plugin/call", strings.NewReader(body))
		if token != "" {
			r.Header.Set("X-Truss-Token", token)
		}
		if depth != "" {
			r.Header.Set("X-Truss-Call-Depth", depth)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := do(`{"target":"a","tool":"Lookup","input":{}}`, "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("无令牌应 403: %d", rec.Code)
	}
	if rec := do(`{bad`, "tok", ""); rec.Code != http.StatusBadRequest || calls != 0 {
		t.Fatalf("非法 JSON 应 400 且不调用: %d calls=%d", rec.Code, calls)
	}
	if rec := do(`{"target":"a","tool":"Lookup","input":{}}`, "tok", "4"); rec.Code != http.StatusForbidden || calls != 0 {
		t.Fatalf("深度 4 应被拒绝: %d calls=%d", rec.Code, calls)
	}
	if rec := do(`{"target":"a","tool":"Lookup","input":{"q":1}}`, "tok", "2"); rec.Code != http.StatusOK || calls != 1 {
		t.Fatalf("合法调用应成功: %d calls=%d body=%s", rec.Code, calls, rec.Body.String())
	}
	if gotCaller != "b" || gotTarget != "a" || gotTool != "Lookup" || gotDepth != 2 || !strings.Contains(string(gotInput), `"q":1`) {
		t.Fatalf("调用参数不对: caller=%s target=%s tool=%s depth=%d input=%s", gotCaller, gotTarget, gotTool, gotDepth, gotInput)
	}
}
