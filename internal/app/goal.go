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
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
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
	SchemaVersion string      `json:"schemaVersion"`
	ID            string      `json:"id"`
	Goal          string      `json:"goal"`
	Inputs        []string    `json:"inputs,omitempty"`
	Outputs       []string    `json:"outputs,omitempty"`
	Acceptance    []string    `json:"acceptance,omitempty"`
	Constraints   []string    `json:"constraints,omitempty"`
	Budget        GoalBudget  `json:"budget"`
	Stages        []GoalStage `json:"stages"`
	Status        string      `json:"status"`
	CurrentStage  int         `json:"currentStage"`
	TotalRounds   int         `json:"totalRounds"`
	NoProgress    int         `json:"noProgress"`
	CreatedAt     time.Time   `json:"createdAt"`
	UpdatedAt     time.Time   `json:"updatedAt"`
	DeadlineAt    time.Time   `json:"deadlineAt"`
	FinishReason  string      `json:"finishReason,omitempty"`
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

func validateGoalStage(projectDir string, in GoalStageSpec) (GoalStage, error) {
	st := GoalStage{ID: strings.TrimSpace(in.ID), Title: strings.TrimSpace(in.Title), Instructions: in.Instructions, Status: "pending"}
	if st.ID == "" {
		return st, fmt.Errorf("goal stage 缺少 id")
	}
	var raw []byte
	var dag *project.WorkflowDAG
	if len(in.InlineWorkflow) > 0 && strings.TrimSpace(string(in.InlineWorkflow)) != "" && strings.TrimSpace(string(in.InlineWorkflow)) != "null" {
		// 内嵌快照不能逃过 project check 等价校验：先检查项目，再解析与校验 DAG。
		if rep := project.CheckProjectDir(filepath.Join(projectDir, project.DirName)); !rep.OK {
			return st, fmt.Errorf("内嵌 workflow 快照前 project check 失败: %v", rep.Violations)
		}
		raw = []byte(in.InlineWorkflow)
		var vs []project.Violation
		dag, vs = project.ParseWorkflowDAG(raw)
		if dag == nil || len(vs) > 0 {
			return st, fmt.Errorf("内嵌 workflow 快照非法: %v", vs)
		}
		st.InlineWorkflow = append(json.RawMessage(nil), raw...)
		st.WorkflowID = "inline"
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
	}
	raw, _ := json.Marshal(payload)
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, fmt.Errorf("goal 参数非法: %w", err)
	}
	if strings.TrimSpace(req.Goal) == "" {
		return nil, fmt.Errorf("goal 不能为空")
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
		rr, rerr := round.StartWithWorkflow(pc.Root, g.Stages[0].WorkflowID, node)
		if rerr != nil {
			return nil, fmt.Errorf("自动开始阶段 round 失败: %w", rerr)
		}
		g.Stages[0].RoundID = rr.Round.ID
		g.Stages[0].RoundFencing = rr.Round.FencingToken
		g.Stages[0].RoundIDs = append(g.Stages[0].RoundIDs, rr.Round.ID)
		g.Stages[0].Attempts = 1
		g.TotalRounds = 1
	}
	if err := atomicWriteJSON(s.goalPath(pc, g.ID), g); err != nil {
		return nil, err
	}
	return g, nil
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
	case "check":
		if active == nil {
			return nil, fmt.Errorf("没有 active goal")
		}
		return map[string]any{"goal": active.ID, "stage": active.Stages[active.CurrentStage].ID, "status": active.Stages[active.CurrentStage].Status, "acceptanceNodes": active.Stages[active.CurrentStage].AcceptanceNodes}, nil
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
		active.UpdatedAt = time.Now().UTC()
		if err := atomicWriteJSON(activePath, active); err != nil {
			return nil, err
		}
		return active, nil
	}
	return nil, fmt.Errorf("未知 goal action %q", action)
}

func goalContext(g *GoalState) any {
	if g == nil {
		return map[string]any{"active": false}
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
