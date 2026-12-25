// 本文件（project_round.go）：POST /v1/project/round/{action} — Host 项目 round 服务入口（0082 slice 1）。
//
// truss: v2.5.7-alpha
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

func handleProjectRound(actionFn func(context.Context, string, map[string]any) (any, error), deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Round/goal endpoints remain project-token scoped for API clients, but a
		// validated workbench session (withAuth sets wbCtxKey) may act as the
		// local human operator and selects the target via X-Truss-Project.
		isWB := wbIsAuth(r)
		if !isWB {
			if authorized(r, deps.Token, deps.Insecure) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "项目 round 端点需要 project token"})
				return
			}
			if deps.ProjectTokenDir == nil {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
				return
			}
			if _, ok := deps.ProjectTokenDir(r.Header.Get("X-Truss-Token")); !ok {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
				return
			}
		}
		if actionFn == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "round 服务未接入"})
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
		var payload map[string]any
		if err := dec.Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON: " + err.Error()})
			return
		}
		dir, _ := payload["dir"].(string)
		if strings.TrimSpace(dir) == "" {
			dir = "."
		}
		if isWB {
			if headerDir := strings.TrimSpace(r.Header.Get("X-Truss-Project")); headerDir != "" {
				dir = headerDir
			}
			payload["dir"] = dir
		} else {
			// 项目 token 已绑定，不再信 body 里的目录作为跨项目凭据。
			if deps.AuthorizeProjectRun == nil || !deps.AuthorizeProjectRun(r.Header.Get("X-Truss-Token"), dir) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "项目令牌无权操作该项目"})
				return
			}
		}
		res, err := actionFn(r.Context(), r.PathValue("action"), payload)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
	}
}
