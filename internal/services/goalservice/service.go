// 本文件（service.go）：goal 状态机服务：Start / Finish / Check 及阶段推进。
//
// 通过函数端口调用 round/run/activity，不持有 app stack 或 projectContext；
// 调用方负责 GoalMu，ActLock 用于 Check 内读取/更新状态的互斥。
//
// truss: v2.7.10-alpha

package goalservice

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/project"
)

// RoundRef 是 goalservice 对 round start 结果的最小视图。
type RoundRef struct {
	ID      string
	Fencing uint64
}

// FinishRoundRequest 是一次阶段 round 落定的请求。
type FinishRoundRequest struct {
	RoundID       string
	Fencing       uint64
	Outcome       string
	Summary       string
	OpenQuestions []string
}

// RunStageRequest 是执行一次阶段 workflow 的请求。
type RunStageRequest struct {
	WorkflowID string
	RoundID    string
	Fencing    uint64
}

// StageRunResult 是 RunStage 端口返回的结果；RunErr/RecordErr 保留原语义。
type StageRunResult struct {
	RunID     string
	Record    runstore.Record
	RecordErr error
	RunErr    error
}

// Service 是一次项目 goal 操作的依赖集合。
type Service struct {
	Store           *Store
	ProjectRoot     string
	ProjectDir      string
	ActLock         sync.Locker
	StartRound      func(workflow, node, ownerSessionID string) (RoundRef, error)
	FinishRound     func(FinishRoundRequest) error
	RunStage        func(context.Context, RunStageRequest) StageRunResult
	PublishActivity func()
}

func (svc *Service) Start(payload map[string]any) (*GoalState, error) {
	if active, _, err := svc.Store.Active(); err != nil {
		return nil, err
	} else if active != nil {
		return nil, fmt.Errorf("项目已有 active goal %s；先 finish/abort", active.ID)
	}
	var req struct {
		Goal        string          `json:"goal"`
		Inputs      []string        `json:"inputs"`
		Outputs     []string        `json:"outputs"`
		Acceptance  []string        `json:"acceptance"`
		Constraints []string        `json:"constraints"`
		Budget      *GoalBudget     `json:"budget"`
		Stages      []GoalStageSpec `json:"stages"`
		Template    string          `json:"template"`
		Workflow    string          `json:"workflow"`
		SessionID   string          `json:"sessionId"`
	}
	raw, _ := json.Marshal(payload)
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, fmt.Errorf("goal 参数非法: %w", err)
	}
	if strings.TrimSpace(req.Goal) == "" {
		return nil, fmt.Errorf("goal 不能为空")
	}
	if len(req.Stages) == 0 && strings.TrimSpace(req.Template) != "" {
		seenTpl := map[string]bool{}
		for _, part := range strings.Split(req.Template, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			stage, terr := GoalTemplateStage(part, req.Workflow)
			if terr != nil {
				return nil, terr
			}
			if seenTpl[stage.ID] {
				return nil, fmt.Errorf("goal template 重复: %s", stage.ID)
			}
			seenTpl[stage.ID] = true
			req.Stages = append(req.Stages, stage)
		}
	}
	if len(req.Stages) == 0 {
		return nil, fmt.Errorf("goal 至少需要一个 stage")
	}
	budget := GoalBudget{MaxRounds: 15, MaxRetriesPerRound: 3, TimeBudgetMinutes: 240}
	if req.Budget != nil {
		if req.Budget.MaxRounds > 0 {
			budget.MaxRounds = req.Budget.MaxRounds
		}
		if req.Budget.MaxRetriesPerRound > 0 {
			budget.MaxRetriesPerRound = req.Budget.MaxRetriesPerRound
		}
		if req.Budget.TimeBudgetMinutes > 0 {
			budget.TimeBudgetMinutes = req.Budget.TimeBudgetMinutes
		}
	}
	now := time.Now().UTC()
	g := &GoalState{SchemaVersion: "twc-goal/v1", ID: newGoalID(), Goal: req.Goal, ProjectRoot: svc.ProjectRoot, Inputs: req.Inputs, Outputs: req.Outputs, Acceptance: req.Acceptance, Constraints: req.Constraints, Budget: budget, OwnerSessionID: strings.TrimSpace(req.SessionID), Status: "running", CreatedAt: now, UpdatedAt: now, DeadlineAt: now.Add(time.Duration(budget.TimeBudgetMinutes) * time.Minute)}
	seen := map[string]bool{}
	for _, sp := range req.Stages {
		st, err := ValidateGoalStage(svc.ProjectDir, sp)
		if err != nil {
			return nil, err
		}
		if seen[st.ID] {
			return nil, fmt.Errorf("goal stage id 重复: %s", st.ID)
		}
		seen[st.ID] = true
		g.Stages = append(g.Stages, st)
	}
	progressDigest, derr := GoalProjectDigest(svc.ProjectRoot)
	if derr != nil {
		return nil, fmt.Errorf("计算 goal 项目摘要失败: %w", derr)
	}
	g.Stages[0].Status = "running"
	if node := g.Stages[0].RoundNode; node != "" {
		rr, rerr := svc.StartRound(g.Stages[0].WorkflowID, node, g.OwnerSessionID)
		if rerr != nil {
			return nil, fmt.Errorf("自动开始阶段 round 失败: %w", rerr)
		}
		g.Stages[0].RoundID = rr.ID
		g.Stages[0].RoundFencing = rr.Fencing
		g.Stages[0].RoundIDs = append(g.Stages[0].RoundIDs, rr.ID)
		g.Stages[0].Attempts = 1
		g.TotalRounds = 1
	}
	g.ProgressDigest = progressDigest
	if err := svc.Store.Save(g); err != nil {
		// CR-332: 写 goal 失败时回滚已启动的 round，避免孤儿 active round。
		if g.Stages[0].RoundID != "" {
			_ = svc.FinishRound(FinishRoundRequest{RoundID: g.Stages[0].RoundID, Fencing: g.Stages[0].RoundFencing, Outcome: "failed", Summary: "goal 创建失败回滚", OpenQuestions: []string{"goal write failed"}})
		}
		return nil, err
	}
	return g, nil
}

// Finish sets a terminal outcome for a goal and closes its current stage round.
func (svc *Service) Finish(g *GoalState, outcome, reason string) (*GoalState, error) {
	if outcome == "" {
		outcome = "done"
	}
	switch outcome {
	case "done", "failed", "aborted":
	default:
		return nil, fmt.Errorf("goal finish outcome 只能是 done/failed/aborted")
	}
	g.Status = outcome
	g.FinishReason = reason
	if g.FinishReason == "" {
		g.FinishReason = "goal " + outcome
	}
	if cerr := svc.closeGoalStageRoundLocked(g, g.FinishReason); cerr != nil {
		return nil, fmt.Errorf("收口 goal 当前阶段 round 失败: %w", cerr)
	}
	g.UpdatedAt = time.Now().UTC()
	if err := svc.Store.Save(g); err != nil {
		return nil, err
	}
	return g, nil
}

// closeGoalStageRoundLocked closes the current stage round with outcome=failed so abort/finish/blocked
// never leave an active round behind (CR-324). Caller holds the app ActMu and GoalMu
// (or the fake ActLock in independent tests).
func (svc *Service) closeGoalStageRoundLocked(g *GoalState, summary string) error {
	if g == nil || g.CurrentStage < 0 || g.CurrentStage >= len(g.Stages) {
		return nil
	}
	st := &g.Stages[g.CurrentStage]
	if st.RoundID == "" {
		return nil
	}
	err := svc.FinishRound(FinishRoundRequest{RoundID: st.RoundID, Fencing: st.RoundFencing, Outcome: "failed", Summary: summary, OpenQuestions: []string{summary}})
	if err != nil {
		if strings.Contains(err.Error(), "没有进行中的 round") || strings.Contains(err.Error(), "round id 不匹配") {
			return nil
		}
		return err
	}
	st.Status = "stopped"
	return nil
}

func (svc *Service) Check(ctx context.Context) (*GoalState, error) {
	svc.ActLock.Lock()
	active, _, err := svc.Store.Active()
	if err != nil {
		svc.ActLock.Unlock()
		return nil, err
	}
	if active == nil || active.Status != "running" {
		svc.ActLock.Unlock()
		return nil, fmt.Errorf("没有 running goal")
	}
	if active.CurrentStage < 0 || active.CurrentStage >= len(active.Stages) {
		svc.ActLock.Unlock()
		return nil, fmt.Errorf("goal currentStage 非法")
	}
	stage := active.Stages[active.CurrentStage]
	workflowID := stage.WorkflowID
	if workflowID == "" || workflowID == "inline" {
		svc.ActLock.Unlock()
		return nil, fmt.Errorf("stage %s 没有可用的引用 workflow（inline stage 已停用）", stage.ID)
	}
	_, wraw, werr := project.ReadWorkflow(svc.ProjectDir, workflowID)
	if werr != nil || GoalSHA(wraw) != stage.WorkflowSHA256 {
		active.Stages[active.CurrentStage].LastError = "workflow 快照与锁定 sha256 不一致，要求迁移 goal 后才能继续"
		active.Status = "blocked"
		active.FinishReason = "workflow snapshot changed"
		active.UpdatedAt = time.Now().UTC()
		if err := svc.closeGoalStageRoundLocked(active, active.FinishReason); err != nil {
			svc.ActLock.Unlock()
			return nil, err
		}
		if err := svc.Store.Save(active); err != nil {
			svc.ActLock.Unlock()
			return nil, err
		}
		svc.ActLock.Unlock()
		return active, nil
	}
	// CR-330: TotalRounds counts consumed attempts (auto-start reserves the first one).
	// A retry is the next attempt (stage.Attempts>1); reject once the global budget is exhausted.
	if stage.Attempts > 1 && active.TotalRounds >= active.Budget.MaxRounds {
		st := &active.Stages[active.CurrentStage]
		st.LastError = "goal 总轮次预算耗尽"
		active.Status = "blocked"
		active.FinishReason = "goal 总轮次预算耗尽"
		active.UpdatedAt = time.Now().UTC()
		if err := svc.closeGoalStageRoundLocked(active, active.FinishReason); err != nil {
			svc.ActLock.Unlock()
			return nil, err
		}
		if err := svc.Store.Save(active); err != nil {
			svc.ActLock.Unlock()
			return nil, err
		}
		svc.ActLock.Unlock()
		return active, nil
	}
	if !active.DeadlineAt.IsZero() && time.Now().After(active.DeadlineAt) {
		st := &active.Stages[active.CurrentStage]
		st.LastError = "goal 时间预算耗尽"
		active.Status = "blocked"
		active.FinishReason = "goal 时间预算耗尽"
		active.UpdatedAt = time.Now().UTC()
		if err := svc.closeGoalStageRoundLocked(active, active.FinishReason); err != nil {
			svc.ActLock.Unlock()
			return nil, err
		}
		if err := svc.Store.Save(active); err != nil {
			svc.ActLock.Unlock()
			return nil, err
		}
		svc.ActLock.Unlock()
		return active, nil
	}
	// CR-391：启动恢复在绑定 round 已结束/丢失时会清掉 stage.RoundID；重试前先开一个新的
	// stage round，保证本轮 run 仍受 round journal 约束。预算由 run 完成后的 TotalRounds++ 统计。
	if stage.RoundID == "" {
		if strings.TrimSpace(stage.RoundNode) == "" {
			st := &active.Stages[active.CurrentStage]
			st.LastError = "stage 缺少起始节点，无法开始 round"
			active.Status = "blocked"
			active.FinishReason = "stage 缺少起始节点，无法开始 round"
			active.UpdatedAt = time.Now().UTC()
			if serr := svc.Store.Save(active); serr != nil {
				svc.ActLock.Unlock()
				return nil, serr
			}
			svc.ActLock.Unlock()
			return active, nil
		}
		rr, rerr := svc.StartRound(workflowID, stage.RoundNode, active.OwnerSessionID)
		if rerr != nil {
			st := &active.Stages[active.CurrentStage]
			st.LastError = "重新开始阶段 round 失败: " + rerr.Error()
			active.NoProgress++
			active.UpdatedAt = time.Now().UTC()
			if active.NoProgress >= 2 {
				active.Status = "blocked"
				active.FinishReason = "阶段 round 启动失败，需要人工处理"
			}
			if serr := svc.Store.Save(active); serr != nil {
				svc.ActLock.Unlock()
				return nil, serr
			}
			svc.ActLock.Unlock()
			return active, nil
		}
		st := &active.Stages[active.CurrentStage]
		st.RoundID = rr.ID
		st.RoundFencing = rr.Fencing
		st.RoundIDs = append(st.RoundIDs, rr.ID)
		if stage.Attempts <= 1 {
			// 首次尝试没有 round 计数时的兜底；重试的 TotalRounds 由 run 结束后的逻辑累加。
			active.TotalRounds++
		}
		active.UpdatedAt = time.Now().UTC()
		if serr := svc.Store.Save(active); serr != nil {
			// 写 goal 失败时回滚刚开的 round，避免留下孤儿 active round（与 Start 一致）。
			_ = svc.FinishRound(FinishRoundRequest{RoundID: rr.ID, Fencing: rr.Fencing, Outcome: "failed", Summary: "goal 重试 round 保存失败回滚", OpenQuestions: []string{"goal write failed"}})
			svc.ActLock.Unlock()
			return nil, serr
		}
		stage = *st
	}
	goalID := active.ID
	beforeDigest := active.ProgressDigest
	svc.ActLock.Unlock()
	stageRun := svc.RunStage(ctx, RunStageRequest{WorkflowID: workflowID, RoundID: stage.RoundID, Fencing: stage.RoundFencing})
	runID := stageRun.RunID
	runErr := stageRun.RunErr
	rec := stageRun.Record
	recErr := stageRun.RecordErr
	svc.ActLock.Lock()
	defer svc.ActLock.Unlock()
	active, _, err = svc.Store.Active()
	if err != nil {
		return nil, err
	}
	if active == nil || active.ID != goalID {
		return nil, fmt.Errorf("goal check 完成后 goal 已变化")
	}
	st := &active.Stages[active.CurrentStage]
	if st.ID != stage.ID {
		return nil, fmt.Errorf("goal check 完成后 stage 已变化")
	}
	st.RunIDs = append(st.RunIDs, runID)
	afterDigest, digestErr := GoalProjectDigest(svc.ProjectRoot)
	if stage.Attempts > 1 {
		active.TotalRounds++
	}
	if digestErr != nil {
		// Never continue with an empty/partial digest: that could incorrectly
		// reset or advance NoProgress. Surface the I/O error and block the goal
		// with the completed stage run already bound in RunIDs (CR-331).
		st.Attempts++
		st.LastError = "计算 goal 项目进展摘要失败: " + digestErr.Error()
		active.Status = "blocked"
		active.FinishReason = "goal 项目进展摘要失败"
		active.UpdatedAt = time.Now().UTC()
		if cerr := svc.closeGoalStageRoundLocked(active, active.FinishReason); cerr != nil {
			return nil, cerr
		}
		if serr := svc.Store.Save(active); serr != nil {
			return nil, serr
		}
		if svc.PublishActivity != nil {
			svc.PublishActivity()
		}
		return active, fmt.Errorf("计算 goal 项目进展摘要失败: %w", digestErr)
	}
	acceptErr := ""
	if recErr == nil && (rec.Status == "succeeded" || rec.Status == runstore.StatusSucceededWithSkips) {
		acceptErr = GoalAcceptanceError(&rec, st.AcceptanceNodes)
		if acceptErr == "" && rec.Status == runstore.StatusSucceededWithSkips {
			// CR-387：partial run（存在 onFailure:skip 失败节点）即使验收节点恰好 ok 也不能算验收通过。
			acceptErr = "run 部分成功（succeeded_with_skips）：存在失败/跳过的节点，不能作为 Goal 验收依据"
		}
	}
	if recErr != nil {
		errText := "run 未产生记录"
		if runErr != nil {
			errText = runErr.Error()
		}
		st.Attempts++
		st.LastError = errText
		if beforeDigest != "" && afterDigest == beforeDigest {
			active.NoProgress++
		} else {
			active.NoProgress = 0
		}
		active.ProgressDigest = afterDigest
	} else if rec.Status == "succeeded" && acceptErr == "" {
		st.Status = "succeeded"
		st.LastError = ""
		st.Evidence = append(st.Evidence, runID)
		active.NoProgress = 0
		active.ProgressDigest = afterDigest
		// finish the stage round, then advance or complete.
		ferr := svc.FinishRound(FinishRoundRequest{RoundID: st.RoundID, Fencing: st.RoundFencing, Outcome: "ok", Summary: "goal stage " + st.ID + " accepted by run " + runID})
		if ferr != nil {
			st.Status = "running"
			st.LastError = "round finish 失败: " + ferr.Error()
			active.NoProgress++
		} else if active.CurrentStage+1 < len(active.Stages) {
			// CR-333：成功推进也要消耗总轮次预算；当前阶段已成功但预算已用尽时，
			// 不再启动下一阶段 round，直接 blocked（最后一阶段恰好用满则正常 done）。
			if active.TotalRounds >= active.Budget.MaxRounds {
				st.LastError = "goal 总轮次预算耗尽，无法启动下一阶段"
				active.Status = "blocked"
				active.FinishReason = "goal 总轮次预算耗尽"
			}
			if active.Status == "running" {
				next := &active.Stages[active.CurrentStage+1]
				if next.WorkflowID == "" || next.WorkflowID == "inline" {
					st.LastError = "下一阶段为内嵌 workflow，自动推进尚未实现"
					active.NoProgress++
					active.Status = "blocked"
					active.FinishReason = "下一阶段不可用（内嵌 workflow 已停用）"
				} else {
					_, wraw, werr := project.ReadWorkflow(svc.ProjectDir, next.WorkflowID)
					if werr != nil || GoalSHA(wraw) != next.WorkflowSHA256 {
						st.LastError = "下一阶段 workflow 快照与锁定 sha256 不一致，请迁移 goal"
						active.NoProgress++
						active.Status = "blocked"
						active.FinishReason = "下一阶段 workflow 快照不一致，需要迁移 goal"
					} else {
						rr, rerr := svc.StartRound(next.WorkflowID, next.RoundNode, active.OwnerSessionID)
						if rerr != nil {
							st.LastError = "开始下一阶段 round 失败: " + rerr.Error()
							active.NoProgress++
							active.Status = "blocked"
							active.FinishReason = "下一阶段 round 启动失败，需要人工处理"
						} else {
							active.CurrentStage++
							next.Status = "running"
							next.Attempts = 1
							next.RoundID = rr.ID
							next.RoundFencing = rr.Fencing
							next.RoundIDs = append(next.RoundIDs, rr.ID)
							active.TotalRounds++
							active.NoProgress = 0
						}
					}
				}
			}
		} else {
			active.Status = "done"
			active.FinishReason = "all stages accepted"
		}
	} else {
		st.Attempts++
		st.LastError = rec.Error
		if acceptErr != "" {
			st.LastError = acceptErr
		} else if st.LastError == "" {
			st.LastError = "run status=" + rec.Status
		}
		if beforeDigest != "" && afterDigest == beforeDigest {
			active.NoProgress++
		} else {
			active.NoProgress = 0
		}
		active.ProgressDigest = afterDigest
	}
	if st.Attempts > active.Budget.MaxRetriesPerRound+1 || active.NoProgress >= 2 {
		active.Status = "blocked"
		active.FinishReason = "stage 重试耗尽或连续无进展"
	}
	if active.Status == "running" && active.TotalRounds >= active.Budget.MaxRounds && active.Stages[active.CurrentStage].Attempts > 1 {
		active.Status = "blocked"
		active.FinishReason = "goal 总轮次预算耗尽"
	}
	if active.Status == "blocked" {
		if cerr := svc.closeGoalStageRoundLocked(active, active.FinishReason); cerr != nil {
			return nil, cerr
		}
	} else if active.Status == "done" || active.Status == "failed" || active.Status == "aborted" {
		if cerr := svc.closeGoalStageRoundLocked(active, active.FinishReason); cerr != nil {
			return nil, cerr
		}
	}
	active.UpdatedAt = time.Now().UTC()
	if err := svc.Store.Save(active); err != nil {
		return nil, err
	}
	if svc.PublishActivity != nil {
		svc.PublishActivity()
	}
	// 验收失败是 Goal 状态机可审计的结果，不是 HTTP 错误：LastError/Attempts/NoProgress 已落盘。
	return active, nil
}
