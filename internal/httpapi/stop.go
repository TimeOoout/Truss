// 本文件（stop.go）：POST /v1/admin/stop — admin token + PID 校验的优雅停止请求（CR-287）。
//
// truss: v2.5.6-beta.1
package httpapi

import (
	"encoding/json"
	"net/http"
)

func handleAdminStop(stop func(int) error, token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if stop == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "宿主要求停止回调未接入"})
			return
		}
		var req struct {
			PID int `json:"pid"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil || req.PID <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "需要 pid"})
			return
		}
		if err := stop(req.PID); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}
