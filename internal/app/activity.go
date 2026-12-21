// 本文件（activity.go）：Host 原子发布项目只读快照 activity.json（0082 slice 1）。
//
// 当前切片先记录 activeRun 与 round 读取状态；round 状态仍由 twc/round 文件提供，后续切片迁移到 Host。
//
// truss: v2.5.7-alpha
package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type activityRound struct {
	ID             string    `json:"id"`
	Workflow       string    `json:"workflow,omitempty"`
	Node           string    `json:"node"`
	Status         string    `json:"status"`
	LeaseExpiresAt time.Time `json:"leaseExpiresAt"`
}

type activitySnapshot struct {
	HostPID      int            `json:"hostPID"`
	UpdatedAt    time.Time      `json:"updatedAt"`
	ProjectRoot  string         `json:"projectRoot"`
	Generation   uint64         `json:"generation"`
	ActiveRunID  string         `json:"activeRunId,omitempty"`
	ActiveRounds *activityRound `json:"activeRound,omitempty"`
}

func (s *stack) publishActivity(pc *projectContext, generation uint64) {
	if pc == nil || s.dataDir == "" {
		return
	}
	snap := activitySnapshot{
		HostPID: os.Getpid(), UpdatedAt: time.Now().UTC(), ProjectRoot: pc.Root, Generation: generation,
	}
	s.runStateMu.Lock()
	for id, sc := range s.activeRuns {
		if canonicalProjectDir(sc.projectRoot) == canonicalProjectDir(pc.Root) {
			snap.ActiveRunID = id
			break
		}
	}
	s.runStateMu.Unlock()
	rawRound, rerr := os.ReadFile(filepath.Join(pc.Root, ".truss", "rounds.json"))
	if rerr != nil {
		rawRound, rerr = os.ReadFile(filepath.Join(s.dataDir, "projects", pc.ID, "rounds.json"))
	}
	if rerr == nil {
		var st struct {
			Round *activityRound `json:"round"`
		}
		if json.Unmarshal(rawRound, &st) == nil && st.Round != nil && st.Round.Status == "started" {
			snap.ActiveRounds = st.Round
		}
	}
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return
	}
	dir := filepath.Join(s.dataDir, "projects", pc.ID)
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "activity-*.tmp")
	if err != nil {
		return
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		_ = tmp.Close()
		return
	}
	_ = tmp.Close()
	_ = os.Rename(name, filepath.Join(dir, "activity.json"))
}
