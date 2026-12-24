// 本文件（lock_path_test.go）：rounds.lock 迁入 dataDir 的 project stateDir，不再创建项目 .truss 的回归测试。
//
// truss: v2.6.2-alpha

package round

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundLockLivesInStateDirNotProject(t *testing.T) {
	root := mkProject(t)
	dataDir := t.TempDir()
	store, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(store.StateDir(), "rounds.lock")
	// A pre-existing empty lock file must not block: OS advisory locks release with the process.
	if err := os.MkdirAll(store.StateDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	start, err := store.StartWithWorkflow("default", "build")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("stateDir rounds.lock missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".truss")); !os.IsNotExist(err) {
		t.Fatalf("round must not create project .truss/: %v", err)
	}
	if _, err := store.FinishFenced(start.Round.ID, "ok", "done", start.Round.FencingToken); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".truss")); !os.IsNotExist(err) {
		t.Fatalf("round finish must not create project .truss/: %v", err)
	}
}
