// 本文件（workbench_test.go）：0099 工作台 ticket/session cookie/CSRF 与只读快照入口回归。
//
// truss: v2.6.2-alpha

package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/platform/capability"
)

func TestWorkbenchTicketCookieCSRFAndSnapshot(t *testing.T) {
	dir := t.TempDir()
	canceledRun := ""
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithRunCanceller(func(id string) error {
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
		CSRF string `json:"csrf"`
	}
	_ = json.NewDecoder(r.Body).Decode(&me)
	r.Body.Close()
	if r.StatusCode != 200 || me.CSRF == "" {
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
	for _, want := range []string{`data-action="approval"`, `data-action="cancel-run"`, `data-action="round-finish"`, `data-action="goal-check"`, `data-action="install-builtin"`, "pollRefresh", "autoRefresh", "EventSource", "X-Truss-Project", "hook-save", "log-level"} {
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
	resetScope := ""
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(WorkbenchDeps{
		DataDir:  t.TempDir(),
		HooksGet: func(pid string) (any, error) { return map[string]any{"projectId": pid}, nil },
		HooksSave: func(scope, pid string, prompts map[string]string) (any, error) {
			savedScope, savedProject, saved = scope, pid, prompts
			return map[string]any{"projectId": pid}, nil
		},
		HooksReset: func(scope, pid string) (any, error) { resetScope = scope; return map[string]any{"projectId": pid}, nil },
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
	r = do("DELETE", "/v1/workbench/hooks/project?project=p1", "", map[string]string{"Origin": srv.URL, "X-Truss-CSRF": me.CSRF})
	r.Body.Close()
	if r.StatusCode != 200 || resetScope != "project" {
		t.Fatalf("hooks reset callback wrong: %d scope=%q", r.StatusCode, resetScope)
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
