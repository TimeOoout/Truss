// 本文件（read_rounds.go）：0098 独立 read round 记录（不占 write 锁、不写 rounds.json、不写 journal）。
//
// 0098/CR-392：read round 支持显式 finish/release——终态（status=finished + finishedAt）保留在
// read_rounds.json 作为审计，但不再计入活跃列表；未显式结束时仍按 30 分钟 lease 自动过期（TTL 兜底）。
// CR-393：owner 为空的 read start 也按 (workflow, node) 幂等。
//
// truss: v2.7.10-alpha

package round

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const readRoundTTL = 30 * time.Minute

type readRoundsFile struct {
	Rounds []Round `json:"rounds"`
}

func (s *Store) readRoundsPath() string { return filepath.Join(s.stateDir, "read_rounds.json") }

func (s *Store) loadReadRoundsLocked() ([]Round, error) {
	raw, err := os.ReadFile(s.readRoundsPath())
	if os.IsNotExist(err) {
		return []Round{}, nil
	}
	if err != nil {
		return nil, err
	}
	var f readRoundsFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	if f.Rounds == nil {
		f.Rounds = []Round{}
	}
	return f.Rounds, nil
}

func (s *Store) saveReadRoundsLocked(rounds []Round) error {
	if err := os.MkdirAll(s.stateDir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(readRoundsFile{Rounds: rounds}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.stateDir, "read-rounds-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, s.readRoundsPath())
}

func liveReadRounds(rounds []Round, now time.Time) []Round {
	live := make([]Round, 0, len(rounds))
	for _, r := range rounds {
		if r.Access == AccessRead && r.Status == "started" && now.Before(r.LeaseExpiresAt) {
			live = append(live, r)
		}
	}
	return live
}

// retainedReadRounds 返回 read_rounds.json 中应继续保留的记录：已显式 finish 的终态记录
// 用于审计，加上未过期的 started（live）；过期的 started 由 TTL 兜底清理。
func retainedReadRounds(rounds []Round, now time.Time) []Round {
	kept := make([]Round, 0, len(rounds))
	for _, r := range rounds {
		if r.Access != AccessRead {
			continue
		}
		if r.Status == "finished" || (r.Status == "started" && now.Before(r.LeaseExpiresAt)) {
			kept = append(kept, r)
		}
	}
	return kept
}

// ReadRounds returns active read-only rounds; expired records are pruned on access,
// while explicitly finished records stay in read_rounds.json as terminal audit.
func (s *Store) ReadRounds() ([]Round, error) {
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	rounds, err := s.loadReadRoundsLocked()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	live := liveReadRounds(rounds, now)
	kept := retainedReadRounds(rounds, now)
	if len(kept) != len(rounds) {
		if err := s.saveReadRoundsLocked(kept); err != nil {
			return nil, err
		}
	}
	return live, nil
}

// FinishReadRound 显式结束/释放一个 read round：把记录标记为 finished 并写入 finishedAt，
// 保留在 read_rounds.json 作为终态审计（不再出现在 live read rounds）。已 finished 的记录
// 再次 finish 幂等返回原终态。matched=false 表示该 id 不是 read round（调用方应回落 write
// round finish）；空 id 或读写错误返回 error。
func (s *Store) FinishReadRound(roundID string) (finished Round, matched bool, err error) {
	id := strings.TrimSpace(roundID)
	if id == "" {
		return Round{}, false, fmt.Errorf("round finish 需要 --round（round id 必填）")
	}
	unlock, lerr := s.lock()
	if lerr != nil {
		return Round{}, false, lerr
	}
	defer unlock()
	rounds, lerr := s.loadReadRoundsLocked()
	if lerr != nil {
		return Round{}, false, lerr
	}
	idx := -1
	for i := range rounds {
		if rounds[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Round{}, false, nil
	}
	r := rounds[idx]
	if r.Access != "" && r.Access != AccessRead {
		return Round{}, false, nil
	}
	if r.Status == "finished" {
		return r, true, nil
	}
	now := time.Now().UTC()
	r.Access = AccessRead
	r.Status = "finished"
	r.FinishedAt = &now
	rounds[idx] = r
	if lerr := s.saveReadRoundsLocked(retainedReadRounds(rounds, now)); lerr != nil {
		return Round{}, false, lerr
	}
	return r, true, nil
}

func (s *Store) startReadRound(workflow, node string, opts StartOptions, brief string, acceptance, upstream []string, nodeSpec json.RawMessage) (StartResult, error) {
	unlock, err := s.lock()
	if err != nil {
		return StartResult{}, err
	}
	defer unlock()
	now := time.Now().UTC()
	st, err := s.State()
	if err != nil {
		return StartResult{}, err
	}
	rounds, err := s.loadReadRoundsLocked()
	if err != nil {
		return StartResult{}, err
	}
	live := liveReadRounds(rounds, now)
	owner := strings.TrimSpace(opts.SessionID)
	for i := range live {
		r := &live[i]
		// 同 owner（或均为空 owner）对同一 (workflow, node) 的重复 start 幂等返回现有 round；
		// owner 为空时不再每次新建、累积记录（CR-393）。
		if strings.TrimSpace(r.OwnerSessionID) == owner && r.Workflow == workflow && r.Node == node {
			ctx := Context{Node: r.Node, Workflow: r.Workflow, RoundID: r.ID, StateVersion: st.StateVersion, ProjectDir: s.root, Brief: brief, Acceptance: acceptance, Upstream: upstream, NodeSpec: nodeSpec}
			return StartResult{Round: *r, Context: ctx}, nil
		}
	}
	id, err := newID()
	if err != nil {
		return StartResult{}, err
	}
	r := Round{ID: id, Workflow: workflow, Node: node, OwnerSessionID: owner, Access: AccessRead, Status: "started", BaseVersion: st.StateVersion, StartedAt: now, LeaseExpiresAt: now.Add(readRoundTTL)}
	kept := append(retainedReadRounds(rounds, now), r)
	if err := s.saveReadRoundsLocked(kept); err != nil {
		return StartResult{}, err
	}
	ctx := Context{Node: node, Workflow: workflow, RoundID: id, StateVersion: st.StateVersion, ProjectDir: s.root, Brief: brief, Acceptance: acceptance, Upstream: upstream, NodeSpec: nodeSpec}
	return StartResult{Round: r, Context: ctx}, nil
}
