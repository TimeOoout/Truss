// 本文件（plugin_call.go）：POST /v1/plugin/call —— 插件→插件的宿主代理调用（M22）。
//
// 职责：令牌解析调用方 → 解析 X-Truss-Call-Depth（上限 3）→ 调注入的 CallPlugin → 记录 plugin.call 审计。
// 业务权限（plugin.call 能力、依赖边、目标版本）在 app/scheduler；handler 不承载规则。
//
// truss: v2.0.0-alpha
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/TimeOoout/truss/internal/platform/capability"
)

func handlePluginCall(deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		plugins := deps.Plugins
		if deps.PluginsFn != nil {
			plugins = deps.PluginsFn()
		}
		caller, ok := plugins[r.Header.Get("X-Truss-Token")]
		if !deps.Insecure && (!ok || len(plugins) == 0) {
			deps.log("plugin.call.denied", map[string]any{"reason": "no-identity"})
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效或未配置"})
			return
		}
		if deps.CallPlugin == nil && deps.CallPluginForToken == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "plugin.call 未接入"})
			return
		}
		body := http.MaxBytesReader(w, r.Body, 1<<20)
		var req struct {
			Target string          `json:"target"`
			Tool   string          `json:"tool"`
			Input  json.RawMessage `json:"input"`
		}
		if err := json.NewDecoder(body).Decode(&req); err != nil || req.Target == "" || req.Tool == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "需要 target、tool 与合法 JSON input"})
			return
		}
		depth := 1
		if v := r.Header.Get("X-Truss-Call-Depth"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "X-Truss-Call-Depth 非法"})
				return
			}
			depth = n
		}
		if depth > capability.MaxPluginCallDepth {
			deps.log("plugin.call.denied", map[string]any{"caller": caller, "target": req.Target, "tool": req.Tool, "reason": "depth"})
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "插件调用嵌套超过深度上限"})
			return
		}
		input := req.Input
		if len(input) == 0 || string(input) == "null" {
			input = json.RawMessage("{}")
		}
		var data json.RawMessage
		var err error
		if deps.CallPluginForToken != nil {
			data, err = deps.CallPluginForToken(r.Context(), r.Header.Get("X-Truss-Token"), caller, req.Target, req.Tool, depth, input)
		} else {
			data, err = deps.CallPlugin(r.Context(), caller, req.Target, req.Tool, depth, input)
		}
		if err != nil {
			status := http.StatusBadGateway
			if errors.Is(err, capability.ErrDenied) {
				status = http.StatusForbidden
			}
			if status == http.StatusForbidden {
				deps.log("plugin.call.denied", map[string]any{"caller": caller, "target": req.Target, "tool": req.Tool, "error": err.Error()})
			} else {
				deps.log("plugin.call.error", map[string]any{"caller": caller, "target": req.Target, "tool": req.Tool, "error": err.Error()})
			}
			writeJSON(w, status, map[string]any{"error": err.Error()})
			return
		}
		deps.log("plugin.call", map[string]any{"caller": caller, "target": req.Target, "tool": req.Tool, "depth": depth})
		writeJSON(w, http.StatusOK, map[string]any{"data": data})
	}
}
