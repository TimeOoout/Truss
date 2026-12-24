// 本文件（read_rounds.go）：0098 独立 read round 记录（不占 write 锁、不写 rounds.json、不写 journal）。
//
// truss: v2.6.2-alpha

package round

import (
	"encoding/json"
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

// ReadRounds returns active read-only rounds; expired records are pruned on access.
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
	live := liveReadRounds(rounds, time.Now().UTC())
	if len(live) != len(rounds) {
		if err := s.saveReadRoundsLocked(live); err != nil {
			return nil, err
		}
	}
	return live, nil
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
		if owner != "" && strings.TrimSpace(r.OwnerSessionID) == owner && r.Workflow == workflow && r.Node == node {
			ctx := Context{Node: r.Node, Workflow: r.Workflow, RoundID: r.ID, StateVersion: st.StateVersion, ProjectDir: s.root, Brief: brief, Acceptance: acceptance, Upstream: upstream, NodeSpec: nodeSpec}
			return StartResult{Round: *r, Context: ctx}, nil
		}
	}
	id, err := newID()
	if err != nil {
		return StartResult{}, err
	}
	r := Round{ID: id, Workflow: workflow, Node: node, OwnerSessionID: owner, Access: AccessRead, Status: "started", BaseVersion: st.StateVersion, StartedAt: now, LeaseExpiresAt: now.Add(readRoundTTL)}
	live = append(live, r)
	if err := s.saveReadRoundsLocked(live); err != nil {
		return StartResult{}, err
	}
	ctx := Context{Node: node, Workflow: workflow, RoundID: id, StateVersion: st.StateVersion, ProjectDir: s.root, Brief: brief, Acceptance: acceptance, Upstream: upstream, NodeSpec: nodeSpec}
	return StartResult{Round: r, Context: ctx}, nil
}
