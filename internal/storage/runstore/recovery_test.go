// 本文件（recovery_test.go）：runstore 启动恢复 run.json 的测试。
//
// truss: v2.5.9-alpha

package runstore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoverInterruptedRuns(t *testing.T) {
	data := t.TempDir()
	dir := ProjectRunsDir(data, "p1")
	runDir := filepath.Join(dir, "r1")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(runDir, "run.json")
	if err := os.WriteFile(path, []byte(`{"runId":"r1","status":"waiting","pendingDecision":{"nodeId":"choose"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := RecoverInterruptedRuns(data); n != 1 {
		t.Fatalf("recovered=%d", n)
	}
	raw, _ := os.ReadFile(path)
	var rec Record
	if json.Unmarshal(raw, &rec) != nil || rec.Status != "failed" || rec.FinishedAt == nil || rec.PendingDecision != nil || !strings.Contains(rec.Error, "宿主重启") {
		t.Fatalf("not recovered: %s", raw)
	}
}

func TestRecoverInterruptedStartingRun(t *testing.T) {
	data := t.TempDir()
	dir := ProjectRunsDir(data, "p1")
	runDir := filepath.Join(dir, "r-start")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(runDir, "run.json")
	if err := os.WriteFile(path, []byte(`{"runId":"r-start","status":"starting"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := RecoverInterruptedRuns(data); n != 1 {
		t.Fatalf("recovered=%d want 1", n)
	}
	raw, _ := os.ReadFile(path)
	var rec Record
	if json.Unmarshal(raw, &rec) != nil || rec.Status != "failed" || rec.FinishedAt == nil || !strings.Contains(rec.Error, "宿主重启") {
		t.Fatalf("starting placeholder not recovered: %s", raw)
	}
}
