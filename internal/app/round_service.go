// 本文件（round_service.go）：Host 的项目 round 适配服务（0082 slice 1）。
//
// 先复用 twc/round 存储，但在宿主内统一串行并校验 active run；后续切片把状态迁入 Host。
//
// truss: v2.5.7-alpha
package app

import (
	"context"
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

func (s *stack) projectRoundAction(ctx context.Context, action string, payload map[string]any) (any, error) {
	dir := mapString(payload, "dir")
	if dir == "" {
		dir = "."
	}
	pjDir, err := project.FindProjectRoot(dir)
	if err != nil {
		return nil, err
	}
	root := filepath.Dir(pjDir)
	s.projectsMu.Lock()
	var actPC *projectContext
	for _, p := range s.projects {
		if canonicalProjectDir(p.Root) == canonicalProjectDir(root) {
			actPC = p
			break
		}
	}
	if actPC != nil {
		actPC.ActMu.Lock()
		defer actPC.ActMu.Unlock()
	}
	s.projectsMu.Unlock()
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
		s.restoreRoundMirror(pc)
		defer s.mirrorRoundState(pc)
	}
	switch action {
	case "state":
		return round.ReadState(dir)
	case "context":
		return round.ContextPackWithWorkflow(dir, mapString(payload, "workflow"), mapString(payload, "node"))
	case "start":
		if s.hasActiveRunForProject(root) {
			return nil, fmt.Errorf("项目有活动 run，不能开始新 round")
		}
		res, err := round.StartWithWorkflow(dir, mapString(payload, "workflow"), mapString(payload, "node"))
		if err == nil {
			s.publishActivityForRoot(root)
		}
		return res, err
	case "finish":
		if s.hasActiveRunForProject(root) {
			return nil, fmt.Errorf("项目有活动 run，先完成/中止 run 再 finish round")
		}
		h := round.Handoff{Artifacts: mapStrings(payload, "artifacts"), Next: mapString(payload, "next"), OpenQuestions: mapStrings(payload, "openQuestions")}
		res, err := round.FinishWithHandoff(dir, mapString(payload, "round"), mapString(payload, "outcome"), mapString(payload, "summary"), mapUint64(payload, "fencing"), h)
		if err == nil {
			s.publishActivityForRoot(root)
		}
		return res, err
	case "renew":
		res, err := round.Renew(dir, mapString(payload, "round"), mapUint64(payload, "fencing"))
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
	if _, err := os.Stat(auth); err == nil {
		return
	}
	raw, err := os.ReadFile(local)
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(auth), 0o755) != nil {
		return
	}
	_ = os.WriteFile(auth, raw, 0o644)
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
