package round

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetDataDirStatePath(t *testing.T) {
	root := t.TempDir()
	projRoot := filepath.Join(root, "p")
	if err := os.MkdirAll(filepath.Join(projRoot, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(root, "data")
	SetDataDir(dataDir)
	defer SetDataDir("")
	got := statePath(projRoot)
	want := filepath.Join(dataDir, "projects", roundProjectID(projRoot), "rounds.json")
	if got != want {
		t.Fatalf("statePath=%q want %q", got, want)
	}
	SetDataDir("")
	if got := statePath(projRoot); got != filepath.Join(projRoot, ".truss", "rounds.json") {
		t.Fatalf("legacy statePath=%q", got)
	}
}
