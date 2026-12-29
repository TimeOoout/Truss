// 本文件（plugin_describe.go）：GET /v1/plugins/describe?plugin=<selector> 与
// GET /v1/plugins/{id}/describe —— 插件发现详情（016）。
//
// 与 GET /v1/plugins（列表含工具名/简述与运行状态）、MCP plugin_list/plugin_describe、
// CLI `truss plugin list|describe` 共用 plugincatalog 的插件发现模型；handler 只做选择器解码、
// 状态码映射与 JSON 编码。
//
// truss: v2.7.6-alpha

package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/TimeOoout/truss/internal/services/plugincatalog"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

func pluginRuntimeStatusMap(status func() []PluginStatus) map[string]plugincatalog.PluginRuntimeStatus {
	out := map[string]plugincatalog.PluginRuntimeStatus{}
	if status == nil {
		return out
	}
	for _, st := range status() {
		out[st.ID] = plugincatalog.PluginRuntimeStatus{State: st.State, Layer: st.Layer, Error: st.Error, Note: st.Note}
	}
	return out
}

// handlePluginDescribe serves both selector-based and id-based describe routes.
// fromQuery=true reads ?plugin=<selector>; otherwise the path wildcard {id} is used.
func handlePluginDescribe(plugins func() []registry.Record, status func() []PluginStatus, fromQuery bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if plugins == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "插件列表未接入"})
			return
		}
		selector := ""
		if fromQuery {
			selector = r.URL.Query().Get("plugin")
		} else {
			selector = r.PathValue("id")
		}
		selector = strings.TrimSpace(selector)
		if selector == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "需要 plugin 选择器（安装记录 id、publisher/name、name 或 name@version）"})
			return
		}
		rec, _, err := plugincatalog.ResolvePluginRecord(plugins(), selector)
		if err != nil {
			code := http.StatusInternalServerError
			switch {
			case errors.Is(err, plugincatalog.ErrPluginNotFound):
				code = http.StatusNotFound
			case errors.Is(err, plugincatalog.ErrPluginSelectorAmbiguous):
				code = http.StatusBadRequest
			}
			writeJSON(w, code, map[string]any{"error": err.Error()})
			return
		}
		detail, err := plugincatalog.PluginCatalogDetail(rec, pluginRuntimeStatusMap(status))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"plugin": detail})
	}
}
