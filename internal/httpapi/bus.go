// 本文件（bus.go）：POST /v1/bus/publish 与 /v1/bus/subscribe —— SDK 事件总线端点（M22）。
//
// 身份由 X-Truss-Token 解析；能力与白名单在 app 层检查（bus.publish / bus.subscribe）。
// body 上限 1 MiB；未知字段拒绝；审计事件 bus.publish / bus.subscribe / *.denied。
//
// truss: v2.1.0-alpha
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/TimeOoout/truss/internal/platform/capability"
)

// busCaller 解析插件令牌得到调用方（与 capability 端点同一口径：默认拒绝）。
func busCaller(deps CapabilityDeps, r *http.Request) (string, bool) {
	plugins := deps.Plugins
	if deps.PluginsFn != nil {
		plugins = deps.PluginsFn()
	}
	caller, ok := plugins[r.Header.Get("X-Truss-Token")]
	if !deps.Insecure && (!ok || len(plugins) == 0) {
		return "", false
	}
	return caller, ok || deps.Insecure
}

func handleBusPublish(deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := busCaller(deps, r)
		if !ok {
			deps.log("bus.publish.denied", map[string]any{"reason": "no-identity"})
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效或未配置"})
			return
		}
		if deps.BusPublish == nil && deps.BusPublishForToken == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "事件总线未接入"})
			return
		}
		var req struct {
			Topic string          `json:"topic"`
			Data  json.RawMessage `json:"data"`
		}
		body := http.MaxBytesReader(w, r.Body, 1<<20)
		dec := json.NewDecoder(body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil || req.Topic == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "需要 topic 与合法 JSON body"})
			return
		}
		depth, _ := strconv.Atoi(r.Header.Get("X-Truss-Call-Depth"))
		if depth < 0 {
			depth = 0
		}
		pctx := capability.WithCallDepth(r.Context(), depth)
		var perr error
		if deps.BusPublishForToken != nil {
			perr = deps.BusPublishForToken(pctx, r.Header.Get("X-Truss-Token"), caller, req.Topic, req.Data)
		} else {
			perr = deps.BusPublish(pctx, caller, req.Topic, req.Data)
		}
		if perr != nil {
			if errors.Is(perr, capability.ErrDenied) {
				deps.log("bus.publish.denied", map[string]any{"caller": caller, "topic": req.Topic, "error": perr.Error()})
				writeJSON(w, http.StatusForbidden, map[string]any{"error": perr.Error()})
			} else {
				// 能力检查通过但投递/参数失败（订阅者失败等）不是权限拒绝，不要回 403。
				deps.log("bus.publish.error", map[string]any{"caller": caller, "topic": req.Topic, "error": perr.Error()})
				writeJSON(w, http.StatusBadGateway, map[string]any{"error": perr.Error()})
			}
			return
		}
		deps.log("bus.publish", map[string]any{"caller": caller, "topic": req.Topic})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

func handleBusSubscribe(deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := busCaller(deps, r)
		if !ok {
			deps.log("bus.subscribe.denied", map[string]any{"reason": "no-identity"})
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效或未配置"})
			return
		}
		if deps.BusSubscribe == nil && deps.BusSubscribeForToken == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "事件总线未接入"})
			return
		}
		var req struct {
			Topic string `json:"topic"`
		}
		body := http.MaxBytesReader(w, r.Body, 1<<20)
		dec := json.NewDecoder(body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil || req.Topic == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "需要 topic 与合法 JSON body"})
			return
		}
		var serr error
		if deps.BusSubscribeForToken != nil {
			serr = deps.BusSubscribeForToken(r.Context(), r.Header.Get("X-Truss-Token"), caller, req.Topic)
		} else {
			serr = deps.BusSubscribe(r.Context(), caller, req.Topic)
		}
		if serr != nil {
			deps.log("bus.subscribe.denied", map[string]any{"caller": caller, "topic": req.Topic, "error": serr.Error()})
			writeJSON(w, http.StatusForbidden, map[string]any{"error": serr.Error()})
			return
		}
		deps.log("bus.subscribe", map[string]any{"caller": caller, "topic": req.Topic})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}
