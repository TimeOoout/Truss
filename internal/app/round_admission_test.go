package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TimeOoout/truss/internal/httpapi"
)

func TestRoundRunAdmissionRequiresMatchingCredentials(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".truss")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"round":{"id":"r1","status":"started","fencingToken":7,"leaseExpiresAt":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano) + `"}}`
	if err := os.WriteFile(filepath.Join(dir, "rounds.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	st := newStack(nil, "127.0.0.1:1", nil)
	if err := st.checkRoundRunAdmission(context.Background(), root); err == nil {
		t.Fatal("active round without credentials should block run")
	}
	ctx := httpapi.WithRoundCredentials(context.Background(), httpapi.RoundCredentials{RoundID: "r1", Fencing: 7})
	if err := st.checkRoundRunAdmission(ctx, root); err != nil {
		t.Fatalf("matching credentials should allow: %v", err)
	}
}
