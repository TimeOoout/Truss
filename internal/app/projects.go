// 本文件（projects.go）：M34 多项目共享宿主的项目上下文/项目 token 注册（串行阶段）。
//
// 项目上下文按规范化 truss.project 路径缓存：ProjectSpec、workspace、approval manager 和 token。
// 插件 registry 仍是全局 dataDir 下的一份；项目目录只由 round Store 创建
// .truss/rounds.lock（锁仍按根目录共享），不写 token 或其它状态文件。
//
// truss: v2.5.5-alpha
package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/capability"
	"github.com/TimeOoout/truss/twc/project"
)

type projectContext struct {
	Root        string
	PjDir       string
	ID          string
	Token       string
	Spec        *project.ProjectSpec
	Approvals   *capability.ApprovalManager
	Runtime     *stack // M35：项目级 runtime stack（自己 scheduler/host/tokens/runMu）
	RunMu       sync.Mutex
	ActMu       sync.Mutex
	GoalMu      sync.Mutex // 0084: serializes goal actions including long-running goal check (single-flight)
	pendingRuns int
	// RuntimeGen is the desired runtime generation; Runtime.runtimeGen is the built generation.
	// A mismatch means pending replacement (not a stale bool); the old runtime still routes
	// tokens only while it has active runs.
	RuntimeGen uint64
}

func canonicalProjectDir(pjDir string) string {
	abs, err := filepath.Abs(pjDir)
	if err == nil {
		pjDir = abs
	}
	if real, err := filepath.EvalSymlinks(pjDir); err == nil {
		pjDir = real
	}
	return filepath.Clean(pjDir)
}

func projectIDFor(pjDir string) string {
	sum := sha256.Sum256([]byte(canonicalProjectDir(pjDir)))
	return hex.EncodeToString(sum[:8])
}

// ensureProjectContext 为指定项目创建/复用上下文。调用方已经解析出 pjDir/spec。
func (s *stack) ensureProjectContext(pjDir string, spec *project.ProjectSpec) (*projectContext, error) {
	canon := canonicalProjectDir(pjDir)
	s.projectsMu.Lock()
	defer s.projectsMu.Unlock()
	if s.projects == nil {
		s.projects = map[string]*projectContext{}
	}
	if s.projectTokens == nil {
		s.projectTokens = map[string]string{}
	}
	if ctx := s.projects[canon]; ctx != nil {
		return ctx, nil
	}
	root := filepath.Dir(canon)
	id := projectIDFor(canon)
	enabled := false
	approver := "human"
	if spec.Approvals != nil {
		enabled = spec.Approvals.Enabled
		if spec.Approvals.Approver != "" {
			approver = spec.Approvals.Approver
		}
	}
	audit := func(event string, fields map[string]any) {
		if s.logf == nil {
			return
		}
		if fields == nil {
			fields = map[string]any{}
		}
		fields["projectId"] = id
		fields["projectRoot"] = root
		s.logf(event, fields)
	}
	token, err := newToken()
	if err != nil {
		return nil, fmt.Errorf("生成项目 token 失败: %w", err)
	}
	ctx := &projectContext{
		Root: root, PjDir: canon, ID: id, Token: token, Spec: spec,
		Approvals: capability.NewApprovalManager(enabled, approver, 10*time.Minute, capability.WithApprovalAudit(audit)),
	}
	if s.dataDir != "" {
		dir := filepath.Join(s.dataDir, "projects", id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建项目数据目录失败: %w", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "project.token"), []byte(token+"\n"), 0o600); err != nil {
			return nil, fmt.Errorf("写项目 token 失败: %w", err)
		}
		_ = os.WriteFile(filepath.Join(dir, "root.txt"), []byte(root+"\n"), 0o644)
	}
	s.projects[canon] = ctx
	s.projectTokens[token] = canon
	return ctx, nil
}

// refreshProjectSpecIfChanged 在项目 RunMu 持有下刷新 project.json 的 permissions/approvals 配置；缓存 runtime 标记 stale。
func (s *stack) refreshProjectSpecIfChanged(pc *projectContext, spec *project.ProjectSpec) {
	s.projectsMu.Lock()
	defer s.projectsMu.Unlock()
	if reflect.DeepEqual(pc.Spec, spec) {
		return
	}
	pc.Spec = spec
	pc.RuntimeGen++
}

func specApprovalConfig(spec *project.ProjectSpec) (bool, string) {
	if spec != nil && spec.Approvals != nil {
		approver := spec.Approvals.Approver
		if approver == "" {
			approver = "human"
		}
		return spec.Approvals.Enabled, approver
	}
	return false, "human"
}

func (s *stack) newProjectApprovalManager(pc *projectContext, spec *project.ProjectSpec) *capability.ApprovalManager {
	enabled, approver := specApprovalConfig(spec)
	audit := func(event string, fields map[string]any) {
		if s.logf == nil {
			return
		}
		if fields == nil {
			fields = map[string]any{}
		}
		fields["projectId"] = pc.ID
		fields["projectRoot"] = pc.Root
		s.logf(event, fields)
	}
	return capability.NewApprovalManager(enabled, approver, 10*time.Minute, capability.WithApprovalAudit(audit))
}

func approvalManagerMatches(spec *project.ProjectSpec, m *capability.ApprovalManager) bool {
	enabled, approver := specApprovalConfig(spec)
	return m != nil && m.Enabled() == enabled && m.Approver() == approver
}

// ensureProjectApprovals 按项目路径准备项目级 approval manager（供 HTTP 审批接口使用，不切换活动 run 上下文）。
func (s *stack) ensureProjectApprovals(dir string) (*capability.ApprovalManager, error) {
	start := strings.TrimSpace(dir)
	if start == "" {
		start = "."
	}
	pjDir, err := project.FindProjectRoot(start)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(pjDir, "project.json"))
	if err != nil {
		return nil, err
	}
	spec, vs := project.ParseProjectSpec(raw)
	if spec == nil {
		return nil, fmt.Errorf("项目规格解析失败: %v", vs)
	}
	for _, v := range vs {
		if v.Severity == project.SeverityError {
			return nil, fmt.Errorf("项目规格有错误: %s %s", v.RuleID, v.Message)
		}
	}
	ctx, err := s.ensureProjectContext(pjDir, spec)
	if err != nil {
		return nil, err
	}
	// 仅在无 active run 时替换 ApprovalManager，避免中断正在等待的审批（CR-279）。
	if ctx.RunMu.TryLock() {
		s.refreshProjectSpecIfChanged(ctx, spec)
		s.projectsMu.Lock()
		if !approvalManagerMatches(ctx.Spec, ctx.Approvals) {
			ctx.Approvals = s.newProjectApprovalManager(ctx, ctx.Spec)
		}
		mgr := ctx.Approvals
		s.projectsMu.Unlock()
		ctx.RunMu.Unlock()
		return mgr, nil
	}
	s.projectsMu.Lock()
	mgr := ctx.Approvals
	s.projectsMu.Unlock()
	return mgr, nil
}

func (s *stack) projectDirForToken(token string) (string, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	s.projectsMu.Lock()
	defer s.projectsMu.Unlock()
	dir, ok := s.projectTokens[token]
	return dir, ok
}

// ensureProjectTokenForDir 是 admin-only 的宿主级 ensure：创建/复用 ProjectContext 并返回 project token（0082 route B）。
func (s *stack) ensureProjectTokenForDir(dir string) (map[string]any, error) {
	start := strings.TrimSpace(dir)
	if start == "" {
		start = "."
	}
	pjDir, err := project.FindProjectRoot(start)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(pjDir, "project.json"))
	if err != nil {
		return nil, err
	}
	spec, vs := project.ParseProjectSpec(raw)
	if spec == nil {
		return nil, fmt.Errorf("项目规格解析失败: %v", vs)
	}
	for _, v := range vs {
		if v.Severity == project.SeverityError {
			return nil, fmt.Errorf("项目规格有错误: %s %s", v.RuleID, v.Message)
		}
	}
	pc, err := s.ensureProjectContext(pjDir, spec)
	if err != nil {
		return nil, err
	}
	return map[string]any{"projectId": pc.ID, "token": pc.Token, "root": pc.Root, "pjDir": pc.PjDir}, nil
}

// authorizeProjectRun 判断 token 是否是某个项目 token，且请求目录属于该项目。
func (s *stack) authorizeProjectRun(token, dir string) bool {
	canon, ok := s.projectDirForToken(token)
	if !ok {
		return false
	}
	_, pjDir, err := canonicalProjectRoot(dir)
	if err != nil {
		return false
	}
	return canonicalProjectDir(pjDir) == canon
}

// canonicalProjectRoot resolves a caller-supplied dir against the Host cwd,
// then canonicalizes the project root for all subsequent Store/token paths.
func canonicalProjectRoot(dir string) (root, pjDir string, err error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	pjDir, err = project.FindProjectRoot(dir)
	if err != nil {
		return "", "", err
	}
	pjDir = canonicalProjectDir(pjDir)
	return filepath.Dir(pjDir), pjDir, nil
}

func (s *stack) authorizeRunProject(token, id string) bool {
	canon, ok := s.projectDirForToken(token)
	if !ok {
		return false
	}
	rec, err := s.getRun(id)
	if err != nil {
		return false
	}
	return canonicalProjectDir(rec.ProjectRoot) == canonicalProjectDir(filepath.Dir(canon))
}
