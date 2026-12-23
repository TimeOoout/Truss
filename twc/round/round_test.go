// 本文件（round_test.go）：M30 第一片 round start/finish/stateVersion 测试。
//
// truss: v2.2.0-alpha
package round

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func mkProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	pj := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pj, "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pj, "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pj, "workflows/default.json"), []byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"build","builtin":"project-check"},{"id":"other","builtin":"project-check"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func newTestStore(t *testing.T, root string) *Store {
	t.Helper()
	store, err := OpenStore(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestRoundStartFinish(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	if start.Context.StateVersion != 0 || start.Round.Node != "build" {
		t.Fatalf("start 结果不对: %+v", start)
	}
	if start.Context.RunDir != "" {
		t.Fatalf("0088 已删除 round 空目录快照，RunDir 应为空: %q", start.Context.RunDir)
	}
	if _, err := store.Start("other"); err == nil {
		t.Fatal("已有 active round 时再次 start 应失败")
	}
	fin, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken)
	if err != nil {
		t.Fatal(err)
	}
	if fin.State.StateVersion != 1 || fin.Round.Status != "finished" || fin.Round.Outcome != "ok" {
		t.Fatalf("finish 结果不对: %+v", fin)
	}
	rawState, rerr := os.ReadFile(store.statePath())
	if rerr != nil {
		t.Fatal(rerr)
	}
	if strings.Contains(string(rawState), `"summary"`) || strings.Contains(string(rawState), `"handoff"`) {
		t.Fatalf("rounds.json 仅应保留索引字段，不应重复内容: %s", rawState)
	}
	if !strings.Contains(string(rawState), `"journalPath": "rounds/`+start.Round.ID+`.json"`) && !strings.Contains(string(rawState), `"journalPath":"rounds/`+start.Round.ID+`.json"`) {
		t.Fatalf("rounds.json 缺少 journalPath: %s", rawState)
	}
	if _, err := store.FinishFenced(start.Round.ID, "ok", "again", start.Round.FencingToken); err == nil {
		t.Fatal("没有 active round 时 finish 应失败")
	}
}

func TestRoundFinishRequiresStartAndVersion(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	if _, err := store.FinishFenced("", "ok", "", 1); err == nil || !strings.Contains(err.Error(), "round id 必填") {
		t.Fatalf("未 start 的 finish 应失败: %v", err)
	}
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	st, _ := store.State()
	st.StateVersion = 5
	st.Round.BaseVersion = 0
	if err := store.saveState(st); err != nil {
		t.Fatal(err)
	}
	if _, err := store.FinishFenced(start.Round.ID, "ok", "", start.Round.FencingToken); err == nil || !strings.Contains(err.Error(), "stateVersion 冲突") {
		t.Fatalf("stateVersion 冲突应拒绝 finish: %v", err)
	}
}

func TestRoundRejectsUnknownNode(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	if _, err := store.Start("missing"); err == nil {
		t.Fatal("未知 workflow 节点应被拒绝")
	}
}

func TestRoundFencingAndLeaseExpiry(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	a, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	if a.Round.FencingToken != 1 {
		t.Fatalf("首次 fencingToken=%d, want 1", a.Round.FencingToken)
	}
	if _, err := store.FinishFenced(a.Round.ID, "ok", "", 99); err == nil {
		t.Fatal("错误 fencingToken 应拒绝")
	}
	// 把当前 lease 改过期，Start 应允许接管且 token 递增。
	st, _ := store.State()
	st.Round.LeaseExpiresAt = time.Now().UTC().Add(-time.Second)
	if err := store.saveState(st); err != nil {
		t.Fatal(err)
	}
	b, err := store.Start("other")
	if err != nil {
		t.Fatalf("lease 过期后应允许接管: %v", err)
	}
	if b.Round.FencingToken != 2 {
		t.Fatalf("接管后 fencingToken=%d, want 2", b.Round.FencingToken)
	}
	if _, err := store.FinishFenced(a.Round.ID, "ok", "", a.Round.FencingToken); err == nil {
		t.Fatal("旧 round 的 finish 应被拒绝")
	}
	if _, err := store.FinishFenced(b.Round.ID, "ok", "done", b.Round.FencingToken); err != nil {
		t.Fatalf("新 round finish: %v", err)
	}
}

func TestConcurrentStartOnlyOneSucceeds(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := store.Start("build"); errs <- err }()
	}
	wg.Wait()
	close(errs)
	ok := 0
	for err := range errs {
		if err == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("并发 start 应只有一个成功，实际 %d", ok)
	}
}

func TestRoundJournalStartFinishSchema(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	j, err := store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	if j.BaseVersion != 0 || j.StartedAt == "" || j.Outcome != "" || j.RunIDs == nil || j.Decisions == nil || j.Actions == nil || j.Artifacts == nil || j.Checks == nil {
		t.Fatalf("初始 journal 不符合 schema: %+v", j)
	}
	if _, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken); err != nil {
		t.Fatal(err)
	}
	j, err = store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	if j.Outcome != "ok" || j.Handoff == nil || j.Handoff.Summary != "done" || len(j.Checks) != 1 || len(j.Actions) != 1 {
		t.Fatalf("finish journal 不符合 schema: %+v", j)
	}
	if j.Checks[0].Kind != "project-check" || j.Actions[0].Kind != "check" || j.Actions[0].Ref != j.Checks[0].ID {
		t.Fatalf("finish 自动 check/action 不正确: checks=%+v actions=%+v", j.Checks, j.Actions)
	}
}

func TestRoundJournalFailedRunAction(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AppendRunEvent("run-fail-1", "started"); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendRunEvent("run-fail-1", "failed"); err != nil {
		t.Fatal(err)
	}
	j, err := store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(j.RunIDs) != 1 || j.RunIDs[0] != "run-fail-1" || len(j.Actions) != 1 || j.Actions[0].Kind != "run" || j.Actions[0].Ref != "run-fail-1" || j.Actions[0].Result != "failed" {
		t.Fatalf("failed run action 不对: %+v", j)
	}
}

func TestFinishRejectsTerminalRunWithoutAction(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	j, err := store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	j.RunIDs = []string{"run-without-action"}
	if err := store.writeJournal(j); err != nil {
		t.Fatalf("active journal 允许 run 尚在运行（无 run action）: %v", err)
	}
	if _, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken); err == nil || !strings.Contains(err.Error(), "终态缺少 run action") {
		t.Fatalf("finish 应拒绝终态 run 缺少 run action: %v", err)
	}
	if st, err := store.State(); err != nil || st.Round == nil || st.Round.ID != start.Round.ID {
		t.Fatalf("校验失败不应改变 active round: %+v err=%v", st, err)
	}
}

func TestRoundJournalAppendChecks(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AppendRunEvent("run-1", "started"); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendChecks("run-1", []RunCheckInput{
		{Kind: "project-check", Passed: true, Evidence: "ok"},
		{Kind: "test", Passed: false, Violations: 1, Evidence: "failed"},
	}); err != nil {
		t.Fatal(err)
	}
	j, err := store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(j.Checks) != 2 || len(j.Actions) != 2 {
		t.Fatalf("check/action 数量不对: checks=%d actions=%d", len(j.Checks), len(j.Actions))
	}
	if j.Checks[0].ID != "C1" || j.Checks[0].RunID != "run-1" || j.Checks[0].Kind != "project-check" || !j.Checks[0].Passed {
		t.Fatalf("passed check 不对: %+v", j.Checks[0])
	}
	if j.Checks[1].ID != "C2" || j.Checks[1].Violations != 1 || j.Checks[1].Passed {
		t.Fatalf("failed check 不对: %+v", j.Checks[1])
	}
	if j.Actions[0].Kind != "check" || j.Actions[0].Ref != "C1" || j.Actions[0].Result != "ok" || j.Actions[1].Ref != "C2" || j.Actions[1].Result != "failed" {
		t.Fatalf("check actions 不对: %+v", j.Actions)
	}
}

func TestRoundFinishRejectsInvalidJournalWithoutMutation(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.FinishFenced(start.Round.ID, "ok", "", start.Round.FencingToken); err == nil || !strings.Contains(err.Error(), "summary") {
		t.Fatalf("空 summary 应拒绝 finish: %v", err)
	}
	if st, err := store.State(); err != nil || st.Round == nil || st.Round.ID != start.Round.ID {
		t.Fatalf("失败 finish 不应改变活动 round: %+v err=%v", st, err)
	}
	if _, err := store.FinishWithHandoff(start.Round.ID, "ok", "done", start.Round.FencingToken, Handoff{Artifacts: []string{"missing.md"}}); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("不存在的 artifact 应拒绝 finish: %v", err)
	}
	j, err := store.Journal(start.Round.ID)
	if err != nil || j.Outcome != "" || len(j.Checks) != 0 {
		t.Fatalf("artifact 失败不应写 finish journal: %+v err=%v", j, err)
	}
	if _, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken); err != nil {
		t.Fatal(err)
	}
}

func TestFinishReadJournalFailureDoesNotOverwrite(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	path := store.journalPath(start.Round.ID)
	if err := os.WriteFile(path, []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken); err == nil {
		t.Fatal("损坏 journal 的 finish 应失败")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "{bad" {
		t.Fatalf("finish 失败不应覆盖已有 journal: %s", raw)
	}
	if st, err := store.State(); err != nil || st.Round == nil || st.Round.ID != start.Round.ID {
		t.Fatalf("失败 finish 不应改变 round: %+v err=%v", st, err)
	}
}

func TestRoundJournalActorGoalManualDecisionsNextArray(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.StartWithOptions("", "build", StartOptions{Actor: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	fin, err := store.FinishWithOptions(start.Round.ID, "ok", "done", start.Round.FencingToken,
		Handoff{Next: []string{"next-1", "next-2"}},
		FinishOptions{Actor: "human", Goal: "goal text", Decisions: []DecisionInput{
			{Source: "agent", Question: "P3 如何处理？", Choice: "进入 BACKLOG", Rationale: "不阻塞验收"},
		}})
	if err != nil {
		t.Fatal(err)
	}
	j, err := store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	if j.Actor != "agent" || j.Goal != "goal text" {
		t.Fatalf("actor/goal 未落 journal: actor=%q goal=%q", j.Actor, j.Goal)
	}
	if j.Handoff == nil || len(j.Handoff.Next) != 2 || j.Handoff.Next[0] != "next-1" || j.Handoff.Next[1] != "next-2" {
		t.Fatalf("handoff.next[] 不对: %+v", j.Handoff)
	}
	if len(j.Decisions) != 1 || j.Decisions[0].ID != "D1" || j.Decisions[0].Source != "agent" || j.Decisions[0].Question != "P3 如何处理？" || j.Decisions[0].Choice != "进入 BACKLOG" || j.Decisions[0].Rationale != "不阻塞验收" || j.Decisions[0].At == "" {
		t.Fatalf("手工 decision 不对: %+v", j.Decisions)
	}
	if len(j.Actions) != 2 || j.Actions[0].Kind != "decision" || j.Actions[0].Ref != "D1" || j.Actions[0].Result != "ok" {
		t.Fatalf("手工 decision action 不对: %+v", j.Actions)
	}
	if len(fin.Decisions) != 1 || fin.Decisions[0].ID != "D1" || fin.Decisions[0].Question != "P3 如何处理？" {
		t.Fatalf("finish 应返回手工 decision 的 ID 映射: %+v", fin.Decisions)
	}
}

func TestStartRollsBackStateWhenJournalWriteFails(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	old := writeJournalForState
	writeJournalForState = func(*Store, Journal) error { return errors.New("injected journal failure") }
	defer func() { writeJournalForState = old }()

	if _, err := store.Start("build"); err == nil {
		t.Fatal("journal 写失败应返回错误")
	}
	st, err := store.State()
	if err != nil {
		t.Fatal(err)
	}
	if st.Round != nil || st.Last != nil {
		t.Fatalf("start journal 写失败后 state 已提交: %+v", st)
	}
	if _, err := os.Stat(store.statePath()); !os.IsNotExist(err) {
		t.Fatalf("start 首次失败后不应残留 rounds.json: %v", err)
	}
	writeJournalForState = old
	start, err := store.Start("build")
	if err != nil {
		t.Fatalf("回滚后重试 start 应成功: %v", err)
	}
	if _, err := store.Journal(start.Round.ID); err != nil {
		t.Fatalf("重试 start 后 journal 应存在: %v", err)
	}
}

func TestFinishRollsBackStateWhenJournalWriteFails(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	before, err := store.State()
	if err != nil {
		t.Fatal(err)
	}
	old := writeJournalForState
	writeJournalForState = func(*Store, Journal) error { return errors.New("injected journal failure") }
	defer func() { writeJournalForState = old }()

	if _, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken); err == nil {
		t.Fatal("journal 写失败应返回错误")
	}
	st, err := store.State()
	if err != nil {
		t.Fatal(err)
	}
	if st.Round == nil || st.Round.ID != start.Round.ID || st.Last != nil || st.StateVersion != before.StateVersion {
		t.Fatalf("finish journal 写失败后 state 已提交: %+v", st)
	}
	j, err := store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	if j.Outcome != "" {
		t.Fatalf("finish journal 写失败后 journal 不应变终态: %+v", j)
	}
	writeJournalForState = old
	if _, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken); err != nil {
		t.Fatalf("回滚后重试 finish 应成功: %v", err)
	}
	done, err := store.State()
	if err != nil || done.Round != nil || done.Last == nil || done.Last.ID != start.Round.ID {
		t.Fatalf("重试 finish state 不对: %+v err=%v", done, err)
	}
	j, err = store.Journal(start.Round.ID)
	if err != nil || j.Outcome != "ok" {
		t.Fatalf("重试 finish journal 不对: %+v err=%v", j, err)
	}
}

func expireTestRound(t *testing.T, store *Store, roundID string) {
	t.Helper()
	st, err := store.State()
	if err != nil {
		t.Fatal(err)
	}
	if st.Round == nil || st.Round.ID != roundID {
		t.Fatalf("没有预期 active round: %+v", st.Round)
	}
	st.Round.LeaseExpiresAt = time.Now().UTC().Add(-time.Second)
	if err := store.saveState(st); err != nil {
		t.Fatal(err)
	}
}

func TestExpiredStartRollsBackWhenOldJournalWriteFails(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	expireTestRound(t, store, start.Round.ID)
	stateBefore, _ := os.ReadFile(store.statePath())
	journalBefore, _ := os.ReadFile(store.journalPath(start.Round.ID))
	old := writeJournalForState
	writeJournalForState = func(*Store, Journal) error { return errors.New("injected old journal failure") }
	defer func() { writeJournalForState = old }()
	if _, err := store.Start("other"); err == nil || !strings.Contains(err.Error(), "旧 round journal 过期落定失败") {
		t.Fatalf("旧 journal 写失败应明确报错: %v", err)
	}
	stateAfter, _ := os.ReadFile(store.statePath())
	journalAfter, _ := os.ReadFile(store.journalPath(start.Round.ID))
	if string(stateAfter) != string(stateBefore) || string(journalAfter) != string(journalBefore) {
		t.Fatal("旧 journal 写失败后 state/journal 应保持原样")
	}
	writeJournalForState = old
	b, err := store.Start("other")
	if err != nil || b.Round.ID == start.Round.ID {
		t.Fatalf("回滚后重试 start 应成功: %+v err=%v", b, err)
	}
	oldJournal, err := store.Journal(start.Round.ID)
	if err != nil || oldJournal.Outcome != "expired" {
		t.Fatalf("重试后旧 journal 应 expired: %+v err=%v", oldJournal, err)
	}
}

func TestExpiredStartRollsBackOldJournalWhenStateWriteFails(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	expireTestRound(t, store, start.Round.ID)
	stateBefore, _ := os.ReadFile(store.statePath())
	journalBefore, _ := os.ReadFile(store.journalPath(start.Round.ID))
	old := saveStateForState
	saveStateForState = func(*Store, State) error { return errors.New("injected state failure") }
	defer func() { saveStateForState = old }()
	if _, err := store.Start("other"); err == nil || !strings.Contains(err.Error(), "injected state failure") {
		t.Fatalf("state 写失败应报错: %v", err)
	}
	stateAfter, _ := os.ReadFile(store.statePath())
	journalAfter, _ := os.ReadFile(store.journalPath(start.Round.ID))
	if string(stateAfter) != string(stateBefore) || string(journalAfter) != string(journalBefore) {
		t.Fatal("state 写失败后旧 expired journal 也必须回滚")
	}
	ids, idsErr := store.ListJournalIDs()
	if idsErr != nil {
		t.Fatal(idsErr)
	}
	if len(ids) != 1 || ids[0] != start.Round.ID {
		t.Fatalf("回滚必须删除事务中已写出的新 orphan journal: %v", ids)
	}
	saveStateForState = old
	if _, err := store.Start("other"); err != nil {
		t.Fatalf("回滚后重试 start 应成功: %v", err)
	}
}

func TestExpiredStartRollsBackOldJournalWhenNewJournalWriteFails(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	expireTestRound(t, store, start.Round.ID)
	stateBefore, _ := os.ReadFile(store.statePath())
	journalBefore, _ := os.ReadFile(store.journalPath(start.Round.ID))
	old := writeJournalForState
	calls := 0
	writeJournalForState = func(s *Store, j Journal) error {
		calls++
		if calls == 2 {
			return errors.New("injected new journal failure")
		}
		return old(s, j)
	}
	defer func() { writeJournalForState = old }()
	if _, err := store.Start("other"); err == nil || !strings.Contains(err.Error(), "injected new journal failure") {
		t.Fatalf("新 journal 写失败应报错: %v", err)
	}
	stateAfter, _ := os.ReadFile(store.statePath())
	journalAfter, _ := os.ReadFile(store.journalPath(start.Round.ID))
	if string(stateAfter) != string(stateBefore) || string(journalAfter) != string(journalBefore) {
		t.Fatal("新 journal 写失败后旧 journal 和 state 必须回滚")
	}
	writeJournalForState = old
	b, err := store.Start("other")
	if err != nil || b.Round.ID == start.Round.ID {
		t.Fatalf("回滚后重试 start 应成功: %+v err=%v", b, err)
	}
	if j, err := store.Journal(start.Round.ID); err != nil || j.Outcome != "expired" {
		t.Fatalf("重试后旧 journal 应 expired: %+v err=%v", j, err)
	}
}

func TestFinishRollsBackJournalWhenStateWriteFails(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	stateBefore, _ := os.ReadFile(store.statePath())
	journalBefore, _ := os.ReadFile(store.journalPath(start.Round.ID))
	old := saveStateForState
	saveStateForState = func(*Store, State) error { return errors.New("injected state failure") }
	defer func() { saveStateForState = old }()
	if _, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken); err == nil {
		t.Fatal("finish state 写失败应报错")
	}
	stateAfter, _ := os.ReadFile(store.statePath())
	journalAfter, _ := os.ReadFile(store.journalPath(start.Round.ID))
	if string(stateAfter) != string(stateBefore) || string(journalAfter) != string(journalBefore) {
		t.Fatal("finish state 写失败后 state/journal 应保持原样")
	}
	saveStateForState = old
	if _, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken); err != nil {
		t.Fatalf("回滚后重试 finish 应成功: %v", err)
	}
}

func TestRecordRunIsIdempotentAndUpsertsAction(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordRun("run-1", "started"); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordRun("run-1", "started"); err != nil {
		t.Fatal(err)
	}
	j, err := store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(j.RunIDs) != 1 || len(j.Actions) != 0 {
		t.Fatalf("started 应只登记一次 runId: %+v", j)
	}
	if err := store.RecordRun("run-1", "succeeded"); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordRun("run-1", "succeeded"); err != nil {
		t.Fatal(err)
	}
	j, err = store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(j.Actions) != 1 || j.Actions[0].Kind != "run" || j.Actions[0].Ref != "run-1" || j.Actions[0].Result != "ok" {
		t.Fatalf("终态 action 应幂等 upsert: %+v", j.Actions)
	}
	if err := store.RecordRun("run-1", "failed"); err != nil {
		t.Fatal(err)
	}
	j, err = store.Journal(start.Round.ID)
	if err != nil || len(j.Actions) != 1 || j.Actions[0].Result != "failed" {
		t.Fatalf("已有 run action 应更新 result: %+v err=%v", j.Actions, err)
	}
}

func TestReconcileRunsAddsMissingTerminalActions(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordRun("run-1", "started"); err != nil {
		t.Fatal(err)
	}
	statuses := map[string]string{"run-1": "succeeded", "run-2": "failed"}
	if err := store.ReconcileRuns(statuses); err != nil {
		t.Fatal(err)
	}
	j, err := store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(j.RunIDs) != 2 || len(j.Actions) != 2 {
		t.Fatalf("reconcile 应补 runId 与终态 action: %+v", j)
	}
	if err := store.ReconcileRuns(statuses); err != nil {
		t.Fatal(err)
	}
	if again, err := store.Journal(start.Round.ID); err != nil || len(again.RunIDs) != 2 || len(again.Actions) != 2 {
		t.Fatalf("重复 reconcile 应 no-op: %+v err=%v", again, err)
	}
}

func expectTestPanic(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected simulated crash panic")
		}
	}()
	fn()
}

func TestOpenStoreRecoversCrashAfterStartJournalBeforeState(t *testing.T) {
	root := mkProject(t)
	dataDir := t.TempDir()
	store, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	oldSave := saveStateForState
	saveStateForState = func(*Store, State) error { panic("simulated crash before state commit") }
	expectTestPanic(t, func() { _, _ = store.Start("build") })
	saveStateForState = oldSave
	recovered, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := recovered.State()
	if err != nil || st.Round != nil || st.Last != nil {
		t.Fatalf("崩溃后启动 journal 应被回滚为 orphan: %+v err=%v", st, err)
	}
	if ids, idsErr := recovered.ListJournalIDs(); idsErr != nil || len(ids) != 0 {
		t.Fatalf("orphan active journal 应被恢复删除: %v err=%v", ids, idsErr)
	}
	if _, err := recovered.Start("build"); err != nil {
		t.Fatalf("恢复后 start 应成功: %v", err)
	}
}

func TestOpenStoreRecoversCrashAfterFinishJournalBeforeState(t *testing.T) {
	root := mkProject(t)
	dataDir := t.TempDir()
	store, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	before, err := store.State()
	if err != nil {
		t.Fatal(err)
	}
	oldSave := saveStateForState
	saveStateForState = func(*Store, State) error { panic("simulated crash before state commit") }
	expectTestPanic(t, func() { _, _ = store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken) })
	saveStateForState = oldSave
	recovered, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := recovered.State()
	if err != nil || st.Round != nil || st.Last == nil || st.Last.ID != start.Round.ID || st.Last.Outcome != "ok" || st.StateVersion != before.StateVersion+1 {
		t.Fatalf("finish journal 已落盘时 OpenStore 应补齐 state: %+v err=%v", st, err)
	}
	if j, jerr := recovered.Journal(start.Round.ID); jerr != nil || j.Outcome != "ok" {
		t.Fatalf("journal 不应被破坏: %+v err=%v", j, jerr)
	}
	if _, err := recovered.Start("other"); err != nil {
		t.Fatalf("恢复后新 start 应成功: %v", err)
	}
}

func TestOpenStoreRecoversCrashAfterExpiredJournalBeforeState(t *testing.T) {
	root := mkProject(t)
	dataDir := t.TempDir()
	store, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	expireTestRound(t, store, start.Round.ID)
	before, err := store.State()
	if err != nil {
		t.Fatal(err)
	}
	oldSave := saveStateForState
	saveStateForState = func(*Store, State) error { panic("simulated crash before state commit") }
	expectTestPanic(t, func() { _, _ = store.Start("other") })
	saveStateForState = oldSave
	recovered, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := recovered.State()
	if err != nil || st.Round != nil || st.Last == nil || st.Last.ID != start.Round.ID || st.Last.Outcome != "expired" || st.StateVersion != before.StateVersion {
		t.Fatalf("过期 journal 已落盘时 OpenStore 应补齐 expired state: %+v err=%v", st, err)
	}
	ids, idsErr := recovered.ListJournalIDs()
	if idsErr != nil || len(ids) != 1 || ids[0] != start.Round.ID {
		t.Fatalf("未提交的新 active journal 应被清理: %v err=%v", ids, idsErr)
	}
	if _, err := recovered.Start("other"); err != nil {
		t.Fatalf("恢复后接管 start 应成功: %v", err)
	}
}

func TestOpenStoreRecoversActiveStateWithoutJournal(t *testing.T) {
	root := mkProject(t)
	dataDir := t.TempDir()
	store, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	before, _ := store.State()
	if err := os.Remove(store.journalPath(start.Round.ID)); err != nil {
		t.Fatal(err)
	}
	recovered, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := recovered.State()
	if err != nil || st.Round != nil || st.Last == nil || st.Last.ID != start.Round.ID || st.Last.Outcome != "failed" || st.StateVersion != before.StateVersion+1 {
		t.Fatalf("active round 缺 journal 时 OpenStore 应自动落定为 failed: %+v err=%v", st, err)
	}
	if _, err := recovered.Start("other"); err != nil {
		t.Fatalf("缺 journal 恢复后应能重新 start: %v", err)
	}
}

func TestOpenStoreRecoversCorruptActiveJournal(t *testing.T) {
	root := mkProject(t)
	dataDir := t.TempDir()
	store, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	before, err := store.State()
	if err != nil {
		t.Fatal(err)
	}
	corrupt := []byte("{truncated")
	if err := os.WriteFile(store.journalPath(start.Round.ID), corrupt, 0o644); err != nil {
		t.Fatal(err)
	}
	recovered, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatalf("OpenStore should recover corrupt active journal: %v", err)
	}
	st, err := recovered.State()
	if err != nil || st.Round != nil || st.Last == nil || st.Last.ID != start.Round.ID || st.Last.Outcome != "failed" || st.StateVersion != before.StateVersion+1 {
		t.Fatalf("损坏 active journal 应终态化为 failed: %+v err=%v", st, err)
	}
	j, jerr := recovered.Journal(start.Round.ID)
	if jerr != nil || j.Outcome != "failed" || j.Handoff == nil || !strings.Contains(j.Handoff.Summary, "journal invalid") {
		t.Fatalf("恢复后 journal 应为合法 failed 终态: %+v err=%v", j, jerr)
	}
	foundBackup := false
	entries, err := os.ReadDir(filepath.Join(recovered.StateDir(), "rounds"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), start.Round.ID+".json.corrupt-") {
			raw, rerr := os.ReadFile(filepath.Join(recovered.StateDir(), "rounds", e.Name()))
			if rerr == nil && string(raw) == string(corrupt) {
				foundBackup = true
			}
		}
	}
	if !foundBackup {
		t.Fatal("损坏的原 journal 应备份为 .json.corrupt-* 文件")
	}
	if _, err := recovered.Start("other"); err != nil {
		t.Fatalf("损坏 journal 恢复后应能重新 start: %v", err)
	}
}

func TestStoreJournalRejectsUnsafeRoundID(t *testing.T) {
	root := mkProject(t)
	store := newTestStore(t, root)
	for _, id := range []string{"", "..", "../rounds", "a/b", `a\\b`, "x y"} {
		if _, err := store.Journal(id); err == nil {
			t.Fatalf("Journal 应拒绝不安全 roundID %q", id)
		}
	}
}
