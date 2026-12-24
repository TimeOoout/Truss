// 本文件（workbench_test.go）：0099 工作台 ticket/session cookie/CSRF 与只读快照入口回归。
//
// truss: v2.6.2-alpha

package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWorkbenchTicketCookieCSRFAndSnapshot(t *testing.T) {
	dir := t.TempDir()
	h := NewRouter("test", WithCapability(CapabilityDeps{Token: "admin"}), WithWorkbench(WorkbenchDeps{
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
