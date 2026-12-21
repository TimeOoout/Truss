// 本文件（recovery.go）：宿主启动时清理上次中断的 ActiveRun/run.json（0082 I11 crash recovery）。
//
// truss: v2.5.7-alpha
package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// recoverInterruptedRuns scans dataDir project runs and marks stale running/waiting records failed.
func recoverInterruptedRuns(dataDir string) int {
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
		root := projectRunsDir(dataDir, e.Name())
		runs, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, re := range runs {
			if !re.IsDir() {
				continue
			}
			path := filepath.Join(root, re.Name(), "run.json")
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			var rec RunRecord
			if json.Unmarshal(raw, &rec) != nil {
				continue
			}
			if rec.Status != "running" && rec.Status != "waiting" {
				continue
			}
			now := time.Now().UTC()
			rec.Status = "failed"
			rec.FinishedAt = &now
			rec.Error = "宿主重启，运行已中断（aborted on host restart）"
			out, err := json.MarshalIndent(rec, "", "  ")
			if err != nil {
				continue
			}
			tmp, err := os.CreateTemp(filepath.Dir(path), "run-*.tmp")
			if err != nil {
				continue
			}
			name := tmp.Name()
			if _, werr := tmp.Write(out); werr == nil {
				_ = tmp.Close()
				if os.Rename(name, path) == nil {
					recovered++
					continue
				}
			} else {
				_ = tmp.Close()
			}
			_ = os.Remove(name)
		}
	}
	return recovered
}
