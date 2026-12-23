// 本文件（decision_test.go）：runhost decision 等待/回答与 runstore 状态更新独立测试。
//
// truss: v2.5.8-alpha

package runhost

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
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
