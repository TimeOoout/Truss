// 本文件（project_run.go）：POST /v1/project/run —— 执行项目 WorkflowDAG（M21）。
//
// truss: v2.0.0-alpha

package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
)

func handleProjectRun(run func(context.Context, string) (any, error), token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if run == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "工作流运行器未接入"})
			return
		}
		var req struct {
			Dir string `json:"dir"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res, err := run(r.Context(), req.Dir)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "result": res})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
	}
}
