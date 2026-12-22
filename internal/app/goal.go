// 本文件（goal.go）：0084 方案 A 的 Goal 状态与 Host 服务（切片 1）。
//
// Goal 是容器/运行实例：表单 + 预算 + stage 列表；stage 引用/内嵌 workflow 快照并绑定独立 round。
//
// truss: v2.5.7-alpha
package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/httpapi"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workspace"
)

type GoalBudget struct {
	MaxRounds          int `json:"maxRounds"`
	MaxRetriesPerRound int `json:"maxRetriesPerRound"`
	TimeBudgetMinutes  int `json:"timeBudgetMinutes"`
}

type GoalStageSpec struct {
	ID              string          `json:"id"`
	Title           string          `json:"title,omitempty"`
	Instructions    string          `json:"instructions,omitempty"`
	Workflow        string          `json:"workflow,omitempty"`
	WorkflowSHA256  string          `json:"workflowSha256,omitempty"`
	InlineWorkflow  json.RawMessage `json:"inlineWorkflow,omitempty"`
	AcceptanceNodes []string        `json:"acceptanceNodes,omitempty"`
	Node            string          `json:"node,omitempty"`
}

type GoalStage struct {
	ID              string          `json:"id"`
	Title           string          `json:"title,omitempty"`
	Instructions    string          `json:"instructions,omitempty"`
	WorkflowID      string          `json:"workflowId,omitempty"`
	WorkflowPath    string          `json:"workflowPath,omitempty"`
	WorkflowSHA256  string          `json:"workflowSha256"`
	InlineWorkflow  json.RawMessage `json:"inlineWorkflow,omitempty"`
	AcceptanceNodes []string        `json:"acceptanceNodes"`
	RoundID         string          `json:"roundId,omitempty"`
	RoundFencing    uint64          `json:"roundFencing,omitempty"`
	RoundNode       string          `json:"roundNode,omitempty"`
	Status          string          `json:"status"`
	Attempts        int             `json:"attempts"`
	RoundIDs        []string        `json:"roundIds,omitempty"`
	RunIDs          []string        `json:"runIds,omitempty"`
	Evidence        []string        `json:"evidence,omitempty"`
	LastError       string          `json:"lastError,omitempty"`
}

type GoalState struct {
	SchemaVersion  string      `json:"schemaVersion"`
	ID             string      `json:"id"`
	Goal           string      `json:"goal"`
	Inputs         []string    `json:"inputs,omitempty"`
	Outputs        []string    `json:"outputs,omitempty"`
	Acceptance     []string    `json:"acceptance,omitempty"`
	Constraints    []string    `json:"constraints,omitempty"`
	Budget         GoalBudget  `json:"budget"`
	Stages         []GoalStage `json:"stages"`
	Status         string      `json:"status"`
	CurrentStage   int         `json:"currentStage"`
	TotalRounds    int         `json:"totalRounds"`
	NoProgress     int         `json:"noProgress"`
	ProgressDigest string      `json:"progressDigest,omitempty"`
	CreatedAt      time.Time   `json:"createdAt"`
	UpdatedAt      time.Time   `json:"updatedAt"`
	DeadlineAt     time.Time   `json:"deadlineAt"`
	FinishReason   string      `json:"finishReason,omitempty"`
}

func newGoalID() string {
	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	return time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(buf)
}

func (s *stack) goalsDir(pc *projectContext) string {
	return filepath.Join(s.dataDir, "projects", pc.ID, "goals")
}

func (s *stack) goalPath(pc *projectContext, id string) string {
	return filepath.Join(s.goalsDir(pc), id+".json")
}

func (s *stack) goalActive(pc *projectContext) (*GoalState, string, error) {
	ents, err := os.ReadDir(s.goalsDir(pc))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, "", nil
		}
		return nil, "", err
	}
	var ids []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			ids = append(ids, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	sort.Strings(ids)
	var latest *GoalState
	latestPath := ""
	for _, id := range ids {
		raw, err := os.ReadFile(s.goalPath(pc, id))
		if err != nil {
			continue
		}
		var g GoalState
		if json.Unmarshal(raw, &g) != nil {
			continue
		}
		if g.Status == "running" || g.Status == "waiting_human" {
			if latest == nil || g.UpdatedAt.After(latest.UpdatedAt) {
				cp := g
				latest = &cp
				latestPath = s.goalPath(pc, id)
			}
		}
	}
	return latest, latestPath, nil
}

func atomicWriteJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "goal-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func goalSHA(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func goalProjectDigest(root string) string {
	h := sha256.New()
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (name == ".truss" || name == ".git" || name == "runs" || name == "shared") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		h.Write([]byte(filepath.ToSlash(rel)))
		h.Write([]byte{0})
		h.Write(raw)
		h.Write([]byte{0})
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))
}

func validateGoalStage(projectDir string, in GoalStageSpec) (GoalStage, error) {
	st := GoalStage{ID: strings.TrimSpace(in.ID), Title: strings.TrimSpace(in.Title), Instructions: in.Instructions, Status: "pending"}
	if st.ID == "" {
		return st, fmt.Errorf("goal stage 缺少 id")
	}
	var raw []byte
	var dag *project.WorkflowDAG
	if len(in.InlineWorkflow) > 0 && strings.TrimSpace(string(in.InlineWorkflow)) != "" && strings.TrimSpace(string(in.InlineWorkflow)) != "null" {
		// CR-326：inline 尚无可用的 Host round 上下文/互斥路径，明确拒绝而不是半实现。
		return st, fmt.Errorf("inline workflow stage 暂不支持（A 当前仅支持引用 project workflow）；请改用 workflow 引用")
	} else {
		wf, wraw, err := project.ReadWorkflow(projectDir, in.Workflow)
		if err != nil {
			return st, err
		}
		raw = wraw
		var vs []project.Violation
		dag, vs = project.ParseWorkflowDAG(raw)
		if dag == nil || len(vs) > 0 {
			return st, fmt.Errorf("workflow %q 非法: %v", wf.ID, vs)
		}
		st.WorkflowID = wf.ID
		st.WorkflowPath = wf.Path
		sha := goalSHA(raw)
		if in.WorkflowSHA256 != "" && !strings.EqualFold(strings.TrimSpace(in.WorkflowSHA256), sha) {
			return st, fmt.Errorf("workflow %q sha256 不匹配: want %s got %s", wf.ID, in.WorkflowSHA256, sha)
		}
		st.WorkflowSHA256 = sha
	}
	st.WorkflowSHA256 = goalSHA(raw)
	nodes := map[string]bool{}
	for _, n := range dag.Nodes {
		nodes[n.ID] = true
	}
	for _, n := range in.AcceptanceNodes {
		if !nodes[n] {
			return st, fmt.Errorf("stage %s 的验收节点 %q 不在 workflow 中", st.ID, n)
		}
		st.AcceptanceNodes = append(st.AcceptanceNodes, n)
	}
	node := strings.TrimSpace(in.Node)
	if node == "" && len(dag.Nodes) > 0 {
		node = dag.Nodes[0].ID
	}
	if node != "" && !nodes[node] {
		return st, fmt.Errorf("stage %s 的起始节点 %q 不在 workflow 中", st.ID, node)
	}
	st.RoundNode = node
	if len(st.AcceptanceNodes) == 0 {
		for _, n := range dag.Nodes {
			if n.Builtin != "" {
				st.AcceptanceNodes = append(st.AcceptanceNodes, n.ID)
			}
		}
		if len(st.AcceptanceNodes) == 0 {
			for _, n := range dag.Nodes {
				st.AcceptanceNodes = append(st.AcceptanceNodes, n.ID)
			}
		}
	}
	return st, nil
}

func (s *stack) goalStart(pc *projectContext, payload map[string]any) (any, error) {
	if active, _, err := s.goalActive(pc); err != nil {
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
			stage, terr := goalTemplateStage(part, req.Workflow)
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
	g := &GoalState{SchemaVersion: "twc-goal/v1", ID: newGoalID(), Goal: req.Goal, Inputs: req.Inputs, Outputs: req.Outputs, Acceptance: req.Acceptance, Constraints: req.Constraints, Budget: budget, Status: "running", CreatedAt: now, UpdatedAt: now, DeadlineAt: now.Add(time.Duration(budget.TimeBudgetMinutes) * time.Minute)}
	seen := map[string]bool{}
	for _, sp := range req.Stages {
		st, err := validateGoalStage(filepath.Join(pc.Root, project.DirName), sp)
		if err != nil {
			return nil, err
		}
		if seen[st.ID] {
			return nil, fmt.Errorf("goal stage id 重复: %s", st.ID)
		}
		seen[st.ID] = true
		g.Stages = append(g.Stages, st)
	}
	g.Stages[0].Status = "running"
	if node := g.Stages[0].RoundNode; node != "" {
		rr, rerr := s.roundStartLocked(pc, g.Stages[0].WorkflowID, node)
		if rerr != nil {
			return nil, fmt.Errorf("自动开始阶段 round 失败: %w", rerr)
		}
		g.Stages[0].RoundID = rr.Round.ID
		g.Stages[0].RoundFencing = rr.Round.FencingToken
		g.Stages[0].RoundIDs = append(g.Stages[0].RoundIDs, rr.Round.ID)
		g.Stages[0].Attempts = 1
		g.TotalRounds = 1
	}
	g.ProgressDigest = goalProjectDigest(pc.Root)
	if err := atomicWriteJSON(s.goalPath(pc, g.ID), g); err != nil {
		// CR-332: 写 goal 失败时回滚已启动的 round，避免孤儿 active round。
		if g.Stages[0].RoundID != "" {
			_, _ = s.roundFinishLocked(pc, g.Stages[0].RoundID, "failed", "goal 创建失败回滚", g.Stages[0].RoundFencing, round.Handoff{OpenQuestions: []string{"goal write failed"}})
		}
		return nil, err
	}
	return g, nil
}

func goalTemplateStage(templateID, workflowOverride string) (GoalStageSpec, error) {
	id := strings.ToLower(strings.TrimSpace(templateID))
	wf := strings.TrimSpace(workflowOverride)
	st := GoalStageSpec{ID: id}
	switch id {
	case "dev":
		if wf == "" {
			wf = "default"
		}
		st.Title = "Dev"
		st.Instructions = "按 goal 实现变更；用标准 devnote（truss-meta + 四节）记录决策，并运行 truss run -workflow devnote .；完成后运行 truss goal check 进行确定性验收。"
	case "test":
		if wf == "" {
			wf = "default"
		}
		st.Title = "Test"
		st.Instructions = "补齐/运行测试并修复失败；验收证据只引用确定性 run/round 记录；完成后运行 truss goal check。"
	case "cr":
		if wf == "" {
			wf = "cr"
		}
		st.Title = "CR"
		st.Instructions = "用 truss run -workflow cr . 在 round.json 写 findings[] 与 README，经 records-validate → human disposition → cr-result → index-build 收尾；A 可邀请宿主子 agent 参与，之后运行 truss goal check。"
	default:
		return GoalStageSpec{}, fmt.Errorf("未知 goal template %q（可选 dev/test/cr）", templateID)
	}
	st.Workflow = wf
	return st, nil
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
	if action == "check" {
		return s.projectGoalCheck(ctx, pc)
	}
	pc.ActMu.Lock()
	defer pc.ActMu.Unlock()
	active, activePath, err := s.goalActive(pc)
	if err != nil {
		return nil, err
	}
	switch action {
	case "start":
		return s.goalStart(pc, payload)
	case "status":
		if active == nil {
			return map[string]any{"active": false}, nil
		}
		return map[string]any{"active": true, "goal": active}, nil
	case "context":
		return goalContext(active), nil
	case "next":
		return goalContext(active), nil
	case "finish", "abort":
		if active == nil {
			return nil, fmt.Errorf("没有 active goal")
		}
		out := mapString(payload, "outcome")
		if action == "abort" {
			out = "aborted"
		}
		if out == "" {
			out = "done"
		}
		switch out {
		case "done":
			active.Status = "done"
		case "failed":
			active.Status = "failed"
		case "aborted":
			active.Status = "aborted"
		default:
			return nil, fmt.Errorf("goal finish outcome 只能是 done/failed/aborted")
		}
		active.FinishReason = mapString(payload, "reason")
		if active.FinishReason == "" {
			active.FinishReason = "goal " + out
		}
		if cerr := s.closeGoalStageRoundLocked(pc, active, active.FinishReason); cerr != nil {
			return nil, fmt.Errorf("收口 goal 当前阶段 round 失败: %w", cerr)
		}
		active.UpdatedAt = time.Now().UTC()
		if err := atomicWriteJSON(activePath, active); err != nil {
			return nil, err
		}
		return active, nil
	}
	return nil, fmt.Errorf("未知 goal action %q", action)
}

// closeGoalStageRoundLocked closes the current stage round with outcome=failed so abort/finish/blocked
// never leave an active round behind (CR-324). Caller holds pc.ActMu and pc.GoalMu.
func (s *stack) closeGoalStageRoundLocked(pc *projectContext, g *GoalState, summary string) error {
	if g == nil || g.CurrentStage < 0 || g.CurrentStage >= len(g.Stages) {
		return nil
	}
	st := &g.Stages[g.CurrentStage]
	if st.RoundID == "" {
		return nil
	}
	_, err := s.roundFinishLocked(pc, st.RoundID, "failed", summary, st.RoundFencing, round.Handoff{OpenQuestions: []string{summary}})
	if err != nil {
		if strings.Contains(err.Error(), "没有进行中的 round") || strings.Contains(err.Error(), "round id 不匹配") {
			return nil
		}
		return err
	}
	st.Status = "stopped"
	return nil
}

func (s *stack) projectGoalCheck(ctx context.Context, pc *projectContext) (any, error) {
	pc.ActMu.Lock()
	active, activePath, err := s.goalActive(pc)
	if err != nil {
		pc.ActMu.Unlock()
		return nil, err
	}
	if active == nil || active.Status != "running" {
		pc.ActMu.Unlock()
		return nil, fmt.Errorf("没有 running goal")
	}
	if active.CurrentStage < 0 || active.CurrentStage >= len(active.Stages) {
		pc.ActMu.Unlock()
		return nil, fmt.Errorf("goal currentStage 非法")
	}
	stage := active.Stages[active.CurrentStage]
	workflowID := stage.WorkflowID
	if workflowID == "" || workflowID == "inline" {
		pc.ActMu.Unlock()
		return nil, fmt.Errorf("stage %s 没有可用的引用 workflow（inline stage 已停用）", stage.ID)
	}
	_, wraw, werr := project.ReadWorkflow(pc.PjDir, workflowID)
	if werr != nil || goalSHA(wraw) != stage.WorkflowSHA256 {
		active.Stages[active.CurrentStage].LastError = "workflow 快照与锁定 sha256 不一致，要求迁移 goal 后才能继续"
		active.Status = "blocked"
		active.FinishReason = "workflow snapshot changed"
		active.UpdatedAt = time.Now().UTC()
		if err := s.closeGoalStageRoundLocked(pc, active, active.FinishReason); err != nil {
			pc.ActMu.Unlock()
			return nil, err
		}
		if err := atomicWriteJSON(activePath, active); err != nil {
			pc.ActMu.Unlock()
			return nil, err
		}
		pc.ActMu.Unlock()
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
		if err := s.closeGoalStageRoundLocked(pc, active, active.FinishReason); err != nil {
			pc.ActMu.Unlock()
			return nil, err
		}
		if err := atomicWriteJSON(activePath, active); err != nil {
			pc.ActMu.Unlock()
			return nil, err
		}
		pc.ActMu.Unlock()
		return active, nil
	}
	if !active.DeadlineAt.IsZero() && time.Now().After(active.DeadlineAt) {
		st := &active.Stages[active.CurrentStage]
		st.LastError = "goal 时间预算耗尽"
		active.Status = "blocked"
		active.FinishReason = "goal 时间预算耗尽"
		active.UpdatedAt = time.Now().UTC()
		if err := s.closeGoalStageRoundLocked(pc, active, active.FinishReason); err != nil {
			pc.ActMu.Unlock()
			return nil, err
		}
		if err := atomicWriteJSON(activePath, active); err != nil {
			pc.ActMu.Unlock()
			return nil, err
		}
		pc.ActMu.Unlock()
		return active, nil
	}
	goalID := active.ID
	beforeDigest := active.ProgressDigest
	pc.ActMu.Unlock()
	runID := workspace.NewRunID()
	rctx := withForcedRunID(ctx, runID)
	rctx = httpapi.WithRoundCredentials(rctx, httpapi.RoundCredentials{RoundID: stage.RoundID, Fencing: stage.RoundFencing})
	_, runErr := s.runProjectWorkflow(rctx, pc.Root, workflowID)
	rec, recErr := s.getRun(runID)
	pc.ActMu.Lock()
	defer pc.ActMu.Unlock()
	active, path, err := s.goalActive(pc)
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
	afterDigest := goalProjectDigest(pc.Root)
	if stage.Attempts > 1 {
		active.TotalRounds++
	}
	acceptErr := ""
	if recErr == nil && rec.Status == "succeeded" {
		acceptErr = goalAcceptanceError(&rec, st.AcceptanceNodes)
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
		_, ferr := s.roundFinishLocked(pc, st.RoundID, "ok", "goal stage "+st.ID+" accepted by run "+runID, st.RoundFencing, round.Handoff{Artifacts: append([]string(nil), st.Evidence...)})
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
					_, wraw, werr := project.ReadWorkflow(pc.PjDir, next.WorkflowID)
					if werr != nil || goalSHA(wraw) != next.WorkflowSHA256 {
						st.LastError = "下一阶段 workflow 快照与锁定 sha256 不一致，请迁移 goal"
						active.NoProgress++
						active.Status = "blocked"
						active.FinishReason = "下一阶段 workflow 快照不一致，需要迁移 goal"
					} else {
						rr, rerr := s.roundStartLocked(pc, next.WorkflowID, next.RoundNode)
						if rerr != nil {
							st.LastError = "开始下一阶段 round 失败: " + rerr.Error()
							active.NoProgress++
							active.Status = "blocked"
							active.FinishReason = "下一阶段 round 启动失败，需要人工处理"
						} else {
							active.CurrentStage++
							next.Status = "running"
							next.Attempts = 1
							next.RoundID = rr.Round.ID
							next.RoundFencing = rr.Round.FencingToken
							next.RoundIDs = append(next.RoundIDs, rr.Round.ID)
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
		if rec.Status == "succeeded" && acceptErr != "" {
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
		if cerr := s.closeGoalStageRoundLocked(pc, active, active.FinishReason); cerr != nil {
			return nil, cerr
		}
	} else if active.Status == "done" || active.Status == "failed" || active.Status == "aborted" {
		if cerr := s.closeGoalStageRoundLocked(pc, active, active.FinishReason); cerr != nil {
			return nil, cerr
		}
	}
	active.UpdatedAt = time.Now().UTC()
	if err := atomicWriteJSON(path, active); err != nil {
		return nil, err
	}
	s.publishActivityForRoot(pc.Root)
	// 验收失败是 Goal 状态机可审计的结果，不是 HTTP 错误：LastError/Attempts/NoProgress 已落盘。
	return active, nil
}

func goalContext(g *GoalState) any {
	if g == nil {
		return map[string]any{"active": false}
	}
	if g.CurrentStage < 0 || g.CurrentStage >= len(g.Stages) {
		return map[string]any{"active": true, "goalId": g.ID, "status": g.Status, "error": "goal currentStage 越界，请检查 goal 文件"}
	}
	st := g.Stages[g.CurrentStage]
	return map[string]any{
		"active": true, "goalId": g.ID, "goal": g.Goal, "status": g.Status,
		"currentStage": g.CurrentStage, "stageId": st.ID, "stageTitle": st.Title,
		"instructions": st.Instructions, "acceptanceNodes": st.AcceptanceNodes,
		"budget": g.Budget, "totalRounds": g.TotalRounds, "noProgress": g.NoProgress,
		"roundId": st.RoundID, "roundFencing": st.RoundFencing, "roundNode": st.RoundNode,
	}
}

// goalAcceptanceError verifies the referenced acceptance nodes really ran ok.
// workflow.Run may return succeeded with an onFailure:skip node recorded as skipped/failed;
// those must not count as acceptance (CR-325).
func goalAcceptanceError(rec *RunRecord, nodes []string) string {
	if rec == nil || rec.Result == nil {
		return "验收结果缺失"
	}
	status := map[string]string{}
	for _, step := range rec.Result.Steps {
		status[step.ID] = step.Status
	}
	for _, id := range nodes {
		s, ok := status[id]
		if !ok {
			return fmt.Sprintf("验收节点 %s 未执行", id)
		}
		if s != "ok" {
			return fmt.Sprintf("验收节点 %s 未通过（status=%s）", id, s)
		}
	}
	return ""
}
