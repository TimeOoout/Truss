package sdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testPlugin() Plugin {
	return Plugin{
		Name: "text-tools",
		Tools: []Tool{{
			Name:        "ToUpper",
			Description: "转大写",
			Run: func(ctx context.Context, in []byte) ([]byte, error) {
				if string(in) == `"fail"` {
					return nil, errors.New("拒绝执行")
				}
				return bytes.ToUpper(in), nil
			},
		}},
	}
}

// TestHealth 验证健康检查。
func TestHealth(t *testing.T) {
	w := httptest.NewRecorder()
	newHandler(testPlugin()).ServeHTTP(w, httptest.NewRequest(http.MethodGet, pathHealth, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("状态码 = %d", w.Code)
	}
}

// TestCallSuccess 验证正常调用：输入原样交给工具，输出原样返回。
func TestCallSuccess(t *testing.T) {
	body := `{"method":"ToUpper","data":{"text":"abc"}}`
	w := httptest.NewRecorder()
	newHandler(testPlugin()).ServeHTTP(w,
		httptest.NewRequest(http.MethodPost, pathCall, bytes.NewBufferString(body)))

	if w.Code != http.StatusOK {
		t.Fatalf("状态码 = %d", w.Code)
	}
	var resp struct {
		Data  json.RawMessage `json:"data"`
		Error string          `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if resp.Error != "" {
		t.Fatalf("不应有错误: %s", resp.Error)
	}
	if string(resp.Data) != `{"TEXT":"ABC"}` {
		t.Fatalf("结果不对: %s", resp.Data)
	}
}

// TestCallUnknownTool 验证未知工具返回结构化错误。
func TestCallUnknownTool(t *testing.T) {
	body := `{"method":"Nope"}`
	w := httptest.NewRecorder()
	newHandler(testPlugin()).ServeHTTP(w,
		httptest.NewRequest(http.MethodPost, pathCall, bytes.NewBufferString(body)))

	var resp struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Error == "" {
		t.Fatalf("未知工具应返回 error 字段: %s", w.Body.String())
	}
}

// TestCallBusinessError 验证业务错误走响应体而不是状态码。
func TestCallBusinessError(t *testing.T) {
	body := `{"method":"ToUpper","data":"fail"}`
	w := httptest.NewRecorder()
	newHandler(testPlugin()).ServeHTTP(w,
		httptest.NewRequest(http.MethodPost, pathCall, bytes.NewBufferString(body)))

	if w.Code != http.StatusOK {
		t.Fatalf("业务错误仍应是 200，实际 %d", w.Code)
	}
	var resp struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Error == "" {
		t.Fatalf("应带上错误原因: %s", w.Body.String())
	}
}
