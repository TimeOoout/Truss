// 本文件（twc_plan.go）：POST /v1/twc/plan —— TWC planner 的宿主 HTTP 入口（provider 显式传入）。
//
// 只做鉴权、严格 JSON 解码与调用注入的 plan 动作；候选校验/重试在 app.stack.planTWC。
// 不写真实项目（写回仍未接），body 上限 1 MiB；planner 可能耗时，清掉本请求写 deadline。
//
// truss: v2.1.0-alpha
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/TimeOoout/truss/twc/planner"
)

func handleTWCPlan(run func(context.Context, string, planner.Request, bool, string) (any, error), token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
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
		if strings.TrimSpace(req.Provider) == "" {
			req.Provider = strings.TrimSpace(os.Getenv("TRUSS_TWC_PLANNER"))
		}
		if strings.TrimSpace(req.Provider) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 provider（请求里显式给，或宿主设置 TRUSS_TWC_PLANNER）"})
			return
		}
		res, err := run(r.Context(), req.Provider, req.Request, req.Apply, req.Dir)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "result": res})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
	}
}
