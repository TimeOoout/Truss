// 本文件（project_run_test.go）：/v1/project/run 的写 deadline 与输入边界测试（CR-100/109）。
//
// truss: v2.0.3-beta.1
package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProjectRunRejectsInvalidJSON(t *testing.T) {
	called := false
	h := handleProjectRun(func(context.Context, string, string) (any, error) {
		called = true
		return nil, nil
	}, "tok", false, func(token, dir string) bool { return token == "ptok" })
	req := httptest.NewRequest(http.MethodPost, "/v1/project/run", strings.NewReader("{bad"))
	req.Header.Set("X-Truss-Token", "ptok")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || called {
		t.Fatalf("非法 JSON 应 400 且不执行: code=%d called=%v", rec.Code, called)
	}
}

func TestProjectRunClearsWriteDeadlineForLongRun(t *testing.T) {
	srv := httptest.NewUnstartedServer(handleProjectRun(func(context.Context, string, string) (any, error) {
		time.Sleep(150 * time.Millisecond)
		return map[string]any{"ok": true}, nil
	}, "tok", false, func(token, dir string) bool { return token == "ptok" }))
	srv.Config.WriteTimeout = 50 * time.Millisecond
	srv.Start()
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/project/run", strings.NewReader(`{"dir":"x"}`))
	req.Header.Set("X-Truss-Token", "ptok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("超过 WriteTimeout 的 workflow 请求不应被截断: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", resp.StatusCode)
	}
}
