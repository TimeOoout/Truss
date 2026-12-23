// 本文件（recovery.go）：宿主启动时清理上次中断的 ActiveRun/run.json（0082 I11 crash recovery）。
//
// truss: v2.5.9-alpha

package runstore

import (
	"os"
	"path/filepath"
	"time"
)

// RecoverInterruptedRuns scans dataDir project runs and marks stale starting/running/waiting records failed.
func RecoverInterruptedRuns(dataDir string) int {
	projectsDir := filepath.Join(dataDir, "projects")
	ents, err := os.ReadDir(projectsDir)
	if err != nil {
		return 0
	}
	recovered := 0
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		root := ProjectRunsDir(dataDir, e.Name())
		runs, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		store := Store{RunsDir: root}
		for _, re := range runs {
			if !re.IsDir() {
				continue
			}
			rec, err := readRecordAt(root, re.Name())
			if err != nil {
				continue
			}
			if rec.Status != "starting" && rec.Status != "running" && rec.Status != "waiting" {
				continue
			}
			now := time.Now().UTC()
			rec.RunID = re.Name()
			rec.Status = "failed"
			rec.FinishedAt = &now
			rec.Error = "宿主重启，运行已中断（aborted on host restart）"
			rec.PendingDecision = nil
			if err := store.Save(rec); err == nil {
				recovered++
			}
		}
	}
	return recovered
}
