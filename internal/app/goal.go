// 本文件（goal.go）：app 的 goal action 适配器与 runtime 端口接线。
//
// 领域状态机、持久化、预算/快照/验收逻辑都在 internal/services/goalservice；这里只负责
// 项目解析、GoalMu/ActMu 调用顺序，以及把 round/run/activity 适配给 goalservice 端口。
//
// truss: v2.7.10-alpha
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/services/goalservice"
	"github.com/TimeOoout/truss/internal/services/runhost"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workspace"
)

// 以下别名保留 app/插件侧既有 Goal 类型名；JSON 格式和字段不变。
type GoalBudget = goalservice.GoalBudget
type GoalStageSpec = goalservice.GoalStageSpec
type GoalStage = goalservice.GoalStage
type GoalState = goalservice.GoalState

func (s *stack) goalPath(pc *projectContext, id string) string {
	return goalservice.NewStore(s.dataDir, pc.ID).Path(id)
}

func (s *stack) goalService(pc *projectContext) *goalservice.Service {
	return &goalservice.Service{
		Store:       goalservice.NewStore(s.dataDir, pc.ID),
		ProjectRoot: pc.Root,
		ProjectDir:  pc.PjDir,
		ActLock:     &pc.ActMu,
		StartRound: func(workflow, node, ownerSessionID string) (goalservice.RoundRef, error) {
			rr, err := s.roundStartLocked(pc, workflow, node, ownerSessionID)
			if err != nil {
				return goalservice.RoundRef{}, err
			}
			return goalservice.RoundRef{ID: rr.Round.ID, Fencing: rr.Round.FencingToken}, nil
		},
		FinishRound: func(req goalservice.FinishRoundRequest) error {
			_, err := s.roundFinishLocked(pc, req.RoundID, req.Outcome, req.Summary, req.Fencing, round.Handoff{OpenQuestions: req.OpenQuestions})
			return err
		},
		RunStage: func(ctx context.Context, req goalservice.RunStageRequest) goalservice.StageRunResult {
			runID := workspace.NewRunID()
			rctx := runhost.WithForcedRunID(ctx, runID)
			rctx = httpapi.WithRoundCredentials(rctx, httpapi.RoundCredentials{RoundID: req.RoundID, Fencing: req.Fencing, Workflow: req.WorkflowID})
			_, runErr := s.runProjectWorkflow(rctx, pc.Root, req.WorkflowID)
			rec, recErr := s.getRun(runID)
			return goalservice.StageRunResult{RunID: runID, Record: rec, RecordErr: recErr, RunErr: runErr}
		},
		PublishActivity: func() { s.publishActivityForRoot(pc.Root) },
	}
}

func (s *stack) projectGoalAction(ctx context.Context, action string, payload map[string]any) (any, error) {
	dir := mapString(payload, "dir")
	if dir == "" {
		dir = "."
	}
	pjDir, err := project.FindProjectRoot(dir)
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
	pc, err := s.ensureProjectContext(pjDir, spec)
	if err != nil {
		return nil, err
	}
	// CR-328: all Goal actions (including the long-running check that releases ActMu while
	// executing the workflow) are single-flight per project.
	pc.GoalMu.Lock()
	defer pc.GoalMu.Unlock()
	svc := s.goalService(pc)
	if action == "check" {
		return svc.Check(ctx)
	}
	pc.ActMu.Lock()
	defer pc.ActMu.Unlock()
	active, _, err := svc.Store.Active()
	if err != nil {
		return nil, err
	}
	switch action {
	case "start":
		return svc.Start(payload)
	case "status":
		if active == nil {
			return map[string]any{"active": false}, nil
		}
		return map[string]any{"active": true, "goal": active}, nil
	case "context", "next":
		return goalservice.GoalContext(active), nil
	case "finish", "abort":
		if active == nil {
			return nil, fmt.Errorf("没有 active goal")
		}
		out := mapString(payload, "outcome")
		if action == "abort" {
			out = "aborted"
		}
		return svc.Finish(active, out, mapString(payload, "reason"))
	}
	return nil, fmt.Errorf("未知 goal action %q", action)
}
