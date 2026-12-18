// 本文件（runs.go）：GET /v1/runs 与 GET /v1/runs/{id} —— 工作流运行历史/状态查询。
//
// truss: v2.0.0-alpha

package httpapi

import "net/http"

func handleRunList(list func() (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if list == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "运行历史未接入"})
			return
		}
		v, err := list()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"runs": v})
	}
}

func handleRunGet(get func(string) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if get == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "运行历史未接入"})
			return
		}
		id := r.PathValue("id")
		v, err := get(id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"run": v})
	}
}
