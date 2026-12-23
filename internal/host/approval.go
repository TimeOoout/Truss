// 本文件（approval.go）：Host 项目审批管理器构造与权限白名单合并纯函数。
//
// truss: v2.5.8-alpha

package host

import (
	"time"

	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/twc/project"
)

// NewProjectApprovalManager builds a project's approval manager with audit logging.
func NewProjectApprovalManager(root, projectID string, spec *project.ProjectSpec, logf func(string, map[string]any)) *capability.ApprovalManager {
	enabled, approver := SpecApprovalConfig(spec)
	audit := func(event string, fields map[string]any) {
		if logf == nil {
			return
		}
		if fields == nil {
			fields = map[string]any{}
		}
		fields["projectId"] = projectID
		fields["projectRoot"] = root
		logf(event, fields)
	}
	return capability.NewApprovalManager(enabled, approver, 10*time.Minute, capability.WithApprovalAudit(audit))
}

// EffectiveAllowlist returns the project's explicit permissions.
// nil means unrestricted; non-nil empty means deny all. Workspace runtime was
// unbound by devnote 0082; workspace permissions are intentionally not consulted
// (CR-360 removes the stale fallback).
func EffectiveAllowlist(proj *project.ProjectSpec) []string {
	if proj != nil {
		return proj.Permissions
	}
	return nil
}
