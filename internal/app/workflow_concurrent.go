// 本文件（workflow_concurrent.go）：M35 并发 run 第一切片 —— builtin-only workflow 使用独立 run runtime，不共享可变项目上下文。
//
// 插件 workflow 仍由 runMu 串行，直到插件能力上下文可逐 run 路由。builtin-only 运行在 fork 的 runtime 上
// 使用自己的 workspaceShared/approvals/run记录，不写 global s.ws/s.proj/s.projectRoot。
//
// truss: v2.5.5-alpha
package app

import (
	"context"
	"fmt"
	"time"

	"github.com/TimeOoout/truss/internal/httpapi"
	"github.com/TimeOoout/truss/internal/runstore"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workflow"
	"github.com/TimeOoout/truss/twc/workspace"
)

func workflowUsesPlugins(spec *project.ProjectSpec, dag *project.WorkflowDAG) bool {
	if spec != nil && len(spec.Plugins) > 0 {
		return true
	}
	if dag != nil {
		for _, n := range dag.Nodes {
			if n.Plugin != "" {
				return true
			}
		}
	}
	return false
}

func (s *stack) forkForProject(ctx *projectContext) *stack {
	rt := newStack(s.reg, s.hostAddr, s.logf)
	if s.root != nil {
		rt.root = s.root
	} else {
		rt.root = s
	}
	rt.dataDir = s.dataDir
	rt.ownContext = ctx
	if s.dataDir != "" {
		rt.runsDir = runstore.ProjectRunsDir(s.dataDir, ctx.ID)
	}
	rt.toolchainRoot = s.toolchainRoot
	rt.idleTimeout = s.idleTimeout
	rt.newRuntime = s.newRuntime
	return rt
}

// runBuiltinOnlyWorkflow 在 fork 的 stack 上跑无插件/无项目插件依赖的 workflow；可由多个项目并发调用。
func (s *stack) runBuiltinOnlyWorkflow(ctx context.Context, pjDir string, spec *project.ProjectSpec, dag *project.WorkflowDAG, pc *projectContext) (any, error) {
	rt := s.forkForProject(pc)
	wsRoot := ""
	runID := forcedRunIDFromContext(ctx)
	if runID == "" {
		runID = workspace.NewRunID()
	}
	runDir := ""
	if rt.runsDir != "" {
		var err error
		runDir, err = runstore.EnsureRunDir(rt.runsDir, runID)
		if err != nil {
			return nil, err
		}
	} else if wsRoot != "" {
		var err error
		runDir, err = workspace.NewRunDir(wsRoot, runID)
		if err != nil {
			return nil, err
		}
	}
	regErr := rt.registerRun(runID, pc.Root, runDir)
	defer func() {
		rt.unregisterRun(runID)
		pc.Approvals.RevokeRun(runID)
	}()
	rec := RunRecord{RunID: runID, RoundID: rt.activeRoundID(pc.Root), ProjectRoot: pc.Root, Status: "running", StartedAt: time.Now().UTC(), Inputs: httpapi.RunInputsFromContext(ctx)}
	if regErr != nil {
		rec.Error = fmt.Sprintf("RoundJournal 登记 run 失败: %v", regErr)
	}
	interactor := &hostInteractor{st: rt, rec: &rec, runDir: runDir}
	_ = rt.saveRun(rec)
	rt.maintainRunsCache(spec, pc.Root)
	res, err := workflow.Run(ctx, dag, workflow.Options{
		ProjectRoot:   pc.Root,
		WorkspaceRoot: wsRoot,
		DataDir:       rt.dataDir,
		RunID:         runID,
		Caller:        &stackCaller{st: rt, ids: map[string]string{}},
		Interactor:    interactor,
		Builtins:      builtinTasks(),
		Inputs:        httpapi.RunInputsFromContext(ctx),
	})
	fin := time.Now().UTC()
	rec.FinishedAt = &fin
	if err != nil {
		rec.Status = "failed"
		rec.Error = err.Error()
	} else {
		rec.Status = "succeeded"
	}
	rr := res
	rec.Result = &rr
	if serr := rt.saveRun(rec); serr != nil && err == nil {
		return res, fmt.Errorf("保存运行记录失败: %w", serr)
	}
	if jerr := rt.recordWorkflowChecks(pc.Root, runID, dag, res); jerr != nil && err == nil {
		err = fmt.Errorf("记录 journal checks 失败: %w", jerr)
		rec.Status = "failed"
		rec.Error = err.Error()
		_ = rt.saveRun(rec)
	}
	if err != nil {
		return res, err
	}
	return res, nil
}
