package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/adapters/httpapi"
	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/twc/round"
)

func TestRoundRunAdmissionRequiresMatchingCredentials(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "truss.project", "project.json"), `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(root, "truss.project", "workflows", "default.json"), `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	dataDir := t.TempDir()
	store, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.Start("check")
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = dataDir
	if err := st.checkRoundRunAdmission(context.Background(), root, "default"); err == nil {
		t.Fatal("active round without credentials should block run")
	}
	ctx := httpapi.WithRoundCredentials(context.Background(), httpapi.RoundCredentials{RoundID: start.Round.ID, Fencing: start.Round.FencingToken, Workflow: "default"})
	if err := st.checkRoundRunAdmission(ctx, root, "default"); err != nil {
		t.Fatalf("matching credentials should allow: %v", err)
	}
}

func TestRoundRunAdmissionExpiredRoundDoesNotBlock(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "truss.project", "project.json"), `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(root, "truss.project", "workflows", "default.json"), `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	dataDir := t.TempDir()
	store, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start("check"); err != nil {
		t.Fatal(err)
	}
	state, err := store.State()
	if err != nil {
		t.Fatal(err)
	}
	state.Round.LeaseExpiresAt = time.Now().UTC().Add(-time.Minute)
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.StateDir(), "rounds.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = dataDir
	if err := st.checkRoundRunAdmission(context.Background(), root, "default"); err != nil {
		t.Fatalf("expired round should not block direct run: %v", err)
	}
}

func TestActiveProjectCounter(t *testing.T) {
	st := newStack(nil, "127.0.0.1:1", nil)
	root := host.CanonicalProjectDir(t.TempDir())
	st.runState.AddRootRun("test-run", root)
	if !st.hasActiveRunForProject(root) {
		t.Fatal("active project counter not detected")
	}
}

func TestRoundRunAdmissionReadsDataDirNotLocalMirror(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "truss.project", "project.json"), `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(root, "truss.project", "workflows", "default.json"), `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	if err := os.MkdirAll(filepath.Join(root, ".truss"), 0o755); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
	raw := `{"round":{"id":"r1","status":"started","fencingToken":7,"leaseExpiresAt":"` + future + `"}}`
	if err := os.WriteFile(filepath.Join(root, ".truss", "rounds.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = filepath.Join(root, "data")
	if err := st.checkRoundRunAdmission(context.Background(), root, "default"); err != nil {
		t.Fatalf("local compatibility mirror must not block when dataDir authority has no round: %v", err)
	}
	store, err := round.OpenStore(root, st.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start("check"); err != nil {
		t.Fatal(err)
	}
	if err := st.checkRoundRunAdmission(context.Background(), root, "default"); err == nil {
		t.Fatal("dataDir authoritative active round should block")
	}
}

func TestRoundRunAdmissionRejectsWorkflowMismatch(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "truss.project", "project.json"), `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(root, "truss.project", "workflows", "default.json"), `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	writeTestFile(t, filepath.Join(root, "truss.project", "workflows", "page.json"), `{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	dataDir := t.TempDir()
	store, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.StartWithWorkflow("default", "check") // 多 workflow 项目需显式指定
	if err != nil {
		t.Fatal(err)
	}
	if start.Round.Workflow != "default" {
		t.Fatalf("active round workflow=%q want default", start.Round.Workflow)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = dataDir
	ctx := httpapi.WithRoundCredentials(context.Background(), httpapi.RoundCredentials{RoundID: start.Round.ID, Fencing: start.Round.FencingToken, Workflow: "default"})
	if err := st.checkRoundRunAdmission(ctx, root, "page"); err == nil || !strings.Contains(err.Error(), "workflow") {
		t.Fatalf("mismatched workflow must be rejected even with matching round creds: %v", err)
	}
	if err := st.checkRoundRunAdmission(ctx, root, ""); err == nil || !strings.Contains(err.Error(), "workflow") {
		t.Fatalf("empty resolved workflow must not match active round workflow: %v", err)
	}
	if err := st.checkRoundRunAdmission(ctx, root, "default"); err != nil {
		t.Fatalf("matching workflow should pass: %v", err)
	}
	// 端到端：入口经 runProjectWorkflow 解析出 workflow 后再校验；跨 workflow 不能产生 run 记录。
	if _, err := st.runProjectWorkflow(ctx, root, "page"); err == nil || !strings.Contains(err.Error(), "workflow") {
		t.Fatalf("running another workflow under the active round must be rejected: %v", err)
	}
	if runs := st.listRuns(); len(runs) != 0 {
		t.Fatalf("rejected workflow mismatch must not create a run record: %+v", runs)
	}
	if _, err := st.runProjectWorkflow(ctx, root, "default"); err != nil {
		t.Fatalf("matching workflow run should pass admission: %v", err)
	}
}
