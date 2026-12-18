// 本文件（twc_plan_test.go）：/v1/twc/plan 入口的鉴权/解码/调用测试（v2.0.4-alpha）。
//
// truss: v2.0.4-alpha
package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/planner"
)

func TestTWCPlanHandler(t *testing.T) {
	called := false
	var gotProvider, gotIntent string
	h := handleTWCPlan(func(_ context.Context, provider string, req planner.Request) (any, error) {
		called = true
		gotProvider, gotIntent = provider, req.Intent
		return map[string]any{"response": map[string]any{"notes": "ok"}}, nil
	}, "tok", false)

	do := func(body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/twc/plan", strings.NewReader(body))
		if token != "" {
			r.Header.Set("X-Truss-Token", token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := do(`{"provider":"planner","request":{"intent":"x"}}`, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("无令牌应 403，实际 %d", rec.Code)
	}
	if rec := do(`{bad`, "tok"); rec.Code != http.StatusBadRequest || called {
		t.Fatalf("非法 JSON 应 400 且不调用: %d called=%v", rec.Code, called)
	}
	if rec := do(`{"request":{"intent":"x"}}`, "tok"); rec.Code != http.StatusBadRequest {
		t.Fatalf("缺 provider 应 400，实际 %d", rec.Code)
	}
	if rec := do(`{"provider":"planner","request":{"intent":"x"}}`, "tok"); rec.Code != http.StatusOK || !called {
		t.Fatalf("应调用 planner 并 200: %d called=%v body=%s", rec.Code, called, rec.Body.String())
	}
	if gotProvider != "planner" || gotIntent != "x" {
		t.Fatalf("provider/request 未透传: %q %q", gotProvider, gotIntent)
	}
}
