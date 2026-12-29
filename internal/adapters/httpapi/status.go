// 本文件（status.go）：GET /v1/plugins/status 运行状态查询。
//
// 技术路线：调度器状态快照（running/failed/stopped + 层号）。
//
// truss: v2.7.4-alpha

package httpapi

import "net/http"

// PluginStatus 是插件运行状态（对外的稳定形状）。
type PluginStatus struct {
	ID    string `json:"id"`
	State string `json:"state"`
	Layer int    `json:"layer"`
	Error string `json:"error,omitempty"`
	// Note 是状态说明（如 pending 的按需启动解释），与 Error 分开，避免把正常等待当故障。
	Note string `json:"note,omitempty"`
}

// handlePluginStatus 返回调度器视角的插件状态。
//
// 安装成功 ≠ 插件起来了：加载/启动失败要能被调用方看到（CR-071）。
func handlePluginStatus(status func() []PluginStatus) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if status == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"error": "调度器未接入",
			})
			return
		}
		list := status()
		// 空列表返回 [] 而不是 null：客户端不该为"没有插件"写特判（CR-092）。
		if list == nil {
			list = []PluginStatus{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"plugins": list})
	}
}
