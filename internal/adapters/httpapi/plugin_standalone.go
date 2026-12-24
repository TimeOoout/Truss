// 本文件（plugin_standalone.go）：0089 管理员 → standalone 插件直调 POST /v1/plugins/call.
//
// truss: v2.5.8-alpha

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type pluginCallerKey struct{}

func WithPluginCaller(ctx context.Context, caller string) context.Context {
	return context.WithValue(ctx, pluginCallerKey{}, caller)
}

func PluginCallerFromContext(ctx context.Context) string {
	v, _ := ctx.Value(pluginCallerKey{}).(string)
	return v
}

func handleStandalonePluginCall(call func(context.Context, string, string, json.RawMessage) (any, error), token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "仅管理员令牌可调用 standalone"})
			return
		}
		if call == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "standalone 调用未接入"})
			return
		}
		var req struct {
			Plugin string          `json:"plugin"`
			Tool   string          `json:"tool"`
			Input  json.RawMessage `json:"input"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON: " + err.Error()})
			return
		}
		if req.Plugin == "" || req.Tool == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "需要 plugin 与 tool"})
			return
		}
		if len(req.Input) == 0 || string(req.Input) == "null" {
			req.Input = json.RawMessage("{}")
		}
		var obj map[string]any
		if err := json.Unmarshal(req.Input, &obj); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "input 必须是 JSON 对象"})
			return
		}
		caller := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Truss-Caller")))
		if caller != "cli" && caller != "mcp" && caller != "http" {
			caller = "http"
		}
		res, err := call(WithPluginCaller(r.Context(), caller), req.Plugin, req.Tool, req.Input)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}
