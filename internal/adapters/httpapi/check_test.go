package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// postCheck 发一个 POST /v1/check 请求并返回状态码与解析后的响应体。
func postCheck(t *testing.T, body string) (int, checkResponse) {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/v1/check", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	NewRouter("test", WithInsecureNoAuth()).ServeHTTP(w, req)

	var resp checkResponse
	if w.Code == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("响应不是合法 JSON: %v\n%s", err, w.Body.String())
		}
	}
	return w.Code, resp
}

// 一份最小但结构合法的清单：wasm 模式 + wasm 入口，无依赖、无工具。
const cleanManifest = `{
  "apiVersion": "truss/v1",
  "declared": {
    "name": "a",
    "version": "1.0.0",
    "mode": "wasm", "sdk": true,
    "runtime": {"entry": "plugin.wasm"}
  }
}`

// TestCheckEndpointClean 验证健康集合返回 ok=true 且违规为空数组。
func TestCheckEndpointClean(t *testing.T) {
	code, resp := postCheck(t, `{"manifests":[`+cleanManifest+`]}`)
	if code != http.StatusOK {
		t.Fatalf("状态码 = %d, 期望 200", code)
	}
	if !resp.OK {
		t.Fatalf("健康集合应返回 ok=true，实际违规: %v", resp.Violations)
	}
	if resp.Violations == nil || len(resp.Violations) != 0 {
		t.Fatalf("违规应为空数组而不是 null，实际: %v", resp.Violations)
	}
}

// TestCheckEndpointPhantom 验证幻影依赖会让 ok 变成 false 且带 G-002。
func TestCheckEndpointPhantom(t *testing.T) {
	body := `{"manifests":[{
      "apiVersion":"truss/v1",
      "declared":{
        "name":"a","version":"1.0.0","mode":"wasm","sdk":true,
        "dependencies":{"hard":[{"name":"ghost","versionRange":"1.0.0","onFailure":"abort"}]},
        "runtime":{"entry":"plugin.wasm"}
      }
    }]}`

	code, resp := postCheck(t, body)
	if code != http.StatusOK {
		t.Fatalf("状态码 = %d, 期望 200", code)
	}
	if resp.OK {
		t.Fatal("存在幻影依赖时 ok 应为 false")
	}

	var found bool
	for _, v := range resp.Violations {
		if v.RuleID == "G-002" {
			found = true
		}
	}
	if !found {
		t.Fatalf("应包含 G-002，实际: %v", resp.Violations)
	}
}

// TestCheckEndpointBadJSON 验证请求体不合法时返回 400。
func TestCheckEndpointBadJSON(t *testing.T) {
	code, _ := postCheck(t, `{"manifests": [ 这不是 JSON ]}`)
	if code != http.StatusBadRequest {
		t.Fatalf("状态码 = %d, 期望 400", code)
	}
}

// TestCheckEndpointStructureRule 验证结构规则也会通过同一个端点暴露出来。
func TestCheckEndpointStructureRule(t *testing.T) {
	body := `{"manifests":[{
      "apiVersion":"truss/v1",
      "declared":{"name":"Bad Name","version":"1.0.0","mode":"wasm","sdk":true,
                  "runtime":{"entry":"plugin.wasm"}}
    }]}`

	code, resp := postCheck(t, body)
	if code != http.StatusOK {
		t.Fatalf("状态码 = %d, 期望 200", code)
	}

	var found bool
	for _, v := range resp.Violations {
		if v.RuleID == "M-002" {
			found = true
		}
	}
	if !found {
		t.Fatalf("应包含 M-002，实际: %v", resp.Violations)
	}
}
