// 本文件（owner_test.go）：round ownerSessionId 在状态与 RoundJournal 中持久化的回归测试。
//
// truss: v2.6.1-alpha

package round

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRoundOwnerSessionPersistsAcrossStartAndFinish(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "session-a"})
	if err != nil {
		t.Fatal(err)
	}
	if start.Round.OwnerSessionID != "session-a" {
		t.Fatalf("start owner=%q want session-a", start.Round.OwnerSessionID)
	}
	rawState, err := os.ReadFile(store.statePath())
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Round Round `json:"round"`
	}
	if err := json.Unmarshal(rawState, &st); err != nil || st.Round.OwnerSessionID != "session-a" {
		t.Fatalf("rounds.json lost ownerSessionId: %v %s", err, rawState)
	}
	journal, err := store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	if journal.OwnerSessionID != "session-a" {
		t.Fatalf("journal owner=%q want session-a", journal.OwnerSessionID)
	}
	finished, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken)
	if err != nil {
		t.Fatal(err)
	}
	if finished.Round.OwnerSessionID != "session-a" {
		t.Fatalf("finish lost ownerSessionId: %+v", finished.Round)
	}
}
