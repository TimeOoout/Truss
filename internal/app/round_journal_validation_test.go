// 本文件（round_journal_validation_test.go）：active journal、records-validate 跨文件校验与 runs 缓存淘汰的回归测试。
//
// truss: v2.5.8-alpha
package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/services/recordsbuiltins"
	twcproject "github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/round"
)

func journalProject(t *testing.T) string {
	t.Helper()
	root := writeStandardProject(t)
	pj := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(filepath.Join(pj, "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pj, "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pj, "workflows", "default.json"), []byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"build","builtin":"project-check"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func journalTestSetup(t *testing.T) (string, string, *round.Store, round.StartResult) {
	t.Helper()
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
	return root, dataDir, store, start
}

func writeJournalTestRun(t *testing.T, store *round.Store, runID, roundID, status string) {
	t.Helper()
	dir := filepath.Join(store.StateDir(), "runs", "workflows", runID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"runId": runID, "roundId": roundID, "status": status})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func mutateJournalTestFile(t *testing.T, store *round.Store, roundID string, mutate func(map[string]any)) {
	t.Helper()
	path := filepath.Join(store.StateDir(), "rounds", roundID+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	mutate(obj)
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRecordsValidateRejectsJournalRunInconsistencies(t *testing.T) {
	t.Run("terminal run missing action", func(t *testing.T) {
		root, dataDir, store, start := journalTestSetup(t)
		if err := store.AppendRunEvent("r1", "started"); err != nil {
			t.Fatal(err)
		}
		writeJournalTestRun(t, store, "r1", start.Round.ID, "succeeded")
		if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "终态 run") {
			t.Fatalf("终态 run 缺 action 应失败: %v", err)
		}
	})

	t.Run("run action result mismatch", func(t *testing.T) {
		root, dataDir, store, start := journalTestSetup(t)
		if err := store.AppendRunEvent("r1", "started"); err != nil {
			t.Fatal(err)
		}
		if err := store.AppendRunEvent("r1", "succeeded"); err != nil {
			t.Fatal(err)
		}
		writeJournalTestRun(t, store, "r1", start.Round.ID, "failed")
		if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "不一致") {
			t.Fatalf("run action result 与 run.json 不一致应失败: %v", err)
		}
	})

	t.Run("run roundId mismatch", func(t *testing.T) {
		root, dataDir, store, _ := journalTestSetup(t)
		if err := store.AppendRunEvent("r1", "started"); err != nil {
			t.Fatal(err)
		}
		if err := store.AppendRunEvent("r1", "succeeded"); err != nil {
			t.Fatal(err)
		}
		writeJournalTestRun(t, store, "r1", "another-round", "succeeded")
		if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "roundId") {
			t.Fatalf("run.json roundId 与 journal 不一致应失败: %v", err)
		}
	})

	t.Run("run bound to round missing from journal", func(t *testing.T) {
		root, dataDir, store, start := journalTestSetup(t)
		writeJournalTestRun(t, store, "r2", start.Round.ID, "succeeded")
		if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "runIds 缺失") {
			t.Fatalf("run.json 绑定本 round 但 journal 缺失应失败: %v", err)
		}
	})

	t.Run("finished round has running run", func(t *testing.T) {
		root, dataDir, store, start := journalTestSetup(t)
		if err := store.AppendRunEvent("r1", "started"); err != nil {
			t.Fatal(err)
		}
		if err := store.AppendRunEvent("r1", "succeeded"); err != nil {
			t.Fatal(err)
		}
		if _, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken); err != nil {
			t.Fatal(err)
		}
		writeJournalTestRun(t, store, "r1", start.Round.ID, "running")
		if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "未终态 run") {
			t.Fatalf("finish 后仍绑定未终态 run 应失败: %v", err)
		}
	})

	t.Run("missing run.json without action", func(t *testing.T) {
		root, dataDir, store, _ := journalTestSetup(t)
		if err := store.AppendRunEvent("r1", "started"); err != nil {
			t.Fatal(err)
		}
		if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "无对应 run.json") {
			t.Fatalf("run.json 淘汰且无终态 action 应失败: %v", err)
		}
	})
}

func TestRecordsValidateRejectsJournalArtifactAndReferenceFailures(t *testing.T) {
	t.Run("artifact file missing", func(t *testing.T) {
		root, dataDir, store, start := journalTestSetup(t)
		artifact := filepath.Join(root, "evidence.txt")
		if err := os.WriteFile(artifact, []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := store.FinishWithHandoff(start.Round.ID, "ok", "done", start.Round.FencingToken, round.Handoff{Artifacts: []string{"evidence.txt"}}); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(artifact); err != nil {
			t.Fatal(err)
		}
		if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "artifact") || !strings.Contains(err.Error(), "不存在") {
			t.Fatalf("artifact 文件缺失应失败: %v", err)
		}
	})

	t.Run("artifact kind cross reference", func(t *testing.T) {
		root, dataDir, store, start := journalTestSetup(t)
		if err := os.WriteFile(filepath.Join(root, "evidence.txt"), []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := store.FinishWithHandoff(start.Round.ID, "ok", "done", start.Round.FencingToken, round.Handoff{Artifacts: []string{"evidence.txt"}}); err != nil {
			t.Fatal(err)
		}
		mutateJournalTestFile(t, store, start.Round.ID, func(obj map[string]any) {
			obj["artifacts"] = []any{map[string]any{"path": "evidence.txt", "kind": "devnote"}}
		})
		if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "devnote artifact") {
			t.Fatalf("artifact kind 与路径不匹配应失败: %v", err)
		}
	})

	t.Run("dangling action reference", func(t *testing.T) {
		root, dataDir, store, start := journalTestSetup(t)
		if err := store.AppendRunEvent("r1", "started"); err != nil {
			t.Fatal(err)
		}
		if err := store.AppendRunEvent("r1", "succeeded"); err != nil {
			t.Fatal(err)
		}
		// 活动 round 的损坏 journal 会被 OpenStore 自愈（CR-365）；用已 finish 的 journal
		// 才能验证 records-validate 对悬空引用的失败。
		if _, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken); err != nil {
			t.Fatal(err)
		}
		mutateJournalTestFile(t, store, start.Round.ID, func(obj map[string]any) {
			actions, ok := obj["actions"].([]any)
			if !ok || len(actions) == 0 {
				t.Fatal("journal actions 缺失")
			}
			first, ok := actions[0].(map[string]any)
			if !ok {
				t.Fatal("journal action 非对象")
			}
			first["ref"] = "missing-run"
		})
		if _, err := store.Journal(start.Round.ID); err == nil {
			t.Fatal("修改后的 journal 应无法通过 Store.Journal 校验")
		}
		if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "引用未登记") {
			t.Fatalf("悬空 action 引用应失败: %v", err)
		}
	})
}

func TestActiveJournalRunWithEvictedRunJSONIsValidated(t *testing.T) {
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
	defer func() {
		_, _ = store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken)
	}()
	if err := store.AppendRunEvent("run-evicted", "started"); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendRunEvent("run-evicted", "succeeded"); err != nil {
		t.Fatal(err)
	}
	if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err != nil {
		t.Fatalf("active journal run 已有终态 action 时，缓存淘汰 run.json 不应让 records-validate 失败: %v", err)
	}
}

func TestRunRecordsBuiltinWithDataDirValidatesJournal(t *testing.T) {
	root := journalProject(t)
	dataDir := t.TempDir()
	store, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start("build"); err != nil {
		t.Fatal(err)
	}
	if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err != nil {
		t.Fatalf("有效 journal 应通过集成入口: %v", err)
	}
	if err := os.WriteFile(filepath.Join(store.StateDir(), "rounds", "bad.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := recordsbuiltins.RunRecordsBuiltinWithDataDir("records-validate", root, dataDir); err == nil || !strings.Contains(err.Error(), "journal") {
		t.Fatalf("带 DataDir 的 records-validate 必须真正校验 journal: %v", err)
	}
}

func TestMaintainRunsCachePreservesActiveJournalRuns(t *testing.T) {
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
	defer func() {
		_, _ = store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken)
	}()
	if err := store.AppendRunEvent("run-old", "started"); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendRunEvent("run-old", "succeeded"); err != nil {
		t.Fatal(err)
	}
	runsRoot := filepath.Join(store.StateDir(), "runs", "workflows")
	mk := func(name string, at time.Time) {
		t.Helper()
		dir := filepath.Join(runsRoot, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "run.json"), []byte("01234567890123456789"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, at, at); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	mk("run-old", now.Add(-2*time.Hour))
	mk("run-new", now.Add(-time.Hour))
	s := newStack(nil, "127.0.0.1:1", nil)
	s.runsDir = runsRoot
	s.dataDir = dataDir
	s.maintainRunsCache(&twcproject.ProjectSpec{RunsCacheMaxBytes: 1}, root)
	if _, err := os.Stat(filepath.Join(runsRoot, "run-old")); err != nil {
		t.Fatalf("active journal 已登记 run 不应被缓存淘汰: %v", err)
	}
	if _, err := os.Stat(filepath.Join(runsRoot, "run-new")); !os.IsNotExist(err) {
		t.Fatalf("未受保护的旧 run 应被淘汰: %v", err)
	}
}
