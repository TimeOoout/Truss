// 本文件（close.go）：POST /v1/plugins/{id}/close —— 关闭插件（连同依赖它的 running 插件）。
//
// truss: v2.0.0-alpha

package httpapi

import (
	"context"
	"net/http"
)

func handleClosePlugin(closeFn func(context.Context, string) error, token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if closeFn == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "关闭动作未接入"})
			return
		}
		if err := closeFn(r.Context(), r.PathValue("id")); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}
