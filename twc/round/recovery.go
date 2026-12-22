// 本文件（recovery.go）：打开 Store 时修复 journal 先写、state 后写事务的崩溃中间态。
//
// truss: v2.5.8-alpha

package round

import (
	"os"
	"time"
)

// recoverCrashState heals the two durable crash windows left by the ordered
// multi-file commit: active state without a journal, or a terminal journal whose
// state commit never landed. It also removes orphan active journals written by
// an uncommitted Start. Invalid journal files are left for the normal error path.
func (s *Store) recoverCrashState() error {
	unlock, lerr := s.lock()
	if lerr != nil {
		return lerr
	}
	defer unlock()
	st, err := s.State()
	if err != nil {
		return err
	}
	ids, err := s.ListJournalIDs()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	journals := map[string]Journal{}
	for _, id := range ids {
		seen[id] = true
		if j, jerr := s.Journal(id); jerr == nil {
			journals[id] = j
		}
	}
	changed := false
	if st.Round != nil && st.Round.Status == "started" {
		id := st.Round.ID
		if !seen[id] {
			// There is no journal content to finish; terminalize the active state so
			// the lease cannot permanently block a new start.
			done := *st.Round
			done.Status = "finished"
			done.Outcome = "failed"
			done.Summary = "round recovery: active round journal missing"
			now := time.Now().UTC()
			done.FinishedAt = &now
			st.Round = nil
			st.Last = &done
			st.StateVersion++
			changed = true
		} else if j, ok := journals[id]; ok && j.Outcome != "" {
			// The journal is the commit point: complete the state transition.
			done := *st.Round
			done.Status = "finished"
			done.Outcome = j.Outcome
			if j.Handoff != nil {
				done.Summary = j.Handoff.Summary
			}
			if ft, perr := time.Parse(time.RFC3339, j.FinishedAt); perr == nil {
				done.FinishedAt = &ft
			} else {
				now := time.Now().UTC()
				done.FinishedAt = &now
			}
			st.Round = nil
			st.Last = &done
			if j.Outcome == "ok" || j.Outcome == "failed" {
				st.StateVersion++
			}
			changed = true
		}
	}
	for _, id := range ids {
		j, ok := journals[id]
		if !ok || j.Outcome != "" {
			continue
		}
		if st.Round == nil || st.Round.ID != id {
			if rerr := os.Remove(s.journalPath(id)); rerr != nil && !os.IsNotExist(rerr) {
				return rerr
			}
		}
	}
	if changed {
		return s.saveState(st)
	}
	return nil
}
