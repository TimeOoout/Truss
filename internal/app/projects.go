// 本文件（projects.go）：app 对 internal/host ProjectRegistry 的项目上下文/token/审批接线。
//
// 项目上下文按规范化 truss.project 路径缓存；map、token 注册锁、ensure/approval/authorize
// 生命周期都在 host.ProjectRegistry；round 状态与 rounds.lock 都归 dataDir 的 projects/<id>/，项目目录不因 round 生成 .truss。
//
// truss: v2.6.2-alpha
package app

import (
	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/twc/project"
)

type projectContext = host.ProjectContext[*stack]

func (s *stack) projectReg() *host.ProjectRegistry[*stack] {
	if s.projects == nil {
		s.projects = host.NewProjectRegistry[*stack]()
	}
	return s.projects
}

// ensureProjectContext 为指定项目创建/复用上下文。调用方已经解析出 pjDir/spec。
func (s *stack) ensureProjectContext(pjDir string, spec *project.ProjectSpec) (*projectContext, error) {
	return s.projectReg().Ensure(pjDir, spec, s.dataDir, s.logf)
}

// refreshProjectSpecIfChanged 在项目 RunMu 持有下刷新 project.json 的 permissions/approvals 配置；缓存 runtime 标记 stale。
func (s *stack) refreshProjectSpecIfChanged(pc *projectContext, spec *project.ProjectSpec) {
	s.projectReg().RefreshSpecIfChanged(pc, spec)
}

func (s *stack) newProjectApprovalManager(pc *projectContext, spec *project.ProjectSpec) *capability.ApprovalManager {
	return host.NewProjectApprovalManager(pc.Root, pc.ID, spec, s.logf)
}

func approvalManagerMatches(spec *project.ProjectSpec, m *capability.ApprovalManager) bool {
	return host.ApprovalManagerMatches(spec, m)
}

// ensureProjectApprovals 按项目路径准备项目级 approval manager（供 HTTP 审批接口使用，不切换活动 run 上下文）。
func (s *stack) ensureProjectApprovals(dir string) (*capability.ApprovalManager, error) {
	return s.projectReg().EnsureApprovals(dir, s.dataDir, s.logf)
}

func (s *stack) projectDirForToken(token string) (string, bool) {
	return s.projectReg().ProjectDirForToken(token)
}

// ensureProjectTokenForDir 是 admin-only 的宿主级 ensure：创建/复用 ProjectContext 并返回 project token（0082 route B）。
func (s *stack) ensureProjectTokenForDir(dir string) (map[string]any, error) {
	return s.projectReg().EnsureTokenForDir(dir, s.dataDir, s.logf)
}

// authorizeProjectRun 判断 token 是否是某个项目 token，且请求目录属于该项目。
func (s *stack) authorizeProjectRun(token, dir string) bool {
	return s.projectReg().AuthorizeProjectRun(token, dir)
}

func (s *stack) authorizeRunProject(token, id string) bool {
	return s.projectReg().AuthorizeRunProject(token, id, func(id string) (string, error) {
		rec, err := s.getRun(id)
		if err != nil {
			return "", err
		}
		return rec.ProjectRoot, nil
	})
}
