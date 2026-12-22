// 本文件（workflow_runs.go）：工作流运行历史的 app 协调层。
//
// 存储、目录、列表、缓存策略和恢复实现已迁到 internal/runstore；本文件保留
// 活动 run 注册表、项目归属过滤、审批注入和 Host run root 协调。
//
// truss: v2.5.8-alpha
package app

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/TimeOoout/truss/internal/capability"
	"github.com/TimeOoout/truss/internal/runstore"
	"github.com/TimeOoout/truss/twc/project"
)

// RunRecord 是 runstore.Record 的兼容别名；字段与 JSON 格式不变。
type RunRecord = runstore.Record

func (s *stack) runStore() runstore.Store {
	return runstore.Store{DataDir: s.dataDir, RunsDir: s.runsDir}
}

func (s *stack) runsRoot() string { return s.runStore().Root() }

func (s *stack) saveRun(rec RunRecord) error { return s.runStore().Save(rec) }

func (s *stack) listRuns() []RunRecord { return s.runStore().List() }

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

func (s *stack) getRun(id string) (RunRecord, error) {
	rec, err := s.runStore().Get(id)
	if err != nil {
		return rec, err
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

func (s *stack) findRunRoot(id string) (string, error) {
	return s.runStore().FindRoot(id)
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
