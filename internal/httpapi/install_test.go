package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TimeOoout/truss/internal/storage/registry"
)

// buildZip 构造一个插件包。
func buildZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("创建 zip 条目失败: %v", err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("写入 zip 条目失败: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("关闭 zip 失败: %v", err)
	}
	return buf.Bytes()
}

const validManifest = `{
  "apiVersion": "truss/v1",
  "declared": {
    "name": "text-tools", "version": "1.0.0", "mode": "wasm", "sdk": true,
    "tools": [{"name":"Ping","description":"ping","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"capabilities":[]}],
    "runtime": {"entry": "plugin.wasm"}
  }
}`

// newInstallRouter 用真实注册表构造路由，数据目录是临时目录。
func newInstallRouter(t *testing.T) (http.Handler, *registry.Registry) {
	t.Helper()
	reg, err := registry.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open 注册表失败: %v", err)
	}
	return NewRouter("test", WithStore(reg), WithInsecureNoAuth()), reg
}

// TestInstallEndpoint 验证正常安装后列表可见。
func TestInstallEndpoint(t *testing.T) {
	h, _ := newInstallRouter(t)
	body := buildZip(t, map[string][]byte{
		"manifest.json": []byte(validManifest),
		"plugin.wasm":   []byte("wasm-bytes"),
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/plugins/install", bytes.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("状态码 = %d, body=%s", w.Code, w.Body.String())
	}

	var resp struct {
		Installed []pluginEntry `json:"installed"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if len(resp.Installed) != 1 || resp.Installed[0].Name != "text-tools" {
		t.Fatalf("安装结果不对: %+v", resp.Installed)
	}

	// 列表里应该能看到
	req = httptest.NewRequest(http.MethodGet, "/v1/plugins", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if notContains(w.Body.String(), "text-tools") {
		t.Fatalf("列表里应有刚装的插件: %s", w.Body.String())
	}
}

// TestInstallRejectsBadZip 验证非法包返回 400 而不是 500。
func TestInstallRejectsBadZip(t *testing.T) {
	h, _ := newInstallRouter(t)

	cases := map[string][]byte{
		"空 body": nil,
		"不是 zip": []byte("not a zip"),
		"缺清单":    buildZip(t, map[string][]byte{"plugin.wasm": []byte("x")}),
		"缺产物":    buildZip(t, map[string][]byte{"manifest.json": []byte(validManifest)}),
		"路径穿越":   buildZip(t, map[string][]byte{"../evil": []byte("x"), "manifest.json": []byte(validManifest), "plugin.wasm": []byte("x")}),
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/plugins/install", bytes.NewReader(body))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("状态码 = %d，期望 400（body=%s）", w.Code, w.Body.String())
			}
		})
	}
}

// TestUninstallEndpoint 验证卸载与 404。
func TestUninstallEndpoint(t *testing.T) {
	h, reg := newInstallRouter(t)

	recs, err := reg.InstallZip(buildZip(t, map[string][]byte{
		"manifest.json": []byte(validManifest),
		"plugin.wasm":   []byte("wasm"),
	}))
	if err != nil {
		t.Fatalf("安装失败: %v", err)
	}

	req := httptest.NewRequest(http.MethodDelete, "/v1/plugins/"+recs[0].ID, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("卸载状态码 = %d", w.Code)
	}

	// 再删一次应 404
	req = httptest.NewRequest(http.MethodDelete, "/v1/plugins/"+recs[0].ID, nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("重复卸载应 404，实际 %d", w.Code)
	}
}

func notContains(s, sub string) bool {
	return !bytes.Contains([]byte(s), []byte(sub))
}
