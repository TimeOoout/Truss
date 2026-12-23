// 本文件（bus_test.go）：/v1/bus/publish 与 /v1/bus/subscribe 的 HTTP 边界测试。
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

func TestBusHandlers(t *testing.T) {
	var gotCaller, gotTopic string
	var gotData json.RawMessage
	calls := 0
	deps := CapabilityDeps{
		Plugins: map[string]string{"tok": "p"},
		Log:     func(string, map[string]any) {},
		BusPublish: func(_ context.Context, caller, topic string, data json.RawMessage) error {
			calls++
			gotCaller, gotTopic, gotData = caller, topic, data
			return nil
		},
		BusSubscribe: func(context.Context, string, string) error {
			calls++
			return nil
		},
	}
	do := func(h http.HandlerFunc, body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		if token != "" {
			r.Header.Set("X-Truss-Token", token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := do(handleBusPublish(deps), `{"topic":"t","data":{"a":1}}`, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("无令牌应 403: %d", rec.Code)
	}
	if rec := do(handleBusPublish(deps), `{bad`, "tok"); rec.Code != http.StatusBadRequest || calls != 0 {
		t.Fatalf("非法 JSON 应 400 且不调用: %d calls=%d", rec.Code, calls)
	}
	if rec := do(handleBusPublish(deps), `{"topic":"t","data":{"a":1}}`, "tok"); rec.Code != http.StatusOK || calls != 1 {
		t.Fatalf("publish 应成功: %d calls=%d", rec.Code, calls)
	}
	if gotCaller != "p" || gotTopic != "t" || !strings.Contains(string(gotData), `"a":1`) {
		t.Fatalf("publish 参数不对: caller=%s topic=%s data=%s", gotCaller, gotTopic, gotData)
	}
	if rec := do(handleBusSubscribe(deps), `{"topic":"t"}`, "tok"); rec.Code != http.StatusOK {
		t.Fatalf("subscribe 应成功: %d", rec.Code)
	}
}
