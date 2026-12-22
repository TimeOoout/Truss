// 本文件（workflow_runs.go）：工作流运行历史（M21 运行状态查询）。
//
// 存储：<工作区根>/runs/workflows/<run-id>/run.json（与 workflow 引擎的运行目录同址）；
// 状态：running → succeeded / failed；GET /v1/runs 列表、GET /v1/runs/{id} 详情、页面与 CLI 共用。
//
// truss: v2.0.0-alpha
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"time"

	"github.com/TimeOoout/truss/internal/capability"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workflow"
)

var runIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// RunRecord 是一次 workflow 运行的持久化记录。
type RunRecord struct {
	RunID            string                     `json:"runId"`
	RoundID          string                     `json:"roundId,omitempty"`
	ProjectRoot      string                     `json:"projectRoot,omitempty"`
	Status           string                     `json:"status"` // running / waiting / succeeded / failed
	StartedAt        time.Time                  `json:"startedAt"`
	FinishedAt       *time.Time                 `json:"finishedAt,omitempty"`
	Result           *workflow.Result           `json:"result,omitempty"`
	PendingDecision  *workflow.DecisionRequest  `json:"pendingDecision,omitempty"`
	PendingApprovals []capability.Approval      `json:"pendingApprovals,omitempty"`
	Error            string                     `json:"error,omitempty"`
	Inputs           map[string]json.RawMessage `json:"inputs,omitempty"`
}

func (s *stack) runsRoot() string {
	if s.runsDir != "" {
		return s.runsDir
	}
	return ""
}

func projectRunsDir(dataDir, projectID string) string {
	return filepath.Join(dataDir, "projects", projectID, "runs", "workflows")
}

func ensureRunDir(root, runID string) (string, error) {
	if !runIDPattern.MatchString(runID) {
		return "", fmt.Errorf("非法 run id %q", runID)
	}
	runDir := filepath.Join(root, runID)
	for _, sub := range []string{"input", "shared", "output", "tmp"} {
		if err := os.MkdirAll(filepath.Join(runDir, sub), 0o755); err != nil {
			return "", err
		}
	}
	return runDir, nil
}

func (s *stack) saveRun(rec RunRecord) error {
	root := s.runsRoot()
	if root == "" {
		return nil
	}
	dir := filepath.Join(root, rec.RunID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "run-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// CR-308：原子替换，轮询永远读到完整 JSON。Windows 上并发 reader 可能短暂
	// 持有目标文件句柄使 Rename 返回 access denied，此时稍后重试同一替换。
	return renameRunRecord(tmpName, filepath.Join(dir, "run.json"))
}

func renameRunRecord(oldName, newName string) error {
	deadline := time.Now().Add(2 * time.Second)
	for {
		err := os.Rename(oldName, newName)
		if err == nil {
			return nil
		}
		if runtime.GOOS != "windows" || !os.IsPermission(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// runRoots 汇总当前活动工作区与所有已登记项目的 runs/workflows 目录（M34 多项目）。
func (s *stack) runRoots() []string {
	var out []string
	seen := map[string]bool{}
	addRoot := func(root string) {
		if root == "" {
			return
		}
		root = filepath.Clean(root)
		if !seen[root] {
			seen[root] = true
			out = append(out, root)
		}
	}
	addRoot(s.runsRoot())
	// 扫描 dataDir/projects/<id>/runs/workflows（自描述项目目录，不依赖 workspace）。
	if s.dataDir != "" {
		if entries, err := os.ReadDir(filepath.Join(s.dataDir, "projects")); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				addRoot(projectRunsDir(s.dataDir, e.Name()))
			}
		}
	}
	return out
}

func (s *stack) readRunAt(root, id string) (RunRecord, error) {
	var rec RunRecord
	raw, err := os.ReadFile(filepath.Join(root, id, "run.json"))
	if err != nil {
		return rec, err
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		return rec, fmt.Errorf("运行记录损坏: %w", err)
	}
	return rec, nil
}

// listRuns 返回所有已知项目的运行记录（按开始时间倒序）；没有运行目录时返回空切片。
func (s *stack) listRuns() []RunRecord {
	out := []RunRecord{}
	seen := map[string]bool{}
	for _, root := range s.runRoots() {
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() || !runIDPattern.MatchString(e.Name()) || seen[e.Name()] {
				continue
			}
			rec, rerr := s.readRunAt(root, e.Name())
			if rerr == nil {
				seen[e.Name()] = true
				out = append(out, rec)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].RunID > out[j].RunID
		}
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	return out
}

func projectRootFromTokenDir(dir string) string {
	dir = filepath.Clean(dir)
	if filepath.Base(dir) == project.DirName {
		dir = filepath.Dir(dir)
	}
	return canonicalProjectDir(dir)
}

func (s *stack) listRunsForProject(dir string) (any, error) {
	want := projectRootFromTokenDir(dir)
	out := []RunRecord{}
	for _, rec := range s.listRuns() {
		if canonicalProjectDir(rec.ProjectRoot) == want {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (s *stack) getRunForProject(dir, id string) (any, error) {
	rec, err := s.getRun(id)
	if err != nil {
		return nil, err
	}
	if canonicalProjectDir(rec.ProjectRoot) != projectRootFromTokenDir(dir) {
		return nil, fmt.Errorf("未找到 run %q", id)
	}
	return rec, nil
}

// getRun 读取一个运行记录；id 必须是安全 slug（防路径穿越）。
func (s *stack) getRun(id string) (RunRecord, error) {
	var rec RunRecord
	if !runIDPattern.MatchString(id) {
		return rec, fmt.Errorf("非法 run id %q", id)
	}
	roots := s.runRoots()
	if len(roots) == 0 {
		return rec, errors.New("没有工作区，运行历史不可用")
	}
	var lastErr error
	found := false
	for _, root := range roots {
		r, err := s.readRunAt(root, id)
		if err == nil {
			rec, found = r, true
			break
		}
		lastErr = err
	}
	if !found {
		return rec, lastErr
	}
	if mgr := s.approvalsForProjectRoot(rec.ProjectRoot); mgr != nil {
		if rec.Status == "running" || rec.Status == "waiting" {
			for _, ap := range mgr.List("pending") {
				if ap.RunID == rec.RunID {
					rec.PendingApprovals = append(rec.PendingApprovals, ap)
				}
			}
		}
	}
	return rec, nil
}

// findRunRoot 找到记录 run id 的 runs/workflows 目录（支持跨项目/独立 workspace 的 decision answer）。
func (s *stack) findRunRoot(id string) (string, error) {
	if !runIDPattern.MatchString(id) {
		return "", fmt.Errorf("非法 run id %q", id)
	}
	for _, root := range s.runRoots() {
		if _, err := os.Stat(filepath.Join(root, id, "run.json")); err == nil {
			return root, nil
		}
	}
	return "", fmt.Errorf("未找到 run %q", id)
}

func (s *stack) approvalsForProjectRoot(root string) *capability.ApprovalManager {
	s.projectsMu.Lock()
	defer s.projectsMu.Unlock()
	for _, p := range s.projects {
		if canonicalProjectDir(p.Root) == canonicalProjectDir(root) {
			return p.Approvals
		}
	}
	return nil
}

// registerRun 登记一个活动运行；单 run 时 project:/run: 指向它，多 run 并发时 fail closed。
func (s *stack) registerRun(id, projectRoot, runDir string) error {
	s.runStateMu.Lock()
	if s.activeRuns == nil {
		s.activeRuns = map[string]runScope{}
	}
	s.activeRuns[id] = runScope{projectRoot: projectRoot, runDir: runDir}
	s.syncRunRootsLocked()
	s.runStateMu.Unlock()
	jerr := s.recordRunEvent(projectRoot, id, "started")
	if jerr != nil && s.logf != nil {
		s.logf("round.journal.append_failed", map[string]any{"runId": id, "error": jerr.Error()})
	}
	root := s.rootStack()
	root.activeIDsMu.Lock()
	if root.activeRunIDs == nil {
		root.activeRunIDs = map[string]bool{}
	}
	root.activeRunIDs[id] = true
	if root.activeProjects == nil {
		root.activeProjects = map[string]int{}
	}
	root.activeProjects[canonicalProjectDir(projectRoot)]++
	root.activeIDsMu.Unlock()
	if s.ownContext != nil {
		s.projectsMu.Lock()
		gen := s.ownContext.RuntimeGen
		s.projectsMu.Unlock()
		s.publishActivity(s.ownContext, gen)
		// Retire an old generation once its last active run finishes (ActiveRun count hit zero).
		s.projectsMu.Lock()
		var retire *stack
		if s.ownContext.Runtime != nil && s.ownContext.Runtime.runtimeGen != s.ownContext.RuntimeGen && !s.ownContext.Runtime.hasActiveRuns() {
			retire = s.ownContext.Runtime
			s.ownContext.Runtime = nil
		}
		s.projectsMu.Unlock()
		if retire != nil {
			if sched := retire.schedNow(); sched != nil {
				_ = sched.Stop(context.Background())
			}
		}
	}
	return jerr
}

func (s *stack) unregisterRun(id string) error {
	s.runStateMu.Lock()
	scope := s.activeRuns[id]
	delete(s.activeRuns, id)
	s.syncRunRootsLocked()
	s.runStateMu.Unlock()
	runStatus := "finished"
	if rec, rerr := s.getRun(id); rerr == nil && rec.Status == "failed" {
		runStatus = "failed"
	}
	jerr := s.recordRunEvent(scope.projectRoot, id, runStatus)
	if jerr != nil {
		if rec, rerr := s.getRun(id); rerr == nil {
			if rec.Error != "" {
				rec.Error += "; "
			}
			rec.Error += fmt.Sprintf("RoundJournal 终态 action 写入失败: %v", jerr)
			if serr := s.saveRun(rec); serr != nil && s.logf != nil {
				s.logf("round.journal.error_record_failed", map[string]any{"runId": id, "error": serr.Error()})
			}
		}
		if s.logf != nil {
			s.logf("round.journal.append_failed", map[string]any{"runId": id, "error": jerr.Error()})
		}
	}
	root := s.rootStack()
	root.activeIDsMu.Lock()
	delete(root.activeRunIDs, id)
	if root.activeProjects != nil {
		key := canonicalProjectDir(scope.projectRoot)
		if root.activeProjects[key] <= 1 {
			delete(root.activeProjects, key)
		} else {
			root.activeProjects[key]--
		}
	}
	root.activeIDsMu.Unlock()
	if s.ownContext != nil {
		s.projectsMu.Lock()
		gen := s.ownContext.RuntimeGen
		s.projectsMu.Unlock()
		s.publishActivity(s.ownContext, gen)
	}
	return jerr
}

func (s *stack) hasActiveRunForProject(projectRoot string) bool {
	root := s.rootStack()
	root.activeIDsMu.Lock()
	defer root.activeIDsMu.Unlock()
	return root.activeProjects[canonicalProjectDir(projectRoot)] > 0
}

func (s *stack) rootStack() *stack {
	if s.root != nil {
		return s.root
	}
	return s
}

// preserveRunIDs 汇总整个宿主的活动 run id（含项目 runtime/fork），供 runs 缓存清理 protect。
func (s *stack) preserveRunIDs() map[string]bool {
	root := s.rootStack()
	root.activeIDsMu.Lock()
	defer root.activeIDsMu.Unlock()
	out := map[string]bool{}
	for id := range root.activeRunIDs {
		out[id] = true
	}
	return out
}

func (s *stack) syncRunRootsLocked() {
	if h := s.hostNow(); h != nil {
		s.applyRunRootsLocked(h)
	}
}

// applyRunRootsLocked 把 activeRuns 的根状态应用到指定 Host（调用方持 runStateMu）。
func (s *stack) applyRunRootsLocked(h *capability.Host) {
	if h == nil {
		return
	}
	switch len(s.activeRuns) {
	case 0:
		h.SetProjectRoot(s.projectRootDir())
		h.SetRunRoot("")
		h.SetRunID("")
	case 1:
		for id, r := range s.activeRuns {
			h.SetProjectRoot(r.projectRoot)
			h.SetRunRoot(r.runDir)
			h.SetRunID(id)
		}
	default:
		// 并发多个 run：run:/project: 无法无歧义归属，明确关闭，等降到 1 个再恢复。
		h.SetProjectRoot("")
		h.SetRunRoot("")
		h.SetRunID("")
	}
}
