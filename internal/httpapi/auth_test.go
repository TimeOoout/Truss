package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestInstallRequiresToken 验证安装端点必须带令牌（CR-026）。
func TestInstallRequiresToken(t *testing.T) {
	body := buildZip(t, map[string][]byte{
		"manifest.json": []byte(validManifest),
		"plugin.wasm":   []byte("x"),
	})

	r := NewRouter("test", WithCapability(CapabilityDeps{Token: "secret"}))

	req := httptest.NewRequest(http.MethodPost, "/v1/plugins/install", bytes.NewReader(body))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("无令牌应返回 403，实际 %d: %s", w.Code, w.Body.String())
	}
}

// TestUninstallRequiresToken 验证卸载端点必须带令牌。
func TestUninstallRequiresToken(t *testing.T) {
	r := NewRouter("test", WithCapability(CapabilityDeps{Token: "secret"}))

	req := httptest.NewRequest(http.MethodDelete, "/v1/plugins/abc", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("无令牌应返回 403，实际 %d", w.Code)
	}
}
