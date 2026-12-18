// 本文件（open.go）：POST /v1/plugins/{id}/open —— 按需打开插件（启动硬依赖闭包）。
//
// 职责：校验管理员令牌、调用注入的打开动作、返回结果。
// 在全局：M21「打开一个插件 = 启动它的依赖闭包」的 HTTP 入口；CLI/页面共用同一动作。
//
// 技术路线：id 是安装记录 id（UUID，与 DELETE 一致）；失败统一 409（未找到/依赖不满足/启动失败），
// 业务判断在 scheduler/stack，不在 handler。
//
// truss: v2.0.0-alpha

package httpapi

import (
	"context"
	"net/http"
)

// handleOpenPlugin 处理按需打开。打开动作由 app 注入（stack.open）。
func handleOpenPlugin(open func(context.Context, string) error, token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if open == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "打开动作未接入"})
			return
		}
		id := r.PathValue("id")
		if err := open(r.Context(), id); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}
