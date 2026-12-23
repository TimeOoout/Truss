package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/platform/capability"
)

// TestCapabilityIdentityFromToken 验证能力请求的身份由令牌解析，而不是请求体自述（CR-027）。
func TestCapabilityIdentityFromToken(t *testing.T) {
	// 只有插件 b 声明了 fs.read。
	b := &manifest.Manifest{
		APIVersion: manifest.APIVersionV1,
		Declared: manifest.Declared{
			Name:         "b",
			Version:      "1.0.0",
			Mode:         manifest.ModeWasm,
			SDK:          true,
			Capabilities: manifest.Capabilities{Requires: []string{"fs.read"}},
		},
	}
	host := capability.NewHost(capability.NewPolicy([]*manifest.Manifest{b}),
		func(string) (string, error) { return t.TempDir(), nil })

	deps := CapabilityDeps{
		Host:    host,
		Plugins: map[string]string{"token-a": "a"}, // a 没有声明能力
	}

	// 用 a 的令牌，但在 body 里自称 b——应被解析成 a 并拒绝。
	body, _ := json.Marshal(map[string]any{
		"plugin":     "b",
		"capability": "fs.read",
		"args":       map[string]string{"path": "x.txt"},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/capability", bytes.NewReader(body))
	req.Header.Set("X-Truss-Token", "token-a")

	w := httptest.NewRecorder()
	handleCapability(deps).ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("冒充应被拒绝（403），实际 %d: %s", w.Code, w.Body.String())
	}
}

// TestCapabilityUnknownToken 验证未知令牌被拒绝。
func TestCapabilityUnknownToken(t *testing.T) {
	deps := CapabilityDeps{
		Host:    capability.NewHost(capability.NewPolicy(nil), func(string) (string, error) { return t.TempDir(), nil }),
		Plugins: map[string]string{"token-a": "a"},
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/capability", bytes.NewReader([]byte(`{"capability":"fs.read"}`)))
	req.Header.Set("X-Truss-Token", "bogus")

	w := httptest.NewRecorder()
	handleCapability(deps).ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("未知令牌应 403，实际 %d", w.Code)
	}
}
