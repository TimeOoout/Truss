// 本文件（project_ensure.go）：POST /v1/admin/projects/ensure — 宿主级项目注册/项目 token 签发（0082 route B）。
//
// truss: v2.5.7-alpha
package httpapi

import (
	"encoding/json"
	"net/http"
)

func handleAdminProjectEnsure(ensure func(string) (map[string]any, error), token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if ensure == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "项目注册动作未接入"})
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
		dec.DisallowUnknownFields()
		var req struct {
			Dir string `json:"dir"`
		}
		if err := dec.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON: " + err.Error()})
			return
		}
		res, err := ensure(req.Dir)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}
