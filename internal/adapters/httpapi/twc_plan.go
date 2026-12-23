// 本文件（twc_plan.go）：POST /v1/twc/plan —— TWC planner 的宿主 HTTP 入口（provider 显式传入）。
//
// 只做鉴权、严格 JSON 解码与调用注入的 plan 动作；候选校验/重试在 app.stack.planTWC。
// apply=true 且候选通过 L1/激活校验时写回真实项目（app.applyTWCCandidate，先备份、写后校验失败回滚）；body 上限 1 MiB；planner 可能耗时，清掉本请求写 deadline。
//
// truss: v2.1.0-alpha
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/TimeOoout/truss/twc/planner"
)

func handleTWCPlan(run func(context.Context, string, planner.Request, bool, string) (any, error), token string, insecure bool, projectAuth ...func(token, dir string) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		isAdmin := authorized(r, token, insecure)
		if !isAdmin && (len(projectAuth) == 0 || projectAuth[0] == nil) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if run == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "TWC planner 入口未接入"})
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		body := http.MaxBytesReader(w, r.Body, maxBody)
		dec := json.NewDecoder(body)
		dec.DisallowUnknownFields()
		var req struct {
			Provider string          `json:"provider"`
			Request  planner.Request `json:"request"`
			Apply    bool            `json:"apply"`
			Dir      string          `json:"dir"`
		}
		if err := dec.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON: " + err.Error()})
			return
		}
		if !isAdmin && !projectAuth[0](r.Header.Get("X-Truss-Token"), req.Dir) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "项目令牌无权运行该项目的 planner"})
			return
		}
		// provider 为空时由 app 按 project.twc.planner > workspace.twc.planner > TRUSS_TWC_PLANNER 解析。
		res, err := run(r.Context(), req.Provider, req.Request, req.Apply, req.Dir)
		if err != nil {
			code := http.StatusConflict
			if errors.Is(err, ErrProviderRequired) {
				code = http.StatusBadRequest
			}
			writeJSON(w, code, map[string]any{"error": err.Error(), "result": res})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
	}
}

// ErrProviderRequired 表示没有可用 TWC planner provider（请求/项目/工作区/env 都未配置）。
var ErrProviderRequired = errors.New("缺少 TWC planner provider")
