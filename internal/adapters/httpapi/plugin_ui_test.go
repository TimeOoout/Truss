// 本文件（plugin_ui_test.go）：0096 UI ticket/cookie、跨插件隔离、sandbox CSP 与 bridge 后端的 HTTP 合约测试。
//
// truss: v2.7.5-alpha

package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestPluginUITicketCookieCrossPluginAndCSP(t *testing.T) {
	var called []string
	assets := map[string]string{
		"index.html":   "<h1>plugin ui</h1>",
		"style.css":    "body{color:#111}",
		"app.js":       "window.demo=1",
		"img/logo.png": "PNG",
	}
	deps := PluginUIDeps{
		Info: func(p string) (PluginUIInfo, error) {
			if p == "demo" || p == "other" {
				return PluginUIInfo{Name: p, Version: "1.0.0", AssetEntry: "index.html", Tools: []string{"lookup"}}, nil
			}
			return PluginUIInfo{}, UIInfoError(p)
		},
		Asset: func(p, rel string) ([]byte, error) {
			if p == "demo" {
				if data, ok := assets[rel]; ok {
					return []byte(data), nil
				}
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
	if strings.Contains(string(sb), `id="bar"`) || strings.Contains(string(sb), "Truss 插件 UI") || !strings.Contains(string(sb), `id="status"`) {
		t.Fatalf("shell must not render the top bar; status should be an overlay: %s", sb)
	}
	r = do(http.MethodPost, "/ui/demo/session", `{"ticket":"`+tk.Ticket+`"}`, map[string]string{"Content-Type": "application/json"})
	if r.StatusCode != 200 {
		body, _ := io.ReadAll(r.Body)
		t.Fatalf("exchange failed: %d %s", r.StatusCode, body)
	}
	var exchangeBody struct {
		CSRF  string `json:"csrf"`
		Asset string `json:"asset"`
	}
	_ = json.NewDecoder(r.Body).Decode(&exchangeBody)
	r.Body.Close()
	var uiCookie *http.Cookie
	for _, c := range r.Cookies() {
		if c.Name == "truss_ui" {
			uiCookie = c
		}
	}
	if uiCookie == nil || !uiCookie.HttpOnly || uiCookie.SameSite != http.SameSiteStrictMode || uiCookie.Path != "/ui/demo/" {
		t.Fatalf("bad UI cookie: %+v", uiCookie)
	}
	if exchangeBody.CSRF == "" || len(exchangeBody.Asset) != 48 || exchangeBody.Asset == uiCookie.Value || exchangeBody.Asset == exchangeBody.CSRF {
		t.Fatalf("session exchange must return per-session CSRF and asset tokens: csrf=%q asset=%q cookie=%q", exchangeBody.CSRF, exchangeBody.Asset, uiCookie.Value)
	}
	uiWrite := map[string]string{"Content-Type": "application/json", "Origin": srv.URL, "X-Truss-CSRF": exchangeBody.CSRF}
	if r := do(http.MethodGet, "/ui/demo/session", "", nil); r.StatusCode != 200 {
		t.Fatalf("existing cookie GET session should return csrf: %d", r.StatusCode)
	} else {
		var sess struct {
			CSRF  string `json:"csrf"`
			Asset string `json:"asset"`
		}
		_ = json.NewDecoder(r.Body).Decode(&sess)
		r.Body.Close()
		if sess.CSRF != exchangeBody.CSRF || sess.Asset != exchangeBody.Asset {
			t.Fatalf("GET session must return the same csrf and asset: %+v vs %+v", sess, exchangeBody)
		}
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
	if r := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"standalone","tool":"lookup","input":{}}`, map[string]string{"Content-Type": "application/json"}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("POST without CSRF must be rejected before call: %d", r.StatusCode)
	}
	if r := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"standalone","tool":"lookup","input":{}}`, map[string]string{"Content-Type": "application/json", "X-Truss-CSRF": exchangeBody.CSRF, "Origin": "null"}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("Origin:null must be rejected: %d", r.StatusCode)
	}
	if r := do(http.MethodGet, "/ui/demo/api/calls?instance=standalone", "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("api/calls without CSRF must be rejected: %d", r.StatusCode)
	}
	if r := do(http.MethodGet, "/ui/demo/api/calls?instance=standalone", "", map[string]string{"X-Truss-CSRF": exchangeBody.CSRF}); r.StatusCode != 200 {
		t.Fatalf("api/calls with session CSRF should pass: %d", r.StatusCode)
	}
	if r := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"standalone","tool":"forbidden","input":{}}`, uiWrite); r.StatusCode != http.StatusForbidden {
		t.Fatalf("ui.tools allowlist must reject: %d", r.StatusCode)
	}
	cr := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"standalone","tool":"lookup","input":{"word":"moon"}}`, uiWrite)
	cb, _ := io.ReadAll(cr.Body)
	cr.Body.Close()
	if cr.StatusCode != 200 || len(called) != 1 || !strings.Contains(called[0], `{"word":"moon"}`) {
		t.Fatalf("UI call failed: %d %s called=%v", cr.StatusCode, cb, called)
	}
	br := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"project:x","tool":"lookup","input":{"mode":"busy"}}`, uiWrite)
	bb, _ := io.ReadAll(br.Body)
	br.Body.Close()
	if br.StatusCode != http.StatusConflict || br.Header.Get("Retry-After") != "2" || !strings.Contains(string(bb), `"runtime_busy"`) {
		t.Fatalf("busy mapping wrong: %d retry=%q body=%s", br.StatusCode, br.Header.Get("Retry-After"), bb)
	}
	apr := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"project:x","tool":"lookup","input":{"mode":"approval"}}`, uiWrite)
	apb, _ := io.ReadAll(apr.Body)
	apr.Body.Close()
	if apr.StatusCode != http.StatusConflict || !strings.Contains(string(apb), `"approval_required"`) || !strings.Contains(string(apb), `"approvalId":"ap-1"`) {
		t.Fatalf("approval mapping wrong: %d %s", apr.StatusCode, apb)
	}
	oldTimeout := uiCallTimeout
	uiCallTimeout = 10 * time.Millisecond
	defer func() { uiCallTimeout = oldTimeout }()
	sr := do(http.MethodPost, "/ui/demo/api/call", `{"instance":"project:x","tool":"lookup","input":{"mode":"slow"}}`, uiWrite)
	sb2, _ := io.ReadAll(sr.Body)
	sr.Body.Close()
	if sr.StatusCode != http.StatusGatewayTimeout || !strings.Contains(string(sb2), `"timeout"`) {
		t.Fatalf("timeout mapping wrong: %d %s", sr.StatusCode, sb2)
	}
	// A sandboxed iframe cannot send truss_ui. The shell instead loads assets
	// under /assets/<session-asset-token>/... and relative files inherit it.
	noCookie := func(path string) *http.Response {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	for rel, want := range assets {
		resp := noCookie("/ui/demo/assets/" + exchangeBody.Asset + "/" + rel)
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(body) != want {
			t.Fatalf("token asset %s without cookie failed: status=%d body=%q", rel, resp.StatusCode, body)
		}
		if rel == "index.html" {
			csp := resp.Header.Get("Content-Security-Policy")
			if !strings.Contains(csp, "sandbox allow-scripts") || strings.Contains(csp, "allow-same-origin") {
				t.Fatalf("token asset CSP lost sandbox: %q", csp)
			}
		}
	}
	if resp := noCookie("/ui/demo/assets/index.html"); resp.StatusCode != http.StatusUnauthorized {
		resp.Body.Close()
		t.Fatalf("legacy asset path without cookie must stay 401: %d", resp.StatusCode)
	}
	if resp := noCookie("/ui/demo/assets/" + strings.Repeat("0", 48) + "/index.html"); resp.StatusCode != http.StatusUnauthorized {
		resp.Body.Close()
		t.Fatalf("unknown asset token must be 401: %d", resp.StatusCode)
	}
	if resp := noCookie("/ui/other/assets/" + exchangeBody.Asset + "/index.html"); resp.StatusCode != http.StatusUnauthorized {
		resp.Body.Close()
		t.Fatalf("asset token must not work for another plugin: %d", resp.StatusCode)
	}
	if resp := noCookie("/ui/demo/api/instances"); resp.StatusCode != http.StatusUnauthorized {
		resp.Body.Close()
		t.Fatalf("asset token must not authorize the API: %d", resp.StatusCode)
	}
	ar := do(http.MethodGet, "/ui/demo/assets/index.html", "", nil)
	ab, _ := io.ReadAll(ar.Body)
	ar.Body.Close()
	assetCSP := ar.Header.Get("Content-Security-Policy")
	if ar.StatusCode != 200 || !strings.Contains(string(ab), "plugin ui") ||
		!strings.Contains(assetCSP, "sandbox allow-scripts") || strings.Contains(assetCSP, "allow-same-origin") ||
		!strings.Contains(assetCSP, "script-src 'self' "+srv.URL+" 'unsafe-inline'") ||
		!strings.Contains(assetCSP, "style-src 'self' "+srv.URL+" 'unsafe-inline'") ||
		!strings.Contains(assetCSP, "frame-ancestors 'self' "+srv.URL) ||
		!strings.Contains(assetCSP, "connect-src 'none'") {
		t.Fatalf("asset CSP must sandbox top-level HTML too: %d %q", ar.StatusCode, ar.Header)
	}
}

func TestPluginUIAssetTokenExpiresWithSessionAndPluginIsolation(t *testing.T) {
	deps := PluginUIDeps{Info: func(p string) (PluginUIInfo, error) {
		if p == "demo" {
			return PluginUIInfo{Name: p, Version: "1.0.0", AssetEntry: "index.html"}, nil
		}
		return PluginUIInfo{}, UIInfoError(p)
	}}
	u := newPluginUI(deps)
	tok := randomUIKey()
	u.sessions["sid"] = uiGrant{plugin: "demo", version: "1.0.0", asset: tok, expires: time.Now().Add(time.Minute)}
	u.assetTokens[tok] = "sid"
	if _, ok := u.grantFromAssetToken("other", tok); ok {
		t.Fatal("asset token must not cross plugins")
	}
	// 跨插件不匹配只拒绝，不得销毁原插件的有效会话/asset token。
	if _, ok := u.sessions["sid"]; !ok {
		t.Fatal("mismatched plugin must not remove the live session")
	}
	if _, ok := u.assetTokens[tok]; !ok {
		t.Fatal("mismatched plugin must not remove the live asset token")
	}
	// 换成已过期会话再验证清理。
	u.sessions["sid"] = uiGrant{plugin: "demo", version: "1.0.0", asset: tok, expires: time.Now().Add(-time.Second)}
	u.assetTokens[tok] = "sid"
	u.mu.Lock()
	u.cleanupLocked(time.Now())
	u.mu.Unlock()
	if _, ok := u.sessions["sid"]; ok {
		t.Fatal("expired session must be removed")
	}
	if _, ok := u.assetTokens[tok]; ok {
		t.Fatal("expired session's asset token must be removed")
	}
}

func TestPluginUIShellEscapesPluginAndMatchesCSPNonce(t *testing.T) {
	plugin := `p"><img src=x onerror=alert(1)>`
	deps := PluginUIDeps{
		Info: func(p string) (PluginUIInfo, error) {
			if p != plugin {
				return PluginUIInfo{}, UIInfoError(p)
			}
			return PluginUIInfo{Name: p, Version: "1.0.0", AssetEntry: "index.html"}, nil
		},
	}
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithPluginUI(deps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/ui/" + url.PathEscape(plugin) + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("shell status=%d body=%s", resp.StatusCode, body)
	}
	text := string(body)
	if strings.Contains(text, "<img") || !strings.Contains(text, "&lt;img") {
		t.Fatalf("plugin name must be HTML-escaped in the shell: %s", text)
	}
	match := regexp.MustCompile(`script-src 'nonce-([^']+)'`).FindStringSubmatch(resp.Header.Get("Content-Security-Policy"))
	if len(match) != 2 {
		t.Fatalf("shell CSP has no script nonce: %q", resp.Header.Get("Content-Security-Policy"))
	}
	nonce := match[1]
	if !strings.Contains(text, `<style nonce="`+nonce+`">`) || !strings.Contains(text, `<script nonce="`+nonce+`">`) {
		t.Fatalf("shell script/style nonce does not match CSP %q", nonce)
	}
	if strings.Contains(text, "{{.") {
		t.Fatalf("shell still contains unreplaced template placeholders")
	}
}

func TestPluginAssetCSPIncludesRequestOriginAndRejectsUnsafeHost(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7788/ui/demo/assets/index.html", nil)
	csp := pluginAssetCSP(req)
	if !strings.Contains(csp, "script-src 'self' http://127.0.0.1:7788 'unsafe-inline'") ||
		!strings.Contains(csp, "frame-ancestors 'self' http://127.0.0.1:7788") {
		t.Fatalf("asset CSP must include explicit origin for opaque-origin iframe: %q", csp)
	}
	req.Host = "bad;script-src *"
	if csp := pluginAssetCSP(req); strings.Contains(csp, "bad;") || !strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Fatalf("invalid Host must not inject into CSP: %q", csp)
	}
}

func TestPluginUITicketAcceptsPublisherQualifiedID(t *testing.T) {
	const pid = "acme.test/dup"
	deps := PluginUIDeps{Info: func(p string) (PluginUIInfo, error) {
		if p != pid {
			return PluginUIInfo{}, UIInfoError(p)
		}
		return PluginUIInfo{Name: pid, Version: "1.0.0", AssetEntry: "index.html"}, nil
	}}
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithPluginUI(deps))
	srv := httptest.NewServer(h)
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/plugins/"+url.PathEscape(pid)+"/ui-ticket", nil)
	req.Header.Set("X-Truss-Token", "admin")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var tk struct {
		Ticket string `json:"ticket"`
		URL    string `json:"url"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&tk) != nil || tk.Ticket == "" || !strings.Contains(tk.URL, "/ui/acme.test%2Fdup/#ticket=") {
		t.Fatalf("qualified ticket failed: %d %+v", resp.StatusCode, tk)
	}
	pageResp, err := http.Get(srv.URL + strings.SplitN(tk.URL, "#", 2)[0])
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(pageResp.Body)
	pageResp.Body.Close()
	if pageResp.StatusCode != http.StatusOK || !strings.Contains(string(body), `const P="acme.test/dup"`) {
		t.Fatalf("qualified shell failed: %d %s", pageResp.StatusCode, body)
	}
	exReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/ui/"+url.PathEscape(pid)+"/session", strings.NewReader(`{"ticket":"`+tk.Ticket+`"}`))
	exReq.Header.Set("Content-Type", "application/json")
	exResp, err := http.DefaultClient.Do(exReq)
	if err != nil {
		t.Fatal(err)
	}
	exResp.Body.Close()
	if exResp.StatusCode != http.StatusOK {
		t.Fatalf("qualified ticket exchange status = %d", exResp.StatusCode)
	}
	cookies := exResp.Cookies()
	if len(cookies) != 1 || cookies[0].Path != "/ui/"+url.PathEscape(pid)+"/" {
		t.Fatalf("qualified cookie path wrong: %+v", cookies)
	}
}

func TestPluginUISessionSlidesAndHonorsAbsoluteCap(t *testing.T) {
	deps := PluginUIDeps{
		Info: func(string) (PluginUIInfo, error) {
			return PluginUIInfo{Name: "demo", Version: "1.0.0", AssetEntry: "index.html", Tools: []string{"lookup"}}, nil
		},
	}
	u := newPluginUI(deps)
	sid, csrf := "sid-slide", "csrf-slide"
	base := time.Now()
	absolute := base.Add(2 * time.Hour)
	u.sessions[sid] = uiGrant{plugin: "demo", version: "1.0.0", tools: toolSet([]string{"lookup"}), csrf: csrf, expires: base.Add(time.Minute), absoluteUntil: absolute}
	req := httptest.NewRequest(http.MethodGet, "/ui/demo/session", nil)
	req.AddCookie(&http.Cookie{Name: "truss_ui", Value: sid})
	rec := httptest.NewRecorder()
	g, ok := u.grantFromRequest(rec, req, "demo")
	if !ok {
		t.Fatal("valid session should pass")
	}
	if g.expires.Before(base.Add(29*time.Minute)) || g.expires.After(absolute) {
		t.Fatalf("idle expiry was not slid and capped: expires=%v absolute=%v", g.expires, absolute)
	}
	res := rec.Result()
	var renewed *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "truss_ui" {
			renewed = c
		}
	}
	if renewed == nil || renewed.Path != "/ui/demo/" || !renewed.HttpOnly || renewed.MaxAge < 1790 || renewed.MaxAge > 1800 {
		t.Fatalf("session should reissue truss_ui cookie with sliding max-age: %+v", renewed)
	}
	res.Body.Close()
	rec1b := httptest.NewRecorder()
	if _, ok := u.grantFromRequest(rec1b, req, "demo"); !ok || len(rec1b.Result().Cookies()) != 0 {
		t.Fatalf("immediate follow-up must not reissue another Set-Cookie: ok=%v cookies=%v", ok, rec1b.Result().Cookies())
	}
	// Sliding can never move past the fixed absolute deadline.
	u.sessions[sid] = uiGrant{plugin: "demo", version: "1.0.0", tools: toolSet([]string{"lookup"}), csrf: csrf, expires: base.Add(time.Hour), absoluteUntil: base.Add(time.Minute)}
	rec2 := httptest.NewRecorder()
	g2, ok := u.grantFromRequest(rec2, req, "demo")
	if !ok || !g2.expires.Equal(base.Add(time.Minute)) {
		t.Fatalf("renewal must be capped by absolute deadline: ok=%v expires=%v", ok, g2.expires)
	}
	_ = rec2.Result().Body.Close()
	// Past the absolute deadline, even a live sliding expiry is rejected and removed.
	sess := u.sessions[sid]
	sess.absoluteUntil = time.Now().Add(-time.Second)
	u.sessions[sid] = sess
	rec3 := httptest.NewRecorder()
	if _, ok := u.grantFromRequest(rec3, req, "demo"); ok {
		t.Fatal("session past absolute deadline must be rejected")
	}
	u.mu.Lock()
	_, exists := u.sessions[sid]
	u.mu.Unlock()
	if exists {
		t.Fatal("absolutely expired session should be removed")
	}
}
