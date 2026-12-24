// 本文件（access_test.go）：0098 access 默认 write、同 owner 同节点 start 幂等、冲突错误与只读占位。
//
// truss: v2.6.2-alpha

package round

import (
	"strings"
	"testing"
)

func TestRoundAccessWriteAndSameOwnerStartIsIdempotent(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	first, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "session-a"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Round.Access != AccessWrite {
		t.Fatalf("default access=%q want write", first.Round.Access)
	}
	j, err := store.Journal(first.Round.ID)
	if err != nil || j.Access != AccessWrite {
		t.Fatalf("journal access=%q err=%v", j.Access, err)
	}
	again, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "session-a"})
	if err != nil {
		t.Fatal(err)
	}
	if again.Round.ID != first.Round.ID || again.Round.FencingToken != first.Round.FencingToken || again.Context.RoundID != first.Round.ID {
		t.Fatalf("same-owner start should reuse round: first=%+v again=%+v", first.Round, again.Round)
	}
	if _, err := store.StartWithOptions("default", "other", StartOptions{SessionID: "session-a"}); err == nil || !strings.Contains(err.Error(), "当前 session 已有 active write round") {
		t.Fatalf("same owner different node should not create second round: %v", err)
	}
	if _, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "session-b"}); err == nil || !strings.Contains(err.Error(), "owner session session-a") || !strings.Contains(err.Error(), "只读问答可继续") {
		t.Fatalf("other owner conflict should name owner and read-only allowance: %v", err)
	}
	if _, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "session-a", Access: "bogus"}); err == nil || !strings.Contains(err.Error(), "access") {
		t.Fatalf("invalid access must be rejected: %v", err)
	}
	if _, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "session-a", Access: "read"}); err == nil || !strings.Contains(err.Error(), "尚未实现") {
		t.Fatalf("read access is explicitly a later slice: %v", err)
	}
}
