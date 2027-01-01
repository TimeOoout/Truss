// 本文件（run.go）：单次 workflow 执行管线（run 记录、插件调用、builtin、decision、journal 采集）。
//
// runhost.Service 的依赖全部显式注入：runstore、scheduler/插件调用、活动 run 注册/注销、
// round journal 采集（经 dataDir）、builtin 任务表、clock/ID 与输入提取；不持有 app stack。
//
// truss: v2.7.10-alpha
package runhost

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workflow"
	"github.com/TimeOoout/truss/twc/workspace"
)

// Service 是一次 run 执行所需的显式依赖集合。
type Service struct {
	DataDir  string
	Store    runstore.Store
	Builtins func() map[string]workflow.Builtin
	Inputs   func(context.Context) map[string]json.RawMessage
	NewRunID func() string
	Now      func() time.Time

	RegisterRun      func(runID, projectRoot, runDir string) error
	UnregisterRun    func(runID string)
	RegisterCancel   func(runID string, cancel context.CancelFunc)
	UnregisterCancel func(runID string)
	OpenPlugin       func(ctx context.Context, instanceID string) error
	CallPlugin       func(ctx context.Context, instanceID, tool string, input json.RawMessage) (json.RawMessage, error)
	MaintainCache    func(spec *project.ProjectSpec, projectRoot string)
	RunWorkflow      func(ctx context.Context, dir, workflowID string) (any, error)
	StrictFinalSave  bool
}

// Validate checks the required host wiring before a run starts.
func (s *Service) Validate() error {
	if s == nil {
		return fmt.Errorf("runhost: Service 为空")
	}
	if strings.TrimSpace(s.DataDir) == "" {
		return fmt.Errorf("runhost: Service.DataDir 未设置")
	}
	if strings.TrimSpace(s.Store.RunsDir) == "" {
		return fmt.Errorf("runhost: Service.Store.RunsDir 未设置")
	}
	return nil
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) newRunID() string {
	if s.NewRunID != nil {
		return s.NewRunID()
	}
	return workspace.NewRunID()
}

func (s *Service) inputs(ctx context.Context) map[string]json.RawMessage {
	if s.Inputs == nil {
		return nil
	}
	return s.Inputs(ctx)
}

type pluginCaller struct {
	ids  map[string]string
	call func(ctx context.Context, instanceID, tool string, input json.RawMessage) (json.RawMessage, error)
}

func (c *pluginCaller) Call(ctx context.Context, plugin, tool string, input json.RawMessage) (json.RawMessage, error) {
	id, ok := c.ids[plugin]
	if !ok {
		return nil, fmt.Errorf("项目引用的插件 %q 未安装或版本不匹配", plugin)
	}
	if c.call == nil {
		return nil, fmt.Errorf("调度器未就绪")
	}
	return c.call(ctx, id, tool, input)
}

// WorkflowUsesPlugins reports whether a workflow needs the project plugin runtime.
func WorkflowUsesPlugins(spec *project.ProjectSpec, dag *project.WorkflowDAG) bool {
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

// Run executes one already-admitted workflow on the runtime stack represented by Service.
func (s *Service) Run(ctx context.Context, pjDir string, spec *project.ProjectSpec, dag *project.WorkflowDAG, ids map[string]string) (workflow.Result, error) {
	if err := s.Validate(); err != nil {
		return workflow.Result{}, err
	}
	root := filepath.Dir(pjDir)
	runID := ForcedRunIDFromContext(ctx)
	if runID == "" {
		runID = s.newRunID()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if s.RegisterCancel != nil {
		s.RegisterCancel(runID, cancel)
		if s.UnregisterCancel != nil {
			defer s.UnregisterCancel(runID)
		}
	}
	runDir, err := runstore.EnsureRunDir(s.Store.RunsDir, runID)
	if err != nil {
		return workflow.Result{}, err
	}
	regErr := error(nil)
	if s.RegisterRun != nil {
		regErr = s.RegisterRun(runID, root, runDir)
	}
	defer func() {
		if s.UnregisterRun != nil {
			s.UnregisterRun(runID)
		}
	}()
	rec := runstore.Record{RunID: runID, RoundID: ActiveRoundID(s.DataDir, root), ProjectRoot: root, Status: "running", StartedAt: s.now().UTC(), Inputs: s.inputs(ctx)}
	if regErr != nil {
		// A run that cannot be registered in the active round's journal cannot
		// safely execute: later decisions/checks would fail validation or rewrite
		// an already-successful run to failed (CR-370). Fail fast and persist the
		// failed record; the deferred unregister cleans up any partial registration.
		fin := s.now().UTC()
		rec.Status = "failed"
		rec.FinishedAt = &fin
		rec.Error = fmt.Sprintf("RoundJournal 登记 run 失败: %v", regErr)
		_ = s.Store.Save(rec)
		return workflow.Result{}, fmt.Errorf("RoundJournal 登记 run 失败: %w", regErr)
	}
	interactor := &Interactor{DataDir: s.DataDir, Store: s.Store, Record: &rec, RunDir: runDir}
	_ = s.Store.Save(rec)
	if s.MaintainCache != nil {
		s.MaintainCache(spec, root)
	}
	if s.OpenPlugin != nil {
		for id, instID := range ids {
			if instID == "" {
				continue
			}
			if err := s.OpenPlugin(ctx, instID); err != nil {
				fin := s.now().UTC()
				rec.FinishedAt = &fin
				rec.Status = "failed"
				rec.Error = fmt.Sprintf("打开项目插件 %s 失败: %v", id, err)
				_ = s.Store.Save(rec)
				return workflow.Result{}, fmt.Errorf("打开项目插件 %s 失败: %w", id, err)
			}
		}
	}
	var builtins map[string]workflow.Builtin
	if s.Builtins != nil {
		builtins = s.Builtins()
	}
	res, err := workflow.Run(ctx, dag, workflow.Options{
		ProjectRoot: root,
		RunDir:      runDir,
		DataDir:     s.DataDir,
		RunID:       runID,
		Caller:      &pluginCaller{ids: ids, call: s.CallPlugin},
		Interactor:  interactor,
		Builtins:    builtins,
		Inputs:      s.inputs(ctx),
	})
	if res.RunDir != runDir {
		dirErr := fmt.Errorf("runhost: workflow.Result.RunDir=%q 与创建的运行目录 %q 不一致", res.RunDir, runDir)
		if err == nil {
			err = dirErr
		} else {
			err = fmt.Errorf("%w（%v）", err, dirErr)
		}
	}
	fin := s.now().UTC()
	rec.FinishedAt = &fin
	if err != nil {
		rec.Status = "failed"
		rec.Error = err.Error()
	} else if res.HasFailedStep() {
		// CR-387：onFailure=skip 的节点失败不中断 run，但顶层不能记为干净成功。
		rec.Status = runstore.StatusSucceededWithSkips
	} else {
		rec.Status = "succeeded"
	}
	rr := res
	rec.Result = &rr
	if serr := s.Store.Save(rec); serr != nil && err == nil && s.StrictFinalSave {
		return res, fmt.Errorf("保存运行记录失败: %w", serr)
	}
	if jerr := RecordWorkflowChecks(s.DataDir, root, runID, dag, res); jerr != nil && err == nil {
		err = fmt.Errorf("记录 journal checks 失败: %w", jerr)
		rec.Status = "failed"
		rec.Error = err.Error()
		_ = s.Store.Save(rec)
	}
	if err != nil {
		return res, err
	}
	return res, nil
}
