package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/httpapi"
	"github.com/TimeOoout/truss/twc/round"
)

func TestRoundRunAdmissionRequiresMatchingCredentials(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	store, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.StateDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"round":{"id":"r1","status":"started","fencingToken":7,"leaseExpiresAt":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano) + `"}}`
	if err := os.WriteFile(filepath.Join(store.StateDir(), "rounds.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = dataDir
	if err := st.checkRoundRunAdmission(context.Background(), root); err == nil {
		t.Fatal("active round without credentials should block run")
	}
	ctx := httpapi.WithRoundCredentials(context.Background(), httpapi.RoundCredentials{RoundID: "r1", Fencing: 7})
	if err := st.checkRoundRunAdmission(ctx, root); err != nil {
		t.Fatalf("matching credentials should allow: %v", err)
	}
}

func TestRoundStateMirrorAndRestore(t *testing.T) {
	root := t.TempDir()
	pc := &projectContext{Root: root, ID: "p1"}
	local := filepath.Join(root, ".truss", "rounds.json")
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, []byte(`{"stateVersion":3}`), 0o644); err != nil {
		t.Fatal(err)
	}
	localJournal := filepath.Join(root, ".truss", "rounds", "r1.json")
	if err := os.MkdirAll(filepath.Dir(localJournal), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localJournal, []byte(`{"schema":"truss.round-journal/v1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = filepath.Join(root, "data")
	dst := st.roundStateMirror(pc)
	// legacy local state migrates to dataDir authority.
	st.restoreRoundMirror(pc)
	if raw, err := os.ReadFile(dst); err != nil || string(raw) != `{"stateVersion":3}` {
		t.Fatalf("migrate missing/wrong: %v %q", err, raw)
	}
	destJournal := filepath.Join(filepath.Dir(dst), "rounds", "r1.json")
	if raw, err := os.ReadFile(destJournal); err != nil || string(raw) != `{"schema":"truss.round-journal/v1"}` {
		t.Fatalf("journal 未随 rounds.json 镜像迁移: %v %q", err, raw)
	}
	// authoritative dataDir state mirrors back to local compatibility path.
	if err := os.WriteFile(dst, []byte(`{"stateVersion":4}`), 0o644); err != nil {
		t.Fatal(err)
	}
	st.mirrorRoundState(pc)
	if raw, err := os.ReadFile(local); err != nil || string(raw) != `{"stateVersion":4}` {
		t.Fatalf("mirror local missing/wrong: %v %q", err, raw)
	}
}

func TestRoundRunAdmissionExpiredRoundDoesNotBlock(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	store, err := round.OpenStore(root, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.StateDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"round":{"id":"r1","status":"started","fencingToken":7,"leaseExpiresAt":"` + time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano) + `"}}`
	if err := os.WriteFile(filepath.Join(store.StateDir(), "rounds.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	st.dataDir = dataDir
	if err := st.checkRoundRunAdmission(context.Background(), root); err != nil {
		t.Fatalf("expired round should not block direct run: %v", err)
	}
}

func TestActiveProjectCounter(t *testing.T) {
	st := newStack(nil, "127.0.0.1:1", nil)
	st.activeProjects = map[string]int{canonicalProjectDir(t.TempDir()): 1}
	for root := range st.activeProjects {
		if !st.hasActiveRunForProject(root) {
			t.Fatal("active project counter not detected")
		}
	}
}

func TestRoundRunAdmissionReadsDataDirNotLocalMirror(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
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
	if err := st.checkRoundRunAdmission(context.Background(), root); err != nil {
		t.Fatalf("local compatibility mirror must not block when dataDir authority has no round: %v", err)
	}
	store, err := round.OpenStore(root, st.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	authDir := store.StateDir()
	if err := os.MkdirAll(authDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(authDir, "rounds.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := st.checkRoundRunAdmission(context.Background(), root); err == nil {
		t.Fatal("dataDir authoritative active round should block")
	}
}
