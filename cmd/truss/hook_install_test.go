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

func TestInstallDSHHooksWritesBundleAndAgentsPrompt(t *testing.T) {
	project := t.TempDir()
	data := t.TempDir()
	agentsPath := filepath.Join(project, "AGENTS.md")
	if err := os.WriteFile(agentsPath, []byte("# AGENTS.md — demo\n\nkeep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := installDSHHooks(project, "/opt/truss", data, "0.3.0-rc.5")
	if err != nil {
		t.Fatal(err)
	}
	if res.HooksAdded != 6 || !res.PromptUpdated || res.BridgeVersion != "0.3.0-rc.5" {
		t.Fatalf("unexpected install result: %+v", res)
	}
	wantBundle := filepath.Join(data, "dsh-hooks", "truss-claude-hooks-bundle")
	if filepath.Clean(res.BundleDir) != filepath.Clean(wantBundle) {
		t.Fatalf("bundle dir=%q want %q", res.BundleDir, wantBundle)
	}
	if _, err := os.Stat(res.SettingsPath); err != nil {
		t.Fatalf("Claude-compatible settings missing: %v", err)
	}
	settingsRaw, _ := os.ReadFile(res.SettingsPath)
	if !strings.Contains(string(settingsRaw), "hook --host claude-code") || len(settingsRaw) == 0 {
		t.Fatalf("DSH hooks settings not generated: %s", settingsRaw)
	}
	pkgRaw, err := os.ReadFile(filepath.Join(res.BundleDir, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Name         string            `json:"name"`
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(pkgRaw, &pkg); err != nil || pkg.Name != "@local/dsh-truss-claude-hooks" {
		t.Fatalf("bundle package.json invalid: %v %s", err, pkgRaw)
	}
	for _, dep := range []string{"@deepseek-ai/dsh-hooks-claude-code", "@deepseek-ai/dsh-hook-protocol"} {
		if pkg.Dependencies[dep] != "0.3.0-rc.5" {
			t.Fatalf("bundle dependency %s=%q, want exact runtime version", dep, pkg.Dependencies[dep])
		}
	}
	patchRaw, err := os.ReadFile(filepath.Join(res.BundleDir, "cordis.patch.yml"))
	if err != nil {
		t.Fatal(err)
	}
	patch := string(patchRaw)
	for _, want := range []string{"id: hooks-claude-code-truss", "name: '@deepseek-ai/dsh-hooks-claude-code'", "configPath: '" + filepath.ToSlash(res.SettingsPath) + "'", "projectDir: '" + filepath.ToSlash(project) + "'"} {
		if !strings.Contains(patch, want) {
			t.Fatalf("bundle patch missing %q:\n%s", want, patch)
		}
	}
	for _, rel := range []string{"index.js", "icon.svg", "locale/en.json", "locale/zh.json"} {
		if _, err := os.Stat(filepath.Join(res.BundleDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("bundle file %s missing: %v", rel, err)
		}
	}
	agentsRaw, err := os.ReadFile(agentsPath)
	if err != nil {
		t.Fatal(err)
	}
	agents := string(agentsRaw)
	if !strings.Contains(agents, "# AGENTS.md — demo") || !strings.Contains(agents, "keep me") {
		t.Fatalf("existing AGENTS.md content lost: %s", agents)
	}
	if strings.Count(agents, dshHookPromptBegin) != 1 || strings.Count(agents, dshHookPromptEnd) != 1 {
		t.Fatalf("DSH prompt block markers wrong: %s", agents)
	}
	for _, want := range []string{res.BundleDir, res.SettingsPath, "plugin_manager", "install_bundle", "0.3.0-rc.5", "不要使用 npm 的 latest"} {
		if !strings.Contains(agents, want) {
			t.Fatalf("AGENTS.md prompt missing %q", want)
		}
	}
	// Re-running must replace the marked block and bundle in place, not duplicate them.
	res2, err := installDSHHooks(project, "/opt/truss", data, "0.3.0-rc.6")
	if err != nil {
		t.Fatal(err)
	}
	if res2.HooksAdded != 0 || !res2.PromptUpdated {
		t.Fatalf("second DSH install should only refresh the prompt: %+v", res2)
	}
	agentsRaw, _ = os.ReadFile(agentsPath)
	if strings.Count(string(agentsRaw), dshHookPromptBegin) != 1 || !strings.Contains(string(agentsRaw), "0.3.0-rc.6") || strings.Contains(string(agentsRaw), "生成时匹配的 DSH bridge 版本：0.3.0-rc.5") {
		t.Fatalf("prompt block not replaced idempotently: %s", agentsRaw)
	}
}

func TestRunHookInstallDSHHost(t *testing.T) {
	project := t.TempDir()
	data := t.TempDir()
	code := runHookInstall([]string{"--host", "dsh", "-dir", project, "-data", data, "-exe", "/opt/truss", "-dsh-version", "0.3.0-rc.5"})
	if code != 0 {
		t.Fatalf("hook install --host dsh exit=%d", code)
	}
	for _, p := range []string{
		filepath.Join(project, ".claude", "settings.json"),
		filepath.Join(data, "dsh-hooks", "truss-claude-hooks-bundle", "package.json"),
		filepath.Join(project, "AGENTS.md"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected file %s: %v", p, err)
		}
	}
}

func TestDSHBridgeVersionPrefersExplicitThenRuntime(t *testing.T) {
	dshInstall := t.TempDir()
	if err := os.WriteFile(filepath.Join(dshInstall, "package.json"), []byte(`{"name":"@deepseek-ai/dsh","version":"0.3.0-rc.5"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_INSTALL_DIR", dshInstall)
	if got := dshHookBridgeVersion(""); got != "0.3.0-rc.5" {
		t.Fatalf("detected DSH version=%q", got)
	}
	if got := dshHookBridgeVersion("9.9.9-explicit"); got != "9.9.9-explicit" {
		t.Fatalf("explicit version not preferred: %q", got)
	}
}
