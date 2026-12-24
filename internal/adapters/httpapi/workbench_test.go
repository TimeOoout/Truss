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
