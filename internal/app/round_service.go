// 本文件（round_service.go）：app 对 internal/services/roundhost 的项目 round 适配接线。
//
// round action、active-run/pendingRuns 互斥、goal 阶段 round gate、reconcile 调用顺序与
// activity 发布回调都在 roundhost.Service；这里只解析项目上下文、持 ActMu 并装配回调。
//
// truss: v2.6.1-alpha
package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/services/roundhost"
	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
)

func mapString(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return strings.TrimSpace(s)
}

func (s *stack) roundHost(pc *projectContext, root string) *roundhost.Service {
	svc := &roundhost.Service{
		DataDir:      s.dataDir,
		Root:         root,
		HasActiveRun: s.hasActiveRunForProject,
		Reconcile: func(store *round.Store) error {
			return roundhost.ReconcileRoundRuns(store, s.listRuns())
		},
		PublishActivity: s.publishActivityForRoot,
	}
	if pc != nil {
		svc.PendingRuns = func() int { return pc.PendingRuns }
	}
	return svc
}

// roundStartLocked is the single Host round-start gate for Goal stages (caller holds pc.ActMu).
func (s *stack) roundStartLocked(pc *projectContext, workflow, node, ownerSessionID string) (round.StartResult, error) {
	return s.roundHost(pc, pc.Root).StartLocked(workflow, node, ownerSessionID)
}

// roundFinishLocked is the single Host round-finish gate for Goal stages (caller holds pc.ActMu).
func (s *stack) roundFinishLocked(pc *projectContext, roundID, outcome, summary string, fencing uint64, h round.Handoff) (round.FinishResult, error) {
	return s.roundHost(pc, pc.Root).FinishLocked(roundID, outcome, summary, fencing, h)
}

func (s *stack) projectRoundAction(ctx context.Context, action string, payload map[string]any) (any, error) {
	dir := mapString(payload, "dir")
	root, pjDir, err := host.CanonicalProjectRoot(dir)
	if err != nil {
		return nil, err
	}
	if _, err := round.OpenStore(root, s.dataDir); err != nil {
		return nil, err
	}
	// ensure project context so activity snapshot has a project ID/token.
	var pc *projectContext
	if raw, rerr := os.ReadFile(filepath.Join(pjDir, "project.json")); rerr == nil {
		if spec, vs := project.ParseProjectSpec(raw); spec != nil {
			ok := true
			for _, v := range vs {
				if v.Severity == project.SeverityError {
					ok = false
				}
			}
			if ok {
				pc, _ = s.ensureProjectContext(pjDir, spec)
			}
		}
	}
	if pc != nil {
		pc.ActMu.Lock()
		defer pc.ActMu.Unlock()
	}
	return s.roundHost(pc, root).Action(action, payload)
}

func (s *stack) publishActivityForRoot(root string) {
	s.projectReg().Lock()
	var pc *projectContext
	for _, p := range s.projectReg().ProjectsLocked() {
		if host.CanonicalProjectDir(p.Root) == host.CanonicalProjectDir(root) {
			pc = p
			break
		}
	}
	if pc != nil {
		gen := pc.RuntimeGen
		s.projectReg().Unlock()
		s.publishActivity(pc, gen)
		return
	}
	s.projectReg().Unlock()
}
