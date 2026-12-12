package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// TestManifestCountLimit 验证清单数量上限，避免修复路径被大输入拖死。
func TestManifestCountLimit(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"manifests":[`)
	for i := 0; i < maxManifests+1; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"apiVersion":"truss/v1","declared":{
          "name":"p%d","version":"1.0.0","mode":"wasm","sdk":true,
          "runtime":{"entry":"plugin.wasm"}}}`, i)
	}
	b.WriteString(`]}`)

	code, _ := postCheck(t, b.String())
	if code != http.StatusBadRequest {
		t.Fatalf("超过 %d 份清单应返回 400，实际 %d", maxManifests, code)
	}

	code, _ = postRepair(t, b.String())
	if code != http.StatusBadRequest {
		t.Fatalf("/v1/repair 也应返回 400，实际 %d", code)
	}
}

// TestManifestCountAtLimit 验证正好等于上限时仍然接受。
func TestManifestCountAtLimit(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"manifests":[`)
	for i := 0; i < maxManifests; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"apiVersion":"truss/v1","declared":{
          "name":"p%d","version":"1.0.0","mode":"wasm","sdk":true,
          "runtime":{"entry":"plugin.wasm"}}}`, i)
	}
	b.WriteString(`]}`)

	code, _ := postCheck(t, b.String())
	if code != http.StatusOK {
		t.Fatalf("等于上限时应返回 200，实际 %d", code)
	}
}
