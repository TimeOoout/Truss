// 本文件（workbench.go）：0099 工作台的一次性 ticket、持久化 HttpOnly 会话、CSRF 与只读快照入口。
//
// truss: v2.7.11-alpha

package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed workbench_assets/*
var workbenchAssets embed.FS

type WorkbenchDeps struct {
	DataDir  string
	Snapshot func() (any, error)
	// Logs 是可选的工作台专用日志源（快照与 SSE 每次取 200 条）。
	// 为 nil 时回退到全局日志源 deps.logs，保持旧行为；/v1/logs 始终走 deps.logs。
	Logs           func(int) []LogEntry
	BuiltinBundles []string
	BuiltinZip     func(id string) ([]byte, error)
	HooksGet       func(projectID string) (any, error)
	HooksSave      func(scope, projectID string, prompts map[string]string) (any, error)
	HooksReset     func(scope, projectID string) (any, error)
}

func WithWorkbench(deps WorkbenchDeps) Option {
	return func(d *routerDeps) { d.workbench = &deps }
}

type wbSession struct {
	idHash      string
	csrf        string
	createdAt   time.Time
	lastSeen    time.Time
	idleExpires time.Time
	absoluteExp time.Time
	renewedAt   time.Time
}

type wbTicket struct {
	expires time.Time
}

type wbStoreFile struct {
	AdminFingerprint string              `json:"adminFingerprint"`
	Sessions         map[string]wbStored `json:"sessions"`
}

type wbStored struct {
	CSRF        string    `json:"csrf"`
	CreatedAt   time.Time `json:"createdAt"`
	LastSeen    time.Time `json:"lastSeen"`
	IdleExpires time.Time `json:"idleExpiresAt"`
	AbsExpires  time.Time `json:"absoluteExpiresAt"`
}

type workbenchManager struct {
	deps      WorkbenchDeps
	adminFp   string
	mu        sync.Mutex
	tickets   map[string]wbTicket
	sessions  map[string]*wbSession // key = sha256(raw session id)
	sessionFP string
	lastSaved time.Time
	saveCount int
	// afterLookup is a test seam for the narrow lookup→re-lock window (CR-374).
	afterLookup func()
}

const (
	wbTicketTTL = 60 * time.Second
	wbIdleTTL   = 30 * 24 * time.Hour
	wbAbsTTL    = 90 * 24 * time.Hour
	wbSaveEvery = time.Minute
)

type wbCtxKey struct{}

func wbSessionPath(dataDir string) string { return filepath.Join(dataDir, "workbench_sessions.json") }

func newWorkbench(deps WorkbenchDeps, adminToken string) *workbenchManager {
	w := &workbenchManager{deps: deps, adminFp: tokenFingerprint(adminToken), tickets: map[string]wbTicket{}, sessions: map[string]*wbSession{}}
	w.loadLocked()
	return w
}

// attachLogs 给工作台快照补上日志：优先工作台专用日志源（保留非 HTTP 事件），
// 未注入时回退到全局日志源 deps.logs；两者都没有时不写 logs 字段（旧协议）。
func (w *workbenchManager) attachLogs(m map[string]any, fallback func(int) []LogEntry) {
	if w.deps.Logs != nil {
		m["logs"] = w.deps.Logs(200)
		return
	}
	if fallback != nil {
		m["logs"] = fallback(200)
	}
}

func tokenFingerprint(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (w *workbenchManager) loadLocked() {
	raw, err := os.ReadFile(wbSessionPath(w.deps.DataDir))
	if err != nil {
		return
	}
	var f wbStoreFile
	if json.Unmarshal(raw, &f) != nil || f.AdminFingerprint != w.adminFp {
		return
	}
	now := time.Now()
	for hash, s := range f.Sessions {
		if now.Before(s.IdleExpires) && now.Before(s.AbsExpires) {
			w.sessions[hash] = &wbSession{idHash: hash, csrf: s.CSRF, createdAt: s.CreatedAt, lastSeen: s.LastSeen, idleExpires: s.IdleExpires, absoluteExp: s.AbsExpires, renewedAt: s.LastSeen}
		}
	}
}

func (w *workbenchManager) saveLocked() {
	if w.deps.DataDir == "" {
		return
	}
	w.lastSaved = time.Now()
	w.saveCount++
	f := wbStoreFile{AdminFingerprint: w.adminFp, Sessions: map[string]wbStored{}}
	now := time.Now()
	for hash, s := range w.sessions {
		if now.Before(s.idleExpires) && now.Before(s.absoluteExp) {
			f.Sessions[hash] = wbStored{CSRF: s.csrf, CreatedAt: s.createdAt, LastSeen: s.lastSeen, IdleExpires: s.idleExpires, AbsExpires: s.absoluteExp}
		}
	}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(w.deps.DataDir, 0o700)
	tmp, err := os.CreateTemp(w.deps.DataDir, "workbench-sessions-*.tmp")
	if err != nil {
		return
	}
	name := tmp.Name()
	if _, err := tmp.Write(append(raw, '\n')); err == nil {
		_ = tmp.Close()
		_ = os.Rename(name, wbSessionPath(w.deps.DataDir))
	} else {
		_ = tmp.Close()
	}
	_ = os.Remove(name)
}

// saveThrottledLocked persists routine lastSeen/idle expiry updates at most once
// per wbSaveEvery. Login, logout and explicit expiry cleanup still call saveLocked directly.
func (w *workbenchManager) saveThrottledLocked(now time.Time) {
	if w.deps.DataDir == "" || (!w.lastSaved.IsZero() && now.Sub(w.lastSaved) < wbSaveEvery) {
		return
	}
	w.saveLocked()
}

func randomWBValue() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func hashWBValue(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

func (w *workbenchManager) issueSessionLocked(now time.Time) (raw string, csrf string) {
	raw = randomWBValue()
	csrf = randomWBValue()
	h := hashWBValue(raw)
	s := &wbSession{idHash: h, csrf: csrf, createdAt: now, lastSeen: now, idleExpires: now.Add(wbIdleTTL), absoluteExp: now.Add(wbAbsTTL), renewedAt: now}
	w.sessions[h] = s
	return raw, csrf
}

func (w *workbenchManager) lookupSession(raw string) *wbSession {
	if raw == "" {
		return nil
	}
	h := hashWBValue(raw)
	now := time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	s := w.sessions[h]
	if s == nil || !now.Before(s.idleExpires) || !now.Before(s.absoluteExp) {
		if s != nil {
			delete(w.sessions, h)
			w.saveLocked()
		}
		return nil
	}
	cp := *s
	return &cp
}

// streamSessionValid 供长连接 SSE 在每次推送前复查 cookie 会话仍存在且未过期。
// 可达入口：SSE 建立后用户 logout 或其他请求使 idle/absolute 到期（客户端仍保持连接）。
// 只做只读校验，不在每次 tick 滑动 idle 续期，避免遗弃标签页靠 SSE 永不过期；
// 无 cookie（纯 admin token 直连）的流不受工作台 logout/过期影响。
func (w *workbenchManager) streamSessionValid(raw string) bool {
	if raw == "" {
		return true
	}
	h := hashWBValue(raw)
	now := time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	s := w.sessions[h]
	if s == nil || !now.Before(s.idleExpires) || !now.Before(s.absoluteExp) {
		if s != nil {
			delete(w.sessions, h)
			w.saveLocked()
		}
		return false
	}
	return true
}

func wbCookie(r *http.Request) string {
	c, err := r.Cookie("truss_workbench")
	if err != nil {
		return ""
	}
	return c.Value
}

func sameOriginWrite(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" || origin == "null" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.User != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	// Host 名大小写不敏感（如 Host: LOCALHOST:7788 与 Origin: http://localhost:7788 同源），
	// 端口仍按原字符串精确比较。
	return strings.EqualFold(u.Host, strings.TrimSpace(r.Host))
}

func (w *workbenchManager) withAuth(next http.Handler, caps CapabilityDeps) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v1/") || r.URL.Path == "/v1/workbench/session" || r.URL.Path == "/v1/workbench/session/token" {
			next.ServeHTTP(rw, r)
			return
		}
		raw := wbCookie(r)
		if raw == "" {
			next.ServeHTTP(rw, r)
			return
		}
		s := w.lookupSession(raw)
		if s == nil {
			next.ServeHTTP(rw, r)
			return
		}
		if w.afterLookup != nil {
			w.afterLookup()
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			csrf := strings.TrimSpace(r.Header.Get("X-Truss-CSRF"))
			if !sameOriginWrite(r) || csrf == "" || subtle.ConstantTimeCompare([]byte(csrf), []byte(s.csrf)) != 1 {
				writeJSON(rw, http.StatusForbidden, map[string]any{"error": "工作台写请求需要同源 Origin 与 X-Truss-CSRF"})
				return
			}
		}
		now := time.Now()
		w.mu.Lock()
		cur := w.sessions[s.idHash]
		if cur == nil || !now.Before(cur.idleExpires) || !now.Before(cur.absoluteExp) {
			if cur != nil {
				delete(w.sessions, s.idHash)
				w.saveLocked()
			}
			w.mu.Unlock()
			// CR-374: concurrent logout/expiry between lookup and this re-lock must
			// revoke authentication; do NOT inject the admin token below.
			next.ServeHTTP(rw, r)
			return
		}
		cur.lastSeen = now
		cur.idleExpires = now.Add(wbIdleTTL)
		if now.Sub(cur.renewedAt) > time.Hour {
			cur.renewedAt = now
			http.SetCookie(rw, &http.Cookie{Name: "truss_workbench", Value: raw, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(wbIdleTTL.Seconds())})
		}
		w.saveThrottledLocked(now)
		w.mu.Unlock()
		// Reuse the existing admin checks without ever exposing the token to page JS.
		rr := r.Clone(context.WithValue(r.Context(), wbCtxKey{}, true))
		rr.Header = r.Header.Clone()
		rr.Header.Set("X-Truss-Token", caps.Token)
		next.ServeHTTP(rw, rr)
	})
}

func wbIsAuth(r *http.Request) bool {
	v, _ := r.Context().Value(wbCtxKey{}).(bool)
	return v
}

func (w *workbenchManager) register(mux *http.ServeMux, deps routerDeps, caps CapabilityDeps) {
	mux.HandleFunc("GET /workbench", func(rw http.ResponseWriter, r *http.Request) { http.Redirect(rw, r, "/workbench/", http.StatusFound) })
	mux.HandleFunc("GET /workbench/{$}", w.servePage)
	mux.HandleFunc("GET /workbench/workbench.css", func(rw http.ResponseWriter, r *http.Request) { w.serveAsset(rw, "workbench_assets/workbench.css") })
	mux.HandleFunc("GET /workbench/workbench.js", func(rw http.ResponseWriter, r *http.Request) { w.serveAsset(rw, "workbench_assets/workbench.js") })
	mux.HandleFunc("GET /v1/workbench/me", func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Cache-Control", "no-store")
		rw.Header().Set("Referrer-Policy", "no-referrer")
		rw.Header().Set("X-Content-Type-Options", "nosniff")
		raw := wbCookie(r)
		s := w.lookupSession(raw)
		localNoAuth := localNoAuthAllowed(r, deps.requireLocalAuth)
		if s == nil && localNoAuth {
			// 0117：本机免登录只复用原有会话签发逻辑自动建立受保护会话；
			// 写请求的 Origin + X-Truss-CSRF 保护与 cookie 属性保持不变。
			now := time.Now()
			w.mu.Lock()
			raw, _ = w.issueSessionLocked(now)
			w.saveLocked()
			w.mu.Unlock()
			http.SetCookie(rw, &http.Cookie{Name: "truss_workbench", Value: raw, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(wbIdleTTL.Seconds())})
			s = w.lookupSession(raw)
		}
		if s == nil {
			writeJSON(rw, http.StatusUnauthorized, map[string]any{"error": "需要工作台会话"})
			return
		}
		writeJSON(rw, http.StatusOK, map[string]any{"ok": true, "csrf": s.csrf, "idleExpiresAt": s.idleExpires, "absoluteExpiresAt": s.absoluteExp, "localNoAuth": localNoAuth})
	})
	mux.HandleFunc("POST /v1/workbench/tickets", func(rw http.ResponseWriter, r *http.Request) {
		if !authorized(r, caps.Token, caps.Insecure) {
			writeJSON(rw, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		t := randomWBValue()
		exp := time.Now().Add(wbTicketTTL)
		w.mu.Lock()
		for k, v := range w.tickets {
			if time.Now().After(v.expires) {
				delete(w.tickets, k)
			}
		}
		w.tickets[t] = wbTicket{expires: exp}
		w.mu.Unlock()
		u := "http://" + r.Host + "/workbench/#ticket=" + t
		writeJSON(rw, http.StatusOK, map[string]any{"ticket": t, "expiresAt": exp.UTC().Format(time.RFC3339), "url": u})
	})
	mux.HandleFunc("POST /v1/workbench/session", func(rw http.ResponseWriter, r *http.Request) {
		if !sameOriginWrite(r) && r.Header.Get("Origin") != "" {
			writeJSON(rw, http.StatusForbidden, map[string]any{"error": "拒绝跨源/Origin:null"})
			return
		}
		body, _ := io.ReadAll(http.MaxBytesReader(rw, r.Body, 32<<10))
		var req struct {
			Ticket string `json:"ticket"`
		}
		if json.Unmarshal(body, &req) != nil || req.Ticket == "" {
			writeJSON(rw, http.StatusBadRequest, map[string]any{"error": "缺少 ticket"})
			return
		}
		now := time.Now()
		w.mu.Lock()
		t, ok := w.tickets[req.Ticket]
		if ok {
			delete(w.tickets, req.Ticket)
		}
		var raw, csrf string
		if ok && now.Before(t.expires) {
			raw, csrf = w.issueSessionLocked(now)
			w.saveLocked()
		}
		w.mu.Unlock()
		if raw == "" {
			writeJSON(rw, http.StatusUnauthorized, map[string]any{"error": "ticket 无效、已使用或已过期"})
			return
		}
		http.SetCookie(rw, &http.Cookie{Name: "truss_workbench", Value: raw, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(wbIdleTTL.Seconds())})
		writeJSON(rw, http.StatusOK, map[string]any{"ok": true, "csrf": csrf, "localNoAuth": localNoAuthAllowed(r, deps.requireLocalAuth)})
	})
	mux.HandleFunc("POST /v1/workbench/session/token", func(rw http.ResponseWriter, r *http.Request) {
		if !sameOriginWrite(r) && r.Header.Get("Origin") != "" {
			writeJSON(rw, http.StatusForbidden, map[string]any{"error": "拒绝跨源/Origin:null"})
			return
		}
		body, _ := io.ReadAll(http.MaxBytesReader(rw, r.Body, 32<<10))
		var req struct {
			Token string `json:"token"`
		}
		if json.Unmarshal(body, &req) != nil {
			writeJSON(rw, http.StatusBadRequest, map[string]any{"error": "请求体不合法"})
			return
		}
		if caps.Token == "" || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.Token)), []byte(caps.Token)) != 1 {
			time.Sleep(150 * time.Millisecond)
			writeJSON(rw, http.StatusUnauthorized, map[string]any{"error": "admin token 不正确"})
			return
		}
		now := time.Now()
		w.mu.Lock()
		raw, csrf := w.issueSessionLocked(now)
		w.saveLocked()
		w.mu.Unlock()
		http.SetCookie(rw, &http.Cookie{Name: "truss_workbench", Value: raw, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(wbIdleTTL.Seconds())})
		writeJSON(rw, http.StatusOK, map[string]any{"ok": true, "csrf": csrf, "localNoAuth": localNoAuthAllowed(r, deps.requireLocalAuth)})
	})
	mux.HandleFunc("POST /v1/workbench/logout", func(rw http.ResponseWriter, r *http.Request) {
		raw := wbCookie(r)
		if raw != "" {
			w.mu.Lock()
			delete(w.sessions, hashWBValue(raw))
			w.saveLocked()
			w.mu.Unlock()
		}
		http.SetCookie(rw, &http.Cookie{Name: "truss_workbench", Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		writeJSON(rw, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /v1/workbench/snapshot", func(rw http.ResponseWriter, r *http.Request) {
		if !wbIsAuth(r) && !authorized(r, caps.Token, caps.Insecure) {
			writeJSON(rw, http.StatusUnauthorized, map[string]any{"error": "需要工作台会话"})
			return
		}
		if deps.workbench == nil || deps.workbench.Snapshot == nil {
			writeJSON(rw, http.StatusServiceUnavailable, map[string]any{"error": "工作台数据未接入"})
			return
		}
		v, err := deps.workbench.Snapshot()
		if err != nil {
			writeJSON(rw, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		m, ok := v.(map[string]any)
		if !ok {
			m = map[string]any{"data": v}
		}
		m["version"] = deps.version
		m["dataDir"] = deps.dataDir
		w.attachLogs(m, deps.logs)
		bundles := w.deps.BuiltinBundles
		if bundles == nil {
			bundles = []string{}
		}
		m["builtinBundles"] = bundles
		writeJSON(rw, http.StatusOK, m)
	})
	mux.HandleFunc("GET /v1/workbench/events", func(rw http.ResponseWriter, r *http.Request) {
		if !wbIsAuth(r) && !authorized(r, caps.Token, caps.Insecure) {
			writeJSON(rw, http.StatusUnauthorized, map[string]any{"error": "需要工作台会话"})
			return
		}
		if deps.workbench == nil || deps.workbench.Snapshot == nil {
			writeJSON(rw, http.StatusServiceUnavailable, map[string]any{"error": "工作台数据未接入"})
			return
		}
		flusher, ok := rw.(http.Flusher)
		if !ok {
			writeJSON(rw, http.StatusInternalServerError, map[string]any{"error": "当前响应不支持事件流"})
			return
		}
		_ = http.NewResponseController(rw).SetWriteDeadline(time.Time{})
		rw.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		rw.Header().Set("Cache-Control", "no-store")
		rw.Header().Set("Connection", "keep-alive")
		rw.Header().Set("X-Accel-Buffering", "no")
		cookieRaw := wbCookie(r)
		send := func() bool {
			// CR-375：withAuth 只在握手时校验一次；每次推送前复查 cookie 会话，
			// 已撤销或过期立即结束 SSE 流（返回 false 由 handler 直接 return 关闭流）。
			if cookieRaw != "" && !w.streamSessionValid(cookieRaw) {
				return false
			}
			v, err := deps.workbench.Snapshot()
			if err != nil {
				return false
			}
			m, ok := v.(map[string]any)
			if !ok {
				m = map[string]any{"data": v}
			}
			m["version"] = deps.version
			m["dataDir"] = deps.dataDir
			w.attachLogs(m, deps.logs)
			bundles := w.deps.BuiltinBundles
			if bundles == nil {
				bundles = []string{}
			}
			m["builtinBundles"] = bundles
			raw, jerr := json.Marshal(m)
			if jerr != nil {
				return false
			}
			if _, werr := fmt.Fprintf(rw, "event: snapshot\ndata: %s\n\n", raw); werr != nil {
				return false
			}
			flusher.Flush()
			return true
		}
		if !send() {
			return
		}
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
				if !send() {
					return
				}
			}
		}
	})
	hooksAllowed := func(r *http.Request) bool {
		return wbIsAuth(r) || authorized(r, caps.Token, caps.Insecure)
	}
	mux.HandleFunc("GET /v1/workbench/hooks", func(rw http.ResponseWriter, r *http.Request) {
		if !hooksAllowed(r) {
			writeJSON(rw, http.StatusUnauthorized, map[string]any{"error": "需要工作台会话"})
			return
		}
		if w.deps.HooksGet == nil {
			writeJSON(rw, http.StatusServiceUnavailable, map[string]any{"error": "hooks 配置未接入"})
			return
		}
		v, err := w.deps.HooksGet(strings.TrimSpace(r.URL.Query().Get("project")))
		if err != nil {
			writeJSON(rw, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(rw, http.StatusOK, map[string]any{"ok": true, "hooks": v})
	})
	saveHooks := func(scope string) http.HandlerFunc {
		return func(rw http.ResponseWriter, r *http.Request) {
			if !hooksAllowed(r) {
				writeJSON(rw, http.StatusUnauthorized, map[string]any{"error": "需要工作台会话"})
				return
			}
			if w.deps.HooksSave == nil {
				writeJSON(rw, http.StatusServiceUnavailable, map[string]any{"error": "hooks 配置未接入"})
				return
			}
			var req struct {
				Prompts map[string]string `json:"prompts"`
			}
			dec := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 64<<10))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&req); err != nil {
				writeJSON(rw, http.StatusBadRequest, map[string]any{"error": "提示词配置请求非法: " + err.Error()})
				return
			}
			v, err := w.deps.HooksSave(scope, strings.TrimSpace(r.URL.Query().Get("project")), req.Prompts)
			if err != nil {
				writeJSON(rw, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			writeJSON(rw, http.StatusOK, map[string]any{"ok": true, "hooks": v})
		}
	}
	mux.HandleFunc("PUT /v1/workbench/hooks/global", saveHooks("global"))
	mux.HandleFunc("PUT /v1/workbench/hooks/project", saveHooks("project"))
	resetHooks := func(scope string) http.HandlerFunc {
		return func(rw http.ResponseWriter, r *http.Request) {
			if !hooksAllowed(r) {
				writeJSON(rw, http.StatusUnauthorized, map[string]any{"error": "需要工作台会话"})
				return
			}
			if w.deps.HooksReset == nil {
				writeJSON(rw, http.StatusServiceUnavailable, map[string]any{"error": "hooks 配置未接入"})
				return
			}
			v, err := w.deps.HooksReset(scope, strings.TrimSpace(r.URL.Query().Get("project")))
			if err != nil {
				writeJSON(rw, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			writeJSON(rw, http.StatusOK, map[string]any{"ok": true, "hooks": v})
		}
	}
	mux.HandleFunc("DELETE /v1/workbench/hooks/global", resetHooks("global"))
	mux.HandleFunc("DELETE /v1/workbench/hooks/project", resetHooks("project"))
	mux.HandleFunc("POST /v1/workbench/plugins/install-builtin", func(rw http.ResponseWriter, r *http.Request) {
		if !wbIsAuth(r) && !authorized(r, caps.Token, caps.Insecure) {
			writeJSON(rw, http.StatusUnauthorized, map[string]any{"error": "需要工作台会话"})
			return
		}
		if w.deps.BuiltinZip == nil {
			writeJSON(rw, http.StatusServiceUnavailable, map[string]any{"error": "未接入内嵌插件包"})
			return
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 16<<10)).Decode(&req); err != nil || strings.TrimSpace(req.ID) == "" {
			writeJSON(rw, http.StatusBadRequest, map[string]any{"error": "需要 builtin id"})
			return
		}
		raw, err := w.deps.BuiltinZip(strings.TrimSpace(req.ID))
		if err != nil {
			writeJSON(rw, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeInstallZipResponse(rw, deps.store, raw)
	})
}

func (w *workbenchManager) servePage(rw http.ResponseWriter, _ *http.Request) {
	w.serveAsset(rw, "workbench_assets/workbench.html")
}

func (w *workbenchManager) serveAsset(rw http.ResponseWriter, name string) {
	data, err := workbenchAssets.ReadFile(name)
	if err != nil {
		http.NotFound(rw, nil)
		return
	}
	ct := mime.TypeByExtension(filepath.Ext(name))
	if ct == "" {
		ct = "application/octet-stream"
	}
	rw.Header().Set("Content-Type", ct)
	rw.Header().Set("Cache-Control", "no-store")
	rw.Header().Set("Referrer-Policy", "no-referrer")
	rw.Header().Set("X-Content-Type-Options", "nosniff")
	rw.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
	_, _ = rw.Write(data)
}
