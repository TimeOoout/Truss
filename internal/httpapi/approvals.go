// 本文件（approvals.go）：M32 运行时权限申请与审批 HTTP 端点。
//
// 插件请求：POST /v1/permissions/request（插件令牌）；管理端：GET /v1/approvals、GET /v1/approvals/{id}、
// POST /v1/approvals/{id}/decision（admin token）。
//
// truss: v2.5.2-alpha
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/TimeOoout/truss/internal/capability"
)

type approvalRequester interface {
	RequestApproval(plugin, capabilityName, reason string) (capability.Approval, error)
}

func handlePermissionRequest(deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.Approvals == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "权限审批未接入"})
			return
		}
		plugins := deps.Plugins
		if deps.PluginsFn != nil {
			plugins = deps.PluginsFn()
		}
		plugin, ok := plugins[r.Header.Get("X-Truss-Token")]
		if !deps.Insecure && (!ok || len(plugins) == 0 || plugin == "") {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效或未配置"})
			return
		}
		requester, ok := deps.Host.(approvalRequester)
		if !ok {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "权限申请接口未接入"})
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		dec.DisallowUnknownFields()
		var req struct {
			Capability string `json:"capability"`
			Reason     string `json:"reason"`
		}
		if err := dec.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求不是合法 JSON: " + err.Error()})
			return
		}
		req.Capability = strings.TrimSpace(req.Capability)
		if req.Capability == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 capability"})
			return
		}
		ap, err := requester.RequestApproval(plugin, req.Capability, req.Reason)
		if err != nil {
			code := http.StatusConflict
			if errors.Is(err, capability.ErrDenied) {
				code = http.StatusForbidden
			}
			writeJSON(w, code, map[string]any{"error": err.Error()})
			return
		}
		if deps.Log != nil {
			deps.Log("permission.request", map[string]any{"plugin": plugin, "capability": req.Capability, "approval": ap.ID})
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "approval": ap, "data": ap})
	}
}

func checkAdminRequest(r *http.Request, token string, insecure bool) bool {
	return authorized(r, token, insecure)
}

func handleApprovalList(m *capability.ApprovalManager, token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !checkAdminRequest(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if m == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "权限审批未接入"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"approvals": m.List(r.URL.Query().Get("status"))})
	}
}

func handleApprovalGet(m *capability.ApprovalManager, token string, insecure bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !checkAdminRequest(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if m == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "权限审批未接入"})
			return
		}
		ap, err := m.Get(r.PathValue("id"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"approval": ap})
	}
}

func handleApprovalDecision(m *capability.ApprovalManager, token string, insecure bool, logf func(string, map[string]any)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !checkAdminRequest(r, token, insecure) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
			return
		}
		if m == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "权限审批未接入"})
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		dec.DisallowUnknownFields()
		var req struct {
			Decision string `json:"decision"`
			Scope    string `json:"scope"`
			By       string `json:"by"`
			Reason   string `json:"reason"`
		}
		if err := dec.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("请求不是合法 JSON: %v", err)})
			return
		}
		ap, err := m.Decide(r.PathValue("id"), req.Decision, req.Scope, req.By, req.Reason)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		if logf != nil {
			logf("permission.decision", map[string]any{"approval": ap.ID, "status": ap.Status, "scope": ap.Scope, "by": ap.DecidedBy})
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "approval": ap})
	}
}
