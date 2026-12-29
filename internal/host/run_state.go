// 本文件（run_state.go）：Host 活动 run 状态（本地 scopes + root 宿主汇总计数）。
//
// 单 run 时把 project:/run: 写到 capability host；多 run 并发时 fail closed。
// root 的 activeRunIDs/activeProjects 只做跨项目 runtime 的汇总与缓存保护。
//
// truss: v2.7.5-alpha

package host

import (
	"sync"

	"github.com/TimeOoout/truss/internal/platform/capability"
)

// RunScope is one active workflow run's directory scope.
type RunScope struct {
	ProjectRoot string
	RunDir      string
}

// RunState holds active run scopes for a stack and host-wide root summaries.
type RunState struct {
	runMu      sync.Mutex
	activeRuns map[string]RunScope
	rootsMu    sync.Mutex
	activeIDs  map[string]bool
	activeProj map[string]int
}

// NewRunState creates an empty active run state.
func NewRunState() *RunState { return &RunState{} }

func (r *RunState) applyRootsLocked(h *capability.Host, defaultProjectRoot string) {
	if h == nil {
		return
	}
	switch len(r.activeRuns) {
	case 0:
		h.SetProjectRoot(defaultProjectRoot)
		h.SetRunRoot("")
		h.SetRunID("")
	case 1:
		for id, scope := range r.activeRuns {
			h.SetProjectRoot(scope.ProjectRoot)
			h.SetRunRoot(scope.RunDir)
			h.SetRunID(id)
		}
	default:
		// 并发多个 run：run:/project: 无法无歧义归属，明确关闭，等降到 1 个再恢复。
		h.SetProjectRoot("")
		h.SetRunRoot("")
		h.SetRunID("")
	}
}

// Register records an active run scope and re-applies the single/multi-run host roots.
func (r *RunState) Register(id, projectRoot, runDir string, h *capability.Host, defaultProjectRoot string) {
	r.runMu.Lock()
	if r.activeRuns == nil {
		r.activeRuns = map[string]RunScope{}
	}
	r.activeRuns[id] = RunScope{ProjectRoot: projectRoot, RunDir: runDir}
	r.applyRootsLocked(h, defaultProjectRoot)
	r.runMu.Unlock()
}

// Unregister removes an active run scope and re-applies host roots; returns its prior scope.
func (r *RunState) Unregister(id string, h *capability.Host, defaultProjectRoot string) RunScope {
	r.runMu.Lock()
	scope := r.activeRuns[id]
	delete(r.activeRuns, id)
	r.applyRootsLocked(h, defaultProjectRoot)
	r.runMu.Unlock()
	return scope
}

// ApplyHostRoots re-applies active run roots after a new capability host is installed.
func (r *RunState) ApplyHostRoots(h *capability.Host, defaultProjectRoot string) {
	r.runMu.Lock()
	r.applyRootsLocked(h, defaultProjectRoot)
	r.runMu.Unlock()
}

// HasActiveRuns reports whether this stack has any active run scope.
func (r *RunState) HasActiveRuns() bool {
	r.runMu.Lock()
	defer r.runMu.Unlock()
	return len(r.activeRuns) > 0
}

// ActiveRunIDForProject returns an active run ID matching projectRoot, if any.
func (r *RunState) ActiveRunIDForProject(projectRoot string) string {
	want := CanonicalProjectDir(projectRoot)
	r.runMu.Lock()
	defer r.runMu.Unlock()
	for id, scope := range r.activeRuns {
		if CanonicalProjectDir(scope.ProjectRoot) == want {
			return id
		}
	}
	return ""
}

// AddRootRun adds a run to the host-wide summary (id set + canonical project count).
func (r *RunState) AddRootRun(id, projectRoot string) {
	r.rootsMu.Lock()
	if r.activeIDs == nil {
		r.activeIDs = map[string]bool{}
	}
	if r.activeProj == nil {
		r.activeProj = map[string]int{}
	}
	r.activeIDs[id] = true
	r.activeProj[CanonicalProjectDir(projectRoot)]++
	r.rootsMu.Unlock()
}

// RemoveRootRun removes a run from the host-wide summary.
func (r *RunState) RemoveRootRun(id, projectRoot string) {
	r.rootsMu.Lock()
	delete(r.activeIDs, id)
	if r.activeProj != nil {
		key := CanonicalProjectDir(projectRoot)
		if r.activeProj[key] <= 1 {
			delete(r.activeProj, key)
		} else {
			r.activeProj[key]--
		}
	}
	r.rootsMu.Unlock()
}

// HasActiveProject reports whether any active run in the host-wide summary belongs to projectRoot.
func (r *RunState) HasActiveProject(projectRoot string) bool {
	r.rootsMu.Lock()
	defer r.rootsMu.Unlock()
	return r.activeProj[CanonicalProjectDir(projectRoot)] > 0
}

// ActiveProjectRuns returns the host-wide active run count registered for projectRoot.
func (r *RunState) ActiveProjectRuns(projectRoot string) int {
	r.rootsMu.Lock()
	defer r.rootsMu.Unlock()
	return r.activeProj[CanonicalProjectDir(projectRoot)]
}

// PreserveIDs returns a copy of all host-wide active run IDs for runs-cache protection.
func (r *RunState) PreserveIDs() map[string]bool {
	r.rootsMu.Lock()
	defer r.rootsMu.Unlock()
	out := map[string]bool{}
	for id := range r.activeIDs {
		out[id] = true
	}
	return out
}
