// 本文件（project_admin.go）：GET /v1/admin/projects 与 DELETE /v1/admin/projects/{id}
// ——项目注册管理（018）：列表（含 runtime/active 运行态）与按 id 注销（只删注册文件）。
//
// 仅 admin token 可调用；handler 只做鉴权、错误码映射与编码，注册/运行态判定在 app 层。
//
// truss: v2.7.5-alpha
package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// ProjectAdminError 是项目注册管理回调返回的可预期状态错误（400/404/409）。
// 与 UIError 一样由 app 构造、handler 映射为 HTTP 状态码；HTTP 层不依赖 host 包
// （host 间接依赖 platform/runtime，httpapi 的导入必须保持轻量）。
type ProjectAdminError struct {
	Status  int
	Message string
}

func (e *ProjectAdminError) Error() string { return e.Message }

func handleAdminProjectList(list func() (any, error), token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if list == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "项目注册列表未接入"})
			return
		}
		res, err := list()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleAdminProjectRemove(remove func(context.Context, string) (any, error), token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if remove == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "项目注销动作未接入"})
			return
		}
		id := strings.TrimSpace(r.PathValue("id"))
		res, err := remove(r.Context(), id)
		if err != nil {
			code := http.StatusInternalServerError
			var pe *ProjectAdminError
			if errors.As(err, &pe) && pe.Status >= 400 && pe.Status < 600 {
				code = pe.Status
			}
			writeJSON(w, code, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "project": res})
	}
}
