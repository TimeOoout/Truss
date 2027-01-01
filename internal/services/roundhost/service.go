// 本文件（service.go）：Host 的项目 round action 适配与活动 run 互斥（round.Store 唯一状态 owner）。
//
// Service 绑定一个规范项目根，通过回调获取活动 run / pendingRuns / reconcile / activity 发布；
// 不持有 app stack/projectContext。调用方负责项目 ActMu（StartLocked/FinishLocked 的锁约定）。
//
// truss: v2.7.10-alpha

package roundhost

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/TimeOoout/truss/twc/round"
)

// Service 是一个项目的 round 协调端口集合。
type Service struct {
	DataDir         string
	Root            string
	HasActiveRun    func(projectRoot string) bool
	PendingRuns     func() int
	Reconcile       func(*round.Store) error
	PublishActivity func(projectRoot string)
}

type stateWithReadRounds struct {
	round.State
	ReadRounds []round.Round `json:"readRounds,omitempty"`
}

func (s *Service) activeBlocked() bool {
	return (s.HasActiveRun != nil && s.HasActiveRun(s.Root)) || (s.PendingRuns != nil && s.PendingRuns() > 0)
}

func (s *Service) publish() {
	if s.PublishActivity != nil {
		s.PublishActivity(s.Root)
	}
}

// StartLocked is the single Host round-start gate for Goal stages (caller holds project ActMu).
func (s *Service) StartLocked(workflow, node, ownerSessionID string) (round.StartResult, error) {
	if s.activeBlocked() {
		return round.StartResult{}, fmt.Errorf("项目有活动 run，不能开始新 round")
	}
	store, err := round.OpenStore(s.Root, s.DataDir)
	if err != nil {
		return round.StartResult{}, err
	}
	res, err := store.StartWithOptions(workflow, node, round.StartOptions{SessionID: ownerSessionID})
	if err == nil {
		s.publish()
	}
	return res, err
}

// FinishLocked is the single Host round-finish gate for Goal stages (caller holds project ActMu).
func (s *Service) FinishLocked(roundID, outcome, summary string, fencing uint64, h round.Handoff) (round.FinishResult, error) {
	if s.activeBlocked() {
		return round.FinishResult{}, fmt.Errorf("项目有活动 run，先完成/中止 run 再 finish round")
	}
	store, err := round.OpenStore(s.Root, s.DataDir)
	if err != nil {
		return round.FinishResult{}, err
	}
	if s.Reconcile != nil {
		if err := s.Reconcile(store); err != nil {
			return round.FinishResult{}, fmt.Errorf("round finish reconcile 失败: %w", err)
		}
	}
	res, err := store.FinishWithHandoff(roundID, outcome, summary, fencing, h)
	if err == nil {
		s.publish()
	}
	return res, err
}

// Action executes one Host round action against the project's round.Store.
func (s *Service) Action(action string, payload map[string]any) (any, error) {
	store, err := round.OpenStore(s.Root, s.DataDir)
	if err != nil {
		return nil, err
	}
	switch action {
	case "state":
		st, err := store.State()
		if err != nil {
			return nil, err
		}
		reads, err := store.ReadRounds()
		if err != nil {
			return nil, err
		}
		return stateWithReadRounds{State: st, ReadRounds: reads}, nil
	case "journal":
		roundID := stringValue(payload, "round")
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
		return store.ContextPackWithWorkflow(stringValue(payload, "workflow"), stringValue(payload, "node"))
	case "start":
		if s.activeBlocked() {
			return nil, fmt.Errorf("项目有活动 run，不能开始新 round")
		}
		res, err := store.StartWithOptions(stringValue(payload, "workflow"), stringValue(payload, "node"), round.StartOptions{Actor: stringValue(payload, "actor"), Goal: stringValue(payload, "goal"), SessionID: stringValue(payload, "sessionId"), Access: stringValue(payload, "access")})
		if err == nil {
			s.publish()
		}
		return res, err
	case "finish":
		// read round 可显式 finish/release：命中 read round id 时直接返回终态（无需 fencing，
		// 不写 write state/journal，也不受活动 run 阻塞）；未命中再走 write round finish。
		if roundID := stringValue(payload, "round"); roundID != "" {
			done, matched, rerr := store.FinishReadRound(roundID)
			if rerr != nil {
				return nil, rerr
			}
			if matched {
				s.publish()
				return done, nil
			}
		}
		if s.activeBlocked() {
			return nil, fmt.Errorf("项目有活动 run，先完成/中止 run 再 finish round")
		}
		h := round.Handoff{Artifacts: stringsValue(payload, "artifacts"), Next: stringsValue(payload, "next"), OpenQuestions: stringsValue(payload, "openQuestions")}
		var decisions []round.DecisionInput
		if raw, ok := payload["decisions"]; ok && raw != nil {
			b, _ := json.Marshal(raw)
			if err := json.Unmarshal(b, &decisions); err != nil {
				return nil, fmt.Errorf("decisions 非法: %w", err)
			}
		}
		opts := round.FinishOptions{Actor: stringValue(payload, "actor"), Goal: stringValue(payload, "goal"), Decisions: decisions}
		if s.Reconcile != nil {
			if err := s.Reconcile(store); err != nil {
				return nil, fmt.Errorf("round finish reconcile 失败: %w", err)
			}
		}
		res, err := store.FinishWithOptions(stringValue(payload, "round"), stringValue(payload, "outcome"), stringValue(payload, "summary"), uint64Value(payload, "fencing"), h, opts)
		if err == nil {
			s.publish()
		}
		return res, err
	case "renew":
		res, err := store.Renew(stringValue(payload, "round"), uint64Value(payload, "fencing"))
		if err == nil {
			s.publish()
		}
		return res, err
	}
	return nil, fmt.Errorf("未知 round action %q", action)
}

func stringValue(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return strings.TrimSpace(s)
}

func uint64Value(m map[string]any, k string) uint64 {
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

func stringsValue(m map[string]any, k string) []string {
	raw, _ := m[k].([]any)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
