// 本文件（workbench_test.go）：0099 工作台 ticket/session cookie/CSRF 与只读快照入口回归。
//
// truss: v2.7.11-alpha

package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/platform/capability"
)

func TestWorkbenchTicketCookieCSRFAndSnapshot(t *testing.T) {
	dir := t.TempDir()
	canceledRun := ""
	// 本测试验证 ticket/cookie/CSRF 与 logout 后的 401 语义，因此显式进入严格模式；
	// 本机免登录的自动会话另有专门回归（local_auth_test.go）。
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithRequireLocalAuth(true), WithRunCanceller(func(id string) error {
		canceledRun = id
		return nil
	}), WithWorkbench(WorkbenchDeps{
		DataDir: dir,
		Snapshot: func() (any, error) {
			return map[string]any{"projects": []any{}, "runs": []any{}, "plugins": []any{}}, nil
		},
	}))
	srv := httptest.NewServer(h)
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	do := func(method, path, body string, headers map[string]string) *http.Response {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	if r := do("GET", "/workbench/", "", nil); r.StatusCode != 200 {
		t.Fatalf("page: %d", r.StatusCode)
	}
	if r := do("GET", "/v1/workbench/snapshot", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("snapshot without auth: %d", r.StatusCode)
	}
	r := do("POST", "/v1/workbench/tickets", "", map[string]string{"X-Truss-Token": "admin"})
	if r.StatusCode != 200 {
		b, _ := io.ReadAll(r.Body)
		t.Fatalf("ticket: %d %s", r.StatusCode, b)
	}
	var tk struct {
		Ticket string `json:"ticket"`
		URL    string `json:"url"`
	}
	_ = json.NewDecoder(r.Body).Decode(&tk)
	r.Body.Close()
	if tk.Ticket == "" || !strings.Contains(tk.URL, "/workbench/#ticket=") {
		t.Fatalf("ticket response: %+v", tk)
	}
	r = do("POST", "/v1/workbench/session", `{"ticket":"`+tk.Ticket+`"}`, map[string]string{"Content-Type": "application/json"})
	if r.StatusCode != 200 {
		t.Fatalf("exchange: %d", r.StatusCode)
	}
	var wb *http.Cookie
	for _, c := range r.Cookies() {
		if c.Name == "truss_workbench" {
			wb = c
		}
	}
	r.Body.Close()
	if wb == nil || !wb.HttpOnly || wb.Path != "/" || wb.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie: %+v", wb)
	}
	if r := do("POST", "/v1/workbench/session", `{"ticket":"`+tk.Ticket+`"}`, nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("ticket replay: %d", r.StatusCode)
	}
	r = do("GET", "/v1/workbench/me", "", nil)
	var me struct {
		CSRF        string `json:"csrf"`
		LocalNoAuth bool   `json:"localNoAuth"`
	}
	_ = json.NewDecoder(r.Body).Decode(&me)
	r.Body.Close()
	if r.StatusCode != 200 || me.CSRF == "" || me.LocalNoAuth {
		t.Fatalf("me: %d %+v", r.StatusCode, me)
	}
	if r := do("GET", "/v1/workbench/snapshot", "", nil); r.StatusCode != 200 {
		t.Fatalf("snapshot with cookie: %d", r.StatusCode)
	}
	if r := do("POST", "/v1/runs/run-wb-cancel/cancel", "{}", map[string]string{"Origin": srv.URL, "X-Truss-CSRF": me.CSRF, "Content-Type": "application/json"}); r.StatusCode != 200 || canceledRun != "run-wb-cancel" {
		t.Fatalf("workbench-authenticated run cancel: %d canceled=%q", r.StatusCode, canceledRun)
	}
	if r := do("POST", "/v1/workbench/logout", "", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("logout without csrf: %d", r.StatusCode)
	}
	if r := do("POST", "/v1/workbench/logout", "", map[string]string{"Origin": "null", "X-Truss-CSRF": me.CSRF}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("null origin: %d", r.StatusCode)
	}
	if r := do("POST", "/v1/workbench/logout", "", map[string]string{"Origin": srv.URL, "X-Truss-CSRF": me.CSRF}); r.StatusCode != 200 {
		t.Fatalf("logout: %d", r.StatusCode)
	}
	if r := do("GET", "/v1/workbench/me", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("after logout: %d", r.StatusCode)
	}
	if r := do("POST", "/v1/workbench/session/token", `{"token":"wrong"}`, nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad manual token: %d", r.StatusCode)
	}
	r = do("POST", "/v1/workbench/session/token", `{"token":"admin"}`, nil)
	if r.StatusCode != 200 {
		b, _ := io.ReadAll(r.Body)
		t.Fatalf("manual token login: %d %s", r.StatusCode, b)
	}
	r.Body.Close()
	if r := do("GET", "/v1/workbench/me", "", nil); r.StatusCode != 200 {
		t.Fatalf("manual token login did not establish session: %d", r.StatusCode)
	}
}

func TestWorkbenchApprovalDecisionThroughWorkbenchAuth(t *testing.T) {
	dir := t.TempDir()
	projectRoot := "/project-root"
	m := capability.NewApprovalManager(true, "human", time.Minute)
	ap, err := m.Request("p", "fs.read", "why", "run-wb")
	if err != nil {
		t.Fatal(err)
	}
	h := NewRouter("test", WithCapability(CapabilityDeps{
		Token: "admin",
		EnsureProjectApprovals: func(got string) (*capability.ApprovalManager, error) {
			if got != projectRoot {
				t.Fatalf("approval routed to %q, want %q", got, projectRoot)
			}
			return m, nil
		},
	}), WithWorkbench(WorkbenchDeps{DataDir: dir}))
	srv := httptest.NewServer(h)
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	do := func(method, path, body string, headers map[string]string) *http.Response {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	r := do("POST", "/v1/workbench/tickets", "", map[string]string{"X-Truss-Token": "admin"})
	var tk struct {
		Ticket string `json:"ticket"`
	}
	_ = json.NewDecoder(r.Body).Decode(&tk)
	r.Body.Close()
	if r.StatusCode != 200 || tk.Ticket == "" {
		t.Fatalf("ticket for approval workflow: %d %+v", r.StatusCode, tk)
	}
	r = do("POST", "/v1/workbench/session", `{"ticket":"`+tk.Ticket+`"}`, map[string]string{"Content-Type": "application/json"})
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("session for approval workflow: %d", r.StatusCode)
	}
	r = do("GET", "/v1/workbench/me", "", nil)
	var me struct {
		CSRF string `json:"csrf"`
	}
	_ = json.NewDecoder(r.Body).Decode(&me)
	r.Body.Close()
	decision := `{"decision":"approve","scope":"run"}`
	if r := do("POST", "/v1/approvals/"+ap.ID+"/decision", decision, map[string]string{"X-Truss-Project": projectRoot, "Origin": srv.URL, "Content-Type": "application/json"}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("workbench approval without CSRF must be 403: %d", r.StatusCode)
	}
	if got, _ := m.Get(ap.ID); got.Status != "pending" {
		t.Fatalf("CSRF rejection must not decide approval: %+v", got)
	}
	r = do("POST", "/v1/approvals/"+ap.ID+"/decision", decision, map[string]string{"X-Truss-Project": projectRoot, "Origin": srv.URL, "X-Truss-CSRF": me.CSRF, "Content-Type": "application/json"})
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("workbench approval action: %d", r.StatusCode)
	}
	if got, _ := m.Get(ap.ID); got.Status != "approved" || got.Scope != "run" || got.DecidedBy != "human" {
		t.Fatalf("workbench approval result wrong: %+v", got)
	}
}

func TestWorkbenchApprovalDecisionRoutesByProjectAndUsesHumanActor(t *testing.T) {
	m := capability.NewApprovalManager(true, "human", time.Minute)
	ap, err := m.Request("p", "fs.read", "why", "run-1")
	if err != nil {
		t.Fatal(err)
	}
	var routed string
	deps := CapabilityDeps{
		Token: "admin",
		EnsureProjectApprovals: func(dir string) (*capability.ApprovalManager, error) {
			routed = dir
			return m, nil
		},
	}
	h := handleApprovalDecision(deps)
	req := httptest.NewRequest(http.MethodPost, "/v1/approvals/"+ap.ID+"/decision", strings.NewReader(`{"decision":"approve","scope":"run","by":"agent"}`))
	req.SetPathValue("id", ap.ID)
	req.Header.Set("X-Truss-Token", "admin") // what workbench withAuth injects
	req.Header.Set("X-Truss-Project", "/proj")
	req = req.WithContext(context.WithValue(req.Context(), wbCtxKey{}, true))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || routed != "/proj" {
		t.Fatalf("workbench approval decision should route to project and pass: %d %s route=%q", rr.Code, rr.Body.String(), routed)
	}
	got, err := m.Get(ap.ID)
	if err != nil || got.Status != "approved" || got.Scope != "run" || got.DecidedBy != "human" {
		t.Fatalf("workbench approval must be decided by human with requested scope: %+v err=%v", got, err)
	}
}

func TestWorkbenchSessionsReloadOnlyWithSameAdminToken(t *testing.T) {
	dir := t.TempDir()
	first := newWorkbench(WorkbenchDeps{DataDir: dir}, "admin")
	now := time.Now()
	first.mu.Lock()
	raw, csrf := first.issueSessionLocked(now)
	first.saveLocked()
	first.mu.Unlock()

	same := newWorkbench(WorkbenchDeps{DataDir: dir}, "admin")
	reloaded := same.lookupSession(raw)
	if reloaded == nil || reloaded.csrf != csrf {
		t.Fatalf("workbench session must reload with the same admin token across restart: %+v", reloaded)
	}
	rotated := newWorkbench(WorkbenchDeps{DataDir: dir}, "new-admin-token")
	if rotated.lookupSession(raw) != nil {
		t.Fatal("different admin token must reject persisted sessions")
	}
}

func TestWorkbenchWithAuthThrottlesSessionPersistence(t *testing.T) {
	dir := t.TempDir()
	w := newWorkbench(WorkbenchDeps{DataDir: dir}, "admin")
	w.mu.Lock()
	raw, _ := w.issueSessionLocked(time.Now())
	w.saveLocked()
	base := w.saveCount
	w.mu.Unlock()
	next := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { rw.WriteHeader(http.StatusOK) })
	h := w.withAuth(next, CapabilityDeps{Token: "admin"})
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/v1/workbench/snapshot", nil)
		req.AddCookie(&http.Cookie{Name: "truss_workbench", Value: raw})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("authenticated request %d: %d", i, rec.Code)
		}
	}
	if w.saveCount != base {
		t.Fatalf("routine requests inside the save window must not rewrite session storage: saves=%d base=%d", w.saveCount, base)
	}
	w.mu.Lock()
	w.lastSaved = time.Now().Add(-wbSaveEvery - time.Second)
	w.mu.Unlock()
	req := httptest.NewRequest(http.MethodGet, "/v1/workbench/snapshot", nil)
	req.AddCookie(&http.Cookie{Name: "truss_workbench", Value: raw})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || w.saveCount != base+1 {
		t.Fatalf("a request after the throttle window must persist once: code=%d saves=%d base=%d", rec.Code, w.saveCount, base)
	}
}

func TestWorkbenchSessionDeletedAfterLookupLosesAdminIdentity(t *testing.T) {
	dir := t.TempDir()
	w := newWorkbench(WorkbenchDeps{DataDir: dir}, "admin")
	w.mu.Lock()
	raw, _ := w.issueSessionLocked(time.Now())
	w.saveLocked()
	w.mu.Unlock()
	w.afterLookup = func() {
		w.mu.Lock()
		delete(w.sessions, hashWBValue(raw))
		w.saveLocked()
		w.mu.Unlock()
	}
	var gotToken string
	next := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Truss-Token")
		if gotToken == "" {
			rw.WriteHeader(http.StatusUnauthorized)
			return
		}
		rw.WriteHeader(http.StatusOK)
	})
	h := w.withAuth(next, CapabilityDeps{Token: "admin"})
	req := httptest.NewRequest(http.MethodGet, "/v1/workbench/snapshot", nil)
	req.AddCookie(&http.Cookie{Name: "truss_workbench", Value: raw})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if gotToken != "" || rec.Code != http.StatusUnauthorized {
		t.Fatalf("session revoked in the lookup→relock window must not get admin identity: code=%d token=%q", rec.Code, gotToken)
	}
}

func TestWorkbenchAssetsExposeControlPlaneActions(t *testing.T) {
	js, err := workbenchAssets.ReadFile("workbench_assets/workbench.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-action="approval"`, `data-action="cancel-run"`, `data-action="round-finish"`, `data-action="goal-check"`, `data-action="install-builtin"`, "pollRefresh", "autoRefresh", "EventSource", "X-Truss-Project", "hook-save", "log-level", "succeeded_with_skips"} {
		if !strings.Contains(string(js), want) {
			t.Fatalf("workbench.js missing control-plane marker %q", want)
		}
	}
	html, err := workbenchAssets.ReadFile("workbench_assets/workbench.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`id="auto-toggle"`, `id="toast"`} {
		if !strings.Contains(string(html), want) {
			t.Fatalf("workbench.html missing control-plane control %q", want)
		}
	}
}

func TestWorkbenchProjectActionUsesHeaderDir(t *testing.T) {
	gotAction, gotPayload := "", map[string]any{}
	h := handleProjectRound(func(_ context.Context, action string, payload map[string]any) (any, error) {
		gotAction, gotPayload = action, payload
		return map[string]any{"ok": true}, nil
	}, CapabilityDeps{Token: "admin"})
	req := httptest.NewRequest(http.MethodPost, "/v1/project/round/finish", strings.NewReader(`{"dir":"/wrong","round":"r1","fencing":7}`))
	req.SetPathValue("action", "finish")
	req.Header.Set("X-Truss-Project", "/project-root")
	req = req.WithContext(context.WithValue(req.Context(), wbCtxKey{}, true))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || gotAction != "finish" || gotPayload["dir"] != "/project-root" {
		t.Fatalf("workbench round action should route by X-Truss-Project: %d action=%q payload=%+v", rr.Code, gotAction, gotPayload)
	}
}

func TestWorkbenchHooksRoutesUseSessionCSRFAndCallbacks(t *testing.T) {
	savedScope, savedProject := "", ""
	saved := map[string]string{}
	resetScope, resetProject := "", ""
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(WorkbenchDeps{
		DataDir:  t.TempDir(),
		HooksGet: func(pid string) (any, error) { return map[string]any{"projectId": pid}, nil },
		HooksSave: func(scope, pid string, prompts map[string]string) (any, error) {
			savedScope, savedProject, saved = scope, pid, prompts
			return map[string]any{"projectId": pid}, nil
		},
		HooksReset: func(scope, pid string) (any, error) {
			resetScope, resetProject = scope, pid
			return map[string]any{"projectId": pid}, nil
		},
	}))
	srv := httptest.NewServer(h)
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	do := func(method, path, body string, headers map[string]string) *http.Response {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	r := do("POST", "/v1/workbench/session/token", `{"token":"admin"}`, map[string]string{"Content-Type": "application/json"})
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("manual workbench login: %d", r.StatusCode)
	}
	r = do("GET", "/v1/workbench/me", "", nil)
	var me struct {
		CSRF string `json:"csrf"`
	}
	_ = json.NewDecoder(r.Body).Decode(&me)
	r.Body.Close()
	r = do("GET", "/v1/workbench/hooks?project=p1", "", nil)
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("hooks get through workbench cookie: %d", r.StatusCode)
	}
	body := `{"prompts":{"sessionStartIntro":"hi {{workflow_ids}}"}}`
	r = do("PUT", "/v1/workbench/hooks/project?project=p1", body, map[string]string{"Content-Type": "application/json"})
	r.Body.Close()
	if r.StatusCode != http.StatusForbidden {
		t.Fatalf("hooks save without CSRF must be 403: %d", r.StatusCode)
	}
	headers := map[string]string{"Content-Type": "application/json", "Origin": srv.URL, "X-Truss-CSRF": me.CSRF}
	r = do("PUT", "/v1/workbench/hooks/project?project=p1", body, headers)
	r.Body.Close()
	if r.StatusCode != 200 || savedScope != "project" || savedProject != "p1" || saved["sessionStartIntro"] != "hi {{workflow_ids}}" {
		t.Fatalf("hooks save callback wrong: %d scope=%q project=%q saved=%v", r.StatusCode, savedScope, savedProject, saved)
	}
	r = do("PUT", "/v1/workbench/hooks/global?project=p1", `{"prompts":{"sessionStartIntro":""}}`, headers)
	r.Body.Close()
	if r.StatusCode != 200 || savedScope != "global" || savedProject != "p1" || saved["sessionStartIntro"] != "" {
		t.Fatalf("global hooks save must return the selected project view: %d scope=%q project=%q saved=%v", r.StatusCode, savedScope, savedProject, saved)
	}
	r = do("DELETE", "/v1/workbench/hooks/project?project=p1", "", map[string]string{"Origin": srv.URL, "X-Truss-CSRF": me.CSRF})
	r.Body.Close()
	if r.StatusCode != 200 || resetScope != "project" || resetProject != "p1" {
		t.Fatalf("hooks reset callback wrong: %d scope=%q project=%q", r.StatusCode, resetScope, resetProject)
	}
	r = do("DELETE", "/v1/workbench/hooks/global?project=p1", "", map[string]string{"Origin": srv.URL, "X-Truss-CSRF": me.CSRF})
	r.Body.Close()
	if r.StatusCode != 200 || resetScope != "global" || resetProject != "p1" {
		t.Fatalf("global hooks reset must return the selected project view: %d scope=%q project=%q", r.StatusCode, resetScope, resetProject)
	}
}

func TestWorkbenchEventsStreamsSnapshot(t *testing.T) {
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(WorkbenchDeps{
		DataDir: t.TempDir(), Snapshot: func() (any, error) { return map[string]any{"marker": "sse-ok"}, nil },
	}))
	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/v1/workbench/events", nil)
	req.Header.Set("X-Truss-Token", "admin")
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("event stream content type: %q", resp.Header.Get("Content-Type"))
	}
	br := bufio.NewReader(resp.Body)
	data := ""
	for i := 0; i < 8; i++ {
		line, rerr := br.ReadString('\n')
		if rerr != nil {
			t.Fatalf("read event: %v", rerr)
		}
		if strings.HasPrefix(line, "data: ") {
			data = strings.TrimSpace(strings.TrimPrefix(line, "data: "))
			break
		}
	}
	if !strings.Contains(data, "sse-ok") {
		t.Fatalf("snapshot event missing marker: %q", data)
	}
	cancel()
}

// cr375TestRouter 复用与 NewRouter 相同的工作台路由与 withAuth 接线，并返回内部 manager 以便测试过期。
func cr375TestRouter(t *testing.T, snapFn func() (any, error)) (*workbenchManager, *httptest.Server) {
	t.Helper()
	wbDeps := WorkbenchDeps{DataDir: t.TempDir(), Snapshot: snapFn}
	caps := CapabilityDeps{Token: "admin"}
	wb := newWorkbench(wbDeps, caps.Token)
	// 这些回归关注 logout / 过期后会话确实失效；用严格模式避免本机免登录自动补发会话。
	rdeps := routerDeps{version: "test", workbench: &wbDeps, dataDir: wbDeps.DataDir, requireLocalAuth: true}
	mux := http.NewServeMux()
	wb.register(mux, rdeps, caps)
	srv := httptest.NewServer(wb.withAuth(requireAdminV1GET(mux, caps), caps))
	t.Cleanup(srv.Close)
	return wb, srv
}

func cr375LoginCookie(t *testing.T, srv *httptest.Server) (cookie *http.Cookie, csrf string) {
	t.Helper()
	client := &http.Client{}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/workbench/session/token", strings.NewReader(`{"token":"admin"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status %d", resp.StatusCode)
	}
	var out struct {
		CSRF string `json:"csrf"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	for _, c := range resp.Cookies() {
		if c.Name == "truss_workbench" {
			return c, out.CSRF
		}
	}
	t.Fatal("login response missing truss_workbench cookie")
	return nil, ""
}

func cr375OpenSSE(t *testing.T, srv *httptest.Server, cookie *http.Cookie, adminToken string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/workbench/events", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if adminToken != "" {
		req.Header.Set("X-Truss-Token", adminToken)
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("SSE status %d", resp.StatusCode)
	}
	return resp
}

func cr375ReadOneSnapshot(br *bufio.Reader, timeout time.Duration) error {
	type res struct{ err error }
	ch := make(chan res, 1)
	go func() {
		gotData := false
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				ch <- res{err}
				return
			}
			if strings.HasPrefix(line, "data: ") {
				gotData = true
			}
			if gotData && line == "\n" {
				ch <- res{nil}
				return
			}
		}
	}()
	select {
	case r := <-ch:
		return r.err
	case <-time.After(timeout):
		return fmt.Errorf("timeout waiting for snapshot event")
	}
}

func cr375WaitStreamEOF(br *bufio.Reader, timeout time.Duration) error {
	type res struct{ err error }
	ch := make(chan res, 1)
	go func() {
		for {
			_, err := br.ReadString('\n')
			if err != nil {
				ch <- res{err}
				return
			}
		}
	}()
	select {
	case <-ch:
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("stream did not close within %s", timeout)
	}
}

func TestCR375WorkbenchSSEStopsAfterLogout(t *testing.T) {
	var revoked atomic.Bool
	var afterRevokeSnapshots atomic.Int32
	_, srv := cr375TestRouter(t, func() (any, error) {
		if revoked.Load() {
			afterRevokeSnapshots.Add(1)
		}
		return map[string]any{"marker": "sse-live"}, nil
	})
	cookie, csrf := cr375LoginCookie(t, srv)
	resp := cr375OpenSSE(t, srv, cookie, "")
	defer resp.Body.Close()
	br := bufio.NewReader(resp.Body)
	if err := cr375ReadOneSnapshot(br, 3*time.Second); err != nil {
		t.Fatalf("initial snapshot: %v", err)
	}
	// Concurrent open stream must also close on revoke; logout itself uses cookie+Origin+CSRF.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/workbench/logout", strings.NewReader("{}"))
	req.AddCookie(cookie)
	req.Header.Set("Origin", srv.URL)
	req.Header.Set("X-Truss-CSRF", csrf)
	loResp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, loResp.Body)
	loResp.Body.Close()
	if loResp.StatusCode != http.StatusOK {
		t.Fatalf("logout status %d", loResp.StatusCode)
	}
	revoked.Store(true)
	if err := cr375WaitStreamEOF(br, 5*time.Second); err != nil {
		t.Fatalf("expected SSE stream to close after logout: %v", err)
	}
	if n := afterRevokeSnapshots.Load(); n != 0 {
		t.Fatalf("server pushed %d snapshots after session logout", n)
	}
	// 其它正常操作（例如重复请求 me）确认会话确已撤销。
	meReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/workbench/me", nil)
	meReq.AddCookie(cookie)
	meResp, err := (&http.Client{}).Do(meReq)
	if err != nil {
		t.Fatal(err)
	}
	meResp.Body.Close()
	if meResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected /me 401 after logout, got %d", meResp.StatusCode)
	}
}

func TestCR375WorkbenchSSEStopsOnIdleAndAbsoluteExpiry(t *testing.T) {
	for _, mode := range []string{"idle", "absolute"} {
		t.Run(mode, func(t *testing.T) {
			var expired atomic.Bool
			var afterExpirySnapshots atomic.Int32
			wb, srv := cr375TestRouter(t, func() (any, error) {
				if expired.Load() {
					afterExpirySnapshots.Add(1)
				}
				return map[string]any{"marker": "sse-exp"}, nil
			})
			cookie, _ := cr375LoginCookie(t, srv)
			resp := cr375OpenSSE(t, srv, cookie, "")
			defer resp.Body.Close()
			br := bufio.NewReader(resp.Body)
			if err := cr375ReadOneSnapshot(br, 3*time.Second); err != nil {
				t.Fatalf("initial snapshot: %v", err)
			}
			h := hashWBValue(cookie.Value)
			wb.mu.Lock()
			s := wb.sessions[h]
			if s == nil {
				wb.mu.Unlock()
				t.Fatal("session not found in manager")
			}
			if mode == "idle" {
				s.idleExpires = time.Now().Add(-time.Second)
			} else {
				s.absoluteExp = time.Now().Add(-time.Second)
			}
			wb.mu.Unlock()
			expired.Store(true)
			if err := cr375WaitStreamEOF(br, 5*time.Second); err != nil {
				t.Fatalf("expected SSE stream to close on %s expiry: %v", mode, err)
			}
			if n := afterExpirySnapshots.Load(); n != 0 {
				t.Fatalf("server pushed %d snapshots after %s expiry", n, mode)
			}
		})
	}
}

func TestCR375WorkbenchSSEAdminTokenDirectUnaffectedByLogout(t *testing.T) {
	_, srv := cr375TestRouter(t, func() (any, error) {
		return map[string]any{"marker": "sse-token"}, nil
	})
	// 先用 cookie 建立流以便检查同一 dataDir 的 logout 不影响无 cookie 直连。
	cookie, csrf := cr375LoginCookie(t, srv)
	tokenResp := cr375OpenSSE(t, srv, nil, "admin")
	defer tokenResp.Body.Close()
	brToken := bufio.NewReader(tokenResp.Body)
	if err := cr375ReadOneSnapshot(brToken, 3*time.Second); err != nil {
		t.Fatalf("initial token snapshot: %v", err)
	}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/workbench/logout", strings.NewReader("{}"))
	req.AddCookie(cookie)
	req.Header.Set("Origin", srv.URL)
	req.Header.Set("X-Truss-CSRF", csrf)
	loResp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	loResp.Body.Close()
	// 纯 admin token 流在下一个 2s tick 仍应收到快照（证明未被误关闭）。
	if err := cr375ReadOneSnapshot(brToken, 5*time.Second); err != nil {
		t.Fatalf("admin token SSE should stay alive after workbench logout: %v", err)
	}
}
