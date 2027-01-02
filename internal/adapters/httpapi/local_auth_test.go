// 本文件（local_auth_test.go）：0117 本机免登录的认证回归。
//
// 覆盖：本机自动建立工作台/插件 UI 会话、-require-local-auth 严格模式、
// 非回环 RemoteAddr、代理转发头、非本机 Host、CSRF/Origin 写保护、
// 工作台与插件 UI 的 cookie 隔离以及旧 ticket 流程兼容。
//
// truss: v2.7.11-alpha

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

const localAuthCanonicalPlugin = "acme.test/demo"

func localAuthTestForwardHeaders() []string {
	return []string{
		"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Forwarded-Port",
		"X-Forwarded-Server", "X-Forwarded-Prefix", "X-Forwarded-Ssl", "X-Forwarded-Scheme",
		"X-Real-IP", "X-Client-IP", "CF-Connecting-IP", "True-Client-IP",
		"X-Original-Forwarded-For", "X-Original-URL", "X-Original-Host", "X-Rewrite-URL", "Via",
	}
}

func localAuthPluginDeps(calls *[]string, assets map[string]string) PluginUIDeps {
	return PluginUIDeps{
		Info: func(p string) (PluginUIInfo, error) {
			if p == "demo" {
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
			if calls != nil {
				*calls = append(*calls, p+"|"+instance+"|"+tool+"|"+string(input))
			}
			return map[string]any{"echo": input}, nil
		},
		Calls: func(_, _ string) (any, error) { return []any{}, nil },
	}
}

func localAuthCanonicalPluginDeps(calls *[]string, assets map[string]string) PluginUIDeps {
	return PluginUIDeps{
		Info: func(p string) (PluginUIInfo, error) {
			if p == "demo" || p == localAuthCanonicalPlugin {
				return PluginUIInfo{Name: localAuthCanonicalPlugin, Version: "1.0.0", AssetEntry: "index.html", Tools: []string{"lookup"}}, nil
			}
			return PluginUIInfo{}, UIInfoError(p)
		},
		Asset: func(p, rel string) ([]byte, error) {
			if p == localAuthCanonicalPlugin {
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
			if p != localAuthCanonicalPlugin {
				return nil, fmt.Errorf("unexpected plugin %q", p)
			}
			if calls != nil {
				*calls = append(*calls, p+"|"+instance+"|"+tool+"|"+string(input))
			}
			return map[string]any{"echo": input}, nil
		},
		Calls: func(p, _ string) (any, error) {
			if p != localAuthCanonicalPlugin {
				return nil, fmt.Errorf("unexpected plugin %q", p)
			}
			return []any{}, nil
		},
	}
}

func localAuthWorkbenchDeps() WorkbenchDeps {
	return WorkbenchDeps{
		DataDir:  "",
		Snapshot: func() (any, error) { return map[string]any{"projects": []any{}}, nil },
	}
}

func localAuthDo(t *testing.T, client *http.Client, method, rawURL, body string, headers map[string]string, cookies ...*http.Cookie) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, rawURL, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		resp.Body.Close()
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp, data
}

func localAuthCookie(resp *http.Response, name string) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func decodeLocalAuthJSON(t *testing.T, data []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("decode JSON failed: %v; body=%s", err, data)
	}
}

func TestLocalNoAuthRequestPredicate(t *testing.T) {
	base := func() *http.Request {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7788/v1/workbench/me", nil)
		req.RemoteAddr = "127.0.0.1:50000"
		return req
	}
	loopback := []string{"127.0.0.1:1234", "127.255.255.254:80", "[::1]:4321", "127.0.0.1", "::1", "[::ffff:127.0.0.1]:1234"}
	for _, addr := range loopback {
		req := base()
		req.RemoteAddr = addr
		if !localNoAuthRequest(req) {
			t.Fatalf("loopback RemoteAddr %q should be eligible", addr)
		}
	}
	nonLoopback := []string{"192.0.2.10:1234", "10.1.2.3:80", "172.16.0.9:443", "[::2]:80", "localhost:1234", "", "not-an-ip:1", "0.0.0.0:80"}
	for _, addr := range nonLoopback {
		req := base()
		req.RemoteAddr = addr
		if localNoAuthRequest(req) {
			t.Fatalf("non-loopback RemoteAddr %q must not be eligible", addr)
		}
	}
	hosts := map[string]bool{
		"127.0.0.1:7788":  true,
		"localhost:7788":  true,
		"LOCALHOST:7788":  true,
		"[::1]:7788":      true,
		"127.0.0.1":       true,
		"127.0.0.2:7788":  false,
		"evil.example:80": false,
		"":                false,
	}
	for host, want := range hosts {
		req := base()
		req.Host = host
		if got := localNoAuthRequest(req); got != want {
			t.Fatalf("Host %q: eligible=%v, want %v", host, got, want)
		}
	}
	for _, name := range localAuthTestForwardHeaders() {
		req := base()
		req.Header.Set(name, "203.0.113.7")
		if localNoAuthRequest(req) {
			t.Fatalf("header %s must disable local no-auth", name)
		}
	}
	// 即使值是空字符串，只要带了代理头就不自动登录。
	req := base()
	req.Header["X-Forwarded-For"] = []string{""}
	if localNoAuthRequest(req) {
		t.Fatal("present but empty X-Forwarded-For must still disable local no-auth")
	}
	req = base()
	if !localNoAuthAllowed(req, false) {
		t.Fatal("eligible request must be allowed when RequireLocalAuth is false")
	}
	if localNoAuthAllowed(req, true) {
		t.Fatal("RequireLocalAuth must disable local no-auth")
	}
	if localNoAuthRequest(nil) {
		t.Fatal("nil request must not be eligible")
	}
}

func TestLocalNoAuthBrowserSignalPredicate(t *testing.T) {
	base := func() *http.Request {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7788/v1/workbench/me", nil)
		req.RemoteAddr = "127.0.0.1:50000"
		return req
	}
	// Sec-Fetch-Site 缺失（curl/旧浏览器/测试）或 same-origin/none 允许。
	if !localNoAuthAllowed(base(), false) {
		t.Fatal("missing Sec-Fetch-Site must be allowed")
	}
	for _, site := range []string{"same-origin", "none", "Same-Origin", "NONE"} {
		req := base()
		req.Header.Set("Sec-Fetch-Site", site)
		if !localNoAuthAllowed(req, false) {
			t.Fatalf("Sec-Fetch-Site %q must be allowed", site)
		}
	}
	// cross-site/same-site/未知值/空值拒绝自动签发。
	for _, site := range []string{"cross-site", "same-site", "Cross-Site", "other", ""} {
		req := base()
		req.Header.Set("Sec-Fetch-Site", site)
		if localNoAuthAllowed(req, false) {
			t.Fatalf("Sec-Fetch-Site %q must be rejected", site)
		}
	}
	// Origin 存在时必须与当前 Host 同源（scheme + host）。
	originCases := []struct {
		name   string
		host   string
		origin string
		want   bool
	}{
		{"same origin", "127.0.0.1:7788", "http://127.0.0.1:7788", true},
		{"host case normalized", "LOCALHOST:7788", "http://localhost:7788", true},
		{"host mismatch", "127.0.0.1:7788", "http://localhost:7788", false},
		{"port mismatch", "127.0.0.1:7788", "http://127.0.0.1:7789", false},
		{"scheme mismatch", "127.0.0.1:7788", "https://127.0.0.1:7788", false},
		{"origin null", "127.0.0.1:7788", "null", false},
		{"cross origin", "127.0.0.1:7788", "http://evil.example:7788", false},
		{"origin userinfo", "127.0.0.1:7788", "http://evil@127.0.0.1:7788", false},
	}
	for _, tc := range originCases {
		req := base()
		req.Host = tc.host
		req.Header.Set("Origin", tc.origin)
		if got := localNoAuthAllowed(req, false); got != tc.want {
			t.Fatalf("%s: localNoAuthAllowed=%v, want %v", tc.name, got, tc.want)
		}
	}
	// 跨站 Sec-Fetch-Site 即使 Origin 同源也拒绝。
	req := base()
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "http://127.0.0.1:7788")
	if localNoAuthAllowed(req, false) {
		t.Fatal("cross-site Sec-Fetch-Site must override same-origin Origin")
	}
	req = base()
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Origin", "http://127.0.0.1:7788")
	if !localNoAuthAllowed(req, false) {
		t.Fatal("same-origin signals must allow")
	}
	if localNoAuthAllowed(req, true) {
		t.Fatal("RequireLocalAuth must still reject regardless of browser signals")
	}
}

func TestLocalNoAuthWorkbenchAutoSession(t *testing.T) {
	deps := localAuthWorkbenchDeps()
	deps.DataDir = t.TempDir()
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(deps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	client := &http.Client{}

	// 1) 无 cookie 的 /me 自动建立会话并下发同属性 cookie。
	resp, body := localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/me", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local /me should auto-login: %d %s", resp.StatusCode, body)
	}
	var me struct {
		OK                bool      `json:"ok"`
		CSRF              string    `json:"csrf"`
		LocalNoAuth       bool      `json:"localNoAuth"`
		IdleExpiresAt     time.Time `json:"idleExpiresAt"`
		AbsoluteExpiresAt time.Time `json:"absoluteExpiresAt"`
	}
	decodeLocalAuthJSON(t, body, &me)
	if !me.OK || me.CSRF == "" || !me.LocalNoAuth {
		t.Fatalf("auto session response missing fields: %s", body)
	}
	now := time.Now()
	if me.IdleExpiresAt.Before(now.Add(wbIdleTTL-2*time.Minute)) || me.IdleExpiresAt.After(now.Add(wbIdleTTL+2*time.Minute)) {
		t.Fatalf("auto session idle TTL wrong: %v", me.IdleExpiresAt)
	}
	if me.AbsoluteExpiresAt.Before(now.Add(wbAbsTTL-2*time.Minute)) || me.AbsoluteExpiresAt.After(now.Add(wbAbsTTL+2*time.Minute)) {
		t.Fatalf("auto session absolute TTL wrong: %v", me.AbsoluteExpiresAt)
	}
	wbCookie := localAuthCookie(resp, "truss_workbench")
	if wbCookie == nil || wbCookie.Value == "" || !wbCookie.HttpOnly || wbCookie.SameSite != http.SameSiteStrictMode || wbCookie.Path != "/" || wbCookie.MaxAge != int(wbIdleTTL/time.Second) {
		t.Fatalf("auto session cookie attributes wrong: %+v", wbCookie)
	}

	// 自动会话只发生在 /me；其它 /v1 端点仍需 cookie/管理员令牌。
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/snapshot", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("snapshot without cookie must stay 401: %d", r.StatusCode)
	}

	// 2) 已有会话正常复用，localNoAuth 在当前本机模式仍为 true。
	resp, body = localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/me", "", nil, wbCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me with cookie: %d %s", resp.StatusCode, body)
	}
	var meAgain struct {
		CSRF        string `json:"csrf"`
		LocalNoAuth bool   `json:"localNoAuth"`
	}
	decodeLocalAuthJSON(t, body, &meAgain)
	if meAgain.CSRF != me.CSRF || !meAgain.LocalNoAuth {
		t.Fatalf("existing session must be reused with localNoAuth=true: %s", body)
	}
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/snapshot", "", nil, wbCookie); r.StatusCode != http.StatusOK {
		t.Fatalf("snapshot with auto-created cookie: %d", r.StatusCode)
	}

	// 3) 写请求仍然要求同源 Origin + X-Truss-CSRF。
	if r, _ := localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/logout", "", nil, wbCookie); r.StatusCode != http.StatusForbidden {
		t.Fatalf("write without Origin/CSRF must be 403: %d", r.StatusCode)
	}
	if r, _ := localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/logout", "", map[string]string{"Origin": "http://evil.example", "X-Truss-CSRF": me.CSRF}, wbCookie); r.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin write must be 403: %d", r.StatusCode)
	}
	if r, _ := localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/logout", "", map[string]string{"Origin": srv.URL}, wbCookie); r.StatusCode != http.StatusForbidden {
		t.Fatalf("write without CSRF must be 403: %d", r.StatusCode)
	}
	if r, _ := localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/logout", "", map[string]string{"Origin": srv.URL, "X-Truss-CSRF": "wrong-csrf"}, wbCookie); r.StatusCode != http.StatusForbidden {
		t.Fatalf("write with wrong CSRF must be 403: %d", r.StatusCode)
	}
	if r, _ := localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/logout", "", map[string]string{"Origin": "null", "X-Truss-CSRF": me.CSRF}, wbCookie); r.StatusCode != http.StatusForbidden {
		t.Fatalf("Origin:null write must be 403: %d", r.StatusCode)
	}

	// 4) 同源 + CSRF 可写；logout 撤销旧会话，本机模式下一次 /me 会重新自动建立新会话。
	if r, _ := localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/logout", "", map[string]string{"Origin": srv.URL, "X-Truss-CSRF": me.CSRF}, wbCookie); r.StatusCode != http.StatusOK {
		t.Fatalf("same-origin CSRF write: %d", r.StatusCode)
	}
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/snapshot", "", nil, wbCookie); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked auto session cookie must not authorize snapshot: %d", r.StatusCode)
	}
	resp, body = localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/me", "", nil, wbCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local /me after logout should auto-login again: %d %s", resp.StatusCode, body)
	}
	freshCookie := localAuthCookie(resp, "truss_workbench")
	var fresh struct {
		CSRF        string `json:"csrf"`
		LocalNoAuth bool   `json:"localNoAuth"`
	}
	decodeLocalAuthJSON(t, body, &fresh)
	if freshCookie == nil || freshCookie.Value == wbCookie.Value || fresh.CSRF == me.CSRF || !fresh.LocalNoAuth {
		t.Fatalf("logout must revoke old session and auto-create a fresh one: cookie=%+v body=%s", freshCookie, body)
	}
}

func TestLocalNoAuthWorkbenchStrictRequiresLogin(t *testing.T) {
	deps := localAuthWorkbenchDeps()
	deps.DataDir = t.TempDir()
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithRequireLocalAuth(true), WithWorkbench(deps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	client := &http.Client{}

	resp, body := localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/me", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("strict /me must be 401: %d %s", resp.StatusCode, body)
	}
	if c := localAuthCookie(resp, "truss_workbench"); c != nil {
		t.Fatalf("strict /me must not issue a cookie: %+v", c)
	}

	// session/token 成功响应带 localNoAuth=false；已有会话在严格模式保持正常返回。
	resp, body = localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/session/token", `{"token":"admin"}`, map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("strict manual token login: %d %s", resp.StatusCode, body)
	}
	var login struct {
		OK          bool   `json:"ok"`
		CSRF        string `json:"csrf"`
		LocalNoAuth bool   `json:"localNoAuth"`
	}
	decodeLocalAuthJSON(t, body, &login)
	wbCookie := localAuthCookie(resp, "truss_workbench")
	if login.CSRF == "" || login.LocalNoAuth || wbCookie == nil {
		t.Fatalf("strict token login response wrong: %s", body)
	}
	resp, body = localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/me", "", nil, wbCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("strict /me with session: %d %s", resp.StatusCode, body)
	}
	var me struct {
		CSRF        string `json:"csrf"`
		LocalNoAuth bool   `json:"localNoAuth"`
	}
	decodeLocalAuthJSON(t, body, &me)
	if me.CSRF != login.CSRF || me.LocalNoAuth {
		t.Fatalf("strict /me response wrong: %s", body)
	}

	// ticket exchange 成功响应也带 localNoAuth=false。
	resp, body = localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/tickets", "", map[string]string{"X-Truss-Token": "admin"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("strict ticket issue: %d %s", resp.StatusCode, body)
	}
	var tk struct {
		Ticket string `json:"ticket"`
	}
	decodeLocalAuthJSON(t, body, &tk)
	resp, body = localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/session", `{"ticket":"`+tk.Ticket+`"}`, map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("strict ticket exchange: %d %s", resp.StatusCode, body)
	}
	decodeLocalAuthJSON(t, body, &login)
	if login.CSRF == "" || login.LocalNoAuth {
		t.Fatalf("strict ticket exchange response wrong: %s", body)
	}
}

func TestLocalNoAuthWorkbenchLoginResponsesExposeFlag(t *testing.T) {
	deps := localAuthWorkbenchDeps()
	deps.DataDir = t.TempDir()
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(deps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	client := &http.Client{}

	resp, body := localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/session/token", `{"token":"admin"}`, map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local token login: %d %s", resp.StatusCode, body)
	}
	var login struct {
		CSRF        string `json:"csrf"`
		LocalNoAuth bool   `json:"localNoAuth"`
	}
	decodeLocalAuthJSON(t, body, &login)
	if login.CSRF == "" || !login.LocalNoAuth {
		t.Fatalf("local token login must expose localNoAuth=true: %s", body)
	}

	resp, body = localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/tickets", "", map[string]string{"X-Truss-Token": "admin"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local ticket issue: %d %s", resp.StatusCode, body)
	}
	var tk struct {
		Ticket string `json:"ticket"`
	}
	decodeLocalAuthJSON(t, body, &tk)
	resp, body = localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/session", `{"ticket":"`+tk.Ticket+`"}`, map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local ticket exchange: %d %s", resp.StatusCode, body)
	}
	decodeLocalAuthJSON(t, body, &login)
	if login.CSRF == "" || !login.LocalNoAuth {
		t.Fatalf("local ticket exchange must expose localNoAuth=true: %s", body)
	}

	// 只禁用自动登录：带转发头的显式 token 登录仍可用，但 localNoAuth 报 false。
	resp, body = localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/session/token", `{"token":"admin"}`, map[string]string{"Content-Type": "application/json", "X-Forwarded-For": "203.0.113.9"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("forwarded token login should still work: %d %s", resp.StatusCode, body)
	}
	decodeLocalAuthJSON(t, body, &login)
	if login.CSRF == "" || login.LocalNoAuth {
		t.Fatalf("forwarded login must expose localNoAuth=false: %s", body)
	}
}

func TestLocalNoAuthPluginUIStrictRequiresTicket(t *testing.T) {
	pluginDeps := localAuthPluginDeps(nil, map[string]string{"index.html": "<h1>plugin ui</h1>"})
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithRequireLocalAuth(true), WithPluginUI(pluginDeps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	client := &http.Client{}

	resp, body := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/session", "", nil)
	if resp.StatusCode != http.StatusUnauthorized || localAuthCookie(resp, "truss_ui") != nil {
		t.Fatalf("strict plugin UI session must be 401 without cookie: %d cookie=%v %s", resp.StatusCode, localAuthCookie(resp, "truss_ui"), body)
	}
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/api/instances", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("strict plugin UI API without cookie must be 401: %d", r.StatusCode)
	}

	// 严格模式保留既有 ticket 流程。
	resp, body = localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/plugins/demo/ui-ticket", "", map[string]string{"X-Truss-Token": "admin"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("strict ui ticket issue: %d %s", resp.StatusCode, body)
	}
	var tk struct {
		Ticket string `json:"ticket"`
	}
	decodeLocalAuthJSON(t, body, &tk)
	resp, body = localAuthDo(t, client, http.MethodPost, srv.URL+"/ui/demo/session", `{"ticket":"`+tk.Ticket+`"}`, map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusOK || localAuthCookie(resp, "truss_ui") == nil {
		t.Fatalf("strict ticket exchange must still work: %d cookie=%v %s", resp.StatusCode, localAuthCookie(resp, "truss_ui"), body)
	}
}

func TestLocalNoAuthRejectsNonLoopbackAndForwarded(t *testing.T) {
	deps := localAuthWorkbenchDeps()
	deps.DataDir = t.TempDir()
	pluginDeps := localAuthPluginDeps(nil, map[string]string{"index.html": "<h1>demo</h1>"})
	router := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(deps), WithPluginUI(pluginDeps))
	client := &http.Client{}

	// 非回环 RemoteAddr：即使 Host 是本机、无转发头，也不自动建会话。
	nonLocalSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = "192.0.2.10:50123"
		router.ServeHTTP(w, r)
	}))
	defer nonLocalSrv.Close()
	if resp, body := localAuthDo(t, client, http.MethodGet, nonLocalSrv.URL+"/v1/workbench/me", "", nil); resp.StatusCode != http.StatusUnauthorized || localAuthCookie(resp, "truss_workbench") != nil {
		t.Fatalf("non-loopback workbench /me must be 401 without cookie: %d cookie=%v %s", resp.StatusCode, localAuthCookie(resp, "truss_workbench"), body)
	}
	if resp, body := localAuthDo(t, client, http.MethodGet, nonLocalSrv.URL+"/ui/demo/session", "", nil); resp.StatusCode != http.StatusUnauthorized || localAuthCookie(resp, "truss_ui") != nil {
		t.Fatalf("non-loopback plugin UI session must be 401 without cookie: %d cookie=%v %s", resp.StatusCode, localAuthCookie(resp, "truss_ui"), body)
	}

	// 带代理转发头：同样不能自动登录。
	srv := httptest.NewServer(router)
	defer srv.Close()
	for _, header := range localAuthTestForwardHeaders() {
		value := "for=203.0.113.9;proto=https"
		if header != "Forwarded" {
			value = "203.0.113.9"
		}
		if resp, body := localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/me", "", map[string]string{header: value}); resp.StatusCode != http.StatusUnauthorized || localAuthCookie(resp, "truss_workbench") != nil {
			t.Fatalf("%s workbench /me must be 401: %d cookie=%v %s", header, resp.StatusCode, localAuthCookie(resp, "truss_workbench"), body)
		}
		if resp, body := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/session", "", map[string]string{header: value}); resp.StatusCode != http.StatusUnauthorized || localAuthCookie(resp, "truss_ui") != nil {
			t.Fatalf("%s plugin UI session must be 401: %d cookie=%v %s", header, resp.StatusCode, localAuthCookie(resp, "truss_ui"), body)
		}
	}
}

func TestLocalNoAuthRejectsNonLocalHost(t *testing.T) {
	deps := localAuthWorkbenchDeps()
	deps.DataDir = t.TempDir()
	pluginDeps := localAuthPluginDeps(nil, map[string]string{"index.html": "<h1>demo</h1>"})
	strict := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithRequireLocalAuth(true), WithWorkbench(deps), WithPluginUI(pluginDeps))
	permissive := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(deps), WithPluginUI(pluginDeps))
	client := &http.Client{}

	// 生产链路：LocalHostOnly 先拒绝非本机 Host（403）。
	srv := httptest.NewServer(LocalHostOnly(strict))
	defer srv.Close()
	for _, path := range []string{"/v1/workbench/me", "/ui/demo/session"} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Host = "evil.example:7788"
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("LocalHostOnly must reject non-local Host on %s: %d %s", path, resp.StatusCode, data)
		}
	}
	// 即使调用方没包 LocalHostOnly，本机免登录判定本身也要求本机 Host（保持 401）。
	srv2 := httptest.NewServer(permissive)
	defer srv2.Close()
	for _, path := range []string{"/v1/workbench/me", "/ui/demo/session"} {
		req, _ := http.NewRequest(http.MethodGet, srv2.URL+path, nil)
		req.Host = "evil.example:7788"
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized || len(resp.Cookies()) != 0 {
			t.Fatalf("non-local Host must not auto-login on %s: %d cookies=%v %s", path, resp.StatusCode, resp.Cookies(), data)
		}
	}

	// 白名单内的其它 Host 写法仍可直接免登录。
	parsed, _ := url.Parse(srv2.URL)
	port := parsed.Port()
	for _, host := range []string{"127.0.0.1:" + port, "localhost:" + port, "[::1]:" + port} {
		req, _ := http.NewRequest(http.MethodGet, srv2.URL+"/v1/workbench/me", nil)
		req.Host = host
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || localAuthCookie(resp, "truss_workbench") == nil {
			t.Fatalf("local Host %q should auto-login: %d %s", host, resp.StatusCode, data)
		}
	}
}

func TestLocalNoAuthPluginUIDirectSession(t *testing.T) {
	var calls []string
	assets := map[string]string{"index.html": "<h1>plugin ui</h1>", "app.js": "window.demo=1"}
	deps := localAuthPluginDeps(&calls, assets)
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithPluginUI(deps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	client := &http.Client{}

	// 壳页公共可读，仍为 sandbox iframe，不读取工作台。
	shellResp, shellBody := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/", "", nil)
	if shellResp.StatusCode != http.StatusOK || !strings.Contains(string(shellBody), `sandbox="allow-scripts"`) || strings.Contains(string(shellBody), "allow-same-origin") {
		t.Fatalf("shell must stay sandboxed: %d %s", shellResp.StatusCode, shellBody)
	}

	// 直接 GET session：无 cookie、无 ticket、无工作台也可建立独立 UI 会话。
	resp, body := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/session", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local plugin UI session must auto-create: %d %s", resp.StatusCode, body)
	}
	var sess struct {
		OK                bool      `json:"ok"`
		CSRF              string    `json:"csrf"`
		Asset             string    `json:"asset"`
		ExpiresAt         time.Time `json:"expiresAt"`
		AbsoluteExpiresAt time.Time `json:"absoluteExpiresAt"`
	}
	decodeLocalAuthJSON(t, body, &sess)
	cookie := localAuthCookie(resp, "truss_ui")
	if cookie == nil || cookie.Value == "" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/ui/demo/" || cookie.MaxAge != int(uiIdleTTL/time.Second) {
		t.Fatalf("auto UI cookie attributes wrong: %+v", cookie)
	}
	if !sess.OK || len(sess.CSRF) != 48 || len(sess.Asset) != 48 || sess.CSRF == sess.Asset || sess.CSRF == cookie.Value || sess.Asset == cookie.Value {
		t.Fatalf("auto UI session tokens wrong: %s", body)
	}
	now := time.Now()
	if sess.ExpiresAt.Before(now.Add(uiIdleTTL-2*time.Minute)) || sess.ExpiresAt.After(now.Add(uiIdleTTL+2*time.Minute)) ||
		sess.AbsoluteExpiresAt.Before(now.Add(uiAbsoluteTTL-2*time.Minute)) || sess.AbsoluteExpiresAt.After(now.Add(uiAbsoluteTTL+2*time.Minute)) {
		t.Fatalf("auto UI session TTLs wrong: %s", body)
	}
	// 已有 cookie 的 GET session 返回同一会话（不重发 cookie）。
	resp, body = localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/session", "", nil, cookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET session with cookie: %d %s", resp.StatusCode, body)
	}
	var sessAgain struct {
		CSRF  string `json:"csrf"`
		Asset string `json:"asset"`
	}
	decodeLocalAuthJSON(t, body, &sessAgain)
	if sessAgain.CSRF != sess.CSRF || sessAgain.Asset != sess.Asset || localAuthCookie(resp, "truss_ui") != nil {
		t.Fatalf("GET session must reuse existing session without reissuing cookie: %s", body)
	}

	// API 仍要求 cookie；写/查询仍要求 CSRF 与同源 Origin。
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/api/instances", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("api/instances without cookie must stay 401: %d", r.StatusCode)
	}
	resp, body = localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/api/instances", "", nil, cookie)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Truss-CSRF") != sess.CSRF {
		t.Fatalf("api/instances with cookie: %d header=%q body=%s", resp.StatusCode, resp.Header.Get("X-Truss-CSRF"), body)
	}
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/api/calls?instance=standalone", "", nil, cookie); r.StatusCode != http.StatusForbidden {
		t.Fatalf("api/calls without CSRF must be 403: %d", r.StatusCode)
	}
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/api/calls?instance=standalone", "", map[string]string{"X-Truss-CSRF": sess.CSRF}, cookie); r.StatusCode != http.StatusOK {
		t.Fatalf("api/calls with CSRF: %d", r.StatusCode)
	}
	callBody := `{"instance":"standalone","tool":"lookup","input":{"word":"moon"}}`
	if r, _ := localAuthDo(t, client, http.MethodPost, srv.URL+"/ui/demo/api/call", callBody, map[string]string{"Content-Type": "application/json"}, cookie); r.StatusCode != http.StatusForbidden {
		t.Fatalf("api/call without CSRF/Origin must be 403: %d", r.StatusCode)
	}
	if r, _ := localAuthDo(t, client, http.MethodPost, srv.URL+"/ui/demo/api/call", callBody, map[string]string{"Content-Type": "application/json", "Origin": "http://evil.example", "X-Truss-CSRF": sess.CSRF}, cookie); r.StatusCode != http.StatusForbidden {
		t.Fatalf("api/call cross-origin must be 403: %d", r.StatusCode)
	}
	if r, _ := localAuthDo(t, client, http.MethodPost, srv.URL+"/ui/demo/api/call", callBody, map[string]string{"Content-Type": "application/json", "Origin": srv.URL, "X-Truss-CSRF": sess.CSRF}, cookie); r.StatusCode != http.StatusOK {
		t.Fatalf("api/call same-origin CSRF: %d", r.StatusCode)
	}
	if len(calls) != 1 || !strings.Contains(calls[0], `{"word":"moon"}`) {
		t.Fatalf("api/call did not reach plugin: %v", calls)
	}

	// asset token 路径无需 cookie；iframe CSP 仍 sandbox 且无 allow-same-origin。
	assetResp, assetBody := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/assets/"+sess.Asset+"/index.html", "", nil)
	csp := assetResp.Header.Get("Content-Security-Policy")
	if assetResp.StatusCode != http.StatusOK || string(assetBody) != assets["index.html"] || !strings.Contains(csp, "sandbox allow-scripts") || strings.Contains(csp, "allow-same-origin") {
		t.Fatalf("asset token response wrong: %d csp=%q body=%s", assetResp.StatusCode, csp, assetBody)
	}
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/assets/index.html", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("legacy asset path without cookie must stay 401: %d", r.StatusCode)
	}
}

func TestLocalNoAuthWorkbenchAndPluginUICookiesStayIsolated(t *testing.T) {
	wbDeps := localAuthWorkbenchDeps()
	wbDeps.DataDir = t.TempDir()
	pluginDeps := localAuthPluginDeps(nil, map[string]string{"index.html": "<h1>plugin ui</h1>"})
	strict := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithRequireLocalAuth(true), WithWorkbench(wbDeps), WithPluginUI(pluginDeps))
	srv := httptest.NewServer(strict)
	defer srv.Close()
	client := &http.Client{}

	// 严格模式下用 ticket 取得 truss_ui 会话。
	resp, body := localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/plugins/demo/ui-ticket", "", map[string]string{"X-Truss-Token": "admin"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ui ticket issue: %d %s", resp.StatusCode, body)
	}
	var tk struct {
		Ticket string `json:"ticket"`
	}
	decodeLocalAuthJSON(t, body, &tk)
	resp, body = localAuthDo(t, client, http.MethodPost, srv.URL+"/ui/demo/session", `{"ticket":"`+tk.Ticket+`"}`, map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ui ticket exchange: %d %s", resp.StatusCode, body)
	}
	uiCookie := localAuthCookie(resp, "truss_ui")
	if uiCookie == nil {
		t.Fatal("ui ticket exchange missing truss_ui cookie")
	}

	// 仅带 truss_ui cookie 不能访问工作台会话/快照。
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/me", "", nil, uiCookie); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("truss_ui cookie must not open workbench session: %d", r.StatusCode)
	}
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/snapshot", "", nil, uiCookie); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("truss_ui cookie must not open workbench snapshot: %d", r.StatusCode)
	}

	// 严格模式下用 admin token 取得 truss_workbench 会话。
	resp, body = localAuthDo(t, client, http.MethodPost, srv.URL+"/v1/workbench/session/token", `{"token":"admin"}`, map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("workbench token login: %d %s", resp.StatusCode, body)
	}
	wbCookie := localAuthCookie(resp, "truss_workbench")
	if wbCookie == nil {
		t.Fatal("workbench token login missing truss_workbench cookie")
	}

	// 仅带 truss_workbench cookie 不能访问插件 UI 会话、API 或资源。
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/session", "", nil, wbCookie); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("truss_workbench cookie must not open plugin UI session: %d", r.StatusCode)
	}
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/api/instances", "", nil, wbCookie); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("truss_workbench cookie must not authorize plugin UI API: %d", r.StatusCode)
	}
	if r, _ := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/assets/index.html", "", nil, wbCookie); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("truss_workbench cookie must not authorize plugin assets: %d", r.StatusCode)
	}

	// 本机免登录模式下发送工作台 cookie 也不会被插件 UI 复用：仍签发独立 UI 会话与 CSRF。
	permissive := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(wbDeps), WithPluginUI(pluginDeps))
	srv2 := httptest.NewServer(permissive)
	defer srv2.Close()
	resp, body = localAuthDo(t, client, http.MethodGet, srv2.URL+"/v1/workbench/me", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("permissive /me: %d %s", resp.StatusCode, body)
	}
	wbLocal := localAuthCookie(resp, "truss_workbench")
	var wbMe struct {
		CSRF string `json:"csrf"`
	}
	decodeLocalAuthJSON(t, body, &wbMe)
	resp, body = localAuthDo(t, client, http.MethodGet, srv2.URL+"/ui/demo/session", "", nil, wbLocal)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("plugin UI local session with workbench cookie: %d %s", resp.StatusCode, body)
	}
	var uiSess struct {
		CSRF  string `json:"csrf"`
		Asset string `json:"asset"`
	}
	decodeLocalAuthJSON(t, body, &uiSess)
	if localAuthCookie(resp, "truss_ui") == nil || uiSess.CSRF == "" || uiSess.CSRF == wbMe.CSRF {
		t.Fatalf("plugin UI must issue its own independent session/csrf: %s", body)
	}
}

func TestLocalNoAuthBrowserSignalEndpoints(t *testing.T) {
	client := &http.Client{}
	cases := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"missing signals", nil, http.StatusOK},
		{"same-origin", map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusOK},
		{"none", map[string]string{"Sec-Fetch-Site": "none"}, http.StatusOK},
		{"same-origin with origin", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "{{origin}}"}, http.StatusOK},
		{"origin only same-origin", map[string]string{"Origin": "{{origin}}"}, http.StatusOK},
		{"cross-site", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusUnauthorized},
		{"same-site", map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusUnauthorized},
		{"cross-site with same origin", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "{{origin}}"}, http.StatusUnauthorized},
		{"same-site with same origin", map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "{{origin}}"}, http.StatusUnauthorized},
		{"origin mismatch", map[string]string{"Origin": "http://evil.example"}, http.StatusUnauthorized},
		{"origin null", map[string]string{"Origin": "null"}, http.StatusUnauthorized},
		{"origin scheme mismatch", map[string]string{"Origin": "{{https-origin}}"}, http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wbDeps := localAuthWorkbenchDeps()
			wbDeps.DataDir = t.TempDir()
			pluginDeps := localAuthPluginDeps(nil, map[string]string{"index.html": "<h1>demo</h1>"})
			h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(wbDeps), WithPluginUI(pluginDeps))
			srv := httptest.NewServer(h)
			defer srv.Close()
			headers := map[string]string{}
			for k, v := range tc.headers {
				v = strings.ReplaceAll(v, "{{origin}}", srv.URL)
				v = strings.ReplaceAll(v, "{{https-origin}}", strings.Replace(srv.URL, "http://", "https://", 1))
				headers[k] = v
			}
			for _, ep := range []struct{ path, cookie string }{
				{"/v1/workbench/me", "truss_workbench"},
				{"/ui/demo/session", "truss_ui"},
			} {
				resp, body := localAuthDo(t, client, http.MethodGet, srv.URL+ep.path, "", headers)
				if resp.StatusCode != tc.want {
					t.Fatalf("%s status=%d want %d body=%s", ep.path, resp.StatusCode, tc.want, body)
				}
				c := localAuthCookie(resp, ep.cookie)
				if tc.want == http.StatusOK {
					if c == nil || !c.HttpOnly {
						t.Fatalf("%s allowed request must issue cookie: %+v body=%s", ep.path, c, body)
					}
				} else if c != nil {
					t.Fatalf("%s rejected request must not set %s: %+v", ep.path, ep.cookie, c)
				}
				if got := resp.Header.Get("Cache-Control"); got != "no-store" {
					t.Fatalf("%s Cache-Control=%q, want no-store", ep.path, got)
				}
			}
		})
	}
}

func TestLocalNoAuthRejectedRequestCreatesNoSessionState(t *testing.T) {
	dataDir := t.TempDir()
	wbDeps := localAuthWorkbenchDeps()
	wbDeps.DataDir = dataDir
	pluginDeps := localAuthPluginDeps(nil, nil)
	caps := CapabilityDeps{Token: "admin"}
	wb := newWorkbench(wbDeps, caps.Token)
	ui := newPluginUI(pluginDeps)
	rdeps := routerDeps{version: "test", workbench: &wbDeps, pluginUI: &pluginDeps, dataDir: dataDir}
	mux := http.NewServeMux()
	wb.register(mux, rdeps, caps)
	ui.register(mux, rdeps, caps)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	client := &http.Client{}
	for _, headers := range []map[string]string{
		{"Sec-Fetch-Site": "cross-site"},
		{"Sec-Fetch-Site": "same-site"},
		{"Origin": "http://evil.example"},
		{"Origin": "null"},
	} {
		if r, body := localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/me", "", headers); r.StatusCode != http.StatusUnauthorized || len(r.Cookies()) != 0 {
			t.Fatalf("rejected /me must be 401 without cookie (%v): %d cookies=%v %s", headers, r.StatusCode, r.Cookies(), body)
		}
		if r, body := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/session", "", headers); r.StatusCode != http.StatusUnauthorized || len(r.Cookies()) != 0 {
			t.Fatalf("rejected UI session must be 401 without cookie (%v): %d cookies=%v %s", headers, r.StatusCode, r.Cookies(), body)
		}
	}
	wb.mu.Lock()
	wbSessions := len(wb.sessions)
	wb.mu.Unlock()
	if wbSessions != 0 {
		t.Fatalf("rejected auto-session must not create workbench sessions: %d", wbSessions)
	}
	if _, err := os.Stat(wbSessionPath(dataDir)); !os.IsNotExist(err) {
		t.Fatalf("rejected auto-session must not write session storage: %v", err)
	}
	ui.mu.Lock()
	uiSessions, uiAssets := len(ui.sessions), len(ui.assetTokens)
	ui.mu.Unlock()
	if uiSessions != 0 || uiAssets != 0 {
		t.Fatalf("rejected auto-session must not create UI session/asset tokens: sessions=%d assets=%d", uiSessions, uiAssets)
	}
}

func TestLocalNoAuthCacheHeaders(t *testing.T) {
	check := func(t *testing.T, resp *http.Response, label string) {
		t.Helper()
		for header, want := range map[string]string{
			"Cache-Control":          "no-store",
			"Referrer-Policy":        "no-referrer",
			"X-Content-Type-Options": "nosniff",
		} {
			if got := resp.Header.Get(header); got != want {
				t.Fatalf("%s: %s=%q, want %q", label, header, got, want)
			}
		}
	}
	client := &http.Client{}
	wbDeps := localAuthWorkbenchDeps()
	wbDeps.DataDir = t.TempDir()
	permissive := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(wbDeps), WithPluginUI(localAuthPluginDeps(nil, map[string]string{"index.html": "<h1>demo</h1>"})))
	srv := httptest.NewServer(permissive)
	defer srv.Close()
	if resp, body := localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/me", "", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("permissive /me: %d %s", resp.StatusCode, body)
	} else {
		check(t, resp, "permissive /me 200")
	}
	if resp, body := localAuthDo(t, client, http.MethodGet, srv.URL+"/ui/demo/session", "", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("permissive GET session: %d %s", resp.StatusCode, body)
	} else {
		check(t, resp, "permissive GET session 200")
	}

	wbStrict := localAuthWorkbenchDeps()
	wbStrict.DataDir = t.TempDir()
	strict := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithRequireLocalAuth(true), WithWorkbench(wbStrict), WithPluginUI(localAuthPluginDeps(nil, map[string]string{"index.html": "<h1>demo</h1>"})))
	srv2 := httptest.NewServer(strict)
	defer srv2.Close()
	if resp, body := localAuthDo(t, client, http.MethodGet, srv2.URL+"/v1/workbench/me", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("strict /me: %d %s", resp.StatusCode, body)
	} else {
		check(t, resp, "strict /me 401")
	}
	if resp, body := localAuthDo(t, client, http.MethodGet, srv2.URL+"/ui/demo/session", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("strict GET session: %d %s", resp.StatusCode, body)
	} else {
		check(t, resp, "strict GET session 401")
	}
}

func TestSameOriginWriteNormalizesHostCase(t *testing.T) {
	cases := []struct {
		host   string
		origin string
		want   bool
	}{
		{"LOCALHOST:7788", "http://localhost:7788", true},
		{"localhost:7788", "http://LOCALHOST:7788", true},
		{"127.0.0.1:7788", "http://127.0.0.1:7788", true},
		{"[::1]:7788", "http://[::1]:7788", true},
		{"localhost:7788", "http://localhost:7789", false},
		{"localhost:7788", "http://localhost:7788.evil.example", false},
		{"localhost:7788", "http://evil.example:7788", false},
		{"localhost:7788", "http://evil@localhost:7788", false},
		{"localhost:7788", "null", false},
		{"localhost:7788", "", false},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, "http://"+tc.host+"/v1/workbench/logout", nil)
		req.Host = tc.host
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		if got := sameOriginWrite(req); got != tc.want {
			t.Fatalf("Host %q Origin %q: sameOriginWrite=%v, want %v", tc.host, tc.origin, got, tc.want)
		}
	}

	// 端到端：Host 与 Origin 仅大小写不同，仍视为同源写请求。
	wbDeps := localAuthWorkbenchDeps()
	wbDeps.DataDir = t.TempDir()
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(wbDeps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	client := &http.Client{}
	resp, body := localAuthDo(t, client, http.MethodGet, srv.URL+"/v1/workbench/me", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("auto /me: %d %s", resp.StatusCode, body)
	}
	wbCookie := localAuthCookie(resp, "truss_workbench")
	var me struct {
		CSRF string `json:"csrf"`
	}
	decodeLocalAuthJSON(t, body, &me)
	parsed, _ := url.Parse(srv.URL)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/workbench/logout", nil)
	req.Host = "LOCALHOST:" + parsed.Port()
	req.AddCookie(wbCookie)
	req.Header.Set("Origin", "http://localhost:"+parsed.Port())
	req.Header.Set("X-Truss-CSRF", me.CSRF)
	wresp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	wbody, _ := io.ReadAll(wresp.Body)
	wresp.Body.Close()
	if wresp.StatusCode != http.StatusOK {
		t.Fatalf("case-normalized Host/Origin write must pass: %d %s", wresp.StatusCode, wbody)
	}
}

func TestPluginUIShortNameCanonicalIdentity(t *testing.T) {
	var calls []string
	assets := map[string]string{"index.html": "<h1>plugin ui</h1>", "app.js": "window.demo=1"}
	deps := localAuthCanonicalPluginDeps(&calls, assets)
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithPluginUI(deps))
	srv := httptest.NewServer(h)
	defer srv.Close()
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	follow := &http.Client{}
	canonicalEsc := url.PathEscape(localAuthCanonicalPlugin)
	canonicalBase := "/ui/" + canonicalEsc

	issueTicket := func(t *testing.T, baseURL string) string {
		t.Helper()
		resp, body := localAuthDo(t, follow, http.MethodPost, baseURL+"/v1/plugins/demo/ui-ticket", "", map[string]string{"X-Truss-Token": "admin"})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("ui ticket issue: %d %s", resp.StatusCode, body)
		}
		var tk struct {
			Ticket string `json:"ticket"`
			URL    string `json:"url"`
		}
		decodeLocalAuthJSON(t, body, &tk)
		if tk.Ticket == "" || !strings.HasPrefix(tk.URL, canonicalBase+"/#ticket=") {
			t.Fatalf("ticket url must use canonical path: %+v", tk)
		}
		return tk.Ticket
	}

	// 1) GET/HEAD 别名统一 302 到规范路径并保留 tail/query（不自动建会话）。
	redirectCases := []struct{ method, path, want string }{
		{http.MethodGet, "/ui/demo/", canonicalBase + "/"},
		{http.MethodHead, "/ui/demo/", canonicalBase + "/"},
		{http.MethodGet, "/ui/demo", canonicalBase + "/"},
		{http.MethodGet, "/ui/demo?x=1&y=2", canonicalBase + "/?x=1&y=2"},
		{http.MethodGet, "/ui/demo/session?x=1", canonicalBase + "/session?x=1"},
		{http.MethodGet, "/ui/demo/api/instances?x=1", canonicalBase + "/api/instances?x=1"},
		{http.MethodGet, "/ui/demo/assets/" + strings.Repeat("0", 48) + "/index.html?x=1", canonicalBase + "/assets/" + strings.Repeat("0", 48) + "/index.html?x=1"},
		{http.MethodHead, "/ui/demo/session", canonicalBase + "/session"},
	}
	for _, tc := range redirectCases {
		resp, body := localAuthDo(t, noRedirect, tc.method, srv.URL+tc.path, "", nil)
		if resp.StatusCode != http.StatusFound {
			t.Fatalf("%s %s: status=%d want 302 body=%s", tc.method, tc.path, resp.StatusCode, body)
		}
		if loc := resp.Header.Get("Location"); loc != tc.want {
			t.Fatalf("%s %s: Location=%q want %q", tc.method, tc.path, loc, tc.want)
		}
		if len(resp.Cookies()) != 0 {
			t.Fatalf("%s %s: redirect must not set cookies: %v", tc.method, tc.path, resp.Cookies())
		}
	}
	if resp, _ := localAuthDo(t, noRedirect, http.MethodGet, srv.URL+"/ui/nope/", "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown plugin shell must be 404: %d", resp.StatusCode)
	}
	if resp, _ := localAuthDo(t, noRedirect, http.MethodGet, srv.URL+"/ui/nope/session", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unknown plugin session must be 401: %d", resp.StatusCode)
	}

	// 2) 壳页：短名经 302 落到规范 URL，壳页内嵌规范插件名与规范 BASE。
	shellResp, shellBody := localAuthDo(t, follow, http.MethodGet, srv.URL+"/ui/demo/", "", nil)
	if shellResp.StatusCode != http.StatusOK {
		t.Fatalf("followed short shell: %d %s", shellResp.StatusCode, shellBody)
	}
	if got := shellResp.Request.URL.EscapedPath(); got != canonicalBase+"/" {
		t.Fatalf("shell final escaped path=%q want %q", got, canonicalBase+"/")
	}
	if !strings.Contains(string(shellBody), `const P="acme.test/demo"`) || !strings.Contains(string(shellBody), `sandbox="allow-scripts"`) {
		t.Fatalf("short shell must embed canonical plugin and sandbox iframe: %s", shellBody)
	}

	// 3) 短名 GET session：跟随 302 后在规范路径签发会话，cookie Path 使用规范身份。
	sessResp, sessBody := localAuthDo(t, follow, http.MethodGet, srv.URL+"/ui/demo/session", "", nil)
	if sessResp.StatusCode != http.StatusOK {
		t.Fatalf("followed short GET session: %d %s", sessResp.StatusCode, sessBody)
	}
	var sess struct {
		OK                bool      `json:"ok"`
		CSRF              string    `json:"csrf"`
		Asset             string    `json:"asset"`
		ExpiresAt         time.Time `json:"expiresAt"`
		AbsoluteExpiresAt time.Time `json:"absoluteExpiresAt"`
	}
	decodeLocalAuthJSON(t, sessBody, &sess)
	cookie := localAuthCookie(sessResp, "truss_ui")
	if cookie == nil || cookie.Path != canonicalBase+"/" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != int(uiIdleTTL/time.Second) {
		t.Fatalf("short-name auto session cookie must use canonical path: %+v", cookie)
	}
	if !sess.OK || len(sess.CSRF) != 48 || len(sess.Asset) != 48 || sess.CSRF == sess.Asset {
		t.Fatalf("short-name auto session body wrong: %s", sessBody)
	}

	// 规范路径 API：带会话 cookie 访问 instances / call。
	instResp, instBody := localAuthDo(t, follow, http.MethodGet, srv.URL+canonicalBase+"/api/instances", "", nil, cookie)
	if instResp.StatusCode != http.StatusOK || instResp.Header.Get("X-Truss-CSRF") != sess.CSRF {
		t.Fatalf("canonical api/instances: %d header=%q body=%s", instResp.StatusCode, instResp.Header.Get("X-Truss-CSRF"), instBody)
	}
	callBody := `{"instance":"standalone","tool":"lookup","input":{"word":"moon"}}`
	callResp, callRespBody := localAuthDo(t, follow, http.MethodPost, srv.URL+canonicalBase+"/api/call", callBody, map[string]string{"Content-Type": "application/json", "Origin": srv.URL, "X-Truss-CSRF": sess.CSRF}, cookie)
	if callResp.StatusCode != http.StatusOK {
		t.Fatalf("canonical api/call: %d %s", callResp.StatusCode, callRespBody)
	}
	if len(calls) != 1 || !strings.HasPrefix(calls[0], localAuthCanonicalPlugin+"|standalone|lookup|") {
		t.Fatalf("api/call must use canonical plugin identity: %v", calls)
	}

	// 规范 asset token 路径可直接加载；短名 asset 路径 302 到规范路径并保留 tail/query。
	assetResp, assetBody := localAuthDo(t, follow, http.MethodGet, srv.URL+canonicalBase+"/assets/"+sess.Asset+"/index.html", "", nil)
	csp := assetResp.Header.Get("Content-Security-Policy")
	if assetResp.StatusCode != http.StatusOK || string(assetBody) != assets["index.html"] || !strings.Contains(csp, "sandbox allow-scripts") || strings.Contains(csp, "allow-same-origin") {
		t.Fatalf("canonical asset token response wrong: %d csp=%q body=%s", assetResp.StatusCode, csp, assetBody)
	}
	shortAsset, _ := localAuthDo(t, noRedirect, http.MethodGet, srv.URL+"/ui/demo/assets/"+sess.Asset+"/index.html?nonce=1", "", nil)
	if shortAsset.StatusCode != http.StatusFound || shortAsset.Header.Get("Location") != canonicalBase+"/assets/"+sess.Asset+"/index.html?nonce=1" {
		t.Fatalf("short asset redirect wrong: %d location=%q", shortAsset.StatusCode, shortAsset.Header.Get("Location"))
	}

	// 4) POST session：短名与规范名都按规范身份签发同一路径类型 cookie。
	for _, path := range []string{"/ui/demo/session", canonicalBase + "/session"} {
		tk := issueTicket(t, srv.URL)
		resp, body := localAuthDo(t, noRedirect, http.MethodPost, srv.URL+path, `{"ticket":"`+tk+`"}`, map[string]string{"Content-Type": "application/json"})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST %s ticket exchange: %d %s", path, resp.StatusCode, body)
		}
		c := localAuthCookie(resp, "truss_ui")
		if c == nil || c.Path != canonicalBase+"/" {
			t.Fatalf("POST %s cookie must use canonical path: %+v", path, c)
		}
	}

	// 5) 严格模式：短名壳页可开、GET session 跟随重定向仍 401；POST ticket 换票（短名/规范名）仍可用。
	strict := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithRequireLocalAuth(true), WithPluginUI(localAuthCanonicalPluginDeps(nil, assets)))
	strictSrv := httptest.NewServer(strict)
	defer strictSrv.Close()
	if resp, body := localAuthDo(t, follow, http.MethodGet, strictSrv.URL+"/ui/demo/session", "", nil); resp.StatusCode != http.StatusUnauthorized || localAuthCookie(resp, "truss_ui") != nil {
		t.Fatalf("strict short GET session must follow redirect then 401: %d cookie=%v %s", resp.StatusCode, localAuthCookie(resp, "truss_ui"), body)
	}
	if resp, body := localAuthDo(t, follow, http.MethodGet, strictSrv.URL+"/ui/demo/", "", nil); resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `const P="acme.test/demo"`) {
		t.Fatalf("strict short shell must still load canonically: %d %s", resp.StatusCode, body)
	}
	for _, path := range []string{"/ui/demo/session", canonicalBase + "/session"} {
		tk := issueTicket(t, strictSrv.URL)
		resp, body := localAuthDo(t, noRedirect, http.MethodPost, strictSrv.URL+path, `{"ticket":"`+tk+`"}`, map[string]string{"Content-Type": "application/json"})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("strict POST %s ticket exchange: %d %s", path, resp.StatusCode, body)
		}
		c := localAuthCookie(resp, "truss_ui")
		if c == nil || c.Path != canonicalBase+"/" {
			t.Fatalf("strict POST %s cookie must use canonical path: %+v", path, c)
		}
	}
}
