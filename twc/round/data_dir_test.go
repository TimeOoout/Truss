package round

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenStoreStateAndJournalPaths(t *testing.T) {
	root := mkProject(t)
	dataDir := t.TempDir()
	store, err := OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := store.statePath(), filepath.Join(store.StateDir(), "rounds.json"); got != want {
		t.Fatalf("statePath=%q want %q", got, want)
	}
	if got, want := store.journalPath("r1"), filepath.Join(store.StateDir(), "rounds", "r1.json"); got != want {
		t.Fatalf("journalPath=%q want %q", got, want)
	}
	if store.StateDir() != filepath.Join(dataDir, "projects", filepath.Base(store.StateDir())) {
		t.Fatalf("状态目录不在 dataDir/projects/<id>: %q", store.StateDir())
	}
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{sub, filepath.Join(root, "truss.project")} {
		if _, err := OpenStore(bad, dataDir); err == nil {
			t.Fatalf("OpenStore 应拒绝未解析的 dir: %s", bad)
		}
	}
	if _, err := OpenStore("", dataDir); err == nil {
		t.Fatal("OpenStore 应拒绝空 root")
	}
}
