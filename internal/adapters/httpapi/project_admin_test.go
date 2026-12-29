// 本文件（project_admin_test.go）：GET /v1/admin/projects 与 DELETE /v1/admin/projects/{id}
// 的 admin 鉴权、列表/注销委派与错误码映射测试（018）。
//
// truss: v2.7.5-alpha

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TimeOoout/truss/internal/host"
)

func adminProjectRequest(t *testing.T, r http.Handler, method, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("X-Truss-Token", token)
	}
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	return rr
}

func TestAdminProjectListAuthAndDelegation(t *testing.T) {
	calls := 0
	list := func() (any, error) {
		calls++
		return map[string]any{"projects": []host.ProjectSummary{{
			ID: "0123456789abcdef", Root: "D:/p", PjDir: "D:/p/truss.project",
			Registered: true, HasToken: true, InMemory: true, Runtime: true, Active: true, ActiveRuns: 2,
		}}}, nil
	}
	r := NewRouter("test", WithCapability(CapabilityDeps{
		Token: "admintok",
		ProjectTokenDir: func(token string) (string, bool) {
			if token == "ptok" {
				return "D:/p", true
			}
			return "", false
		},
		ListProjects: list,
	}))
	for _, tc := range []struct{ name, token string }{{"无令牌", ""}, {"project token", "ptok"}} {
		rr := adminProjectRequest(t, r, http.MethodGet, "/v1/admin/projects", tc.token)
		if rr.Code != http.StatusForbidden {
			t.Errorf("%s: code=%d want 403 body=%s", tc.name, rr.Code, rr.Body.String())
		}
	}
	if calls != 0 {
		t.Fatalf("未授权请求不应调用列表回调，calls=%d", calls)
	}
	rr := adminProjectRequest(t, r, http.MethodGet, "/v1/admin/projects", "admintok")
	if rr.Code != http.StatusOK {
		t.Fatalf("admin 列表应 200，实际 %d: %s", rr.Code, rr.Body.String())
	}
	if calls != 1 {
		t.Fatalf("admin 列表应调用一次回调，calls=%d", calls)
	}
	var out struct {
		Projects []host.ProjectSummary `json:"projects"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatalf("列表响应非法: %v body=%s", err, rr.Body.String())
	}
	if len(out.Projects) != 1 || out.Projects[0].ID != "0123456789abcdef" ||
		!out.Projects[0].Runtime || !out.Projects[0].Active || out.Projects[0].ActiveRuns != 2 {
		t.Fatalf("列表响应字段不对: %+v", out.Projects)
	}
}

func TestAdminProjectListUnavailableAndError(t *testing.T) {
	r := NewRouter("test", WithCapability(CapabilityDeps{Token: "admintok"}))
	if rr := adminProjectRequest(t, r, http.MethodGet, "/v1/admin/projects", "admintok"); rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("未接入列表回调应 503，实际 %d: %s", rr.Code, rr.Body.String())
	}
	r = NewRouter("test", WithCapability(CapabilityDeps{Token: "admintok", ListProjects: func() (any, error) {
		return nil, errors.New("boom")
	}}))
	if rr := adminProjectRequest(t, r, http.MethodGet, "/v1/admin/projects", "admintok"); rr.Code != http.StatusInternalServerError {
		t.Fatalf("列表回调失败应 500，实际 %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAdminProjectRemoveAuthAndStatusMapping(t *testing.T) {
	gotID := ""
	remove := func(_ context.Context, id string) (any, error) {
		gotID = id
		switch id {
		case "0123456789abcdef":
			return host.ProjectSummary{ID: id, Root: "D:/p"}, nil
		case "aaaaaaaaaaaaaaaa":
			return nil, &ProjectAdminError{Status: http.StatusConflict, Message: "项目有活动运行"}
		case "bbbbbbbbbbbbbbbb":
			return nil, &ProjectAdminError{Status: http.StatusNotFound, Message: "项目未注册"}
		case "cccccccccccccccc":
			return nil, &ProjectAdminError{Status: http.StatusBadRequest, Message: "非法项目 ID"}
		case "eeeeeeeeeeeeeeee":
			return nil, fmt.Errorf("包装后的忙碌: %w", &ProjectAdminError{Status: http.StatusConflict, Message: "项目有活动运行"})
		default:
			return nil, errors.New("boom")
		}
	}
	r := NewRouter("test", WithCapability(CapabilityDeps{Token: "admintok", UnregisterProject: remove}))
	for _, tc := range []struct{ name, token string }{{"无令牌", ""}, {"project token", "ptok"}} {
		rr := adminProjectRequest(t, r, http.MethodDelete, "/v1/admin/projects/0123456789abcdef", tc.token)
		if rr.Code != http.StatusForbidden {
			t.Errorf("%s: code=%d want 403 body=%s", tc.name, rr.Code, rr.Body.String())
		}
	}
	if gotID != "" {
		t.Fatalf("未授权请求不应调用注销回调: %q", gotID)
	}
	rr := adminProjectRequest(t, r, http.MethodDelete, "/v1/admin/projects/0123456789abcdef", "admintok")
	if rr.Code != http.StatusOK || gotID != "0123456789abcdef" {
		t.Fatalf("注销成功响应不对: code=%d gotID=%q body=%s", rr.Code, gotID, rr.Body.String())
	}
	var out struct {
		OK      bool                `json:"ok"`
		Project host.ProjectSummary `json:"project"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatalf("注销响应非法: %v body=%s", err, rr.Body.String())
	}
	if !out.OK || out.Project.ID != "0123456789abcdef" || out.Project.Root != "D:/p" {
		t.Fatalf("注销响应字段不对: %+v", out)
	}
	for _, tc := range []struct {
		id   string
		want int
	}{
		{"aaaaaaaaaaaaaaaa", http.StatusConflict},
		{"eeeeeeeeeeeeeeee", http.StatusConflict},
		{"bbbbbbbbbbbbbbbb", http.StatusNotFound},
		{"cccccccccccccccc", http.StatusBadRequest},
		{"dddddddddddddddd", http.StatusInternalServerError},
	} {
		rr = adminProjectRequest(t, r, http.MethodDelete, "/v1/admin/projects/"+tc.id, "admintok")
		if rr.Code != tc.want {
			t.Errorf("id=%s code=%d want %d body=%s", tc.id, rr.Code, tc.want, rr.Body.String())
		}
		if gotID != tc.id {
			t.Errorf("id=%s 未正确传给注销回调: got %q", tc.id, gotID)
		}
	}
}

func TestAdminProjectRemoveUnavailable(t *testing.T) {
	r := NewRouter("test", WithCapability(CapabilityDeps{Token: "admintok"}))
	if rr := adminProjectRequest(t, r, http.MethodDelete, "/v1/admin/projects/0123456789abcdef", "admintok"); rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("未接入注销回调应 503，实际 %d: %s", rr.Code, rr.Body.String())
	}
}
