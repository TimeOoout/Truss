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

func TestAdminV1ReadMiddlewareGuardsHead(t *testing.T) {
	called := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called++
		w.WriteHeader(http.StatusNoContent)
	})
	h := requireAdminV1GET(next, CapabilityDeps{Token: "secret"})
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		called = 0
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/v1/logs", nil)
		h.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden || called != 0 {
			t.Fatalf("%s without token: code=%d called=%d", method, w.Code, called)
		}
		req = httptest.NewRequest(method, "/v1/logs", nil)
		req.Header.Set("X-Truss-Token", "secret")
		w = httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusNoContent || called != 1 {
			t.Fatalf("%s with token: code=%d called=%d", method, w.Code, called)
		}
	}
}
