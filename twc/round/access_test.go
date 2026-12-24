// 本文件（access_test.go）：0098 access 默认 write、同 owner 同节点 start 幂等、冲突错误与只读占位。
//
// truss: v2.6.2-alpha

package round

import (
	"os"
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
}

func TestReadRoundsAreIndependentConcurrentAndDoNotLockWrite(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	read1, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "reader-a", Access: "read"})
	if err != nil {
		t.Fatal(err)
	}
	read2, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "reader-b", Access: "read"})
	if err != nil {
		t.Fatal(err)
	}
	if read1.Round.Access != AccessRead || read1.Round.ID == read2.Round.ID || read1.Round.FencingToken != 0 {
		t.Fatalf("read rounds not independent: %+v / %+v", read1.Round, read2.Round)
	}
	st, err := store.State()
	if err != nil || st.Round != nil || st.StateVersion != 0 || st.FencingCounter != 0 {
		t.Fatalf("read round must not occupy write state: %+v err=%v", st, err)
	}
	reads, err := store.ReadRounds()
	if err != nil || len(reads) != 2 {
		t.Fatalf("read rounds list=%v err=%v", reads, err)
	}
	if again, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "reader-a", Access: "read"}); err != nil || again.Round.ID != read1.Round.ID {
		t.Fatalf("same owner read start should be idempotent: %v / %+v", err, again.Round)
	}
	write, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "writer", Access: "write"})
	if err != nil || write.Round.Access != AccessWrite {
		t.Fatalf("write must start while read rounds exist: %+v err=%v", write, err)
	}
	if _, err := store.StartWithOptions("default", "other", StartOptions{SessionID: "reader-c", Access: "read"}); err != nil {
		t.Fatalf("read must start while write round active: %v", err)
	}
	if cur, _ := store.State(); cur.Round == nil || cur.Round.ID != write.Round.ID {
		t.Fatalf("read start must not replace write round: %+v", cur.Round)
	}
	if _, err := store.Journal(read1.Round.ID); err == nil {
		t.Fatal("read rounds do not get write-round journals")
	}
	if _, err := os.Stat(store.readRoundsPath()); err != nil {
		t.Fatalf("read_rounds.json missing: %v", err)
	}
}
