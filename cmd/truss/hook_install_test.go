package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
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
	if _, added, err := installClaudeHooks(dir, "/opt/truss", "/tmp/truss-data"); err != nil || added != 5 {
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
	for _, ev := range []string{"SessionStart", "PreToolUse", "PostToolUse", "Stop", "SubagentStop"} {
		if _, ok := hooks[ev]; !ok {
			t.Fatalf("missing event %s in %s", ev, raw)
		}
	}
	if _, ok := hooks["UserPromptSubmit"]; ok {
		t.Fatalf("UserPromptSubmit should not be installed: %s", raw)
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
	registry := t.TempDir()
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

	res, err := installDSHHooks(exe, data, "0.3.0-rc.5", registry)
	if err != nil {
		t.Fatal(err)
	}
	if res.HooksAdded != 5 || res.BridgeVersion != "0.3.0-rc.5" {
		t.Fatalf("unexpected install result: %+v", res)
	}
	if res.SettingsPath != filepath.Join(data, "dsh-hooks", "truss-claude-settings.json") {
		t.Fatalf("global settings path=%q", res.SettingsPath)
	}
	if res.PromptPath != filepath.Join(data, "dsh-hooks", "truss-dsh-setup.md") {
		t.Fatalf("global prompt path=%q", res.PromptPath)
	}
	if res.RegistryDir != registry {
		t.Fatalf("registry dir=%q want %q", res.RegistryDir, registry)
	}
	if filepath.Clean(res.BundleDir) != filepath.Clean(filepath.Join(data, "dsh-hooks", "truss-claude-hooks-bundle")) {
		t.Fatalf("bundle dir=%q", res.BundleDir)
	}
	if filepath.Clean(res.RouterBundleDir) != filepath.Clean(filepath.Join(data, "dsh-hooks", "truss-session-router-bundle")) {
		t.Fatalf("router bundle dir=%q", res.RouterBundleDir)
	}
	settingsRaw, err := os.ReadFile(res.SettingsPath)
	if err != nil {
		t.Fatal(err)
	}
	settings := string(settingsRaw)
	for _, want := range []string{"hook --host claude-code --route-by-project --data", "--data", "--instance-dir", filepath.ToSlash(registry)} {
		if !strings.Contains(settings, want) {
			t.Fatalf("global DSH settings missing %q: %s", want, settings)
		}
	}
	if strings.Contains(settings, "--route-by-session") {
		t.Fatalf("new global DSH settings should use --route-by-project: %s", settings)
	}
	if strings.Contains(settings, filepath.ToSlash(project)) {
		t.Fatalf("global DSH settings must not contain a project path: %s", settings)
	}
	for _, ev := range []string{"SessionStart", "PreToolUse", "PostToolUse", "Stop", "SubagentStop"} {
		if !strings.Contains(settings, `"`+ev+`"`) {
			t.Fatalf("global DSH settings missing event %s", ev)
		}
	}
	if strings.Contains(settings, `"UserPromptSubmit"`) {
		t.Fatalf("global DSH settings should not install UserPromptSubmit: %s", settings)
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
	routerPkgRaw, err := os.ReadFile(filepath.Join(res.RouterBundleDir, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var routerPkg struct {
		Name         string            `json:"name"`
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(routerPkgRaw, &routerPkg); err != nil || routerPkg.Name != "@local/dsh-truss-session-router" {
		t.Fatalf("router package.json invalid: %v %s", err, routerPkgRaw)
	}
	if routerPkg.Dependencies["@deepseek-ai/dsh-mcp-client"] != "0.3.0-rc.5" {
		t.Fatalf("router mcp-client dependency=%q, want exact runtime version", routerPkg.Dependencies["@deepseek-ai/dsh-mcp-client"])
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
	routerPatchRaw, err := os.ReadFile(filepath.Join(res.RouterBundleDir, "cordis.patch.yml"))
	if err != nil {
		t.Fatal(err)
	}
	routerPatch := string(routerPatchRaw)
	for _, want := range []string{
		"id: truss-dsh-session-router",
		"name: '@local/dsh-truss-session-router'",
		"defaultTrussExe: '" + filepath.ToSlash(exe) + "'",
		"registryDir: '" + filepath.ToSlash(registry) + "'",
		"serverName: 'truss'",
		"toolLoading: 'on-demand'",
	} {
		if !strings.Contains(routerPatch, want) {
			t.Fatalf("router bundle patch missing %q:\n%s", want, routerPatch)
		}
	}
	for _, rel := range []string{"index.js", "icon.svg", "locale/en.json", "locale/zh.json", "cordis.patch.yml", "package.json"} {
		if _, err := os.Stat(filepath.Join(res.BundleDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("bundle file %s missing: %v", rel, err)
		}
	}
	for _, rel := range []string{"index.js", "icon.svg", "locale/en.json", "locale/zh.json"} {
		if _, err := os.Stat(filepath.Join(res.RouterBundleDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("router bundle file %s missing: %v", rel, err)
		}
	}
	routerIndex, err := os.ReadFile(filepath.Join(res.RouterBundleDir, "index.js"))
	if err != nil || !strings.Contains(string(routerIndex), "truss-dsh-session-router") || !strings.Contains(string(routerIndex), "agent/created") {
		t.Fatalf("router index.js not generated as expected: err=%v", err)
	}
	promptRaw, err := os.ReadFile(res.PromptPath)
	if err != nil {
		t.Fatal(err)
	}
	prompt := string(promptRaw)
	for _, want := range []string{res.BundleDir, res.RouterBundleDir, res.SettingsPath, registry, "plugin_manager", "install_bundle", "0.3.0-rc.5", "不要使用 npm 的 latest", "全局", "session_id", "truss instance register", "truss-mcp", "--route-by-project", "实例注册"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("DSH global setup prompt missing %q", want)
		}
	}

	res2, err := installDSHHooks(exe, data, "0.3.0-rc.6", registry)
	if err != nil {
		t.Fatal(err)
	}
	if res2.HooksAdded != 0 || res2.SettingsPath != res.SettingsPath || res2.PromptPath != res.PromptPath {
		t.Fatalf("second DSH install should update in place: %+v", res2)
	}
	promptRaw, _ = os.ReadFile(res.PromptPath)
	if !strings.Contains(string(promptRaw), "0.3.0-rc.6") || strings.Contains(string(promptRaw), "生成时匹配的 DSH 包版本：0.3.0-rc.5") {
		t.Fatalf("global prompt not refreshed: %s", promptRaw)
	}
}

func TestInstallHooksPrunesLegacyTrussUserPromptSubmit(t *testing.T) {
	const legacy = `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"old-truss hook --host claude-code --data old"}]},{"hooks":[{"type":"command","command":"my-custom-hook"}]}]}}`
	for _, host := range []string{"claude-code", "dsh"} {
		t.Run(host, func(t *testing.T) {
			dir := t.TempDir()
			var settingsPath string
			var install func() (int, error)
			if host == "claude-code" {
				settingsPath = filepath.Join(dir, ".claude", "settings.json")
				install = func() (int, error) {
					_, added, err := installClaudeHooks(dir, "/opt/truss", "/tmp/truss-data")
					return added, err
				}
			} else {
				data := filepath.Join(dir, "data")
				registry := filepath.Join(dir, "instances")
				settingsPath = filepath.Join(data, "dsh-hooks", "truss-claude-settings.json")
				install = func() (int, error) {
					res, err := installDSHHooks(filepath.Join(dir, "truss.exe"), data, "0.4.0-rc.1", registry)
					return res.HooksAdded, err
				}
			}
			if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(settingsPath, []byte(legacy), 0o644); err != nil {
				t.Fatal(err)
			}
			added, err := install()
			if err != nil {
				t.Fatal(err)
			}
			if added != 5 {
				t.Fatalf("added=%d, want 5", added)
			}
			raw, err := os.ReadFile(settingsPath)
			if err != nil {
				t.Fatal(err)
			}
			var settings map[string]any
			if err := json.Unmarshal(raw, &settings); err != nil {
				t.Fatal(err)
			}
			hooks, _ := settings["hooks"].(map[string]any)
			groups, ok := hooks["UserPromptSubmit"].([]any)
			if !ok || len(groups) != 1 {
				t.Fatalf("custom UserPromptSubmit hook should remain: %s", raw)
			}
			group, _ := groups[0].(map[string]any)
			inner, _ := group["hooks"].([]any)
			if len(inner) != 1 {
				t.Fatalf("only the custom hook should remain under UserPromptSubmit: %s", raw)
			}
			cmd, _ := inner[0].(map[string]any)["command"].(string)
			if cmd != "my-custom-hook" {
				t.Fatalf("legacy Truss hook not pruned, remaining command=%q: %s", cmd, raw)
			}
			for _, ev := range []string{"SessionStart", "PreToolUse", "PostToolUse", "Stop", "SubagentStop"} {
				if _, ok := hooks[ev]; !ok {
					t.Fatalf("missing event %s after install: %s", ev, raw)
				}
			}
			addedAgain, err := install()
			if err != nil || addedAgain != 0 {
				t.Fatalf("second install should be idempotent: added=%d err=%v", addedAgain, err)
			}
		})
	}
}

func makeTestTrussProject(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "truss.project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "truss.project", "project.json"), []byte(`{"schemaVersion":"twc/v1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

// requireDSHWorkspaceOutsideProject 断言 DSH 工作区测试目录不在任何 Truss 项目内。
// 显式 -dir 不会向上映射到外层项目（CR-384）；若 t.TempDir() 落在仓库项目树里
// （例如 GOTMPDIR 指向仓库内），工作区测试必须直接失败并提示修正环境，而不是误测外层配置。
func requireDSHWorkspaceOutsideProject(t *testing.T, dir string) {
	t.Helper()
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if root, findErr := project.FindProjectRoot(abs); findErr == nil {
		t.Fatalf("DSH 工作区测试目录 %s 位于 Truss 项目 %s 内；请把 GOTMPDIR/TEMP 指向系统临时目录（不要放在仓库项目树内）", abs, root)
	}
}

func TestRunHookInstallDSHGlobalUsesExeSiblingDataDir(t *testing.T) {
	installDir := filepath.Join(t.TempDir(), "install")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := writeTestExe(t, filepath.Join(installDir, "truss.exe"))
	project := t.TempDir()
	other := t.TempDir()
	t.Setenv("TRUSS_DATA", other)
	registry := t.TempDir()
	code := runHookInstall([]string{"--host", "dsh", "-exe", exe, "-dsh-version", "0.4.0-rc.1", "-instance-dir", registry})
	if code != 0 {
		t.Fatalf("hook install --host dsh exit=%d", code)
	}
	data := filepath.Join(installDir, ".truss")
	for _, p := range []string{
		filepath.Join(data, "dsh-hooks", "truss-claude-settings.json"),
		filepath.Join(data, "dsh-hooks", "truss-claude-hooks-bundle", "package.json"),
		filepath.Join(data, "dsh-hooks", "truss-session-router-bundle", "package.json"),
		filepath.Join(data, "dsh-hooks", "truss-session-router-bundle", "index.js"),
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
	if _, err := os.Stat(filepath.Join(project, "truss.project", "hook.json")); !os.IsNotExist(err) {
		t.Fatalf("global install must not write a project config: %v", err)
	}
}

func TestRunHookInstallDSHProjectWritesExplicitConfig(t *testing.T) {
	installDir := filepath.Join(t.TempDir(), "install")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := writeTestExe(t, filepath.Join(installDir, "truss.exe"))
	project := t.TempDir()
	makeTestTrussProject(t, project)
	other := t.TempDir()
	t.Setenv("TRUSS_DATA", other)

	code := runHookInstall([]string{"--host", "dsh", "-dir", project, "-exe", exe})
	if code != 0 {
		t.Fatalf("project hook install exit=%d", code)
	}
	configPath := filepath.Join(project, "truss.project", "hook.json")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("project hook config not written: %v", err)
	}
	var cfg dshProjectConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Schema != dshHookProjectSchema || cfg.TrussExe == "" || cfg.DataDir != ".truss" {
		t.Fatalf("unexpected project config: %+v", cfg)
	}
	if cfg.ProjectDir != "" {
		t.Fatalf("normal project config must not set projectDir: %+v", cfg)
	}
	route, err := discoverDSHProjectRoute(project)
	if err != nil || route == nil {
		t.Fatalf("project config not discoverable: route=%+v err=%v", route, err)
	}
	if route.ProjectDir != project || route.DataDir != filepath.Join(project, ".truss") || route.TrussExe != exe {
		t.Fatalf("resolved project route=%+v", route)
	}
	if _, err := os.Stat(filepath.Join(installDir, ".truss", "dsh-hooks", "truss-claude-settings.json")); !os.IsNotExist(err) {
		t.Fatalf("project install must not rewrite global hook settings: %v", err)
	}
	if entries, _ := os.ReadDir(other); len(entries) != 0 {
		t.Fatalf("project install should ignore TRUSS_DATA: %v", entries)
	}
	for _, p := range []string{filepath.Join(project, "AGENTS.md"), filepath.Join(project, ".claude", "settings.json")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("DSH project install must not create %s: %v", p, err)
		}
	}
}

func TestRunHookInstallDSHWorkspaceMapping(t *testing.T) {
	workspace := t.TempDir()
	requireDSHWorkspaceOutsideProject(t, workspace)
	exe := writeTestExe(t, filepath.Join(workspace, "truss.exe"))
	project := filepath.Join(workspace, "lienis-assistant")
	makeTestTrussProject(t, project)
	code := runHookInstall([]string{"--host", "dsh", "-dir", workspace, "-exe", exe})
	if code != 0 {
		t.Fatalf("workspace hook install exit=%d", code)
	}
	configPath := filepath.Join(workspace, ".truss", "hook.json")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("workspace hook config not written: %v", err)
	}
	var cfg dshProjectConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.ProjectDir != "lienis-assistant" || cfg.TrussExe != "truss.exe" || cfg.DataDir != ".truss" {
		t.Fatalf("unexpected workspace config: %+v", cfg)
	}
	route, err := discoverDSHProjectRoute(workspace)
	if err != nil || route == nil {
		t.Fatalf("workspace config not discoverable: route=%+v err=%v", route, err)
	}
	if route.ProjectDir != project || route.DataDir != filepath.Join(workspace, ".truss") {
		t.Fatalf("resolved workspace route=%+v", route)
	}
	if _, err := os.Stat(filepath.Join(project, "truss.project", "hook.json")); !os.IsNotExist(err) {
		t.Fatalf("workspace mapping should write .truss/hook.json, not project hook.json: %v", err)
	}
}

func TestRunHookInstallDSHWorkspaceExplicitProjectAndAmbiguity(t *testing.T) {
	workspace := t.TempDir()
	requireDSHWorkspaceOutsideProject(t, workspace)
	exe := writeTestExe(t, filepath.Join(workspace, "truss.exe"))
	p1 := filepath.Join(workspace, "p1")
	p2 := filepath.Join(workspace, "p2")
	makeTestTrussProject(t, p1)
	makeTestTrussProject(t, p2)
	if code := runHookInstall([]string{"--host", "dsh", "-dir", workspace, "-exe", exe}); code == 0 {
		t.Fatalf("workspace with two projects should require -project")
	}
	if code := runHookInstall([]string{"--host", "dsh", "-dir", workspace, "-project", "p2", "-exe", exe}); code != 0 {
		t.Fatalf("explicit -project workspace install exit=%d", code)
	}
	route, err := discoverDSHProjectRoute(workspace)
	if err != nil || route == nil || route.ProjectDir != p2 {
		t.Fatalf("explicit workspace route=%+v err=%v", route, err)
	}
}

// TestRunHookInstallDSHExplicitDirNeverEscapesToEnclosingProject 覆盖 CR-384：
// -dir 位于外层 Truss 项目内时，只能写 -dir 自身（项目根）或 -dir/.truss/hook.json
// （映射到其下子项目），绝不能向上改写外层项目的 truss.project/hook.json。
func TestRunHookInstallDSHExplicitDirNeverEscapesToEnclosingProject(t *testing.T) {
	outer := t.TempDir()
	makeTestTrussProject(t, outer)
	outerHook := filepath.Join(outer, "truss.project", "hook.json")
	exe := writeTestExe(t, filepath.Join(outer, "bin", "truss.exe"))
	assertOuterHookAbsent := func(t *testing.T) {
		t.Helper()
		if _, err := os.Stat(outerHook); !os.IsNotExist(err) {
			t.Fatalf("显式 -dir 绝不能改写外层项目配置 %s: %v", outerHook, err)
		}
	}

	t.Run("inside enclosing project without child errors", func(t *testing.T) {
		inner := filepath.Join(outer, ".cache", "tmp", "ws-empty")
		if err := os.MkdirAll(inner, 0o755); err != nil {
			t.Fatal(err)
		}
		if code := runHookInstall([]string{"--host", "dsh", "-dir", inner, "-exe", exe}); code == 0 {
			t.Fatal("-dir 位于外层项目内且无子项目时必须失败")
		}
		assertOuterHookAbsent(t)
		if _, err := os.Stat(filepath.Join(inner, ".truss", "hook.json")); !os.IsNotExist(err) {
			t.Fatalf("失败时不应写工作区配置: %v", err)
		}
	})

	t.Run("project flag pointing to enclosing project errors", func(t *testing.T) {
		inner := filepath.Join(outer, ".cache", "tmp", "ws-project-outer")
		if err := os.MkdirAll(inner, 0o755); err != nil {
			t.Fatal(err)
		}
		if code := runHookInstall([]string{"--host", "dsh", "-dir", inner, "-project", outer, "-exe", exe}); code == 0 {
			t.Fatal("-project 指回外层项目时必须失败")
		}
		assertOuterHookAbsent(t)
	})

	t.Run("child project is mapped without touching outer project", func(t *testing.T) {
		inner := filepath.Join(outer, ".cache", "tmp", "ws")
		child := filepath.Join(inner, "child")
		makeTestTrussProject(t, child)
		if code := runHookInstall([]string{"--host", "dsh", "-dir", inner, "-exe", exe}); code != 0 {
			t.Fatalf("工作区映射安装 exit=%d", code)
		}
		assertOuterHookAbsent(t)
		raw, err := os.ReadFile(filepath.Join(inner, ".truss", "hook.json"))
		if err != nil {
			t.Fatalf("工作区 hook 配置未写入: %v", err)
		}
		var cfg dshProjectConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		if cfg.ProjectDir != "child" {
			t.Fatalf("projectDir=%q, want child", cfg.ProjectDir)
		}
		route, err := discoverDSHProjectRoute(inner)
		if err != nil || route == nil || route.BaseDir != inner || route.ProjectDir != child {
			t.Fatalf("工作区路由=%+v err=%v", route, err)
		}
	})

	t.Run("explicit project flag selects child within dir", func(t *testing.T) {
		inner := filepath.Join(outer, ".cache", "tmp", "ws-multi")
		p1 := filepath.Join(inner, "p1")
		p2 := filepath.Join(inner, "p2")
		makeTestTrussProject(t, p1)
		makeTestTrussProject(t, p2)
		if code := runHookInstall([]string{"--host", "dsh", "-dir", inner, "-exe", exe}); code == 0 {
			t.Fatal("有两个子项目时必须要求 -project")
		}
		assertOuterHookAbsent(t)
		if code := runHookInstall([]string{"--host", "dsh", "-dir", inner, "-project", "p2", "-exe", exe}); code != 0 {
			t.Fatalf("显式 -project 指向 -dir 内子项目 exit=%d", code)
		}
		assertOuterHookAbsent(t)
		route, err := discoverDSHProjectRoute(inner)
		if err != nil || route == nil || route.ProjectDir != p2 {
			t.Fatalf("显式 -project 工作区路由=%+v err=%v", route, err)
		}
	})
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
