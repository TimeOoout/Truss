// 本文件（runhost_adapter.go）：app 对 internal/services/runhost 的装配端口（scheduler/run 注册/journal/builtins）。
//
// runhost 持有执行管线；这里把 stack 的活动 run 注册、审批撤销、scheduler 调用与
// builtin 表显式注入，供主 runtime 与 builtin-only fork 共用同一条执行路径。
//
// truss: v2.7.12-alpha

package app

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/services/archcheck"
	"github.com/TimeOoout/truss/internal/services/devbuiltins"
	"github.com/TimeOoout/truss/internal/services/modecheck"
	"github.com/TimeOoout/truss/internal/services/plugincheck"
	"github.com/TimeOoout/truss/internal/services/processgate"
	"github.com/TimeOoout/truss/internal/services/runhost"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workflow"
	"github.com/TimeOoout/truss/twc/workspace"
)

// hostBuiltins merges the workflow builtin tables owned by services layers. Keeping the
// aggregation in app avoids new same-layer services->services edges under the 0094 layering gate.
func hostBuiltins() map[string]workflow.Builtin {
	tasks := devbuiltins.Builtins()
	for _, group := range []map[string]workflow.Builtin{
		archcheck.Builtins(),
		plugincheck.Builtins(),
		modecheck.Builtins(),
		processgate.Builtins(),
	} {
		for name, fn := range group {
			tasks[name] = fn
		}
	}
	return tasks
}

func (s *stack) runHost(strictFinalSave bool) *runhost.Service {
	return &runhost.Service{
		DataDir:  s.dataDir,
		Store:    s.runStore(),
		Builtins: hostBuiltins,
		Inputs:   httpapi.RunInputsFromContext,
		NewRunID: workspace.NewRunID,
		CallPlugin: func(ctx context.Context, instanceID, tool string, input json.RawMessage) (json.RawMessage, error) {
			sched := s.schedNow()
			if sched == nil {
				return nil, fmt.Errorf("调度器未就绪")
			}
			return sched.Call(ctx, instanceID, tool, input)
		},
		OpenPlugin: func(ctx context.Context, instanceID string) error {
			if sched := s.schedNow(); sched != nil {
				return sched.Open(ctx, instanceID)
			}
			return nil
		},
		RegisterRun: s.registerRun,
		UnregisterRun: func(runID string) {
			_ = s.unregisterRun(runID)
			if mgr := s.approvalManager(); mgr != nil {
				mgr.RevokeRun(runID)
			}
		},
		RegisterCancel:   s.registerRunCancel,
		UnregisterCancel: s.unregisterRunCancel,
		MaintainCache:    s.maintainRunsCache,
		RunWorkflow:      s.runProjectWorkflow,
		StrictFinalSave:  strictFinalSave,
	}
}

// runBuiltinOnlyWorkflow runs a builtin-only workflow on a project fork stack.
func (s *stack) runBuiltinOnlyWorkflow(ctx context.Context, pjDir string, spec *project.ProjectSpec, dag *project.WorkflowDAG, pc *projectContext) (any, error) {
	rt := s.forkForProject(pc)
	res, err := rt.runHost(true).Run(ctx, pjDir, spec, dag, map[string]string{})
	if err != nil {
		return res, err
	}
	return res, nil
}
