package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoverInterruptedRuns(t *testing.T) {
	data := t.TempDir()
	dir := projectRunsDir(data, "p1")
	runDir := filepath.Join(dir, "r1")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(runDir, "run.json")
	if err := os.WriteFile(path, []byte(`{"runId":"r1","status":"waiting"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := recoverInterruptedRuns(data); n != 1 {
		t.Fatalf("recovered=%d", n)
	}
	raw, _ := os.ReadFile(path)
	var rec RunRecord
	if json.Unmarshal(raw, &rec) != nil || rec.Status != "failed" || rec.FinishedAt == nil || !strings.Contains(rec.Error, "宿主重启") {
		t.Fatalf("not recovered: %s", raw)
	}
}
