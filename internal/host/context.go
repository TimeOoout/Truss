// 本文件（context.go）：Host 项目上下文合同与项目注册文件写入、审批配置纯函数。
//
// ProjectContext 的 Runtime 字段由 app 以泛型参数注入具体 stack 类型，host 不依赖 app。
//
// truss: v2.7.5-alpha

package host

import (
	"path/filepath"
	"sync"

	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/internal/storage/projectstore"
	"github.com/TimeOoout/truss/twc/project"
)

// ProjectContext 是项目在 Host 内的身份、审批与调度上下文。
type ProjectContext[T any] struct {
	Root        string
	PjDir       string
	ID          string
	Token       string
	Spec        *project.ProjectSpec
	Approvals   *capability.ApprovalManager
	Runtime     T
	RunMu       sync.Mutex
	ActMu       sync.Mutex
	GoalMu      sync.Mutex
	PendingRuns int
	RuntimeGen  uint64
	// retired 在项目被注销时由 ProjectRegistry.Unregister 置位（持注册表锁），
	// 阻止已拿到旧上下文指针的调用方在注销后重新构建 runtime。
	retired        bool
	runtimeBuildMu sync.Mutex
}

// NewProjectContext builds the project context for a canonical truss.project directory.
func NewProjectContext[T any](pjDir string, spec *project.ProjectSpec, token string, approvals *capability.ApprovalManager) *ProjectContext[T] {
	canon := CanonicalProjectDir(pjDir)
	return &ProjectContext[T]{
		Root: filepath.Dir(canon), PjDir: canon, ID: ProjectIDFor(canon),
		Token: token, Spec: spec, Approvals: approvals,
	}
}

// WriteProjectRegistration writes projects/<id>/{project.token,root.txt} under dataDir.
func WriteProjectRegistration(dataDir, projectID, token, root string) error {
	return projectstore.WriteProjectRegistration(dataDir, projectID, token, root)
}

// SpecApprovalConfig returns whether approval is enabled and its approver role.
func SpecApprovalConfig(spec *project.ProjectSpec) (bool, string) {
	if spec != nil && spec.Approvals != nil {
		approver := spec.Approvals.Approver
		if approver == "" {
			approver = "human"
		}
		return spec.Approvals.Enabled, approver
	}
	return false, "human"
}

// ApprovalManagerMatches reports whether m matches spec's approval settings.
func ApprovalManagerMatches(spec *project.ProjectSpec, m *capability.ApprovalManager) bool {
	enabled, approver := SpecApprovalConfig(spec)
	return m != nil && m.Enabled() == enabled && m.Approver() == approver
}
