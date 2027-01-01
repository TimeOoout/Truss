package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProjectRoundRequiresProjectToken(t *testing.T) {
	deps := CapabilityDeps{
		Token: "admin",
		ProjectTokenDir: func(tok string) (string, bool) {
			if tok == "ptok" {
				return "/p/truss.project", true
			}
			return "", false
		},
		AuthorizeProjectRun: func(token, dir string) bool { return token == "ptok" && dir == "/p" },
	}
	called := false
	h := handleProjectRound(func(ctx context.Context, action string, payload map[string]any) (any, error) {
		called = true
		if action != "start" {
			t.Fatalf("action=%q", action)
		}
		return map[string]any{"ok": true}, nil
	}, deps)
	req := httptest.NewRequest(http.MethodPost, "/v1/project/round/start", strings.NewReader(`{"dir":"/p"}`))
	req.SetPathValue("action", "start")
	req.Header.Set("X-Truss-Token", "admin")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden || called {
		t.Fatalf("admin must be forbidden: %d called=%v", rr.Code, called)
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/project/round/start", strings.NewReader(`{"dir":"/p"}`))
	req.SetPathValue("action", "start")
	req.Header.Set("X-Truss-Token", "ptok")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !called {
		t.Fatalf("project token should pass: %d %s called=%v", rr.Code, rr.Body.String(), called)
	}
}

func TestAsyncRunParsesRoundCredentials(t *testing.T) {
	called := false
	h := handleProjectRunAsync(func(ctx context.Context, dir, workflow string) (any, error) {
		called = true
		cred := RoundCredentialsFromContext(ctx)
		if cred.RoundID != "r1" || cred.Fencing != 7 || cred.Workflow != "default" {
			t.Fatalf("round credentials lost: %+v", cred)
		}
		return map[string]any{"runId": "run-1"}, nil
	}, "admin", false, func(token, dir string) bool { return token == "ptok" })
	req := httptest.NewRequest(http.MethodPost, "/v1/project/run/async", strings.NewReader(`{"dir":"/p","workflow":"default","roundId":"r1","fencing":7}`))
	req.Header.Set("X-Truss-Token", "ptok")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !called {
		t.Fatalf("async round creds failed: %d %s called=%v", rr.Code, rr.Body.String(), called)
	}
}

func TestRunParsesRoundCredentials(t *testing.T) {
	called := false
	h := handleProjectRun(func(ctx context.Context, dir, workflow string) (any, error) {
		called = true
		cred := RoundCredentialsFromContext(ctx)
		if cred.RoundID != "r1" || cred.Fencing != 7 || cred.Workflow != "default" || workflow != "default" {
			t.Fatalf("round credentials lost: %+v workflow=%q", cred, workflow)
		}
		return map[string]any{"ok": true}, nil
	}, "admin", false, func(token, dir string) bool { return token == "ptok" })
	req := httptest.NewRequest(http.MethodPost, "/v1/project/run", strings.NewReader(`{"dir":"/p","workflow":"default","roundId":"r1","fencing":7}`))
	req.Header.Set("X-Truss-Token", "ptok")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !called {
		t.Fatalf("sync round creds failed: %d %s called=%v", rr.Code, rr.Body.String(), called)
	}
}

func TestProjectGoalRouteRequiresProjectTokenAndDispatchesAction(t *testing.T) {
	deps := CapabilityDeps{
		Token: "admin",
		ProjectTokenDir: func(tok string) (string, bool) {
			if tok == "ptok" {
				return "/p/truss.project", true
			}
			return "", false
		},
		AuthorizeProjectRun: func(token, dir string) bool { return token == "ptok" && dir == "/p" },
	}
	called := ""
	h := handleProjectRound(func(ctx context.Context, action string, payload map[string]any) (any, error) {
		called = action
		if payload["dir"] != "/p" {
			t.Fatalf("dir payload lost: %#v", payload)
		}
		return map[string]any{"active": false}, nil
	}, deps)
	req := httptest.NewRequest(http.MethodPost, "/v1/project/goal/status", strings.NewReader(`{"dir":"/p"}`))
	req.SetPathValue("action", "status")
	req.Header.Set("X-Truss-Token", "admin")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden || called != "" {
		t.Fatalf("admin must be forbidden on goal route: %d called=%q", rr.Code, called)
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/project/goal/status", strings.NewReader(`{"dir":"/p"}`))
	req.SetPathValue("action", "status")
	req.Header.Set("X-Truss-Token", "ptok")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || called != "status" {
		t.Fatalf("project token goal route failed: %d %s called=%q", rr.Code, rr.Body.String(), called)
	}
}
