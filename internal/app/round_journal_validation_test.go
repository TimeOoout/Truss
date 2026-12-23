// 本文件（round_journal_validation_test.go）：active journal 与 runs 缓存淘汰的回归测试。
//
// truss: v2.5.8-alpha
package app

import (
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
