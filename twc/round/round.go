// Package round 实现 M30：项目级 stateVersion + round start/finish 检查点（lease/fencing/context/handoff）。
//
// Store 持有规范化项目根与宿主 dataDir 路径：生命周期索引在 projects/<id>/rounds.json，
// RoundJournal 在 projects/<id>/rounds/<roundId>.json；不再有本地 .truss fallback。
// 原子写 + baseVersion 冲突检测 + 多文件事务回滚。
//
// truss: v2.7.10-alpha
package round

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TimeOoout/truss/twc/project"
)

type Handoff struct {
	Artifacts     []string `json:"artifacts,omitempty"`
	Next          []string `json:"next,omitempty"`
	OpenQuestions []string `json:"openQuestions,omitempty"`
}

// StartOptions carries optional journal metadata for a new round (0088).
type StartOptions struct {
	Actor     string
	Goal      string
	SessionID string
	Access    string
}

// DecisionInput is a caller-supplied human/agent decision recorded at finish.
type DecisionInput struct {
	Source    string `json:"source"`
	Question  string `json:"question"`
	Choice    string `json:"choice"`
	Rationale string `json:"rationale,omitempty"`
	Actor     string `json:"actor,omitempty"`
}

// FinishOptions adds optional journal metadata and manual decisions at finish.
type FinishOptions struct {
	Actor     string
	Goal      string
	Decisions []DecisionInput
}

const (
	AccessWrite = "write"
	AccessRead  = "read"
)

// NormalizeAccess 冻结 access 字段语义；空值按 write（兼容旧状态）。
func NormalizeAccess(v string) (string, error) {
	switch x := strings.ToLower(strings.TrimSpace(v)); x {
	case "", AccessWrite:
		return AccessWrite, nil
	case AccessRead:
		return AccessRead, nil
	default:
		return "", fmt.Errorf("round access 只能是 write 或 read，实际 %q", v)
	}
}

func (r *Round) IsWrite() bool {
	return r == nil || r.Access == "" || r.Access == AccessWrite
}

type Round struct {
	ID              string     `json:"id"`
	Workflow        string     `json:"workflow,omitempty"`
	Node            string     `json:"node"`
	OwnerSessionID  string     `json:"ownerSessionId,omitempty"`
	Status          string     `json:"status"` // started / finished
	Outcome         string     `json:"outcome,omitempty"`
	Summary         string     `json:"-"`
	BaseVersion     int        `json:"baseVersion"`
	StartedAt       time.Time  `json:"startedAt"`
	FinishedAt      *time.Time `json:"finishedAt,omitempty"`
	ChecksPassed    bool       `json:"-"`
	CheckViolations int        `json:"-"`
	FencingToken    uint64     `json:"fencingToken"`
	LeaseExpiresAt  time.Time  `json:"leaseExpiresAt"`
	Access          string     `json:"access,omitempty"`
	Handoff         *Handoff   `json:"-"`
	JournalPath     string     `json:"journalPath,omitempty"`
}

type State struct {
	StateVersion   int    `json:"stateVersion"`
	FencingCounter uint64 `json:"fencingCounter,omitempty"`
	Round          *Round `json:"round,omitempty"`
	Last           *Round `json:"last,omitempty"`
}

type Context struct {
	Node         string          `json:"node"`
	Workflow     string          `json:"workflow,omitempty"`
	RoundID      string          `json:"roundId"`
	StateVersion int             `json:"stateVersion"`
	ProjectDir   string          `json:"projectDir"`
	Brief        string          `json:"brief,omitempty"`
	Acceptance   []string        `json:"acceptance,omitempty"`
	Upstream     []string        `json:"upstream,omitempty"`
	NodeSpec     json.RawMessage `json:"nodeSpec"`
	RunDir       string          `json:"runDir"`
}

type StartResult struct {
	Round   Round   `json:"round"`
	Context Context `json:"context"`
}

type FinishResult struct {
	State     State             `json:"state"`
	Round     Round             `json:"round"`
	Decisions []JournalDecision `json:"decisions,omitempty"` // 本次 finish 手工提交的 decisions（按输入顺序，含宿主分配 ID）
}

func newID() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("生成 round id 失败: %w", err)
	}
	return time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b), nil
}

// Start 开始一轮：要求没有未 finish 的 active round；stateVersion 不变。
func (s *Store) Start(node string) (StartResult, error) {
	return s.StartWithWorkflow("", node)
}

// StartWithWorkflow 以指定 workflow（空时按默认/唯一选择）开始一轮。
func (s *Store) StartWithWorkflow(workflow, node string) (StartResult, error) {
	return s.StartWithOptions(workflow, node, StartOptions{})
}

// StartWithOptions is StartWithWorkflow with optional actor/goal journal metadata.
func (s *Store) StartWithOptions(workflow, node string, opts StartOptions) (StartResult, error) {
	node = strings.TrimSpace(node)
	if node == "" {
		return StartResult{}, fmt.Errorf("round start 需要 --node")
	}
	opts.Actor = strings.TrimSpace(opts.Actor)
	opts.Goal = strings.TrimSpace(opts.Goal)
	access, accessErr := NormalizeAccess(opts.Access)
	if accessErr != nil {
		return StartResult{}, accessErr
	}
	if opts.Actor != "" && opts.Actor != "human" && opts.Actor != "agent" && opts.Actor != "system" {
		return StartResult{}, fmt.Errorf("round start actor 只能是 human / agent / system")
	}
	root := s.root
	projRaw, err := os.ReadFile(filepath.Join(root, "truss.project", "project.json"))
	if err != nil {
		return StartResult{}, fmt.Errorf("读取项目规格失败: %w", err)
	}
	wf, dagRaw, err := project.ReadWorkflow(filepath.Join(root, "truss.project"), workflow)
	if err != nil {
		return StartResult{}, err
	}
	var proj struct {
		Name              string   `json:"name"`
		Description       string   `json:"description"`
		Acceptance        []string `json:"acceptance"`
		RunsCacheMaxBytes int64    `json:"runsCacheMaxBytes"`
	}
	if err := json.Unmarshal(projRaw, &proj); err != nil {
		return StartResult{}, fmt.Errorf("project.json 非法: %w", err)
	}
	var dag struct {
		Nodes []json.RawMessage `json:"nodes"`
	}
	if err := json.Unmarshal(dagRaw, &dag); err != nil {
		return StartResult{}, fmt.Errorf("workflow 非法: %w", err)
	}
	var nodeSpec json.RawMessage
	after := map[string][]string{}
	for _, raw := range dag.Nodes {
		var n struct {
			ID    string   `json:"id"`
			After []string `json:"after"`
		}
		if json.Unmarshal(raw, &n) == nil && n.ID != "" {
			after[n.ID] = n.After
			if n.ID == node {
				nodeSpec = raw
			}
		}
	}
	if nodeSpec == nil {
		return StartResult{}, fmt.Errorf("workflow %q 中没有节点 %q", wf.ID, node)
	}
	upSeen := map[string]bool{}
	var upstream []string
	var collect func(string)
	collect = func(id string) {
		for _, p := range after[id] {
			if !upSeen[p] {
				upSeen[p] = true
				upstream = append(upstream, p)
				collect(p)
			}
		}
	}
	collect(node)
	if access == AccessRead {
		return s.startReadRound(wf.ID, node, opts, proj.Name+" — "+proj.Description, proj.Acceptance, upstream, nodeSpec)
	}
	now := time.Now().UTC()
	unlock, lerr := s.lock()
	if lerr != nil {
		return StartResult{}, lerr
	}
	defer unlock()
	st, err := s.State()
	if err != nil {
		return StartResult{}, err
	}
	var oldExpired *Round
	var oldJournal Journal
	if st.Round != nil && st.Round.Status == "started" {
		if now.Before(st.Round.LeaseExpiresAt) {
			// 同 session 的相同 start 重试幂等返回现有 round（不创建第二个、不换 fencing）。
			if strings.TrimSpace(opts.SessionID) != "" && strings.TrimSpace(st.Round.OwnerSessionID) == strings.TrimSpace(opts.SessionID) && st.Round.Workflow == wf.ID && st.Round.Node == node {
				existing := *st.Round
				ctxPack := Context{Node: existing.Node, Workflow: existing.Workflow, RoundID: existing.ID, StateVersion: st.StateVersion, ProjectDir: root, Brief: proj.Name + " — " + proj.Description, Acceptance: proj.Acceptance, Upstream: upstream, NodeSpec: nodeSpec}
				return StartResult{Round: existing, Context: ctxPack}, nil
			}
			owner := strings.TrimSpace(st.Round.OwnerSessionID)
			if owner == "" {
				owner = "unowned"
			}
			if owner != strings.TrimSpace(opts.SessionID) {
				return StartResult{}, fmt.Errorf("项目已有其他会话的 active write round %s（owner session %s，node=%s，lease 到 %s）；若你是父会话的子会话并继承该 round，直接在同一 round 内编辑即可，不要另开；否则只读问答可继续，编辑请等待该 round finish 或 lease 过期，不要自动开第二个", st.Round.ID, owner, st.Round.Node, st.Round.LeaseExpiresAt.Format(time.RFC3339))
			}
			return StartResult{}, fmt.Errorf("当前 session 已有 active write round %s（node=%s，lease 到 %s）；请先 finish，或继续使用该 round", st.Round.ID, st.Round.Node, st.Round.LeaseExpiresAt.Format(time.RFC3339))
		}
		// lease 过期：允许接管；旧 round 标记 expired，其 fencingToken 已失效。
		old := *st.Round
		old.Status = "expired"
		old.Outcome = "expired"
		old.FinishedAt = &now
		jOld, jerr := s.buildFinishJournal(old, Handoff{}, true, FinishOptions{})
		if jerr != nil {
			return StartResult{}, fmt.Errorf("旧 round journal 过期落定失败: %w", jerr)
		}
		oldExpired = &old
		oldJournal = jOld
		st.Last = &old
		st.Round = nil
	}
	st.FencingCounter++
	rid, idErr := newID()
	if idErr != nil {
		return StartResult{}, idErr
	}
	r := Round{ID: rid, Workflow: wf.ID, Node: node, OwnerSessionID: strings.TrimSpace(opts.SessionID), Status: "started", BaseVersion: st.StateVersion, StartedAt: now, FencingToken: st.FencingCounter, LeaseExpiresAt: now.Add(time.Hour), JournalPath: journalRelPath(rid), Access: access}
	st.Round = &r
	newJournal := Journal{RoundID: r.ID, Workflow: r.Workflow, Node: r.Node, OwnerSessionID: r.OwnerSessionID, Access: access, Actor: opts.Actor, Goal: opts.Goal, BaseVersion: r.BaseVersion, StartedAt: r.StartedAt.Format(time.RFC3339)}
	ids := []string{rid}
	if oldExpired != nil {
		ids = append(ids, oldExpired.ID)
	}
	snap, snapErr := s.captureSnapshot(ids...)
	if snapErr != nil {
		return StartResult{}, snapErr
	}
	if oldExpired != nil {
		if err := writeJournalForState(s, oldJournal); err != nil {
			return StartResult{}, snap.rollback(s, fmt.Errorf("旧 round journal 过期落定失败: %w", err))
		}
	}
	if err := writeJournalForState(s, newJournal); err != nil {
		return StartResult{}, snap.rollback(s, err)
	}
	if err := saveStateForState(s, st); err != nil {
		return StartResult{}, snap.rollback(s, err)
	}
	ctxPack := Context{Node: node, Workflow: wf.ID, RoundID: r.ID, StateVersion: st.StateVersion, ProjectDir: root, Brief: proj.Name + " — " + proj.Description, Acceptance: proj.Acceptance, Upstream: upstream, NodeSpec: nodeSpec}
	return StartResult{Round: r, Context: ctxPack}, nil
}

// FinishFenced 结束当前 round：校验 round id、stateVersion 未变、lease 未过期、fencingToken 匹配。
func (s *Store) FinishFenced(roundID, outcome, summary string, fencing uint64) (FinishResult, error) {
	return s.FinishWithHandoff(roundID, outcome, summary, fencing, Handoff{})
}

// FinishWithHandoff 是带结构化 handoff 的 finish：Artifacts/Next/OpenQuestions 随 round 保存。
func (s *Store) FinishWithHandoff(roundID, outcome, summary string, fencing uint64, handoff Handoff) (FinishResult, error) {
	return s.FinishWithOptions(roundID, outcome, summary, fencing, handoff, FinishOptions{})
}

// FinishWithOptions is FinishWithHandoff with optional actor/goal/manual decisions.
func (s *Store) FinishWithOptions(roundID, outcome, summary string, fencing uint64, handoff Handoff, opts FinishOptions) (FinishResult, error) {
	if strings.TrimSpace(roundID) == "" {
		return FinishResult{}, fmt.Errorf("round finish 需要 --round（round id 必填）")
	}
	if fencing == 0 {
		return FinishResult{}, fmt.Errorf("round finish 需要 --fencing（fencingToken 必填）")
	}
	root := s.root
	unlock, lerr := s.lock()
	if lerr != nil {
		return FinishResult{}, lerr
	}
	defer unlock()
	st, err := s.State()
	if err != nil {
		return FinishResult{}, err
	}
	if st.Round == nil || st.Round.Status != "started" {
		return FinishResult{}, fmt.Errorf("没有进行中的 round；先 start")
	}
	if st.Round.ID != strings.TrimSpace(roundID) {
		return FinishResult{}, fmt.Errorf("round id 不匹配: 当前 %s", st.Round.ID)
	}
	if time.Now().UTC().After(st.Round.LeaseExpiresAt) {
		return FinishResult{}, fmt.Errorf("round lease 已过期（fencing=%d）；请重新 start 获取新 lease", st.Round.FencingToken)
	}
	if st.Round.FencingToken != fencing {
		return FinishResult{}, fmt.Errorf("fencingToken 不匹配: current=%d got=%d（旧会话被抢占）", st.Round.FencingToken, fencing)
	}
	if st.StateVersion != st.Round.BaseVersion {
		return FinishResult{}, fmt.Errorf("stateVersion 冲突: base=%d current=%d；请重新 start/读取", st.Round.BaseVersion, st.StateVersion)
	}
	outcome = strings.TrimSpace(outcome)
	if outcome == "" {
		outcome = "ok"
	}
	if outcome != "ok" && outcome != "failed" {
		return FinishResult{}, fmt.Errorf("outcome 只能是 ok 或 failed")
	}
	opts.Actor = strings.TrimSpace(opts.Actor)
	opts.Goal = strings.TrimSpace(opts.Goal)
	if opts.Actor != "" && opts.Actor != "human" && opts.Actor != "agent" && opts.Actor != "system" {
		return FinishResult{}, fmt.Errorf("round finish actor 只能是 human / agent / system")
	}
	if strings.TrimSpace(summary) == "" {
		return FinishResult{}, fmt.Errorf("round finish 需要非空 summary（outcome=%s 时必填）", outcome)
	}
	rep := project.CheckProjectDir(filepath.Join(root, "truss.project"))
	if !rep.OK && outcome != "failed" {
		return FinishResult{}, fmt.Errorf("项目检查未通过（%d 条 violation）；修复后重试，或用 -outcome failed 记录失败", len(rep.Violations))
	}
	now := time.Now().UTC()
	done := *st.Round
	done.ChecksPassed = rep.OK
	done.CheckViolations = len(rep.Violations)
	done.Status = "finished"
	done.Outcome = outcome
	done.Summary = summary
	if len(handoff.Artifacts) > 0 || len(handoff.Next) > 0 || len(handoff.OpenQuestions) > 0 {
		h := handoff
		done.Handoff = &h
	}
	done.FinishedAt = &now
	done.JournalPath = journalRelPath(done.ID)
	j, err := s.buildFinishJournal(done, handoff, false, opts)
	if err != nil {
		return FinishResult{}, fmt.Errorf("finish journal 校验失败: %w", err)
	}
	snap, snapErr := s.captureSnapshot(done.ID)
	if snapErr != nil {
		return FinishResult{}, snapErr
	}
	st.Round = nil
	st.Last = &done
	st.StateVersion++
	if err := writeJournalForState(s, j); err != nil {
		return FinishResult{}, snap.rollback(s, err)
	}
	if err := saveStateForState(s, st); err != nil {
		return FinishResult{}, snap.rollback(s, err)
	}
	var assigned []JournalDecision
	if n := len(opts.Decisions); n > 0 && n <= len(j.Decisions) {
		assigned = append([]JournalDecision(nil), j.Decisions[len(j.Decisions)-n:]...)
	}
	return FinishResult{State: st, Round: done, Decisions: assigned}, nil
}

// ContextPack 只读生成一个节点的最小 context（不创建 round/runDir、不写状态）；供 `truss twc context` 和 MCP 使用。
func (s *Store) ContextPack(node string) (Context, error) {
	return s.ContextPackWithWorkflow("", node)
}

// ContextPackWithWorkflow 以指定 workflow（空时默认/唯一）生成 context。
func (s *Store) ContextPackWithWorkflow(workflow, node string) (Context, error) {
	node = strings.TrimSpace(node)
	if node == "" {
		return Context{}, fmt.Errorf("twc context 需要 --node")
	}
	root := s.root
	projRaw, err := os.ReadFile(filepath.Join(root, "truss.project", "project.json"))
	if err != nil {
		return Context{}, fmt.Errorf("读取项目规格失败: %w", err)
	}
	wf, dagRaw, err := project.ReadWorkflow(filepath.Join(root, "truss.project"), workflow)
	if err != nil {
		return Context{}, err
	}
	var proj struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Acceptance  []string `json:"acceptance"`
	}
	if err := json.Unmarshal(projRaw, &proj); err != nil {
		return Context{}, fmt.Errorf("project.json 非法: %w", err)
	}
	var dag struct {
		Nodes []json.RawMessage `json:"nodes"`
	}
	if err := json.Unmarshal(dagRaw, &dag); err != nil {
		return Context{}, fmt.Errorf("workflow 非法: %w", err)
	}
	var nodeSpec json.RawMessage
	after := map[string][]string{}
	for _, raw := range dag.Nodes {
		var n struct {
			ID    string   `json:"id"`
			After []string `json:"after"`
		}
		if json.Unmarshal(raw, &n) == nil && n.ID != "" {
			after[n.ID] = n.After
			if n.ID == node {
				nodeSpec = raw
			}
		}
	}
	if nodeSpec == nil {
		return Context{}, fmt.Errorf("workflow %q 中没有节点 %q", wf.ID, node)
	}
	upSeen := map[string]bool{}
	var upstream []string
	var collect func(string)
	collect = func(id string) {
		for _, p := range after[id] {
			if !upSeen[p] {
				upSeen[p] = true
				upstream = append(upstream, p)
				collect(p)
			}
		}
	}
	collect(node)
	st, lerr := s.State()
	if lerr != nil {
		return Context{}, lerr
	}
	return Context{Node: node, Workflow: wf.ID, StateVersion: st.StateVersion, ProjectDir: root, Brief: proj.Name + " — " + proj.Description, Acceptance: proj.Acceptance, Upstream: upstream, NodeSpec: nodeSpec}, nil
}

// Renew 续租当前 round：round id 与 fencingToken 必须匹配，lease 未过期；成功后延长 1 小时。
func (s *Store) Renew(roundID string, fencing uint64) (FinishResult, error) {
	if strings.TrimSpace(roundID) == "" {
		return FinishResult{}, fmt.Errorf("round renew 需要 --round")
	}
	if fencing == 0 {
		return FinishResult{}, fmt.Errorf("round renew 需要 --fencing")
	}
	unlock, lerr := s.lock()
	if lerr != nil {
		return FinishResult{}, lerr
	}
	defer unlock()
	st, err := s.State()
	if err != nil {
		return FinishResult{}, err
	}
	if st.Round == nil || st.Round.Status != "started" {
		return FinishResult{}, fmt.Errorf("没有进行中的 round")
	}
	if st.Round.ID != strings.TrimSpace(roundID) {
		return FinishResult{}, fmt.Errorf("round id 不匹配: 当前 %s", st.Round.ID)
	}
	if st.Round.FencingToken != fencing {
		return FinishResult{}, fmt.Errorf("fencingToken 不匹配")
	}
	now := time.Now().UTC()
	if now.After(st.Round.LeaseExpiresAt) {
		return FinishResult{}, fmt.Errorf("round lease 已过期，无法续租")
	}
	st.Round.LeaseExpiresAt = now.Add(time.Hour)
	if err := s.saveState(st); err != nil {
		return FinishResult{}, err
	}
	return FinishResult{State: st, Round: *st.Round}, nil
}
