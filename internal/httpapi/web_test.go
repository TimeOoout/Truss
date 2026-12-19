// 本文件（web_test.go）：内嵌演示页不再含 admin token / 占位符（安全回归）。
//
// truss: v2.2.0-alpha
package httpapi

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIndexPageHasNoInjectedToken(t *testing.T) {
	h := handleIndex(pageInfo{Version: "v2.2.0-alpha", DataDir: "D:\\data"})
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest("GET", "/", nil))
	body, _ := io.ReadAll(rec.Result().Body)
	text := string(body)
	if strings.Contains(text, "__TRUSS_ADMIN_TOKEN__") || strings.Contains(text, "v-secret-token") {
		t.Fatal("演示页不应包含 admin token 或注入占位符")
	}
	if !strings.Contains(text, "v2.2.0-alpha") {
		t.Fatal("版本占位符应被替换")
	}
	if strings.Contains(text, "D:\\data") == false {
		t.Fatal("数据目录占位符应被替换")
	}
}
