// 本文件（activity_test.go）：Host activity.json 快照发布独立测试。
//
// truss: v2.6.1-alpha

package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPublishActivitySnapshot(t *testing.T) {
	dataDir := t.TempDir()
	projectID := "p1"
	dir := filepath.Join(dataDir, "projects", projectID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	state := `{"round":{"id":"r1","workflow":"default","node":"check","ownerSessionId":"session-a","status":"started","leaseExpiresAt":"2030-01-01T00:00:00Z"}}`
	if err := os.WriteFile(filepath.Join(dir, "rounds.json"), []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	PublishActivity(dataDir, projectID, t.TempDir(), "run-1", 7)
	raw, err := os.ReadFile(filepath.Join(dir, "activity.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		HostPID      int    `json:"hostPID"`
		Generation   uint64 `json:"generation"`
		ActiveRunID  string `json:"activeRunId"`
		ActiveRounds *struct {
			ID             string `json:"id"`
			OwnerSessionID string `json:"ownerSessionId"`
		} `json:"activeRound"`
		UpdatedAt time.Time `json:"updatedAt"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Generation != 7 || got.ActiveRunID != "run-1" || got.ActiveRounds == nil || got.ActiveRounds.ID != "r1" || got.ActiveRounds.OwnerSessionID != "session-a" || got.HostPID == 0 {
		t.Fatalf("activity snapshot wrong: %+v", got)
	}
}
