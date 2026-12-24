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

func TestInstallDSHHooksWritesGlobalSettingsBundleAndPrompt(t *testing.T) {
	project := t.TempDir()
	data := t.TempDir()
	exe := filepath.Join(t.TempDir(), "truss.exe")
	agentsPath := filepath.Join(project, "AGENTS.md")
	agentsBefore := []byte("# AGENTS.md — demo\n\nkeep me\n")
	if err := os.WriteFile(agentsPath, agentsBefore, 0o644); err != nil {
		t.Fatal(err)
	}
	projectSettings := filepath.Join(project, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(projectSettings), 0o755); err != nil {
		t.Fatal(err)
	}
	settingsBefore := []byte(`{"theme":"dark"}`)
	if err := os.WriteFile(projectSettings, settingsBefore, 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := installDSHHooks(exe, data, "0.3.0-rc.5")
	if err != nil {
		t.Fatal(err)
	}
	if res.HooksAdded != 6 || res.BridgeVersion != "0.3.0-rc.5" {
		t.Fatalf("unexpected install result: %+v", res)
	}
	if res.SettingsPath != filepath.Join(data, "dsh-hooks", "truss-claude-settings.json") {
		t.Fatalf("global settings path=%q", res.SettingsPath)
	}
	if res.PromptPath != filepath.Join(data, "dsh-hooks", "truss-dsh-setup.md") {
		t.Fatalf("global prompt path=%q", res.PromptPath)
	}
	if filepath.Clean(res.BundleDir) != filepath.Clean(filepath.Join(data, "dsh-hooks", "truss-claude-hooks-bundle")) {
		t.Fatalf("bundle dir=%q", res.BundleDir)
	}
	settingsRaw, err := os.ReadFile(res.SettingsPath)
	if err != nil {
		t.Fatal(err)
	}
	settings := string(settingsRaw)
	for _, want := range []string{"hook --host claude-code --route-by-session --data", "--data"} {
		if !strings.Contains(settings, want) {
			t.Fatalf("global DSH settings missing %q: %s", want, settings)
		}
	}
	if strings.Contains(settings, filepath.ToSlash(project)) {
		t.Fatalf("global DSH settings must not contain a project path: %s", settings)
	}
	for _, ev := range []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "PostToolUse", "Stop", "SubagentStop"} {
		if !strings.Contains(settings, `"`+ev+`"`) {
			t.Fatalf("global DSH settings missing event %s", ev)
		}
	}
	if got, _ := os.ReadFile(agentsPath); string(got) != string(agentsBefore) {
		t.Fatalf("project AGENTS.md should not be touched by DSH install: %s", got)
	}
	if got, _ := os.ReadFile(projectSettings); string(got) != string(settingsBefore) {
		t.Fatalf("project .claude/settings.json should not be touched by DSH install: %s", got)
	}

	pkgRaw, err := os.ReadFile(filepath.Join(res.BundleDir, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct {
		Name         string            `json:"name"`
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(pkgRaw, &pkg); err != nil || pkg.Name != "@local/dsh-truss-hooks-bundle" {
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
	for _, want := range []string{"id: truss-dsh-hooks", "name: '@deepseek-ai/dsh-hooks-claude-code'", "configPath: '" + filepath.ToSlash(res.SettingsPath) + "'"} {
		if !strings.Contains(patch, want) {
			t.Fatalf("bundle patch missing %q:\n%s", want, patch)
		}
	}
	if strings.Contains(patch, "projectDir:") {
		t.Fatalf("global bundle must not pin a projectDir:\n%s", patch)
	}
	for _, rel := range []string{"index.js", "icon.svg", "locale/en.json", "locale/zh.json"} {
		if _, err := os.Stat(filepath.Join(res.BundleDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("bundle file %s missing: %v", rel, err)
		}
	}
	promptRaw, err := os.ReadFile(res.PromptPath)
	if err != nil {
		t.Fatal(err)
	}
	prompt := string(promptRaw)
	for _, want := range []string{res.BundleDir, res.SettingsPath, "plugin_manager", "install_bundle", "0.3.0-rc.5", "不要使用 npm 的 latest", "全局", "session_id"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("DSH global setup prompt missing %q", want)
		}
	}

	res2, err := installDSHHooks(exe, data, "0.3.0-rc.6")
	if err != nil {
		t.Fatal(err)
	}
	if res2.HooksAdded != 0 || res2.SettingsPath != res.SettingsPath || res2.PromptPath != res.PromptPath {
		t.Fatalf("second DSH install should update in place: %+v", res2)
	}
	promptRaw, _ = os.ReadFile(res.PromptPath)
	if !strings.Contains(string(promptRaw), "0.3.0-rc.6") || strings.Contains(string(promptRaw), "生成时匹配的 DSH bridge 版本：0.3.0-rc.5") {
		t.Fatalf("global prompt not refreshed: %s", promptRaw)
	}
}

func TestRunHookInstallDSHHostUsesExeSiblingDataDir(t *testing.T) {
	installDir := filepath.Join(t.TempDir(), "install")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(installDir, "truss.exe")
	project := t.TempDir()
	other := t.TempDir()
	t.Setenv("TRUSS_DATA", other)
	code := runHookInstall([]string{"--host", "dsh", "-dir", project, "-exe", exe, "-dsh-version", "0.3.0-rc.5"})
	if code != 0 {
		t.Fatalf("hook install --host dsh exit=%d", code)
	}
	data := filepath.Join(installDir, ".truss")
	for _, p := range []string{
		filepath.Join(data, "dsh-hooks", "truss-claude-settings.json"),
		filepath.Join(data, "dsh-hooks", "truss-claude-hooks-bundle", "package.json"),
		filepath.Join(data, "dsh-hooks", "truss-dsh-setup.md"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected DSH global file %s: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(project, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("DSH install must not create project AGENTS.md: %v", err)
	}
	if _, err := os.Stat(filepath.Join(project, ".claude", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("DSH install must not create project .claude/settings.json: %v", err)
	}
	if entries, _ := os.ReadDir(other); len(entries) != 0 {
		t.Fatalf("DSH install should ignore TRUSS_DATA and use the installed exe sibling .truss: %v", entries)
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
