// 本文件（owner_test.go）：goal 启动时把 session owner 传给自动开始的阶段 round。
//
// truss: v2.6.1-alpha

package goalservice

import "testing"

func TestServiceStartPropagatesOwnerSessionToRound(t *testing.T) {
	root, pjDir := writeGoalServiceProject(t)
	svc, _, _ := newFakeGoalService(root, pjDir)
	oldStart := svc.StartRound
	var gotOwner string
	svc.StartRound = func(workflow, node, ownerSessionID string) (RoundRef, error) {
		gotOwner = ownerSessionID
		return oldStart(workflow, node, ownerSessionID)
	}
	g, err := svc.Start(map[string]any{
		"goal": "owned goal", "sessionId": "session-a",
		"stages": []any{map[string]any{"id": "dev", "workflow": "default", "acceptanceNodes": []any{"check"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotOwner != "session-a" || g.OwnerSessionID != "session-a" {
		t.Fatalf("goal owner not propagated: startedOwner=%q goalOwner=%q", gotOwner, g.OwnerSessionID)
	}
	active, _, err := svc.Store.Active()
	if err != nil || active == nil || active.OwnerSessionID != "session-a" {
		t.Fatalf("goal owner was not persisted: %+v err=%v", active, err)
	}
}
