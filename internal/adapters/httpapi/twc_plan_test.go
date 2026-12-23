// 本文件（twc_plan_test.go）：/v1/twc/plan 入口的鉴权/解码/调用测试（v2.1.0-alpha）。
//
// truss: v2.1.0-alpha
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
	var gotApply bool
	var gotDir string
	h := handleTWCPlan(func(_ context.Context, provider string, req planner.Request, apply bool, dir string) (any, error) {
		if provider == "" {
			return nil, ErrProviderRequired
		}
		called = true
		gotProvider, gotIntent, gotApply, gotDir = provider, req.Intent, apply, dir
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
	if rec := do(`{"provider":"planner","request":{"intent":"x"},"apply":true,"dir":"D"}`, "tok"); rec.Code != http.StatusOK || !called {
		t.Fatalf("应调用 planner 并 200: %d called=%v body=%s", rec.Code, called, rec.Body.String())
	}
	if gotProvider != "planner" || gotIntent != "x" || !gotApply || gotDir != "D" {
		t.Fatalf("provider/request 未透传: %q %q", gotProvider, gotIntent)
	}
}
