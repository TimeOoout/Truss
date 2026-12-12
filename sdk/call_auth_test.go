package sdk

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestCallRequiresToken 验证宿主调用插件时必须带令牌（CR-031）。
func TestCallRequiresToken(t *testing.T) {
	t.Setenv("TRUSS_HOST_TOKEN", "secret")
	t.Setenv("TRUSS_INSECURE", "0")

	h := newHandler(testPlugin())

	// 无令牌
	req := httptest.NewRequest(http.MethodPost, pathCall,
		bytes.NewBufferString(`{"method":"ToUpper","data":"abc"}`))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	var resp struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Error == "" {
		t.Fatal("无令牌调用应被拒绝")
	}

	// 带正确令牌
	req = httptest.NewRequest(http.MethodPost, pathCall,
		bytes.NewBufferString(`{"method":"ToUpper","data":"abc"}`))
	req.Header.Set("X-Truss-Token", "secret")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)

	resp = struct {
		Error string `json:"error"`
	}{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Error != "" {
		t.Fatalf("带正确令牌应成功: %s", resp.Error)
	}
}
