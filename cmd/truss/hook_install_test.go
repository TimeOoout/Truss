package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallClaudeHooksMergesAndIdempotent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"theme":"dark","hooks":{"Stop":[{"hooks":[{"type":"command","command":"my-custom-hook"}]}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, added, err := installClaudeHooks(dir, "/opt/truss", "/tmp/truss-data"); err != nil || added != 6 {
		t.Fatalf("first install: added=%d err=%v", added, err)
	}
	raw, _ := os.ReadFile(path)
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	if settings["theme"] != "dark" || !strings.Contains(string(raw), "my-custom-hook") || !strings.Contains(string(raw), "hook --host claude-code") {
		t.Fatalf("existing settings or hook missing: %s", raw)
	}
	if strings.Contains(string(raw), `\"/opt/truss\" hook`) {
		t.Fatalf("simple hook path must not be quoted (PowerShell parsing): %s", raw)
	}
	hooks := settings["hooks"].(map[string]any)
	for _, ev := range []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "PostToolUse", "Stop", "SubagentStop"} {
		if _, ok := hooks[ev]; !ok {
			t.Fatalf("missing event %s in %s", ev, raw)
		}
	}
	if _, added, err := installClaudeHooks(dir, "/opt/truss", "/tmp/truss-data"); err != nil || added != 0 {
		t.Fatalf("second install should be idempotent: added=%d err=%v", added, err)
	}
}
