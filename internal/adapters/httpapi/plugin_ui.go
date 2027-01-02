// 本文件（plugin_ui.go）：0096 插件 Web UI 的单端口壳页、ticket/cookie 与 iframe 桥。
//
// 插件 HTML 只进 sandbox iframe；壳页只做认证与受限的 JSON 转发。
//
// truss: v2.7.11-alpha

package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"
)

type PluginUIInstance struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Label     string `json:"label"`
	Available bool   `json:"available"`
}

type PluginUIInfo struct {
	Name       string
	Version    string
	AssetEntry string
	Instances  bool
	Tools      []string
}

// UIError 是项目实例调用可预期的状态错误（starting / busy / approval_required / timeout）。
type UIError struct {
	Status     int
	Code       string
	Message    string
	ApprovalID string
	RetryAfter int
}

func (e *UIError) Error() string { return e.Message }

var (
	uiCallTimeout = 30 * time.Second
	uiIdleTTL     = 30 * time.Minute
	uiAbsoluteTTL = 2 * time.Hour
	uiRenewEvery  = 5 * time.Minute
)

type PluginUIDeps struct {
	Info      func(plugin string) (PluginUIInfo, error)
	Asset     func(plugin, rel string) ([]byte, error)
	Instances func() []PluginUIInstance
	Call      func(ctx context.Context, plugin, instance, tool string, input json.RawMessage) (any, error)
	Calls     func(plugin, instance string) (any, error)
}

func WithPluginUI(deps PluginUIDeps) Option {
	return func(d *routerDeps) { d.pluginUI = &deps }
}

type uiGrant struct {
	plugin        string
	version       string
	tools         map[string]bool
	csrf          string
	asset         string    // session-scoped read-only token used as the iframe asset path prefix
	expires       time.Time // ticket TTL or sliding cookie idle deadline
	absoluteUntil time.Time // zero for one-time tickets; 2h hard cap for sessions
	renewedAt     time.Time // when the browser cookie was last reissued
}

type pluginUI struct {
	deps        PluginUIDeps
	mu          sync.Mutex
	tickets     map[string]uiGrant
	sessions    map[string]uiGrant
	assetTokens map[string]string // asset token -> session id
}

func newPluginUI(deps PluginUIDeps) *pluginUI {
	return &pluginUI{deps: deps, tickets: map[string]uiGrant{}, sessions: map[string]uiGrant{}, assetTokens: map[string]string{}}
}

func randomUIKey() string {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(b[:])
}

func (u *pluginUI) register(mux *http.ServeMux, deps routerDeps, caps CapabilityDeps) {
	mux.HandleFunc("POST /v1/plugins/{name}/ui-ticket", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, caps.Token, caps.Insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		info, err := u.deps.Info(r.PathValue("name"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
			return
		}
		ticket := randomUIKey()
		expires := time.Now().Add(60 * time.Second)
		g := uiGrant{plugin: info.Name, version: info.Version, tools: toolSet(info.Tools), expires: expires}
		u.mu.Lock()
		u.cleanupLocked(time.Now())
		u.tickets[ticket] = g
		u.mu.Unlock()
		p := url.PathEscape(info.Name)
		writeJSON(w, http.StatusOK, map[string]any{
			"ticket": ticket, "expiresAt": expires.UTC().Format(time.RFC3339),
			"url": "/ui/" + p + "/#ticket=" + ticket,
		})
	})
	mux.Handle("/ui/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { u.handle(w, r, deps) }))
}

func toolSet(names []string) map[string]bool {
	out := map[string]bool{}
	for _, n := range names {
		if n != "" && n != "__truss_event" {
			out[n] = true
		}
	}
	return out
}

func (u *pluginUI) cleanupLocked(now time.Time) {
	for k, g := range u.tickets {
		if !now.Before(g.expires) {
			delete(u.tickets, k)
		}
	}
	for k, g := range u.sessions {
		if !now.Before(g.expires) || (!g.absoluteUntil.IsZero() && !now.Before(g.absoluteUntil)) {
			delete(u.sessions, k)
		}
	}
	for token, sid := range u.assetTokens {
		if g, ok := u.sessions[sid]; !ok || g.asset != token {
			delete(u.assetTokens, token)
		}
	}
}

func (u *pluginUI) grantFromRequest(w http.ResponseWriter, r *http.Request, plugin string) (uiGrant, bool) {
	c, err := r.Cookie("truss_ui")
	if err != nil {
		return uiGrant{}, false
	}
	now := time.Now()
	u.mu.Lock()
	g, ok := u.sessions[c.Value]
	if !ok || g.plugin != plugin || !now.Before(g.expires) || (!g.absoluteUntil.IsZero() && !now.Before(g.absoluteUntil)) {
		if ok {
			delete(u.sessions, c.Value)
		}
		u.mu.Unlock()
		return uiGrant{}, false
	}
	u.mu.Unlock()
	info, err := u.deps.Info(plugin)
	if err != nil || info.Version != g.version {
		u.mu.Lock()
		delete(u.sessions, c.Value)
		u.mu.Unlock()
		return uiGrant{}, false
	}
	// 30m sliding idle TTL, capped by the fixed 2h absolute deadline from exchange.
	now = time.Now()
	u.mu.Lock()
	cur, ok := u.sessions[c.Value]
	if !ok || cur.plugin != plugin || !now.Before(cur.expires) || (!cur.absoluteUntil.IsZero() && !now.Before(cur.absoluteUntil)) {
		if ok {
			delete(u.sessions, c.Value)
		}
		u.mu.Unlock()
		return uiGrant{}, false
	}
	cur.expires = now.Add(uiIdleTTL)
	if !cur.absoluteUntil.IsZero() && cur.expires.After(cur.absoluteUntil) {
		cur.expires = cur.absoluteUntil
	}
	// Slide in memory on every authorized request, but throttle Set-Cookie:
	// static assets should not each emit a duplicate cookie header. The
	// browser cookie's Max-Age is still far longer than uiRenewEvery.
	reissue := now.Sub(cur.renewedAt) >= uiRenewEvery
	if reissue {
		cur.renewedAt = now
	}
	u.sessions[c.Value] = cur
	g = cur
	u.mu.Unlock()
	if reissue {
		maxAge := int(time.Until(g.expires).Seconds())
		if maxAge < 1 {
			maxAge = 1
		}
		http.SetCookie(w, &http.Cookie{Name: "truss_ui", Value: c.Value, Path: "/ui/" + url.PathEscape(plugin) + "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
	}
	return g, true
}

// grantFromAssetToken authorizes a static asset request from a sandboxed iframe.
// The iframe has an opaque origin, so browsers omit the SameSite=Strict truss_ui
// cookie even for relative subresources. The shell therefore carries a separate
// read-only session token in the iframe path; relative CSS/JS/image URLs inherit
// that prefix automatically. API routes still require the cookie and CSRF token.
func (u *pluginUI) grantFromAssetToken(plugin, token string) (uiGrant, bool) {
	now := time.Now()
	u.mu.Lock()
	sid, ok := u.assetTokens[token]
	if !ok {
		u.mu.Unlock()
		return uiGrant{}, false
	}
	g, ok := u.sessions[sid]
	if !ok || g.asset != token {
		if ok {
			delete(u.sessions, sid)
		}
		delete(u.assetTokens, token)
		u.mu.Unlock()
		return uiGrant{}, false
	}
	// 另一个插件拿这个 asset token 请求：身份不匹配即拒绝，但不能销毁原插件的有效会话。
	if g.plugin != plugin {
		u.mu.Unlock()
		return uiGrant{}, false
	}
	if !now.Before(g.expires) || (!g.absoluteUntil.IsZero() && !now.Before(g.absoluteUntil)) {
		delete(u.sessions, sid)
		delete(u.assetTokens, token)
		u.mu.Unlock()
		return uiGrant{}, false
	}
	u.mu.Unlock()
	info, err := u.deps.Info(plugin)
	if err != nil || info.Version != g.version {
		u.mu.Lock()
		delete(u.sessions, sid)
		delete(u.assetTokens, token)
		u.mu.Unlock()
		return uiGrant{}, false
	}
	// Slide the session idle deadline like cookie-backed requests, but leave the
	// cookie renewal timestamp alone: asset responses do not need to emit a
	// Set-Cookie header, and the next cookie-backed request can still reissue it.
	now = time.Now()
	u.mu.Lock()
	cur, ok := u.sessions[sid]
	if !ok || cur.asset != token {
		if ok {
			delete(u.sessions, sid)
		}
		delete(u.assetTokens, token)
		u.mu.Unlock()
		return uiGrant{}, false
	}
	if cur.plugin != plugin {
		u.mu.Unlock()
		return uiGrant{}, false
	}
	if !now.Before(cur.expires) || (!cur.absoluteUntil.IsZero() && !now.Before(cur.absoluteUntil)) {
		delete(u.sessions, sid)
		delete(u.assetTokens, token)
		u.mu.Unlock()
		return uiGrant{}, false
	}
	cur.expires = now.Add(uiIdleTTL)
	if !cur.absoluteUntil.IsZero() && cur.expires.After(cur.absoluteUntil) {
		cur.expires = cur.absoluteUntil
	}
	u.sessions[sid] = cur
	u.mu.Unlock()
	return cur, true
}

// splitAssetToken recognizes the 48-hex session asset token that the shell puts
// before the plugin-relative file path. Other first segments keep the legacy
// cookie-authenticated /assets/<rel> behavior.
func splitAssetToken(rel string) (token, rest string, ok bool) {
	slash := strings.IndexByte(rel, '/')
	if slash <= 0 {
		return "", "", false
	}
	token = rel[:slash]
	if len(token) != 48 {
		return "", "", false
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "", "", false
		}
	}
	return token, rel[slash+1:], true
}

// redirectUICanonical 302 到规范插件路径（publisher/name 经 URL 转义），保留 tail 与查询串。
// 短名/大小写别名统一在这里归一，避免壳页、cookie Path、API 与 asset token 各用一套身份。
func redirectUICanonical(w http.ResponseWriter, r *http.Request, pluginEsc, tailEsc string) {
	target := "/ui/" + pluginEsc + "/"
	if tailEsc != "" {
		target += tailEsc
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.Redirect(w, r, target, http.StatusFound)
}

func (u *pluginUI) handle(w http.ResponseWriter, r *http.Request, deps routerDeps) {
	// Plugin identity is publisher/name, which contains a slash. Match the
	// escaped path so a single encoded segment (%2F) stays one plugin name;
	// ordinary names behave exactly as before.
	restEsc := strings.TrimPrefix(r.URL.EscapedPath(), "/ui/")
	slash := strings.IndexByte(restEsc, '/')
	pluginEsc, tailEsc := restEsc, ""
	if slash >= 0 {
		pluginEsc, tailEsc = restEsc[:slash], restEsc[slash+1:]
	}
	if pluginEsc == "" {
		http.NotFound(w, r)
		return
	}
	plugin, err := url.PathUnescape(pluginEsc)
	if err != nil || plugin == "" || strings.Contains(plugin, `\`) {
		http.NotFound(w, r)
		return
	}
	// 0117/P1-1：Info 接受短名/规范名查询，但会话、cookie Path、asset token 与
	// 授权校验统一使用 publisher/name 规范身份。GET/HEAD 跳转到规范 URL 并保留
	// tail/query；非 GET 请求（如 POST session）直接按规范身份处理，避免丢 body。
	info, infoErr := u.deps.Info(plugin)
	canonical := plugin
	if infoErr == nil && info.Name != "" {
		canonical = info.Name
	}
	if slash < 0 {
		if canonical != plugin && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			redirectUICanonical(w, r, url.PathEscape(canonical), "")
			return
		}
		redirectUICanonical(w, r, pluginEsc, "")
		return
	}
	if canonical != plugin {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			redirectUICanonical(w, r, url.PathEscape(canonical), tailEsc)
			return
		}
		plugin = canonical
	}
	tail, err := url.PathUnescape(tailEsc)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if tail == "" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		u.shell(w, r, plugin)
		return
	}
	if tail == "session" && r.Method == http.MethodPost {
		u.exchange(w, r, plugin)
		return
	}
	if tail == "session" && r.Method == http.MethodGet {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		g, ok := u.grantFromRequest(w, r, plugin)
		if !ok {
			// 0117：无需 ticket/工作台；本机免登录生效时按现有签发规则建立独立 UI 会话。
			g, ok = u.localSession(w, r, plugin, deps)
		}
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "需要 UI 会话"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "csrf": g.csrf, "asset": g.asset, "expiresAt": g.expires, "absoluteExpiresAt": g.absoluteUntil})
		return
	}
	if tail == "api/instances" && r.Method == http.MethodGet {
		g, ok := u.grantFromRequest(w, r, plugin)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "需要 UI 会话"})
			return
		}
		w.Header().Set("X-Truss-CSRF", g.csrf)
		writeJSON(w, http.StatusOK, u.deps.Instances())
		return
	}
	if tail == "api/call" && r.Method == http.MethodPost {
		u.call(w, r, plugin)
		return
	}
	if tail == "api/calls" && r.Method == http.MethodGet {
		g, ok := u.grantFromRequest(w, r, plugin)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "需要 UI 会话"})
			return
		}
		if !u.validCSRF(r, g) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "UI 查询需要 X-Truss-CSRF"})
			return
		}
		out, err := u.deps.Calls(plugin, r.URL.Query().Get("instance"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	if strings.HasPrefix(tail, "assets/") && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		rel := strings.TrimPrefix(tail, "assets/")
		if token, rest, ok := splitAssetToken(rel); ok {
			if _, ok := u.grantFromAssetToken(plugin, token); !ok {
				writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "UI 资源令牌无效或已过期"})
				return
			}
			rel = rest
		} else if _, ok := u.grantFromRequest(w, r, plugin); !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "需要 UI 会话"})
			return
		}
		data, err := u.deps.Asset(plugin, rel)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		ct := mime.TypeByExtension(path.Ext(rel))
		if ct == "" {
			ct = "application/octet-stream"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", pluginAssetCSP(r))
		_, _ = w.Write(data)
		return
	}
	http.NotFound(w, r)
}

// pluginAssetCSP builds the CSP for files served from a plugin's static UI.
//
// The iframe is intentionally sandboxed without allow-same-origin, so its
// document origin is opaque. Some browsers resolve CSP 'self' against that
// opaque origin and reject even same-origin relative CSS/JS. Include the
// concrete request origin (scheme://host) as well as 'self': URL-source
// matching does not depend on the opaque document origin, and the iframe
// stays without allow-same-origin.
func pluginAssetCSP(r *http.Request) string {
	self := "'self'"
	if origin := requestOrigin(r); origin != "" {
		self += " " + origin
	}
	return "sandbox allow-scripts; default-src " + self + " data: blob:; script-src " + self + " 'unsafe-inline'; style-src " + self + " 'unsafe-inline'; img-src " + self + " data: blob:; media-src " + self + " data: blob:; connect-src 'none'; frame-ancestors " + self
}

// requestOrigin returns scheme://host for CSP insertion, or "" for an invalid
// Host value. Only characters valid in a loopback HTTP Host are accepted so
// the value can never terminate or inject a CSP directive.
func requestOrigin(r *http.Request) string {
	if r == nil {
		return ""
	}
	host := strings.TrimSpace(r.Host)
	if host == "" || len(host) > 255 {
		return ""
	}
	for _, c := range host {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '-' || c == ':' || c == '[' || c == ']' || c == '_' {
			continue
		}
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	u, err := url.Parse(scheme + "://" + host)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	return scheme + "://" + u.Host
}

func (u *pluginUI) exchange(w http.ResponseWriter, r *http.Request, plugin string) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求体过大"})
		return
	}
	var req struct {
		Ticket string `json:"ticket"`
	}
	if json.Unmarshal(body, &req) != nil || req.Ticket == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 ticket"})
		return
	}
	now := time.Now()
	u.mu.Lock()
	u.cleanupLocked(now)
	g, ok := u.tickets[req.Ticket]
	if ok {
		delete(u.tickets, req.Ticket) // single use, even if version/plugin check below fails
	}
	var sid, sessionCSRF, sessionAsset string
	if ok && g.plugin == plugin && now.Before(g.expires) {
		info, ierr := u.deps.Info(plugin)
		if ierr == nil && info.Version == g.version {
			var s uiGrant
			sid, s = u.issueSessionLocked(now, g.plugin, g.version, g.tools)
			sessionCSRF = s.csrf
			sessionAsset = s.asset
		} else {
			ok = false
		}
	} else {
		ok = false
	}
	u.mu.Unlock()
	if !ok || sid == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "ticket 无效、已使用或已过期"})
		return
	}
	setUISessionCookie(w, plugin, sid)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "csrf": sessionCSRF, "asset": sessionAsset})
}

// issueSessionLocked 按 ticket exchange 的同一规则签发 UI 会话：
// 30 分钟滑动 / 2 小时绝对上限、独立 CSRF 与 session-scoped asset token。
// 调用方必须持有 u.mu。
func (u *pluginUI) issueSessionLocked(now time.Time, plugin, version string, tools map[string]bool) (sid string, g uiGrant) {
	sid = randomUIKey()
	expires := now.Add(uiIdleTTL)
	absolute := now.Add(uiAbsoluteTTL)
	if expires.After(absolute) {
		expires = absolute
	}
	g = uiGrant{
		plugin:        plugin,
		version:       version,
		tools:         tools,
		csrf:          randomUIKey(),
		asset:         randomUIKey(),
		expires:       expires,
		absoluteUntil: absolute,
		renewedAt:     now,
	}
	if u.assetTokens == nil {
		u.assetTokens = map[string]string{}
	}
	u.assetTokens[g.asset] = sid
	u.sessions[sid] = g
	return sid, g
}

// setUISessionCookie 下发与 ticket exchange 相同属性/路径/TTL 的 truss_ui cookie。
func setUISessionCookie(w http.ResponseWriter, plugin, sid string) {
	maxAge := int(uiIdleTTL / time.Second)
	if absolute := int(uiAbsoluteTTL / time.Second); absolute > 0 && absolute < maxAge {
		maxAge = absolute
	}
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{Name: "truss_ui", Value: sid, Path: "/ui/" + url.PathEscape(plugin) + "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}

// localSession 在无有效 truss_ui 会话且本机免登录生效时自动建立独立 UI 会话。
// 它不读取 truss_workbench cookie；插件不存在/没有 UI 时仍按未登录处理。
func (u *pluginUI) localSession(w http.ResponseWriter, r *http.Request, plugin string, deps routerDeps) (uiGrant, bool) {
	if !localNoAuthAllowed(r, deps.requireLocalAuth) {
		return uiGrant{}, false
	}
	info, err := u.deps.Info(plugin)
	if err != nil || info.Name != plugin {
		return uiGrant{}, false
	}
	now := time.Now()
	u.mu.Lock()
	u.cleanupLocked(now)
	sid, g := u.issueSessionLocked(now, info.Name, info.Version, toolSet(info.Tools))
	u.mu.Unlock()
	setUISessionCookie(w, plugin, sid)
	return g, true
}

func (u *pluginUI) validCSRF(r *http.Request, g uiGrant) bool {
	csrf := strings.TrimSpace(r.Header.Get("X-Truss-CSRF"))
	return csrf != "" && g.csrf != "" && subtle.ConstantTimeCompare([]byte(csrf), []byte(g.csrf)) == 1
}

func (u *pluginUI) call(w http.ResponseWriter, r *http.Request, plugin string) {
	g, ok := u.grantFromRequest(w, r, plugin)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "需要 UI 会话"})
		return
	}
	if !sameOriginWrite(r) || !u.validCSRF(r, g) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "UI 调用需要同源 Origin 与 X-Truss-CSRF"})
		return
	}
	var req struct {
		Instance string          `json:"instance"`
		Tool     string          `json:"tool"`
		Input    json.RawMessage `json:"input"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求体不是合法 JSON"})
		return
	}
	if req.Instance == "" || req.Tool == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 instance 或 tool"})
		return
	}
	if !g.tools[req.Tool] {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "该 UI ticket 不允许调用此工具"})
		return
	}
	if len(req.Input) == 0 {
		req.Input = json.RawMessage(`{}`)
	}
	var obj map[string]any
	if json.Unmarshal(req.Input, &obj) != nil || obj == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "input 必须是 JSON 对象"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), uiCallTimeout)
	defer cancel()
	data, err := u.deps.Call(ctx, plugin, req.Instance, req.Tool, req.Input)
	if err != nil {
		var ue *UIError
		if errors.As(err, &ue) {
			if ue.RetryAfter > 0 {
				w.Header().Set("Retry-After", fmt.Sprintf("%d", ue.RetryAfter))
			}
			body := map[string]any{"error": ue.Error(), "status": ue.Code}
			if ue.ApprovalID != "" {
				body["approvalId"] = ue.ApprovalID
			}
			code := ue.Status
			if code == 0 {
				code = http.StatusConflict
			}
			writeJSON(w, code, body)
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			writeJSON(w, http.StatusGatewayTimeout, map[string]any{"error": "UI 调用超时，请稍后重试", "status": "timeout"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "data": data})
}

const uiShellHTML = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Truss UI · {{.Plugin}}</title>
<style nonce="{{.Nonce}}">html,body{margin:0;height:100%;font:14px system-ui}body{display:flex;flex-direction:column;background:#fff}#status{position:fixed;left:50%;top:12px;transform:translateX(-50%);z-index:10;max-width:min(680px,calc(100% - 32px));padding:8px 12px;border-radius:8px;background:#1b1b1b;color:#f99;box-shadow:0 4px 16px rgba(0,0,0,.2);font-size:13px}#status:empty{display:none}#frame{flex:1;width:100%;border:0;background:#fff;display:block}</style>
</head><body><div id="status" role="alert"></div>
<iframe id="frame" sandbox="allow-scripts" referrerpolicy="no-referrer"></iframe>
<script nonce="{{.Nonce}}">(async()=>{
const P={{.PluginJS}},BASE='/ui/'+encodeURIComponent(P)+'/',NONCE={{.NonceJS}};
const statusEl=document.getElementById('status'),frame=document.getElementById('frame');
let csrf='',asset='';
const applySession=(j)=>{csrf=j.csrf||'';asset=j.asset||'';return csrf;};
const fetchSession=async()=>{
 const s=await fetch(BASE+'session');
 if(!s.ok)return null;
 const j=await s.json();
 if(!j||!j.csrf)return null;
 return applySession(j);
};
const fallbackLocalSession=async(ticketError)=>{
 let ok=false;
 try{ ok=!!(await fetchSession()); }catch(e){ ok=false; }
 if(!ok) throw ticketError;
 history.replaceState(null,'',location.pathname);
};
const exchangeTicket=async(ticket)=>{
 const x=await fetch(BASE+'session',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({ticket})});
 if(!x.ok) throw new Error('ticket 无效、已使用或已过期；请重新运行 truss plugin ui '+P);
 const j=await x.json();
 history.replaceState(null,'',location.pathname);
 return applySession(j);
};
window.addEventListener('hashchange',async()=>{
 const next=new URLSearchParams(location.hash.slice(1)).get('ticket'); if(!next)return;
 statusEl.textContent='';
 try{ await exchangeTicket(next); location.reload(); }
 catch(e){
  try{ await fallbackLocalSession(e); location.reload(); }
  catch(e2){ statusEl.textContent=String(e2&&e2.message||e2); }
 }
});
try{
 let hash=new URLSearchParams(location.hash.slice(1)),ticket=hash.get('ticket');
 if(ticket){
  try{ await exchangeTicket(ticket); }
  catch(e){ await fallbackLocalSession(e); }
 }
 if(!csrf && !(await fetchSession())) throw new Error('未登录：请运行 truss plugin ui '+P+'，或从工作台进入');
 const ir=await fetch(BASE+'api/instances'); if(!ir.ok) throw new Error('未登录：请运行 truss plugin ui '+P+'，或从工作台进入');
 const instances=await ir.json();
 frame.addEventListener('load',()=>frame.contentWindow.postMessage({type:'truss.init',nonce:NONCE,plugin:P,instances},'*'));
 frame.src=BASE+(asset?'assets/'+encodeURIComponent(asset)+'/':'assets/')+{{.EntryJS}}+'?nonce='+encodeURIComponent(NONCE);
 window.addEventListener('message',async(ev)=>{
  if(ev.source!==frame.contentWindow||!ev.data||ev.data.nonce!==NONCE)return;
  const m=ev.data,reply={type:'truss.result',nonce:NONCE,id:m.id,ok:false};
  try{
   if(m.type==='truss.call'){
    const r=await fetch(BASE+'api/call',{method:'POST',headers:{'Content-Type':'application/json','X-Truss-CSRF':csrf},body:JSON.stringify({instance:m.instance||'standalone',tool:m.tool,input:m.input??{}})});
    const j=await r.json(); if(!r.ok)throw new Error(j.error||('HTTP '+r.status));
    reply.ok=true;reply.data=j;
   }else if(m.type==='truss.calls'){
    const r=await fetch(BASE+'api/calls?instance='+encodeURIComponent(m.instance||'standalone'),{headers:{'X-Truss-CSRF':csrf}});
    const j=await r.json(); if(!r.ok)throw new Error(j.error||('HTTP '+r.status));
    reply.ok=true;reply.data=j;
   }else return;
  }catch(e){reply.error=String(e&&e.message||e)}
  ev.source.postMessage(reply,'*');
 });
}catch(e){statusEl.textContent=String(e&&e.message||e)}
})();</script></body></html>`

func (u *pluginUI) shell(w http.ResponseWriter, r *http.Request, plugin string) {
	if _, err := u.deps.Info(plugin); err != nil {
		http.NotFound(w, r)
		return
	}
	// Re-read after auth check: AssetEntry is part of Info; loading via shell must never use a stale path.
	// Info is cheap (installed registry lookup).
	info, _ := u.deps.Info(plugin)
	pluginJSON, _ := json.Marshal(plugin)
	entryJSON, _ := json.Marshal(info.AssetEntry)
	nonceJSON, _ := json.Marshal(randomUIKey())
	nonce := randomUIKey()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; style-src 'nonce-"+nonce+"'; connect-src 'self'; frame-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	// This is one fixed page, not a template language: keep HTML escaping for
	// plugin/nonce text and raw JSON literals for the JS bridge. Avoiding
	// html/template drops a large text/template+crypto dependency subtree from
	// the single-exe binary while preserving the same document.
	page := strings.NewReplacer(
		"{{.Plugin}}", html.EscapeString(plugin),
		"{{.Nonce}}", html.EscapeString(nonce),
		"{{.PluginJS}}", string(pluginJSON),
		"{{.EntryJS}}", string(entryJSON),
		"{{.NonceJS}}", string(nonceJSON),
	).Replace(uiShellHTML)
	_, _ = io.WriteString(w, page)
}

var errNoUI = errors.New("插件没有声明 Web UI")

func UIInfoError(name string) error { return fmt.Errorf("%s: %w", name, errNoUI) }
