// 本文件（rollback.go）：round state 与 RoundJournal 多文件事务的快照、回滚与失败注入。
//
// truss: v2.5.8-alpha

package round

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// writeJournalForState/saveStateForState are test seams for failure injection around commits.
var writeJournalForState = (*Store).writeJournal
var saveStateForState = (*Store).saveState

// snapshot captures the exact original bytes for the state file and every
// journal that may be touched by one Store transaction.
type snapshot struct {
	statePath     string
	stateRaw      []byte
	exists        bool
	journals      map[string][]byte
	journalExists map[string]bool
}

func (s *Store) captureSnapshot(roundIDs ...string) (*snapshot, error) {
	snap := &snapshot{statePath: s.statePath(), journals: map[string][]byte{}, journalExists: map[string]bool{}}
	raw, err := os.ReadFile(snap.statePath)
	if err == nil {
		snap.stateRaw, snap.exists = raw, true
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	seen := map[string]bool{}
	for _, id := range roundIDs {
		if strings.TrimSpace(id) == "" || seen[id] {
			continue
		}
		if err := validateRoundID(id); err != nil {
			return nil, err
		}
		seen[id] = true
		raw, err := os.ReadFile(s.journalPath(id))
		if err == nil {
			snap.journals[id], snap.journalExists[id] = raw, true
		} else if os.IsNotExist(err) {
			snap.journals[id] = nil
			snap.journalExists[id] = false
		} else {
			return nil, err
		}
	}
	return snap, nil
}

func restoreSnapshotFile(path string, raw []byte, existed bool) error {
	if !existed {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "rollback-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func (snap *snapshot) restore(s *Store) error {
	var first error
	if err := restoreSnapshotFile(snap.statePath, snap.stateRaw, snap.exists); err != nil {
		first = err
	}
	for id, raw := range snap.journals {
		if err := restoreSnapshotFile(s.journalPath(id), raw, snap.journalExists[id]); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (snap *snapshot) rollback(s *Store, cause error) error {
	if rbErr := snap.restore(s); rbErr != nil {
		return fmt.Errorf("%w；回滚 state/journal 失败: %v", cause, rbErr)
	}
	return cause
}
