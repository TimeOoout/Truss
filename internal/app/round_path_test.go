// 本文件（round_path_test.go）：CR-348 CLI 子目录相对路径经 Host 后仍读 canonical Store。
//
// truss: v2.6.2-alpha
package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/twc/round"
)

func TestProjectRoundJournalResolvesSubdirAgainstCanonicalStore(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"build","builtin":"project-check"}]}`)
	sub := filepath.Join(proj, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "data")
	store, err := round.OpenStore(proj, data)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.Start("build")
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	t.Chdir(t.TempDir()) // Host cwd 与项目目录无关。
	got, err := st.projectRoundAction(context.Background(), "journal", map[string]any{"dir": sub})
	if err != nil {
		t.Fatalf("从子目录读取 journal 失败: %v", err)
	}
	j, ok := got.(round.Journal)
	if !ok || j.RoundID != start.Round.ID {
		t.Fatalf("读到的不是当前 round journal: %#v", got)
	}
}

func TestProjectRoundActionDoesNotWriteLegacyRoundMirror(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"build","builtin":"project-check"}]}`)
	data := filepath.Join(root, "data")
	store, err := round.OpenStore(proj, data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start("build"); err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = data
	if _, err := st.projectRoundAction(context.Background(), "state", map[string]any{"dir": proj}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".truss", "rounds.json")); !os.IsNotExist(err) {
		t.Fatalf("round action 不应再写本地 rounds.json mirror: %v", err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".truss", "rounds")); !os.IsNotExist(err) {
		t.Fatalf("round action 不应再写本地 rounds/ mirror: %v", err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".truss")); !os.IsNotExist(err) {
		t.Fatalf("round action 不应在项目目录留下 .truss/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.StateDir(), "rounds.lock")); err != nil {
		t.Fatalf("rounds.lock 应在 dataDir 的 stateDir 中: %v", err)
	}
}
