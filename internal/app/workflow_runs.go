// 本文件（workflow_runs.go）：工作流运行历史的 app 协调层。
//
// 存储、目录、列表、缓存策略和恢复实现已迁到 internal/storage/runstore；本文件保留
// 活动 run 注册表、项目归属过滤、审批注入和 Host run root 协调。
//
// truss: v2.7.10-alpha
package app

import (
	"context"
	"fmt"

	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/platform/capability"
	"github.com/TimeOoout/truss/internal/storage/runstore"
)

// RunRecord 是 runstore.Record 的兼容别名；字段与 JSON 格式不变。
type RunRecord = runstore.Record

func (s *stack) runStore() runstore.Store {
	return runstore.Store{DataDir: s.dataDir, RunsDir: s.runsDir}
}

func (s *stack) runsRoot() string { return s.runStore().Root() }

func (s *stack) saveRun(rec RunRecord) error { return s.runStore().Save(rec) }

func (s *stack) listRuns() []RunRecord { return s.runStore().List() }

func (s *stack) listRunsForProject(dir string) (any, error) {
	want := host.ProjectRootFromTokenDir(dir)
	out := []RunRecord{}
	for _, rec := range s.listRuns() {
		if host.CanonicalProjectDir(rec.ProjectRoot) == want {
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
	if host.CanonicalProjectDir(rec.ProjectRoot) != host.ProjectRootFromTokenDir(dir) {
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
	s.projectReg().Lock()
	defer s.projectReg().Unlock()
	for _, p := range s.projectReg().ProjectsLocked() {
		if host.CanonicalProjectDir(p.Root) == host.CanonicalProjectDir(root) {
			return p.Approvals
		}
	}
	return nil
}

// registerRun 登记一个活动运行；单 run 时 project:/run: 指向它，多 run 并发时 fail closed。
func (s *stack) registerRun(id, projectRoot, runDir string) error {
	s.runState.Register(id, projectRoot, runDir, s.hostNow(), s.projectRootDir())
	jerr := s.recordRunEvent(projectRoot, id, "started")
	if jerr != nil && s.logf != nil {
		s.logf("round.journal.append_failed", map[string]any{"runId": id, "error": jerr.Error()})
	}
	root := s.rootStack()
	root.runState.AddRootRun(id, projectRoot)
	if s.ownContext != nil {
		s.projectReg().Lock()
		gen := s.ownContext.RuntimeGen
		s.projectReg().Unlock()
		s.publishActivity(s.ownContext, gen)
		// Retire an old generation once its last active run finishes (ActiveRun count hit zero).
		s.projectReg().Lock()
		var retire *stack
		if s.ownContext.Runtime != nil && s.ownContext.Runtime.runtimeGen != s.ownContext.RuntimeGen && !s.ownContext.Runtime.hasActiveRuns() {
			retire = s.ownContext.Runtime
			s.ownContext.Runtime = nil
		}
		s.projectReg().Unlock()
		if retire != nil {
			if sched := retire.schedNow(); sched != nil {
				_ = sched.Stop(context.Background())
			}
		}
	}
	return jerr
}

func (s *stack) unregisterRun(id string) error {
	scope := s.runState.Unregister(id, s.hostNow(), s.projectRootDir())
	runStatus := "finished"
	if rec, rerr := s.getRun(id); rerr == nil && (rec.Status == "failed" || rec.Status == runstore.StatusSucceededWithSkips) {
		// CR-387：partial run 在 journal 里按 failed run action 记账（journal 结果只有 ok/failed），
		// 避免把带失败节点的 run 记成干净成功。
		runStatus = "failed"
	}
	jerr := s.recordRunEvent(scope.ProjectRoot, id, runStatus)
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
	if s.ownContext != nil {
		s.projectReg().Lock()
		gen := s.ownContext.RuntimeGen
		s.projectReg().Unlock()
		s.publishActivity(s.ownContext, gen)
	}
	// Remove the root-level active marker only after the final activity/journal writes:
	// tests and cache-protection callers wait on preserveRunIDs, so earlier removal races TempDir cleanup.
	root := s.rootStack()
	root.runState.RemoveRootRun(id, scope.ProjectRoot)
	return jerr
}

func (s *stack) hasActiveRunForProject(projectRoot string) bool {
	root := s.rootStack()
	return root.runState.HasActiveProject(projectRoot)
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
	return root.runState.PreserveIDs()
}

func (s *stack) registerRunCancel(runID string, cancel context.CancelFunc) {
	if cancel == nil {
		return
	}
	s.rootStack().runCancels.Store(runID, cancel)
}

func (s *stack) unregisterRunCancel(runID string) {
	s.rootStack().runCancels.Delete(runID)
}

// cancelRun cancels the live context for an active run. Completed/unknown run
// IDs are rejected instead of inventing a successful cancellation.
func (s *stack) cancelRun(runID string) error {
	if runID == "" {
		return fmt.Errorf("缺少 run id")
	}
	v, ok := s.rootStack().runCancels.Load(runID)
	if !ok {
		return fmt.Errorf("run %s 不是活动运行或已结束，无法取消", runID)
	}
	cancel, ok := v.(context.CancelFunc)
	if !ok || cancel == nil {
		return fmt.Errorf("run %s 的取消入口不可用", runID)
	}
	cancel()
	return nil
}
