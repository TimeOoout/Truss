// 本文件（project_run.go）：POST /v1/project/run —— 执行项目 WorkflowDAG（M21）。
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

type roundCredKey struct{}

type RoundCredentials struct {
	RoundID  string
	Fencing  uint64
	Workflow string
}

func WithRoundCredentials(ctx context.Context, c RoundCredentials) context.Context {
	return context.WithValue(ctx, roundCredKey{}, c)
}

func RoundCredentialsFromContext(ctx context.Context) RoundCredentials {
	c, _ := ctx.Value(roundCredKey{}).(RoundCredentials)
	return c
}

func handleProjectRun(run func(context.Context, string, string) (any, error), token string, insecure bool, projectAuth ...func(token, dir string) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		isAdmin := authorized(r, token, insecure)
		if isAdmin || len(projectAuth) == 0 || projectAuth[0] == nil {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if run == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "工作流运行器未接入"})
			return
		}
		// 节点预算（600/900s）可能超过 Server.WriteTimeout(60s)：本请求单独清掉写 deadline（CR-100）。
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		var req struct {
			Dir      string                     `json:"dir"`
			Workflow string                     `json:"workflow"`
			RoundID  string                     `json:"roundId"`
			Fencing  uint64                     `json:"fencing"`
			Inputs   map[string]json.RawMessage `json:"inputs"`
		}
		body := http.MaxBytesReader(w, r.Body, maxBody)
		dec := json.NewDecoder(body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON: " + err.Error()})
			return
		}
		if !projectAuth[0](r.Header.Get("X-Truss-Token"), req.Dir) {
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
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
	}
}
