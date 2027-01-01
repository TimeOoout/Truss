// 本文件（project_run_async.go）：POST /v1/project/run/async — MCP 非阻塞启动 run（CR-300）。
//
// truss: v2.7.10-alpha
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

func handleProjectRunAsync(run func(context.Context, string, string) (any, error), token string, insecure bool, projectAuth func(string, string) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		isAdmin := authorized(r, token, insecure)
		if isAdmin || projectAuth == nil {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if run == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "异步工作流运行器未接入"})
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		var req struct {
			Dir      string                     `json:"dir"`
			Workflow string                     `json:"workflow"`
			RoundID  string                     `json:"roundId"`
			Fencing  uint64                     `json:"fencing"`
			Inputs   map[string]json.RawMessage `json:"inputs"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON: " + err.Error()})
			return
		}
		if !projectAuth(r.Header.Get("X-Truss-Token"), req.Dir) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "项目令牌无权运行该项目"})
			return
		}
		rctx := WithRoundCredentials(r.Context(), RoundCredentials{RoundID: req.RoundID, Fencing: req.Fencing, Workflow: req.Workflow})
		rctx = WithRunInputs(rctx, req.Inputs)
		res, err := run(rctx, req.Dir, req.Workflow)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "result": res})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "started": true, "run": res})
	}
}
