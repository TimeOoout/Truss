// 本文件（approval.go）：Host 项目审批管理器构造与权限白名单合并纯函数。
//
// truss: v2.5.8-alpha

package host

import (
	"time"

	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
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

// EffectiveAllowlist returns project permissions when present, else workspace permissions.
// nil means unrestricted; non-nil empty means deny all.
func EffectiveAllowlist(ws *workspace.Workspace, proj *project.ProjectSpec) []string {
	if proj != nil && proj.Permissions != nil {
		return proj.Permissions
	}
	if ws != nil && ws.Permissions != nil {
		return ws.Permissions
	}
	return nil
}
