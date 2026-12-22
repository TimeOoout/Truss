// Package round 实现 M30：项目级 stateVersion + round start/finish 检查点（lease/fencing/context/handoff）。
//
// Host 调用 SetDataDir 后状态文件在 <dataDir>/projects/<id>/rounds.json；默认兼容 <projectRoot>/.truss/rounds.json。
// 原子写 + baseVersion 冲突检测。
//
// truss: v2.2.0-alpha
package round

import (
	"crypto/rand"
	"crypto/sha256"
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
	Actor string
	Goal  string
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

type Round struct {
	ID              string     `json:"id"`
	Workflow        string     `json:"workflow,omitempty"`
	Node            string     `json:"node"`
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

var dataDirOverride string

// SetDataDir makes round state live under <dataDir>/projects/<id>/rounds.json (0082 Host authority).
// Empty restores the legacy <project>/.truss/rounds.json path (used by compatibility tests/tools).
func SetDataDir(dir string) { dataDirOverride = strings.TrimSpace(dir) }

func roundProjectID(projectDir string) string {
	pj := projectDir
	if filepath.Base(filepath.Clean(pj)) != project.DirName {
		pj = filepath.Join(pj, project.DirName)
	}
	if abs, err := filepath.Abs(pj); err == nil {
		pj = abs
	}
	if real, err := filepath.EvalSymlinks(pj); err == nil {
		pj = real
	}
	sum := sha256.Sum256([]byte(filepath.Clean(pj)))
	return hex.EncodeToString(sum[:8])
}

func statePath(projectDir string) string {
	if dataDirOverride != "" {
		return filepath.Join(dataDirOverride, "projects", roundProjectID(projectDir), "rounds.json")
	}
	return filepath.Join(projectDir, ".truss", "rounds.json")
}

// ReadState 读取项目的 round 检查点状态（只读；未 start 过时返回零值状态）。
func ReadState(dir string) (State, error) {
	root, err := projectRoot(dir)
	if err != nil {
		return State{}, err
	}
	return load(root)
}

// ReadStateAt reads state directly from a known project directory without requiring truss.project/.
// This is used by records-only validation where the records tree may not be a full Truss project.
func ReadStateAt(projectDir string) (State, error) {
	return load(projectDir)
}

func load(projectDir string) (State, error) {
	raw, err := os.ReadFile(statePath(projectDir))
	if os.IsNotExist(err) {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, fmt.Errorf("rounds.json 非法: %w", err)
	}
	return st, nil
}

func save(projectDir string, st State) error {
	dir := filepath.Dir(statePath(projectDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "rounds-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, statePath(projectDir))
}

func projectRoot(dir string) (string, error) {
	pjDir, err := project.FindProjectRoot(dir)
	if err != nil {
		return "", err
	}
	return filepath.Dir(pjDir), nil
}

func newID() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("生成 round id 失败: %w", err)
	}
	return time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b), nil
}

// Start 开始一轮：要求没有未 finish 的 active round；stateVersion 不变。
func Start(dir, node string) (StartResult, error) {
	return StartWithWorkflow(dir, "", node)
}

// StartWithWorkflow 以指定 workflow（空时按默认/唯一选择）开始一轮。
func StartWithWorkflow(dir, workflow, node string) (StartResult, error) {
	return StartWithOptions(dir, workflow, node, StartOptions{})
}

// StartWithOptions is StartWithWorkflow with optional actor/goal journal metadata.
func StartWithOptions(dir, workflow, node string, opts StartOptions) (StartResult, error) {
	node = strings.TrimSpace(node)
	if node == "" {
		return StartResult{}, fmt.Errorf("round start 需要 --node")
	}
	opts.Actor = strings.TrimSpace(opts.Actor)
	opts.Goal = strings.TrimSpace(opts.Goal)
	if opts.Actor != "" && opts.Actor != "human" && opts.Actor != "agent" && opts.Actor != "system" {
		return StartResult{}, fmt.Errorf("round start actor 只能是 human / agent / system")
	}
	root, err := projectRoot(dir)
	if err != nil {
		return StartResult{}, err
	}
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
	now := time.Now().UTC()
	unlock, lerr := acquireRoundLock(root)
	if lerr != nil {
		return StartResult{}, lerr
	}
	defer unlock()
	st, err := load(root)
	if err != nil {
		return StartResult{}, err
	}
	origState, stateExisted, snapErr := snapshotState(root)
	if snapErr != nil {
		return StartResult{}, snapErr
	}
	if st.Round != nil && st.Round.Status == "started" {
		if now.Before(st.Round.LeaseExpiresAt) {
			return StartResult{}, fmt.Errorf("项目已有进行中的 round %s（node=%s，lease 到 %s）；先 finish", st.Round.ID, st.Round.Node, st.Round.LeaseExpiresAt.Format(time.RFC3339))
		}
		// lease 过期：允许接管；旧 round 标记 expired，其 fencingToken 已失效。
		old := *st.Round
		old.Status = "expired"
		old.Outcome = "expired"
		old.FinishedAt = &now
		if err := finishJournal(root, old, Handoff{}, true, FinishOptions{}); err != nil {
			return StartResult{}, fmt.Errorf("旧 round journal 过期落定失败: %w", err)
		}
		st.Last = &old
		st.Round = nil
	}
	st.FencingCounter++
	rid, idErr := newID()
	if idErr != nil {
		return StartResult{}, idErr
	}
	r := Round{ID: rid, Workflow: wf.ID, Node: node, Status: "started", BaseVersion: st.StateVersion, StartedAt: now, FencingToken: st.FencingCounter, LeaseExpiresAt: now.Add(time.Hour), JournalPath: journalRelPath(rid)}
	st.Round = &r
	if err := saveRoundStateAndJournal(root, st, Journal{RoundID: r.ID, Workflow: r.Workflow, Node: r.Node, Actor: opts.Actor, Goal: opts.Goal, BaseVersion: r.BaseVersion, StartedAt: r.StartedAt.Format(time.RFC3339)}, origState, stateExisted); err != nil {
		return StartResult{}, err
	}
	ctxPack := Context{Node: node, Workflow: wf.ID, RoundID: r.ID, StateVersion: st.StateVersion, ProjectDir: root, Brief: proj.Name + " — " + proj.Description, Acceptance: proj.Acceptance, Upstream: upstream, NodeSpec: nodeSpec}
	return StartResult{Round: r, Context: ctxPack}, nil
}

// FinishFenced 结束当前 round：校验 round id、stateVersion 未变、lease 未过期、fencingToken 匹配。
func FinishFenced(dir, roundID, outcome, summary string, fencing uint64) (FinishResult, error) {
	return FinishWithHandoff(dir, roundID, outcome, summary, fencing, Handoff{})
}

// FinishWithHandoff 是带结构化 handoff 的 finish：Artifacts/Next/OpenQuestions 随 round 保存。
func FinishWithHandoff(dir, roundID, outcome, summary string, fencing uint64, handoff Handoff) (FinishResult, error) {
	return FinishWithOptions(dir, roundID, outcome, summary, fencing, handoff, FinishOptions{})
}

// FinishWithOptions is FinishWithHandoff with optional actor/goal/manual decisions.
func FinishWithOptions(dir, roundID, outcome, summary string, fencing uint64, handoff Handoff, opts FinishOptions) (FinishResult, error) {
	if strings.TrimSpace(roundID) == "" {
		return FinishResult{}, fmt.Errorf("round finish 需要 --round（round id 必填）")
	}
	if fencing == 0 {
		return FinishResult{}, fmt.Errorf("round finish 需要 --fencing（fencingToken 必填）")
	}
	root, err := projectRoot(dir)
	if err != nil {
		return FinishResult{}, err
	}
	unlock, lerr := acquireRoundLock(root)
	if lerr != nil {
		return FinishResult{}, lerr
	}
	defer unlock()
	st, err := load(root)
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
	j, err := buildFinishJournal(root, done, handoff, false, opts)
	if err != nil {
		return FinishResult{}, fmt.Errorf("finish journal 校验失败: %w", err)
	}
	origState, stateExisted, snapErr := snapshotState(root)
	if snapErr != nil {
		return FinishResult{}, snapErr
	}
	st.Round = nil
	st.Last = &done
	st.StateVersion++
	if err := saveRoundStateAndJournal(root, st, j, origState, stateExisted); err != nil {
		return FinishResult{}, err
	}
	var assigned []JournalDecision
	if n := len(opts.Decisions); n > 0 && n <= len(j.Decisions) {
		assigned = append([]JournalDecision(nil), j.Decisions[len(j.Decisions)-n:]...)
	}
	return FinishResult{State: st, Round: done, Decisions: assigned}, nil
}

// ContextPack 只读生成一个节点的最小 context（不创建 round/runDir、不写状态）；供 `truss twc context` 和 MCP 使用。
func ContextPack(dir, node string) (Context, error) {
	return ContextPackWithWorkflow(dir, "", node)
}

// ContextPackWithWorkflow 以指定 workflow（空时默认/唯一）生成 context。
func ContextPackWithWorkflow(dir, workflow, node string) (Context, error) {
	node = strings.TrimSpace(node)
	if node == "" {
		return Context{}, fmt.Errorf("twc context 需要 --node")
	}
	root, err := projectRoot(dir)
	if err != nil {
		return Context{}, err
	}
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
	st, lerr := load(root)
	if lerr != nil {
		return Context{}, lerr
	}
	return Context{Node: node, Workflow: wf.ID, StateVersion: st.StateVersion, ProjectDir: root, Brief: proj.Name + " — " + proj.Description, Acceptance: proj.Acceptance, Upstream: upstream, NodeSpec: nodeSpec}, nil
}

// Renew 续租当前 round：round id 与 fencingToken 必须匹配，lease 未过期；成功后延长 1 小时。
func Renew(dir, roundID string, fencing uint64) (FinishResult, error) {
	if strings.TrimSpace(roundID) == "" {
		return FinishResult{}, fmt.Errorf("round renew 需要 --round")
	}
	if fencing == 0 {
		return FinishResult{}, fmt.Errorf("round renew 需要 --fencing")
	}
	root, err := projectRoot(dir)
	if err != nil {
		return FinishResult{}, err
	}
	unlock, lerr := acquireRoundLock(root)
	if lerr != nil {
		return FinishResult{}, lerr
	}
	defer unlock()
	st, err := load(root)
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
	if err := save(root, st); err != nil {
		return FinishResult{}, err
	}
	return FinishResult{State: st, Round: *st.Round}, nil
}
