// 本文件（activity.go）：Host 原子发布项目只读快照 activity.json。
//
// 快照数据由调用方提供 activeRunID/generation；round 当前状态读取自 dataDir 的 round.Store 文件。
//
// truss: v2.6.1-alpha

package host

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
	OwnerSessionID string    `json:"ownerSessionId,omitempty"`
	Status         string    `json:"status"`
	LeaseExpiresAt time.Time `json:"leaseExpiresAt"`
	Access         string    `json:"access,omitempty"`
}

type activitySnapshot struct {
	HostPID      int            `json:"hostPID"`
	UpdatedAt    time.Time      `json:"updatedAt"`
	ProjectRoot  string         `json:"projectRoot"`
	Generation   uint64         `json:"generation"`
	ActiveRunID  string         `json:"activeRunId,omitempty"`
	ActiveRounds *activityRound `json:"activeRound,omitempty"`
}

// PublishActivity writes projects/<projectID>/activity.json atomically.
func PublishActivity(dataDir, projectID, projectRoot, activeRunID string, generation uint64) {
	if dataDir == "" {
		return
	}
	snap := activitySnapshot{
		HostPID: os.Getpid(), UpdatedAt: time.Now().UTC(), ProjectRoot: projectRoot, Generation: generation,
		ActiveRunID: activeRunID,
	}
	rawRound, rerr := os.ReadFile(filepath.Join(dataDir, "projects", projectID, "rounds.json"))
	if rerr != nil {
		rawRound, rerr = os.ReadFile(filepath.Join(projectRoot, ".truss", "rounds.json"))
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
	dir := filepath.Join(dataDir, "projects", projectID)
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
