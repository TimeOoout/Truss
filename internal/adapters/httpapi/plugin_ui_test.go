// 本文件（plugin_ui_test.go）：0096 UI ticket/cookie、跨插件隔离、sandbox CSP 与 bridge 后端的 HTTP 合约测试。
//
// truss: v2.6.2-alpha

package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPluginUITicketCookieCrossPluginAndCSP(t *testing.T) {
	var called []string
	deps := PluginUIDeps{
		Info: func(p string) (PluginUIInfo, error) {
			if p == "demo" || p == "other" {
				return PluginUIInfo{Name: p, Version: "1.0.0", AssetEntry: "index.html", Tools: []string{"lookup"}}, nil
			}
			return PluginUIInfo{}, UIInfoError(p)
		},
		Asset: func(p, rel string) ([]byte, error) {
			if p == "demo" && rel == "index.html" {
				return []byte("<h1>plugin ui</h1>"), nil
			}
			return nil, io.EOF
		},
		Instances: func() []PluginUIInstance {
			return []PluginUIInstance{{ID: "standalone", Kind: "standalone", Label: "Standalone", Available: true}}
		},
		Call: func(_ context.Context, p, instance, tool string, input json.RawMessage) (any, error) {
			called = append(called, p+"|"+instance+"|"+tool+"|"+string(input))
			if strings.Contains(string(input), `"busy"`) {
				return nil, &UIError{Status: 409, Code: "runtime_busy", Message: "busy", RetryAfter: 2}
			}
			if strings.Contains(string(input), `"approval"`) {
				return nil, &UIError{Status: 409, Code: "approval_required", Message: "approval needed", ApprovalID: "ap-1"}
			}
			if strings.Contains(string(input), `"slow"`) {
				return nil, context.DeadlineExceeded
			}
			return map[string]any{"echo": input}, nil
		},
		Calls: func(_, _ string) (any, error) { return []any{}, nil },
	}
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithPluginUI(deps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	do := func(method, path, body string, hs map[string]string) *http.Response {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		for k, v := range hs {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	if r := do(http.MethodGet, "/ui/demo/api/instances", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no cookie must be 401: %d", r.StatusCode)
	}
	if r := do(http.MethodPost, "/v1/plugins/demo/ui-ticket", "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("ticket needs admin: %d", r.StatusCode)
	}
	r := do(http.MethodPost, "/v1/plugins/demo/ui-ticket", "", map[string]string{"X-Truss-Token": "admin"})
	var tk struct {
		Ticket string `json:"ticket"`
		URL    string `json:"url"`
	}
	_ = json.NewDecoder(r.Body).Decode(&tk)
	r.Body.Close()
	if r.StatusCode != http.StatusOK || tk.Ticket == "" || !strings.Contains(tk.URL, "#ticket=") {
		t.Fatalf("ticket issue failed: %d %+v", r.StatusCode, tk)
	}
	// Shell is public HTML but uses a sandbox iframe, no-store and CSP nonce.
	sh := do(http.MethodGet, "/ui/demo/", "", nil)
	sb, _ := io.ReadAll(sh.Body)
	sh.Body.Close()
	if sh.StatusCode != 200 || !strings.Contains(string(sb), `sandbox="allow-scripts"`) || strings.Contains(string(sb), "allow-same-origin") || sh.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("unsafe shell: %d %q", sh.StatusCode, sh.Header)
	}
	r = do(http.MethodPost, "/ui/demo/session", `{"ticket":"`+tk.Ticket+`"}`, map[string]string{"Content-Type": "application/json"})
	if r.StatusCode != 200 {
		body, _ := io.ReadAll(r.Body)
		t.Fatalf("exchange failed: %d %s", r.StatusCode, body)
	}
	var uiCookie *http.Cookie
	for _, c := range r.Cookies() {
		if c.Name == "truss_ui" {
			uiCookie = c
		}
	}
	r.Body.Close()
	if uiCookie == nil || !uiCookie.HttpOnly || uiCookie.SameSite != http.SameSiteStrictMode || uiCookie.Path != "/ui/demo/" {
		t.Fatalf("bad UI cookie: %+v", uiCookie)
	}
	if r := do(http.MethodPost, "/ui/demo/session", `{"ticket":"`+tk.Ticket+`"}`, nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("ticket must be single-use: %d", r.StatusCode)
	}
	if r := do(http.MethodGet, "/ui/demo/api/instances", "", nil); r.StatusCode != 200 {
		t.Fatalf("cookie instances failed: %d", r.StatusCode)
	}
	if r := do(http.MethodGet, "/ui/other/api/instances", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("cookie must not cross plugins: %d", r.StatusCode)
	}
	if r := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"standalone","tool":"forbidden","input":{}}`, nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("ui.tools allowlist must reject: %d", r.StatusCode)
	}
	cr := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"standalone","tool":"lookup","input":{"word":"moon"}}`, map[string]string{"Content-Type": "application/json"})
	cb, _ := io.ReadAll(cr.Body)
	cr.Body.Close()
	if cr.StatusCode != 200 || len(called) != 1 || !strings.Contains(called[0], `{"word":"moon"}`) {
		t.Fatalf("UI call failed: %d %s called=%v", cr.StatusCode, cb, called)
	}
	br := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"project:x","tool":"lookup","input":{"mode":"busy"}}`, map[string]string{"Content-Type": "application/json"})
	bb, _ := io.ReadAll(br.Body)
	br.Body.Close()
	if br.StatusCode != http.StatusConflict || br.Header.Get("Retry-After") != "2" || !strings.Contains(string(bb), `"runtime_busy"`) {
		t.Fatalf("busy mapping wrong: %d retry=%q body=%s", br.StatusCode, br.Header.Get("Retry-After"), bb)
	}
	apr := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"project:x","tool":"lookup","input":{"mode":"approval"}}`, map[string]string{"Content-Type": "application/json"})
	apb, _ := io.ReadAll(apr.Body)
	apr.Body.Close()
	if apr.StatusCode != http.StatusConflict || !strings.Contains(string(apb), `"approval_required"`) || !strings.Contains(string(apb), `"approvalId":"ap-1"`) {
		t.Fatalf("approval mapping wrong: %d %s", apr.StatusCode, apb)
	}
	oldTimeout := uiCallTimeout
	uiCallTimeout = 10 * time.Millisecond
	defer func() { uiCallTimeout = oldTimeout }()
	sr := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"project:x","tool":"lookup","input":{"mode":"slow"}}`, map[string]string{"Content-Type": "application/json"})
	sb2, _ := io.ReadAll(sr.Body)
	sr.Body.Close()
	if sr.StatusCode != http.StatusGatewayTimeout || !strings.Contains(string(sb2), `"timeout"`) {
		t.Fatalf("timeout mapping wrong: %d %s", sr.StatusCode, sb2)
	}
	ar := do(http.MethodGet, "/ui/demo/assets/index.html", "", nil)
	ab, _ := io.ReadAll(ar.Body)
	ar.Body.Close()
	if ar.StatusCode != 200 || !strings.Contains(string(ab), "plugin ui") || !strings.Contains(ar.Header.Get("Content-Security-Policy"), "sandbox allow-scripts") || strings.Contains(ar.Header.Get("Content-Security-Policy"), "allow-same-origin") {
		t.Fatalf("asset CSP must sandbox top-level HTML too: %d %q", ar.StatusCode, ar.Header)
	}
}
