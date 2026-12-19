// Package round 实现 M30 第一片：项目级 stateVersion + round start/finish 检查点（无 lease）。
//
// 状态文件在 <projectRoot>/.truss/rounds.json（运行时、不提交）；原子写 + baseVersion 冲突检测。
//
// truss: v2.2.0-alpha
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

type Round struct {
	ID              string     `json:"id"`
	Node            string     `json:"node"`
	Status          string     `json:"status"` // started / finished
	Outcome         string     `json:"outcome,omitempty"`
	Summary         string     `json:"summary,omitempty"`
	BaseVersion     int        `json:"baseVersion"`
	StartedAt       time.Time  `json:"startedAt"`
	FinishedAt      *time.Time `json:"finishedAt,omitempty"`
	ChecksPassed    bool       `json:"checksPassed,omitempty"`
	CheckViolations int        `json:"checkViolations,omitempty"`
}

type State struct {
	StateVersion int    `json:"stateVersion"`
	Round        *Round `json:"round,omitempty"`
	Last         *Round `json:"last,omitempty"`
}

type Context struct {
	Node         string          `json:"node"`
	RoundID      string          `json:"roundId"`
	StateVersion int             `json:"stateVersion"`
	ProjectDir   string          `json:"projectDir"`
	Project      json.RawMessage `json:"project"`
	Workflow     json.RawMessage `json:"workflow"`
	NodeSpec     json.RawMessage `json:"nodeSpec"`
}

type StartResult struct {
	Round   Round   `json:"round"`
	Context Context `json:"context"`
}

type FinishResult struct {
	State State `json:"state"`
	Round Round `json:"round"`
}

func statePath(projectDir string) string { return filepath.Join(projectDir, ".truss", "rounds.json") }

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

func newID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return time.Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b)
}

// Start 开始一轮：要求没有未 finish 的 active round；stateVersion 不变。
func Start(dir, node string) (StartResult, error) {
	node = strings.TrimSpace(node)
	if node == "" {
		return StartResult{}, fmt.Errorf("round start 需要 --node")
	}
	root, err := projectRoot(dir)
	if err != nil {
		return StartResult{}, err
	}
	projRaw, err := os.ReadFile(filepath.Join(root, "truss.project", "project.json"))
	if err != nil {
		return StartResult{}, fmt.Errorf("读取项目规格失败: %w", err)
	}
	dagRaw, err := os.ReadFile(filepath.Join(root, "truss.project", "workflow.dag.json"))
	if err != nil {
		return StartResult{}, fmt.Errorf("读取 workflow 失败: %w", err)
	}
	var dag struct {
		Nodes []json.RawMessage `json:"nodes"`
	}
	if err := json.Unmarshal(dagRaw, &dag); err != nil {
		return StartResult{}, fmt.Errorf("workflow.dag.json 非法: %w", err)
	}
	var nodeSpec json.RawMessage
	for _, raw := range dag.Nodes {
		var n struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &n) == nil && n.ID == node {
			nodeSpec = raw
			break
		}
	}
	if nodeSpec == nil {
		return StartResult{}, fmt.Errorf("workflow 中没有节点 %q", node)
	}
	st, err := load(root)
	if err != nil {
		return StartResult{}, err
	}
	if st.Round != nil && st.Round.Status == "started" {
		return StartResult{}, fmt.Errorf("项目已有进行中的 round %s（node=%s）；先 finish", st.Round.ID, st.Round.Node)
	}
	r := Round{ID: newID(), Node: node, Status: "started", BaseVersion: st.StateVersion, StartedAt: time.Now().UTC()}
	st.Round = &r
	if err := save(root, st); err != nil {
		return StartResult{}, err
	}
	return StartResult{Round: r, Context: Context{Node: node, RoundID: r.ID, StateVersion: st.StateVersion, ProjectDir: root, Project: json.RawMessage(projRaw), Workflow: json.RawMessage(dagRaw), NodeSpec: nodeSpec}}, nil
}

// Finish 结束当前 round：要求 round id 匹配、stateVersion 未变（并发冲突拒绝），成功后 stateVersion+1。
func Finish(dir, roundID, outcome, summary string) (FinishResult, error) {
	root, err := projectRoot(dir)
	if err != nil {
		return FinishResult{}, err
	}
	st, err := load(root)
	if err != nil {
		return FinishResult{}, err
	}
	if st.Round == nil || st.Round.Status != "started" {
		return FinishResult{}, fmt.Errorf("没有进行中的 round；先 start")
	}
	if strings.TrimSpace(roundID) != "" && st.Round.ID != strings.TrimSpace(roundID) {
		return FinishResult{}, fmt.Errorf("round id 不匹配: 当前 %s", st.Round.ID)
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
	done.FinishedAt = &now
	st.Round = nil
	st.Last = &done
	st.StateVersion++
	if err := save(root, st); err != nil {
		return FinishResult{}, err
	}
	return FinishResult{State: st, Round: done}, nil
}
