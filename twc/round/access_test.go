// 本文件（access_test.go）：0098 access 默认 write、同 owner 同节点 start 幂等、冲突错误与只读占位。
//
// truss: v2.7.10-alpha

package round

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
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

func TestReadRoundExplicitFinishPersistsTerminalAndIsIdempotent(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	read, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "reader-a", Access: "read"})
	if err != nil {
		t.Fatal(err)
	}
	write, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "writer", Access: "write"})
	if err != nil {
		t.Fatal(err)
	}

	// 与 write round 并存时也可显式 finish read round（不需要 fencing，不动 write state）。
	done, matched, err := store.FinishReadRound(read.Round.ID)
	if err != nil || !matched {
		t.Fatalf("finish read round: matched=%v err=%v", matched, err)
	}
	if done.ID != read.Round.ID || done.Status != "finished" || done.FinishedAt == nil {
		t.Fatalf("finished read round wrong: %+v", done)
	}
	if st, err := store.State(); err != nil || st.Round == nil || st.Round.ID != write.Round.ID || st.Round.Status != "started" || st.StateVersion != 0 {
		t.Fatalf("read finish must not change write state: %+v err=%v", st, err)
	}
	reads, err := store.ReadRounds()
	if err != nil || len(reads) != 0 {
		t.Fatalf("finished read round must not be live: %v err=%v", reads, err)
	}
	// 终态记录仍保留在 read_rounds.json 供审计。
	raw, err := os.ReadFile(store.readRoundsPath())
	if err != nil {
		t.Fatal(err)
	}
	var f readRoundsFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Rounds) != 1 || f.Rounds[0].ID != read.Round.ID || f.Rounds[0].Status != "finished" || f.Rounds[0].FinishedAt == nil {
		t.Fatalf("terminal read round should remain in read_rounds.json: %s", raw)
	}
	// 重复 finish 幂等，finishedAt 不变。
	again, matched, err := store.FinishReadRound(read.Round.ID)
	if err != nil || !matched || again.Status != "finished" || again.FinishedAt == nil || !again.FinishedAt.Equal(*done.FinishedAt) {
		t.Fatalf("repeated finish should be idempotent: %+v matched=%v err=%v", again, matched, err)
	}
	// 未知 id / write round id 不匹配 read round（返回 matched=false 让上层回落 write finish）。
	if _, matched, err := store.FinishReadRound("no-such-round"); err != nil || matched {
		t.Fatalf("unknown id should not match read round: matched=%v err=%v", matched, err)
	}
	if _, matched, err := store.FinishReadRound(write.Round.ID); err != nil || matched {
		t.Fatalf("write round id should not match read round: matched=%v err=%v", matched, err)
	}
	if _, _, err := store.FinishReadRound("  "); err == nil {
		t.Fatal("empty round id should error")
	}
}

func TestReadRoundEmptyOwnerStartIsIdempotent(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	first, err := store.StartWithOptions("default", "build", StartOptions{Access: "read"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Round.OwnerSessionID != "" {
		t.Fatalf("empty owner should remain empty: %+v", first.Round)
	}
	again, err := store.StartWithOptions("default", "build", StartOptions{Access: "read"})
	if err != nil || again.Round.ID != first.Round.ID {
		t.Fatalf("empty-owner read start should be idempotent: err=%v first=%s again=%s", err, first.Round.ID, again.Round.ID)
	}
	// 不同节点仍可各自创建独立 read round。
	other, err := store.StartWithOptions("default", "other", StartOptions{Access: "read"})
	if err != nil || other.Round.ID == first.Round.ID {
		t.Fatalf("different node should get its own read round: %v / %+v", err, other.Round)
	}
	// 显式 owner 与空 owner 互不复用。
	owned, err := store.StartWithOptions("default", "build", StartOptions{SessionID: "reader-x", Access: "read"})
	if err != nil || owned.Round.ID == first.Round.ID {
		t.Fatalf("owned read start should be independent from empty-owner round: %v / %+v", err, owned.Round)
	}
	reads, err := store.ReadRounds()
	if err != nil || len(reads) != 3 {
		t.Fatalf("expected 3 live read rounds (one per owner/node), got %v err=%v", reads, err)
	}
}

func TestReadRoundsTTLPruneKeepsFinishedAudit(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	now := time.Now().UTC()
	expired := now.Add(-time.Minute)
	finishedAt := now.Add(-2 * time.Minute)
	seeded := readRoundsFile{Rounds: []Round{
		{ID: "read-expired", Workflow: "default", Node: "build", Access: AccessRead, Status: "started", StartedAt: now.Add(-40 * time.Minute), LeaseExpiresAt: expired},
		{ID: "read-finished", Workflow: "default", Node: "build", Access: AccessRead, Status: "finished", StartedAt: now.Add(-50 * time.Minute), LeaseExpiresAt: expired, FinishedAt: &finishedAt},
	}}
	if err := store.saveReadRoundsLocked(seeded.Rounds); err != nil {
		t.Fatal(err)
	}
	live, err := store.ReadRounds()
	if err != nil || len(live) != 0 {
		t.Fatalf("expired/finished read rounds must not be live: %v err=%v", live, err)
	}
	after, err := store.loadReadRoundsLocked()
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 1 || after[0].ID != "read-finished" || after[0].Status != "finished" || after[0].FinishedAt == nil {
		t.Fatalf("TTL prune should drop expired started but keep finished audit: %+v", after)
	}
}
