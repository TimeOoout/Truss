// 本文件（runs.go）：GET /v1/runs 与 GET /v1/runs/{id} —— 工作流运行历史/状态查询。
//
// truss: v2.7.10-alpha

package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

func handleRunList(list func() (any, error), scope ...CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if len(scope) > 0 {
			dir := ""
			if authorized(r, scope[0].Token, scope[0].Insecure) {
				dir = strings.TrimSpace(r.Header.Get("X-Truss-Project"))
			} else if scope[0].ProjectTokenDir != nil {
				if d, ok := scope[0].ProjectTokenDir(r.Header.Get("X-Truss-Token")); ok {
					dir = d
				}
			}
			if dir != "" {
				if scope[0].ListRunsForProject == nil {
					writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "项目运行历史未接入"})
					return
				}
				v, err := scope[0].ListRunsForProject(dir)
				if err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"runs": v})
				return
			}
		}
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

func handleRunGet(get func(string) (any, error), scope ...CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if len(scope) > 0 {
			dir := ""
			if authorized(r, scope[0].Token, scope[0].Insecure) {
				dir = strings.TrimSpace(r.Header.Get("X-Truss-Project"))
			} else if scope[0].ProjectTokenDir != nil {
				if d, ok := scope[0].ProjectTokenDir(r.Header.Get("X-Truss-Token")); ok {
					dir = d
				}
			}
			if dir != "" {
				if scope[0].GetRunForProject == nil {
					writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "项目运行历史未接入"})
					return
				}
				v, err := scope[0].GetRunForProject(dir, r.PathValue("id"))
				if err != nil {
					writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"run": v})
				return
			}
		}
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

// handleRunAnswer 回答等待中的 decision 节点：POST /v1/runs/{id}/answer
func handleRunAnswer(answer func(string, string, string) error, token string, insecure bool, projectAuth ...func(token, id string) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		isAdmin := authorized(r, token, insecure)
		if !isAdmin && (len(projectAuth) == 0 || projectAuth[0] == nil || !projectAuth[0](r.Header.Get("X-Truss-Token"), id)) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if answer == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "运行决策回答未接入"})
			return
		}
		var req struct {
			Node   string `json:"node"`
			Answer string `json:"answer"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			if errors.Is(err, io.EOF) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不能为空"})
			} else {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON: " + err.Error()})
			}
			return
		}
		// CR-389：空/纯空白答案不是合法 decision choice，直接 400 让用户重答（不写 claim/answer）。
		if strings.TrimSpace(req.Node) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "node 不能为空"})
			return
		}
		if strings.TrimSpace(req.Answer) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "answer 不能为空或纯空白"})
			return
		}
		if err := answer(id, req.Node, req.Answer); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// handleRunCancel cancels an active workflow run by id. Admin (including a
// validated workbench session after withAuth) or the owning project token may call it.
func handleRunCancel(cancel func(string) error, token string, insecure bool, projectAuth ...func(token, id string) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		isAdmin := authorized(r, token, insecure)
		if !isAdmin && (len(projectAuth) == 0 || projectAuth[0] == nil || !projectAuth[0](r.Header.Get("X-Truss-Token"), id)) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if cancel == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "运行取消未接入"})
			return
		}
		if err := cancel(id); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "runId": id})
	}
}
