// 本文件（decision_test.go）：runhost decision 等待/回答与 runstore 状态更新独立测试。
//
// truss: v2.7.10-alpha

package runhost

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/projectstore"
	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/round"
	"github.com/TimeOoout/truss/twc/workflow"
)

func TestDecisionPauseAnswerRoundTrip(t *testing.T) {
	root := t.TempDir()
	store := runstore.Store{RunsDir: filepath.Join(root, "shared", "runs", "workflows")}
	rec := runstore.Record{RunID: "run-ask", Status: "running", StartedAt: time.Now()}
	if err := store.Save(rec); err != nil {
		t.Fatal(err)
	}
	inter := &Interactor{Store: store, Record: &rec, RunDir: filepath.Join(store.RunsDir, "run-ask")}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type result struct {
		raw json.RawMessage
		err error
	}
	ch := make(chan result, 1)
	go func() {
		raw, err := inter.Ask(ctx, workflow.DecisionRequest{NodeID: "choose", Actor: "human", Prompt: "选哪个？", Options: []string{"A", "B"}})
		ch <- result{raw, err}
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		got, err := store.Get("run-ask")
		if err == nil && got.PendingDecision != nil {
			if got.Status != "waiting" || got.PendingDecision.NodeID != "choose" {
				t.Fatalf("等待态记录不对: %+v", got)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("run 未进入 waiting: %+v %v", got, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := AnswerRun(store, "run-ask", "wrong-node", "A"); err == nil {
		t.Fatal("错误节点应被拒绝")
	}
	if err := AnswerRun(store, "run-ask", "choose", "A"); err != nil {
		t.Fatalf("AnswerRun: %v", err)
	}
	res := <-ch
	if res.err != nil || string(res.raw) != `"A"` {
		t.Fatalf("Ask 应返回答案 JSON: %q %v", res.raw, res.err)
	}
	got, err := store.Get("run-ask")
	if err != nil || got.PendingDecision != nil || got.Status != "running" {
		t.Fatalf("回答后应清除 pending 并回到 running: %+v %v", got, err)
	}
}

func TestAnswerRunRejectsTerminalRunWithPendingDecision(t *testing.T) {
	root := t.TempDir()
	store := runstore.Store{RunsDir: filepath.Join(root, "runs", "workflows")}
	rec := runstore.Record{
		RunID: "run-ended", Status: "failed", StartedAt: time.Now(),
		PendingDecision: &workflow.DecisionRequest{NodeID: "choose", Actor: "human", Prompt: "选一个"},
	}
	if err := store.Save(rec); err != nil {
		t.Fatal(err)
	}
	if err := AnswerRun(store, rec.RunID, "choose", "A"); err == nil {
		t.Fatal("已终止 run 的 pendingDecision 不应接受回答")
	}
	if _, err := os.Stat(filepath.Join(store.RunsDir, rec.RunID, "decision", "choose.answer.json")); !os.IsNotExist(err) {
		t.Fatalf("已终止 run 不应写出 answer 文件: %v", err)
	}
}

func TestAnswerRunRejectsEmptyAnswersBeforeWritingClaim(t *testing.T) {
	root := t.TempDir()
	store := runstore.Store{RunsDir: filepath.Join(root, "runs", "workflows")}
	rec := runstore.Record{
		RunID: "run-empty-answer", Status: "waiting", StartedAt: time.Now(),
		PendingDecision: &workflow.DecisionRequest{NodeID: "choose", Actor: "human", Prompt: "选一个"},
	}
	if err := store.Save(rec); err != nil {
		t.Fatal(err)
	}
	answerPath := filepath.Join(store.RunsDir, rec.RunID, "decision", "choose.answer.json")
	for _, bad := range []string{"", "   ", "\t\n"} {
		if err := AnswerRun(store, rec.RunID, "choose", bad); err == nil || !strings.Contains(err.Error(), "不能为空") {
			t.Fatalf("AnswerRun(%q) should reject empty/whitespace answer: %v", bad, err)
		}
		if _, err := os.Stat(answerPath); !os.IsNotExist(err) {
			t.Fatalf("rejected answer %q must not write answer file: %v", bad, err)
		}
		if _, err := os.Stat(answerPath + ".claim"); !os.IsNotExist(err) {
			t.Fatalf("rejected answer %q must not consume claim: %v", bad, err)
		}
		got, gerr := store.Get(rec.RunID)
		if gerr != nil || got.Status != "waiting" || got.PendingDecision == nil {
			t.Fatalf("run must stay waiting after rejected answer %q: %+v err=%v", bad, got, gerr)
		}
	}
	if err := AnswerRun(store, rec.RunID, "choose", "A"); err != nil {
		t.Fatalf("valid answer after rejected empty answers should work: %v", err)
	}
	if _, err := os.Stat(answerPath); err != nil {
		t.Fatalf("valid answer file missing: %v", err)
	}
}

func TestDecisionEmptyAnswerRejectedWithActiveRoundThenValidAnswered(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(filepath.Join(pjDir, "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pjDir, "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pjDir, "workflows", "default.json"), []byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "data")
	rs, err := round.OpenStore(root, data)
	if err != nil {
		t.Fatal(err)
	}
	start, err := rs.Start("check")
	if err != nil {
		t.Fatal(err)
	}
	store := runstore.Store{DataDir: data, RunsDir: runstore.ProjectRunsDir(data, projectstore.ProjectIDFor(pjDir))}
	rec := runstore.Record{RunID: "run-answer-round", RoundID: start.Round.ID, ProjectRoot: root, Status: "running", StartedAt: time.Now().UTC()}
	if err := store.Save(rec); err != nil {
		t.Fatal(err)
	}
	if err := rs.RecordRun(rec.RunID, "started"); err != nil {
		t.Fatal(err)
	}
	inter := &Interactor{DataDir: data, Store: store, Record: &rec, RunDir: filepath.Join(store.RunsDir, rec.RunID)}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type result struct {
		raw json.RawMessage
		err error
	}
	ch := make(chan result, 1)
	go func() {
		raw, aerr := inter.Ask(ctx, workflow.DecisionRequest{NodeID: "choose", Actor: "human", Prompt: "选哪个？", Options: []string{"A", "B"}})
		ch <- result{raw, aerr}
	}()
	waitPending := func() {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			got, gerr := store.Get(rec.RunID)
			if gerr == nil && got.PendingDecision != nil {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("run did not enter waiting: %+v err=%v", got, gerr)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	waitPending()
	answerDir := filepath.Join(store.RunsDir, rec.RunID, "decision")
	if err := AnswerRun(store, rec.RunID, "choose", "  "); err == nil || !strings.Contains(err.Error(), "不能为空") {
		t.Fatalf("whitespace answer with active round must be rejected: %v", err)
	}
	if _, err := os.Stat(filepath.Join(answerDir, "choose.answer.json")); !os.IsNotExist(err) {
		t.Fatalf("rejected answer must not write answer file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(answerDir, "choose.answer.json.claim")); !os.IsNotExist(err) {
		t.Fatalf("rejected answer must not consume claim: %v", err)
	}
	if got, gerr := store.Get(rec.RunID); gerr != nil || got.Status != "waiting" {
		t.Fatalf("run must keep waiting after rejected answer: %+v err=%v", got, gerr)
	}
	if err := AnswerRun(store, rec.RunID, "choose", "B"); err != nil {
		t.Fatalf("valid answer should be accepted: %v", err)
	}
	res := <-ch
	if res.err != nil || string(res.raw) != `"B"` {
		t.Fatalf("Ask should return the valid answer: %q %v", res.raw, res.err)
	}
	j, jerr := rs.Journal(start.Round.ID)
	if jerr != nil || len(j.Decisions) != 1 || j.Decisions[0].Choice != "B" || j.Decisions[0].Node != "choose" || j.Decisions[0].RunID != rec.RunID {
		t.Fatalf("journal decision wrong: %+v err=%v", j.Decisions, jerr)
	}
}

func TestDecisionAskIgnoresWhitespaceAnswerFileUntilValidAnswer(t *testing.T) {
	root := t.TempDir()
	store := runstore.Store{RunsDir: filepath.Join(root, "runs", "workflows")}
	rec := runstore.Record{RunID: "run-ask-bad-file", Status: "running", StartedAt: time.Now()}
	if err := store.Save(rec); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(store.RunsDir, rec.RunID)
	inter := &Interactor{Store: store, Record: &rec, RunDir: runDir}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type result struct {
		raw json.RawMessage
		err error
	}
	ch := make(chan result, 1)
	go func() {
		raw, aerr := inter.Ask(ctx, workflow.DecisionRequest{NodeID: "choose", Actor: "human", Prompt: "选哪个？"})
		ch <- result{raw, aerr}
	}()
	answerDir := filepath.Join(runDir, "decision")
	answerPath := filepath.Join(answerDir, "choose.answer.json")
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, serr := os.Stat(filepath.Join(answerDir, "choose.request.json")); serr == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Ask did not write decision request file")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// A whitespace-only answer file must not poison the journal; Ask discards it and keeps waiting.
	if err := os.WriteFile(answerPath, []byte(`"   "`), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for {
		if _, serr := os.Stat(answerPath); os.IsNotExist(serr) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Ask did not discard whitespace-only answer file")
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case res := <-ch:
		t.Fatalf("Ask must keep waiting on whitespace answer, got %q err=%v", res.raw, res.err)
	default:
	}
	if err := AnswerRun(store, rec.RunID, "choose", "A"); err != nil {
		t.Fatalf("valid answer after discarded whitespace: %v", err)
	}
	res := <-ch
	if res.err != nil || string(res.raw) != `"A"` {
		t.Fatalf("Ask should return valid answer: %q %v", res.raw, res.err)
	}
}
