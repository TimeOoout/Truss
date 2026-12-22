// 本文件（round_service.go）：Host 的项目 round 适配服务（0082 slice 1）。
//
// Host 在此统一串行并校验 active run，状态读写全部交给 twc/round.Store（显式 dataDir）。
//
// truss: v2.5.7-alpha
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
)

func mapString(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return strings.TrimSpace(s)
}

func mapUint64(m map[string]any, k string) uint64 {
	switch v := m[k].(type) {
	case float64:
		if v >= 0 {
			return uint64(v)
		}
	case uint64:
		return v
	}
	return 0
}

func mapStrings(m map[string]any, k string) []string {
	raw, _ := m[k].([]any)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// roundStartLocked is the single Host round-start gate for Goal stages (caller holds pc.ActMu).
// It enforces the same active-run/pendingRuns exclusion, mirror and activity publication as projectRoundAction.
func (s *stack) roundStartLocked(pc *projectContext, workflow, node string) (round.StartResult, error) {
	if s.hasActiveRunForProject(pc.Root) || pc.pendingRuns > 0 {
		return round.StartResult{}, fmt.Errorf("项目有活动 run，不能开始新 round")
	}
	s.restoreRoundMirror(pc)
	defer s.mirrorRoundState(pc)
	store, err := round.OpenStore(pc.Root, s.dataDir)
	if err != nil {
		return round.StartResult{}, err
	}
	res, err := store.StartWithWorkflow(workflow, node)
	if err == nil {
		s.publishActivityForRoot(pc.Root)
	}
	return res, err
}

// roundFinishLocked is the single Host round-finish gate for Goal stages (caller holds pc.ActMu).
func (s *stack) roundFinishLocked(pc *projectContext, roundID, outcome, summary string, fencing uint64, h round.Handoff) (round.FinishResult, error) {
	if s.hasActiveRunForProject(pc.Root) || pc.pendingRuns > 0 {
		return round.FinishResult{}, fmt.Errorf("项目有活动 run，先完成/中止 run 再 finish round")
	}
	s.restoreRoundMirror(pc)
	defer s.mirrorRoundState(pc)
	store, err := round.OpenStore(pc.Root, s.dataDir)
	if err != nil {
		return round.FinishResult{}, err
	}
	if err := s.reconcileRoundRuns(store); err != nil {
		return round.FinishResult{}, fmt.Errorf("round finish reconcile 失败: %w", err)
	}
	res, err := store.FinishWithHandoff(roundID, outcome, summary, fencing, h)
	if err == nil {
		s.publishActivityForRoot(pc.Root)
	}
	return res, err
}

func (s *stack) projectRoundAction(ctx context.Context, action string, payload map[string]any) (any, error) {
	dir := mapString(payload, "dir")
	root, pjDir, err := canonicalProjectRoot(dir)
	if err != nil {
		return nil, err
	}
	store, err := round.OpenStore(root, s.dataDir)
	if err != nil {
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
		s.restoreRoundMirror(pc)
		defer s.mirrorRoundState(pc)
	}
	switch action {
	case "state":
		return store.State()
	case "journal":
		roundID := mapString(payload, "round")
		if roundID == "" {
			st, serr := store.State()
			if serr != nil {
				return nil, serr
			}
			if st.Round == nil {
				return nil, fmt.Errorf("没有当前 round，需指定 round id")
			}
			roundID = st.Round.ID
		}
		return store.Journal(roundID)
	case "context":
		return store.ContextPackWithWorkflow(mapString(payload, "workflow"), mapString(payload, "node"))
	case "start":
		if s.hasActiveRunForProject(root) || (pc != nil && pc.pendingRuns > 0) {
			return nil, fmt.Errorf("项目有活动 run，不能开始新 round")
		}
		res, err := store.StartWithOptions(mapString(payload, "workflow"), mapString(payload, "node"), round.StartOptions{Actor: mapString(payload, "actor"), Goal: mapString(payload, "goal")})
		if err == nil {
			s.publishActivityForRoot(root)
		}
		return res, err
	case "finish":
		if s.hasActiveRunForProject(root) || (pc != nil && pc.pendingRuns > 0) {
			return nil, fmt.Errorf("项目有活动 run，先完成/中止 run 再 finish round")
		}
		h := round.Handoff{Artifacts: mapStrings(payload, "artifacts"), Next: mapStrings(payload, "next"), OpenQuestions: mapStrings(payload, "openQuestions")}
		var decisions []round.DecisionInput
		if raw, ok := payload["decisions"]; ok && raw != nil {
			b, _ := json.Marshal(raw)
			if err := json.Unmarshal(b, &decisions); err != nil {
				return nil, fmt.Errorf("decisions 非法: %w", err)
			}
		}
		opts := round.FinishOptions{Actor: mapString(payload, "actor"), Goal: mapString(payload, "goal"), Decisions: decisions}
		if err := s.reconcileRoundRuns(store); err != nil {
			return nil, fmt.Errorf("round finish reconcile 失败: %w", err)
		}
		res, err := store.FinishWithOptions(mapString(payload, "round"), mapString(payload, "outcome"), mapString(payload, "summary"), mapUint64(payload, "fencing"), h, opts)
		if err == nil {
			s.publishActivityForRoot(root)
		}
		return res, err
	case "renew":
		res, err := store.Renew(mapString(payload, "round"), mapUint64(payload, "fencing"))
		if err == nil {
			s.publishActivityForRoot(root)
		}
		return res, err
	}
	return nil, fmt.Errorf("未知 round action %q", action)
}

// roundStateMirror 返回 Host 权威 round 状态路径 dataDir/projects/<id>/rounds.json。
func (s *stack) roundStateMirror(pc *projectContext) string {
	if pc == nil || s.dataDir == "" {
		return ""
	}
	return filepath.Join(s.dataDir, "projects", pc.ID, "rounds.json")
}

func (s *stack) mirrorRoundState(pc *projectContext) {
	auth := s.roundStateMirror(pc)
	if auth == "" {
		return
	}
	local := filepath.Join(pc.Root, ".truss", "rounds.json")
	raw, err := os.ReadFile(auth)
	if err != nil {
		// one-time migration from legacy local state
		raw, err = os.ReadFile(local)
		if err != nil {
			return
		}
		if os.MkdirAll(filepath.Dir(auth), 0o755) != nil {
			return
		}
		_ = os.WriteFile(auth, raw, 0o644)
	}
	if os.MkdirAll(filepath.Dir(local), 0o755) != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(local), "rounds-*.tmp")
	if err != nil {
		return
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return
	}
	_ = tmp.Close()
	_ = os.Rename(name, local)
}

func (s *stack) restoreRoundMirror(pc *projectContext) {
	auth := s.roundStateMirror(pc)
	if auth == "" {
		return
	}
	local := filepath.Join(pc.Root, ".truss", "rounds.json")
	if _, err := os.Stat(auth); os.IsNotExist(err) {
		raw, rerr := os.ReadFile(local)
		if rerr != nil {
			return
		}
		if os.MkdirAll(filepath.Dir(auth), 0o755) != nil {
			return
		}
		_ = os.WriteFile(auth, raw, 0o644)
	}
	// Legacy compatibility move: copy RoundJournal files alongside the migrated
	// rounds.json so an active legacy round remains readable in dataDir.
	srcDir := filepath.Join(pc.Root, ".truss", "rounds")
	ents, rerr := os.ReadDir(srcDir)
	if rerr != nil {
		return
	}
	dstDir := filepath.Join(filepath.Dir(auth), "rounds")
	if os.MkdirAll(dstDir, 0o755) != nil {
		return
	}
	for _, e := range ents {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		dst := filepath.Join(dstDir, e.Name())
		if _, serr := os.Stat(dst); serr == nil {
			continue
		}
		raw, ferr := os.ReadFile(filepath.Join(srcDir, e.Name()))
		if ferr != nil {
			continue
		}
		_ = os.WriteFile(dst, raw, 0o644)
	}
}

func (s *stack) publishActivityForRoot(root string) {
	s.projectsMu.Lock()
	var pc *projectContext
	for _, p := range s.projects {
		if canonicalProjectDir(p.Root) == canonicalProjectDir(root) {
			pc = p
			break
		}
	}
	if pc != nil {
		gen := pc.RuntimeGen
		s.projectsMu.Unlock()
		s.publishActivity(pc, gen)
		return
	}
	s.projectsMu.Unlock()
}
