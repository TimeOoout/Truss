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
	for _, ev := range []string{"PreToolUse", "PostToolUse"} {
		found := false
		for _, g := range hooks[ev].([]any) {
			group := g.(map[string]any)
			matcher, _ := group["matcher"].(string)
			inner, _ := group["hooks"].([]any)
			for _, h := range inner {
				cmd, _ := h.(map[string]any)["command"].(string)
				if strings.Contains(cmd, "hook --host claude-code") {
					found = true
					if matcher != claudeHookMatcher {
						t.Fatalf("%s matcher=%q, want %q", ev, matcher, claudeHookMatcher)
					}
				}
			}
		}
		if !found {
			t.Fatalf("%s has no Truss hook", ev)
		}
	}
	for _, tool := range []string{"write", "edit", "apply_patch"} {
		if !strings.Contains(claudeHookMatcher, tool) {
			t.Fatalf("matcher missing DSH tool %q", tool)
		}
	}
	if _, added, err := installClaudeHooks(dir, "/opt/truss", "/tmp/truss-data"); err != nil || added != 0 {
		t.Fatalf("second install should be idempotent: added=%d err=%v", added, err)
	}
}

func TestInstallClaudeHooksUpgradesLegacyMatcher(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := `{"hooks":{"PreToolUse":[{"matcher":"Write|Edit|MultiEdit|NotebookEdit","hooks":[{"type":"command","command":"old-truss hook --host claude-code --data old"}]}]}}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := installClaudeHooks(dir, "/opt/truss", "/tmp/truss-data"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	hooks := settings["hooks"].(map[string]any)
	group := hooks["PreToolUse"].([]any)[0].(map[string]any)
	if group["matcher"] != claudeHookMatcher {
		t.Fatalf("old Truss matcher 未升级: %v", group["matcher"])
	}
	cmd := group["hooks"].([]any)[0].(map[string]any)["command"].(string)
	if !strings.Contains(cmd, "/opt/truss") || strings.Contains(cmd, "old-truss") {
		t.Fatalf("old Truss command 未升级: %s", cmd)
	}
}
