// 本文件（healthz_test.go）：/healthz 返回 pid 的回归测试（019 实例注册表实时核对依赖它）。
//
// truss: v2.7.9-alpha
package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestHealthzReportsPIDAndVersion(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()
	NewRouter("v9.9.9-test").ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("healthz status=%d body=%s", w.Code, w.Body.String())
	}
	var got struct {
		Status  string `json:"status"`
		Version string `json:"version"`
		PID     int    `json:"pid"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("healthz JSON invalid: %v body=%s", err, w.Body.String())
	}
	if got.Status != "ok" || got.Version != "v9.9.9-test" {
		t.Fatalf("unexpected healthz payload: %+v", got)
	}
	if got.PID != os.Getpid() {
		t.Fatalf("healthz pid=%d want current pid=%d", got.PID, os.Getpid())
	}
}
