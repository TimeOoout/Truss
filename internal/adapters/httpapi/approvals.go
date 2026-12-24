// 本文件（approvals.go）：M32 运行时权限申请与审批 HTTP 端点。
//
// 插件请求：POST /v1/permissions/request（插件令牌）；管理端：GET /v1/approvals、GET /v1/approvals/{id}、
// POST /v1/approvals/{id}/decision（admin token）。
//
// truss: v2.5.2-alpha
package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/TimeOoout/truss/internal/platform/capability"
)

type approvalRequester interface {
	RequestApproval(plugin, capabilityName, reason string) (capability.Approval, error)
}

func handlePermissionRequest(deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		plugins := deps.Plugins
		if deps.PluginsFn != nil {
			plugins = deps.PluginsFn()
		}
		plugin, ok := plugins[r.Header.Get("X-Truss-Token")]
		if !deps.Insecure && (!ok || len(plugins) == 0 || plugin == "") {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效或未配置"})
			return
		}
		host := deps.Host
		if deps.HostForToken != nil {
			h := deps.HostForToken(r.Header.Get("X-Truss-Token"))
			if h == nil {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌已失效"})
				return
			}
			host = h
		}
		if host == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "权限审批未接入"})
			return
		}
		requester, ok := host.(approvalRequester)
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
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "approval": ap, "data": ap})
	}
}

func checkAdminRequest(r *http.Request, token string, insecure bool) bool {
	return authorized(r, token, insecure)
}

// resolveApprovalManager 根据项目 token 或 host admin + X-Truss-Project 选择项目级 approval manager。
// 兼容旧的：admin token 且无项目头时使用 deps.Approvals（当前/启动项目）。
func resolveApprovalManager(deps CapabilityDeps, r *http.Request) (*capability.ApprovalManager, int, string) {
	// Workbench sessions are authenticated by withAuth, which sets wbCtxKey and
	// injects the admin token for the rest of the host API. For the project-scoped
	// approval endpoints the workbench supplies X-Truss-Project (canonical root)
	// so the action still routes to that project's approval manager.
	if wbIsAuth(r) {
		dir := strings.TrimSpace(r.Header.Get("X-Truss-Project"))
		if dir == "" {
			return nil, http.StatusBadRequest, "工作台审批请求需要 X-Truss-Project"
		}
		if deps.EnsureProjectApprovals == nil {
			return nil, http.StatusServiceUnavailable, "项目审批未接入"
		}
		m, err := deps.EnsureProjectApprovals(dir)
		if err != nil {
			return nil, http.StatusBadRequest, err.Error()
		}
		if m == nil {
			return nil, http.StatusServiceUnavailable, "项目审批未接入"
		}
		return m, http.StatusOK, ""
	}
	token := r.Header.Get("X-Truss-Token")
	isAdmin := authorized(r, deps.Token, deps.Insecure)
	if isAdmin {
		return nil, http.StatusForbidden, "项目审批端点需要 project token"
	}
	if deps.ProjectTokenDir == nil {
		return nil, http.StatusForbidden, "令牌无效"
	}
	projectDir, ok := deps.ProjectTokenDir(token)
	if !ok {
		return nil, http.StatusForbidden, "令牌无效"
	}
	if deps.EnsureProjectApprovals == nil {
		return nil, http.StatusServiceUnavailable, "项目审批未接入"
	}
	m, err := deps.EnsureProjectApprovals(projectDir)
	if err != nil {
		return nil, http.StatusBadRequest, err.Error()
	}
	if m == nil {
		return nil, http.StatusServiceUnavailable, "项目审批未接入"
	}
	return m, http.StatusOK, ""
}

func handleApprovalList(deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, code, msg := resolveApprovalManager(deps, r)
		if m == nil {
			writeJSON(w, code, map[string]any{"error": msg})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"approvals": m.List(r.URL.Query().Get("status"))})
	}
}

func handleApprovalGet(deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, code, msg := resolveApprovalManager(deps, r)
		if m == nil {
			writeJSON(w, code, map[string]any{"error": msg})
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

func handleApprovalDecision(deps CapabilityDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, code, msg := resolveApprovalManager(deps, r)
		if m == nil {
			writeJSON(w, code, map[string]any{"error": msg})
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
		// actor 由宿主认证凭据派生，不采用请求体里的 by 自报身份（CR-234）。
		actor := "agent"
		if wbIsAuth(r) || (deps.ApprovalToken != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Truss-Approval-Token")), []byte(deps.ApprovalToken)) == 1) {
			actor = "human"
		}
		ap, err := m.Decide(r.PathValue("id"), req.Decision, req.Scope, actor, req.Reason)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "approval": ap})
	}
}
