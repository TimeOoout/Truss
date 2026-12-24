// 本文件（run_control_test.go）：0101 Slice 1 的 POST /v1/runs/{id}/cancel 权限与错误映射。
//
// truss: v2.7.0-beta

package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRunCancelHandlerAuthAndErrorMapping(t *testing.T) {
	got := ""
	h := handleRunCancel(func(id string) error {
		got = id
		if id == "missing" {
			return errString("run 不在活动状态")
		}
		return nil
	}, "admin", false, func(token, id string) bool { return token == "ptok" && id == "run-1" })
	call := func(id, token string) *httptest.ResponseRecorder {
		got = ""
		req := httptest.NewRequest(http.MethodPost, "/v1/runs/"+id+"/cancel", strings.NewReader(`{}`))
		req.SetPathValue("id", id)
		if token != "" {
			req.Header.Set("X-Truss-Token", token)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}
	if rr := call("run-1", "admin"); rr.Code != http.StatusOK || got != "run-1" {
		t.Fatalf("admin cancel: %d %s got=%q", rr.Code, rr.Body.String(), got)
	}
	if rr := call("run-1", "ptok"); rr.Code != http.StatusOK || got != "run-1" {
		t.Fatalf("owning project token cancel: %d %s got=%q", rr.Code, rr.Body.String(), got)
	}
	if rr := call("run-1", "bad"); rr.Code != http.StatusForbidden || got != "" {
		t.Fatalf("bad token must not cancel: %d %s got=%q", rr.Code, rr.Body.String(), got)
	}
	if rr := call("missing", "admin"); rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), "不在活动状态") {
		t.Fatalf("non-active run should map to conflict: %d %s", rr.Code, rr.Body.String())
	}
	nilH := handleRunCancel(nil, "admin", false)
	nilRR := httptest.NewRecorder()
	nilReq := httptest.NewRequest(http.MethodPost, "/v1/runs/x/cancel", nil)
	nilReq.Header.Set("X-Truss-Token", "admin")
	nilH.ServeHTTP(nilRR, nilReq)
	if rr := nilRR; rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing cancel callback should be 503, got %d", rr.Code)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
