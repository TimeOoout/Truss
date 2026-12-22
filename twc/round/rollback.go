// 本文件（rollback.go）：round state 与 RoundJournal 双写失败时的状态快照回滚。
//
// truss: v2.5.8-alpha

package round

import (
	"fmt"
	"os"
	"path/filepath"
)

// writeJournalForState is a test seam for failure-injection around the state/journal commit.
var writeJournalForState = writeJournal

func snapshotState(projectDir string) ([]byte, bool, error) {
	raw, err := os.ReadFile(statePath(projectDir))
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return raw, true, nil
}

// restoreStateSnapshot restores the exact bytes of rounds.json (or removes it if
// it did not exist) after a failed companion journal write.
func restoreStateSnapshot(projectDir string, raw []byte, existed bool) error {
	path := statePath(projectDir)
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
	tmp, err := os.CreateTemp(dir, "rounds-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// saveRoundStateAndJournal writes state, then the validated journal; if the
// journal write fails the previous state snapshot is restored.
func saveRoundStateAndJournal(projectDir string, st State, j Journal, oldRaw []byte, existed bool) error {
	if err := save(projectDir, st); err != nil {
		return err
	}
	if err := writeJournalForState(projectDir, j); err != nil {
		if rbErr := restoreStateSnapshot(projectDir, oldRaw, existed); rbErr != nil {
			return fmt.Errorf("写 journal 失败: %w；回滚 round state 失败: %v", err, rbErr)
		}
		return fmt.Errorf("写 journal 失败: %w", err)
	}
	return nil
}
