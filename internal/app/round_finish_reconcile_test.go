// 本文件（round_finish_reconcile_test.go）：CR-350 finish 前补写缺失终态 run action。
//
// truss: v2.5.8-alpha
package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/twc/round"
)

func TestRoundFinishReconcilesMissingTerminalRunAction(t *testing.T) {
	root := journalProject(t)
	dataDir := t.TempDir()
	store, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordRun("run-recover", "started"); err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = dataDir
	st.runsDir = filepath.Join(store.StateDir(), "runs", "workflows")
	rec := RunRecord{RunID: "run-recover", RoundID: start.Round.ID, ProjectRoot: store.Root(), Status: "succeeded", StartedAt: time.Now().UTC()}
	if err := st.saveRun(rec); err != nil {
		t.Fatal(err)
	}
	_, err = st.projectRoundAction(context.Background(), "finish", map[string]any{
		"dir": root, "round": start.Round.ID, "outcome": "ok", "summary": "done", "fencing": float64(start.Round.FencingToken),
	})
	if err != nil {
		t.Fatalf("finish 前 reconcile 应自动补终态 action: %v", err)
	}
	j, err := store.Journal(start.Round.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range j.Actions {
		if a.Kind == "run" && a.Ref == "run-recover" && a.Result == "ok" {
			found = true
		}
	}
	if !found {
		t.Fatalf("reconcile 未补 run action: %+v", j.Actions)
	}
	if state, serr := store.State(); serr != nil || state.Round != nil || state.Last == nil || state.Last.ID != start.Round.ID {
		t.Fatalf("reconcile 后 finish 应成功落定 state: %+v err=%v", state, serr)
	}
}

func TestRoundFinishReconcileFailureIsExplicit(t *testing.T) {
	root := journalProject(t)
	dataDir := t.TempDir()
	store, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordRun("run-recover", "started"); err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = dataDir
	st.runsDir = filepath.Join(store.StateDir(), "runs", "workflows")
	if err := st.saveRun(RunRecord{RunID: "run-recover", RoundID: start.Round.ID, ProjectRoot: store.Root(), Status: "succeeded", StartedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.StateDir(), "rounds", start.Round.ID+".json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = st.projectRoundAction(context.Background(), "finish", map[string]any{
		"dir": root, "round": start.Round.ID, "outcome": "ok", "summary": "done", "fencing": float64(start.Round.FencingToken),
	})
	if err == nil || !strings.Contains(err.Error(), "round finish reconcile 失败") {
		t.Fatalf("reconcile 失败必须返回明确错误: %v", err)
	}
	if state, serr := store.State(); serr != nil || state.Round == nil || state.Round.ID != start.Round.ID {
		t.Fatalf("reconcile 失败不应改变 active round: %+v err=%v", state, serr)
	}
}

func TestUnregisterRunRecordsJournalFailureInRunError(t *testing.T) {
	root := journalProject(t)
	dataDir := t.TempDir()
	store, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start("build"); err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = dataDir
	st.runsDir = filepath.Join(store.StateDir(), "runs", "workflows")
	if err := st.registerRun("run-write-fail", root, ""); err != nil {
		t.Fatal(err)
	}
	if err := st.saveRun(RunRecord{RunID: "run-write-fail", ProjectRoot: store.Root(), Status: "succeeded", StartedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	jp := filepath.Join(store.StateDir(), "rounds", storeJournalID(t, store)+".json")
	if err := os.WriteFile(jp, []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := st.unregisterRun("run-write-fail"); err == nil {
		t.Fatal("unregisterRun 的 journal 写失败必须返回错误")
	}
	rec, err := st.getRun("run-write-fail")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rec.Error, "RoundJournal 终态 action 写入失败") {
		t.Fatalf("run.json 应记录 journal 写失败: %+v", rec)
	}
}

func storeJournalID(t *testing.T, store *round.Store) string {
	t.Helper()
	state, err := store.State()
	if err != nil || state.Round == nil {
		t.Fatalf("读取 active round 失败: %+v %v", state, err)
	}
	return state.Round.ID
}
