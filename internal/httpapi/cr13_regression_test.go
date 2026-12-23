package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/platform/capability"
)

type cr13HostA struct{}
type cr13HostB struct{}

func (cr13HostA) Read(string, string) ([]byte, error)                             { return []byte("AAA"), nil }
func (cr13HostA) Write(string, string, []byte) error                              { return nil }
func (cr13HostA) Stat(string, string) (os.FileInfo, error)                        { return nil, nil }
func (cr13HostA) List(string, string) ([]os.DirEntry, error)                      { return nil, nil }
func (cr13HostA) OpenFile(string, string, string) (*capability.OpenedFile, error) { return nil, nil }

func (cr13HostB) Read(string, string) ([]byte, error)                             { return []byte("BBB"), nil }
func (cr13HostB) Write(string, string, []byte) error                              { return nil }
func (cr13HostB) Stat(string, string) (os.FileInfo, error)                        { return nil, nil }
func (cr13HostB) List(string, string) ([]os.DirEntry, error)                      { return nil, nil }
func (cr13HostB) OpenFile(string, string, string) (*capability.OpenedFile, error) { return nil, nil }

// CR-230: routed Host 必须是每请求本地拷贝，并发两个 token 不串路由/data race。
func TestCR230CapabilityRoutingIsPerRequest(t *testing.T) {
	deps := CapabilityDeps{
		Host:    cr13HostA{},
		Plugins: map[string]string{"ta": "pa", "tb": "pb"},
		HostForToken: func(token string) CapabilityHost {
			if token == "ta" {
				return cr13HostA{}
			}
			if token == "tb" {
				return cr13HostB{}
			}
			return nil
		},
		Log: func(string, map[string]any) {},
	}
	h := handleCapability(deps)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				for _, tc := range []struct{ token, tag string }{{"ta", "AAA"}, {"tb", "BBB"}} {
					req := httptest.NewRequest(http.MethodPost, "/v1/capability", strings.NewReader(`{"plugin":"forged","capability":"fs.read","args":{"path":"plugin:x"}}`))
					req.Header.Set("X-Truss-Token", tc.token)
					rr := httptest.NewRecorder()
					h.ServeHTTP(rr, req)
					if rr.Code != 200 || !strings.Contains(rr.Body.String(), tc.tag) {
						t.Errorf("token %s routed wrong: %d %s", tc.token, rr.Code, rr.Body.String())
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}

// CR-234: 服务端 actor 由认证凭据派生，admin 自报 by 不能批准 human-only。
func TestCR234ApprovalActorFromCredential(t *testing.T) {
	m := capability.NewApprovalManager(true, "human", time.Minute)
	ap, err := m.Request("p", "fs.read", "why", "run-1")
	if err != nil {
		t.Fatal(err)
	}
	deps := CapabilityDeps{
		Token: "admin", ApprovalToken: "human-secret",
		ProjectTokenDir: func(tok string) (string, bool) {
			if tok == "ptok" {
				return "/p", true
			}
			return "", false
		},
		EnsureProjectApprovals: func(string) (*capability.ApprovalManager, error) { return m, nil },
	}
	h := handleApprovalDecision(deps)
	call := func(secret string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/approvals/"+ap.ID+"/decision", strings.NewReader(`{"decision":"approve","scope":"once","by":"human"}`))
		req.SetPathValue("id", ap.ID)
		req.Header.Set("X-Truss-Token", "ptok")
		if secret != "" {
			req.Header.Set("X-Truss-Approval-Token", secret)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}
	if rr := call(""); rr.Code != http.StatusConflict {
		t.Fatalf("admin without human token must not approve human-only: %d %s", rr.Code, rr.Body.String())
	}
	if rr := call("human-secret"); rr.Code != http.StatusOK {
		t.Fatalf("human token should approve: %d %s", rr.Code, rr.Body.String())
	}
}

// CR-240: 项目 token 不能读全局日志；runs 列表按项目 token 过滤，不会回退主列表。
func TestCR240ProjectTokenGETScopeAndRunFilter(t *testing.T) {
	deps := CapabilityDeps{
		Token: "admin",
		ProjectTokenDir: func(tok string) (string, bool) {
			if tok == "ptok" {
				return "/p/project", true
			}
			return "", false
		},
		ListRunsForProject: func(dir string) (any, error) {
			if dir != "/p/project" {
				t.Fatalf("unexpected dir %q", dir)
			}
			return []string{"project-run"}, nil
		},
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	guarded := requireAdminV1GET(next, deps)
	for path, want := range map[string]int{"/v1/approvals": 200, "/v1/runs": 200, "/v1/logs": 403} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-Truss-Token", "ptok")
		rr := httptest.NewRecorder()
		guarded.ServeHTTP(rr, req)
		if rr.Code != want {
			t.Fatalf("GET %s with project token: got %d want %d", path, rr.Code, want)
		}
	}
	runList := handleRunList(func() (any, error) { return []string{"global"}, nil }, deps)
	req := httptest.NewRequest(http.MethodGet, "/v1/runs", nil)
	req.Header.Set("X-Truss-Token", "ptok")
	rr := httptest.NewRecorder()
	runList.ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "project-run") || strings.Contains(rr.Body.String(), "global") {
		t.Fatalf("scoped run list leaked: %d %s", rr.Code, rr.Body.String())
	}
}

func TestCR304AdminWithProjectHeaderStillFilters(t *testing.T) {
	deps := CapabilityDeps{
		Token: "admin",
		ListRunsForProject: func(dir string) (any, error) {
			if dir != "/proj/a" {
				t.Fatalf("dir=%q", dir)
			}
			return []string{"only-a"}, nil
		},
	}
	h := handleRunList(func() (any, error) { return []string{"all-projects"}, nil }, deps)
	req := httptest.NewRequest(http.MethodGet, "/v1/runs", nil)
	req.Header.Set("X-Truss-Token", "admin")
	req.Header.Set("X-Truss-Project", "/proj/a")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "only-a") || strings.Contains(rr.Body.String(), "all-projects") {
		t.Fatalf("admin project header ignored: %d %s", rr.Code, rr.Body.String())
	}
}
