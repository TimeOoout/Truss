package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TimeOoout/truss/internal/platform/capability"
)

// TestCapabilityDefaultDeny 验证未配置插件令牌时默认拒绝（CR-046）。
func TestCapabilityDefaultDeny(t *testing.T) {
	deps := CapabilityDeps{
		Host: capability.NewHost(capability.NewPolicy(nil),
			func(string) (string, error) { return t.TempDir(), nil }),
		// Plugins 未配置，Insecure 未开启
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/capability",
		bytes.NewBufferString(`{"plugin":"a","capability":"fs.read","args":{"path":"x"}}`))
	w := httptest.NewRecorder()
	handleCapability(deps).ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("未配置身份时应 403，实际 %d", w.Code)
	}
}

// TestInstallDefaultDeny 验证未配置令牌时安装端点默认拒绝。
func TestInstallDefaultDeny(t *testing.T) {
	r := NewRouter("test") // 无令牌、无 Insecure

	req := httptest.NewRequest(http.MethodPost, "/v1/plugins/install",
		bytes.NewBufferString(`{}`))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("未配置令牌时应 403，实际 %d", w.Code)
	}
}
