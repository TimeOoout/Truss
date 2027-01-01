// 本文件（workflow.go）：项目工作流入口的宿主适配：项目解析/admission/runtime 分发与 builtin 注册。
//
// 职责：加载项目规格与 workflow，校验项目、按项目插件引用找到已安装实例，接到 scheduler.Call，
// 单次 run 执行（run 记录、插件调用、decision、journal 采集）委托 internal/services/runhost。
//
// truss: v2.7.10-alpha

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/contract/manifest"
	"github.com/TimeOoout/truss/internal/services/pluginconfig"
	"github.com/TimeOoout/truss/internal/services/runhost"
	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
)

// runProject 执行默认 workflow（兼容旧调用方）。
func (s *stack) runProject(ctx context.Context, dir string) (any, error) {
	return s.runProjectWorkflow(ctx, dir, "")
}

// runProjectWorkflow 执行项目工作流；workflowID 为空时按默认/唯一 workflow 选择。
func (s *stack) runProjectWorkflow(ctx context.Context, dir, workflowID string) (any, error) {
	start := dir
	if start == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		start = cwd
	}
	pjDir, err := project.FindProjectRoot(start)
	if err != nil {
		return nil, err
	}
	rep := project.CheckProjectDir(pjDir)
	if !rep.OK {
		return nil, fmt.Errorf("project check 失败: %v", rep.Violations)
	}
	rawSpec, err := os.ReadFile(filepath.Join(pjDir, "project.json"))
	if err != nil {
		return nil, err
	}
	wf, rawDag, err := project.ReadWorkflow(pjDir, workflowID)
	if err != nil {
		return nil, err
	}
	spec, _ := project.ParseProjectSpec(rawSpec)
	dag, _ := project.ParseWorkflowDAG(rawDag)
	if spec == nil || dag == nil {
		return nil, fmt.Errorf("项目规格/工作流解析失败")
	}
	preparedInputs, ierr := workflow.PrepareInputs(dag, httpapi.RunInputsFromContext(ctx))
	if ierr != nil {
		return nil, ierr
	}
	ctx = httpapi.WithRunInputs(ctx, preparedInputs)
	var admissionPC *projectContext
	if s.ownContext == nil {
		pc, perr := s.ensureProjectContext(pjDir, spec)
		if perr != nil {
			return nil, fmt.Errorf("加载项目上下文失败: %w", perr)
		}
		pc.ActMu.Lock()
		// 注销与 run 准入互斥：若 ensure 之后、拿到 ActMu 之前项目已被注销，拒绝该次准入，
		// 避免已摘除注册/失效 token 的上下文继续执行；重新执行会按需重新注册。
		if !s.projectReg().Current(pc) {
			pc.ActMu.Unlock()
			return nil, fmt.Errorf("项目已注销（%s）；请重新执行以重新注册", pc.ID)
		}
		if err := s.checkRoundRunAdmission(ctx, filepath.Dir(pjDir), wf.ID); err != nil {
			pc.ActMu.Unlock()
			return nil, err
		}
		pc.PendingRuns++
		pc.ActMu.Unlock()
		admissionPC = pc
		defer func() {
			pc.ActMu.Lock()
			pc.PendingRuns--
			pc.ActMu.Unlock()
		}()
	} else if err := s.checkRoundRunAdmission(ctx, filepath.Dir(pjDir), wf.ID); err != nil {
		return nil, err
	}
	projectCtx := s.ownContext
	if projectCtx == nil {
		projectCtx = admissionPC
		// CR-238：所有路径（含 builtin-only）都按项目串行；跨项目由独立 runtime 并发。
		if err := lockProjectRunMu(ctx, projectCtx); err != nil {
			return nil, err
		}
		defer projectCtx.RunMu.Unlock()
		s.refreshProjectSpecIfChanged(projectCtx, spec)
		// 无插件依赖的 workflow 用 fork runtime 并发。
		if !runhost.WorkflowUsesPlugins(spec, dag) {
			return s.runBuiltinOnlyWorkflow(ctx, pjDir, spec, dag, projectCtx)
		}
		// 有插件依赖：进入项目级 runtime（每个项目一个 scheduler/host/tokens/runMu），跨项目可并发。
		rt, rerr := s.projectRuntime(ctx, projectCtx)
		if rerr != nil {
			return nil, rerr
		}
		return rt.runProjectWorkflow(ctx, dir, workflowID)
	}
	s.runMu.Lock()
	defer s.runMu.Unlock()
	installed := []*manifest.Manifest{}
	for _, rec := range s.reg.List() {
		m, _, perr := manifest.Parse(rec.Manifest)
		if perr == nil && m != nil {
			installed = append(installed, m)
		}
	}
	if vs := project.CheckActivationAt(spec, dag, installed, wf.Path); len(vs) > 0 {
		return nil, fmt.Errorf("项目激活检查失败: %v", vs)
	}
	ids := map[string]string{}
	for id, ref := range spec.Plugins {
		found := ""
		for _, m := range installed {
			if strings.EqualFold(pluginconfig.PluginID(m), id) && m.Declared.Version == ref.Version {
				found = manifest.NodeIDFor(m)
				break
			}
		}
		if found == "" {
			return nil, fmt.Errorf("项目插件 %s@%s 未安装或版本不匹配", id, ref.Version)
		}
		ids[id] = found
	}
	if h := s.hostNow(); h != nil {
		h.ResetUsage("")
	}
	res, err := s.runHost(false).Run(ctx, pjDir, spec, dag, ids)
	if err != nil {
		return res, err
	}
	return res, nil
}

// lockProjectRunMu is the context-cancellable project serialization lock used
// by runs (including async starting placeholders waiting behind another run).
func lockProjectRunMu(ctx context.Context, pc *projectContext) error {
	for {
		if pc.RunMu.TryLock() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// maintainRunsCache 在 run 启动段清理旧缓存；preserve 使用宿主级活动 run 注册表，
// 覆盖主栈/项目 runtime/builtin fork 的全部活动 run（CR-233）。
func (s *stack) maintainRunsCache(spec *project.ProjectSpec, projectRoot string) {
	if spec == nil || spec.RunsCacheMaxBytes <= 0 || s.runsRoot() == "" {
		return
	}
	preserve := s.preserveRunIDs()
	if s.dataDir != "" {
		if store, err := round.OpenStore(projectRoot, s.dataDir); err == nil {
			if st, serr := store.State(); serr == nil && st.Round != nil && st.Round.Status == "started" {
				if j, jerr := store.Journal(st.Round.ID); jerr == nil {
					for _, id := range j.RunIDs {
						preserve[id] = true
					}
				}
			}
		}
	}
	if _, _, cerr := runstore.CleanRunCache(s.runsRoot(), spec.RunsCacheMaxBytes, preserve); cerr != nil && s.logf != nil {
		s.logf("runs.cache.cleanup.failed", map[string]any{"error": cerr.Error()})
	}
}
