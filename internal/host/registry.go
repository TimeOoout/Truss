// 本文件（registry.go）：Host 项目上下文注册表、项目 token 生命周期与项目审批/准入辅助。
//
// Registry 只保存 ProjectContext 指针与 token → canonical truss.project 目录映射；
// 调用方读 map 时持有 Lock，项目 runtime 等 app 领域状态仍由泛型 T 承载。
//
// truss: v2.5.8-alpha

package host

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"

	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/twc/project"
)

// ProjectRegistry 是 Host 的项目上下文/token 注册表。
type ProjectRegistry[T any] struct {
	mu       sync.Mutex
	projects map[string]*ProjectContext[T]
	tokens   map[string]string
}

// NewProjectRegistry creates an empty project registry.
func NewProjectRegistry[T any]() *ProjectRegistry[T] {
	return &ProjectRegistry[T]{}
}

// Lock guards ProjectsLocked/TokensLocked access. Callers must not retain the lock across runtime builds.
func (r *ProjectRegistry[T]) Lock() { r.mu.Lock() }

// Unlock releases Lock.
func (r *ProjectRegistry[T]) Unlock() { r.mu.Unlock() }

// ProjectsLocked returns the canonical pjDir → context map; caller must hold Lock.
func (r *ProjectRegistry[T]) ProjectsLocked() map[string]*ProjectContext[T] {
	if r.projects == nil {
		r.projects = map[string]*ProjectContext[T]{}
	}
	return r.projects
}

// TokensLocked returns the token → canonical pjDir map; caller must hold Lock.
func (r *ProjectRegistry[T]) TokensLocked() map[string]string {
	if r.tokens == nil {
		r.tokens = map[string]string{}
	}
	return r.tokens
}

// Ensure creates or reuses the project context for a parsed pjDir/spec.
func (r *ProjectRegistry[T]) Ensure(pjDir string, spec *project.ProjectSpec, dataDir string, logf func(string, map[string]any)) (*ProjectContext[T], error) {
	canon := CanonicalProjectDir(pjDir)
	r.mu.Lock()
	defer r.mu.Unlock()
	projects := r.ProjectsLocked()
	tokens := r.TokensLocked()
	if ctx := projects[canon]; ctx != nil {
		return ctx, nil
	}
	token, err := NewToken()
	if err != nil {
		return nil, fmt.Errorf("生成项目 token 失败: %w", err)
	}
	root := filepath.Dir(canon)
	id := ProjectIDFor(canon)
	ctx := NewProjectContext[T](canon, spec, token, NewProjectApprovalManager(root, id, spec, logf))
	if dataDir != "" {
		if err := WriteProjectRegistration(dataDir, ctx.ID, ctx.Token, ctx.Root); err != nil {
			return nil, err
		}
	}
	projects[canon] = ctx
	tokens[token] = canon
	return ctx, nil
}

// RefreshSpecIfChanged updates a context spec and bumps runtime generation.
// Caller must hold pc.RunMu exclusively (projectRuntime/settings refresh path).
func (r *ProjectRegistry[T]) RefreshSpecIfChanged(pc *ProjectContext[T], spec *project.ProjectSpec) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if reflect.DeepEqual(pc.Spec, spec) {
		return
	}
	pc.Spec = spec
	pc.RuntimeGen++
}

func loadProjectSpec(dir string) (pjDir string, spec *project.ProjectSpec, err error) {
	start := strings.TrimSpace(dir)
	if start == "" {
		start = "."
	}
	pjDir, err = project.FindProjectRoot(start)
	if err != nil {
		return "", nil, err
	}
	raw, err := os.ReadFile(filepath.Join(pjDir, "project.json"))
	if err != nil {
		return "", nil, err
	}
	spec, vs := project.ParseProjectSpec(raw)
	if spec == nil {
		return "", nil, fmt.Errorf("项目规格解析失败: %v", vs)
	}
	for _, v := range vs {
		if v.Severity == project.SeverityError {
			return "", nil, fmt.Errorf("项目规格有错误: %s %s", v.RuleID, v.Message)
		}
	}
	return pjDir, spec, nil
}

// EnsureApprovals prepares a project's approval manager; replaces it only when no run holds RunMu.
func (r *ProjectRegistry[T]) EnsureApprovals(dir, dataDir string, logf func(string, map[string]any)) (*capability.ApprovalManager, error) {
	pjDir, spec, err := loadProjectSpec(dir)
	if err != nil {
		return nil, err
	}
	ctx, err := r.Ensure(pjDir, spec, dataDir, logf)
	if err != nil {
		return nil, err
	}
	// 仅在无 active run 时替换 ApprovalManager，避免中断正在等待的审批（CR-279）。
	if ctx.RunMu.TryLock() {
		r.RefreshSpecIfChanged(ctx, spec)
		r.mu.Lock()
		if !ApprovalManagerMatches(ctx.Spec, ctx.Approvals) {
			ctx.Approvals = NewProjectApprovalManager(ctx.Root, ctx.ID, ctx.Spec, logf)
		}
		mgr := ctx.Approvals
		r.mu.Unlock()
		ctx.RunMu.Unlock()
		return mgr, nil
	}
	r.mu.Lock()
	mgr := ctx.Approvals
	r.mu.Unlock()
	return mgr, nil
}

// ProjectDirForToken looks up the canonical pjDir bound to a project token.
func (r *ProjectRegistry[T]) ProjectDirForToken(token string) (string, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	dir, ok := r.TokensLocked()[token]
	return dir, ok
}

// EnsureTokenForDir is the admin-only host ensure: create/reuse the context and return project token info.
func (r *ProjectRegistry[T]) EnsureTokenForDir(dir, dataDir string, logf func(string, map[string]any)) (map[string]any, error) {
	pjDir, spec, err := loadProjectSpec(dir)
	if err != nil {
		return nil, err
	}
	pc, err := r.Ensure(pjDir, spec, dataDir, logf)
	if err != nil {
		return nil, err
	}
	return map[string]any{"projectId": pc.ID, "token": pc.Token, "root": pc.Root, "pjDir": pc.PjDir}, nil
}

// AuthorizeProjectRun checks that token belongs to the canonical project dir requested.
func (r *ProjectRegistry[T]) AuthorizeProjectRun(token, dir string) bool {
	canon, ok := r.ProjectDirForToken(token)
	if !ok {
		return false
	}
	_, pjDir, err := CanonicalProjectRoot(dir)
	if err != nil {
		return false
	}
	return CanonicalProjectDir(pjDir) == canon
}

// AuthorizeRunProject checks that token belongs to a project containing the run record's root.
func (r *ProjectRegistry[T]) AuthorizeRunProject(token, id string, getRunRoot func(string) (string, error)) bool {
	canon, ok := r.ProjectDirForToken(token)
	if !ok {
		return false
	}
	runRoot, err := getRunRoot(id)
	if err != nil {
		return false
	}
	return CanonicalProjectDir(runRoot) == CanonicalProjectDir(filepath.Dir(canon))
}
