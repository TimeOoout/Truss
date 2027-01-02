// 本文件（hookinstall_test.go）：hook 事件清理/安装结果与版本解析的直接单测。
//
// truss: v2.7.10-alpha

package hookinstall

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallHookSettingsPrunesLegacyUserPromptSubmit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	legacy := `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"old-truss hook --host claude-code --data old"}]},{"hooks":[{"type":"command","command":"my-custom-hook"}]}],"Stop":[{"hooks":[{"type":"command","command":"custom-stop"}]}]}}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	added, err := installHookSettings(path, "/opt/truss hook --host claude-code")
	if err != nil || added != 5 {
		t.Fatalf("added=%d err=%v, want 5", added, err)
	}
	raw, _ := os.ReadFile(path)
	text := string(raw)
	if strings.Contains(text, "old-truss") {
		t.Fatalf("legacy Truss UserPromptSubmit not pruned: %s", text)
	}
	for _, want := range []string{"my-custom-hook", "custom-stop", "SessionStart", "PreToolUse", "PostToolUse", "Stop", "SubagentStop"} {
		if !strings.Contains(text, want) {
			t.Fatalf("settings missing %q: %s", want, text)
		}
	}
	added, err = installHookSettings(path, "/opt/truss hook --host claude-code")
	if err != nil || added != 0 {
		t.Fatalf("second install added=%d err=%v", added, err)
	}
}

func TestInstallClaudeHooksWritesFiveEvents(t *testing.T) {
	dir := t.TempDir()
	path, added, err := InstallClaudeHooks(dir, "/opt/truss", t.TempDir())
	if err != nil || added != 5 {
		t.Fatalf("InstallClaudeHooks path=%q added=%d err=%v", path, added, err)
	}
	raw, _ := os.ReadFile(path)
	var settings struct {
		Hooks map[string]any `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	if len(settings.Hooks) != 5 {
		t.Fatalf("hook events=%v, want 5", settings.Hooks)
	}
	if _, ok := settings.Hooks["UserPromptSubmit"]; ok {
		t.Fatalf("UserPromptSubmit must not be installed: %s", raw)
	}
	if !strings.Contains(string(raw), "apply_patch") {
		t.Fatalf("matcher missing DSH apply_patch: %s", raw)
	}
}

func TestBridgeVersionAndInstallDSHHooks(t *testing.T) {
	if got := BridgeVersion("9.9.9-explicit"); got != "9.9.9-explicit" {
		t.Fatalf("BridgeVersion explicit=%q", got)
	}
	exe := filepath.Join(t.TempDir(), "truss.exe")
	data := t.TempDir()
	legacySettings := filepath.Join(data, "dsh-hooks", "truss-claude-settings.json")
	if err := os.MkdirAll(filepath.Dir(legacySettings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacySettings, []byte(`{"hooks":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	hookJS := []byte("export const name = 'truss-dsh-hooks'\n")
	routerJS := []byte("console.log('router')\n")
	res, err := InstallDSHHooks(exe, data, "0.4.0-rc.1", t.TempDir(), hookJS, routerJS)
	if err != nil {
		t.Fatal(err)
	}
	if res.BridgeVersion != "0.4.0-rc.1" || res.RegistryDir == "" || res.BundleDir == "" || res.RouterBundleDir == "" || res.PromptPath == "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if _, err := os.Stat(legacySettings); !os.IsNotExist(err) {
		t.Fatalf("legacy truss-claude-settings.json should be removed: %v", err)
	}
	bundleIndex, err := os.ReadFile(filepath.Join(res.BundleDir, "index.js"))
	if err != nil || string(bundleIndex) != string(hookJS) {
		t.Fatalf("hook bundle index.js mismatch: err=%v got=%q", err, bundleIndex)
	}
	patch, err := os.ReadFile(filepath.Join(res.BundleDir, "cordis.patch.yml"))
	if err != nil {
		t.Fatal(err)
	}
	patchText := string(patch)
	for _, want := range []string{"id: truss-dsh-hooks", "name: '@local/dsh-truss-hooks-bundle'", "trussExe: '" + filepath.ToSlash(exe) + "'", "dataDir: '" + filepath.ToSlash(data) + "'"} {
		if !strings.Contains(patchText, want) {
			t.Fatalf("hook bundle patch missing %q:\n%s", want, patchText)
		}
	}
	if strings.Contains(patchText, "dsh-hooks-claude-code") {
		t.Fatalf("hook bundle must not depend on the official Claude Code bridge:\n%s", patchText)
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
		t.Fatalf("hook bundle package.json invalid: %v %s", err, pkgRaw)
	}
	if len(pkg.Dependencies) != 0 {
		t.Fatalf("native hook bundle should have no npm dependencies: %v", pkg.Dependencies)
	}
	for _, p := range []string{filepath.Join(res.BundleDir, "package.json"), filepath.Join(res.RouterBundleDir, "index.js"), res.PromptPath} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing generated file %s: %v", p, err)
		}
	}
	prompt, err := os.ReadFile(res.PromptPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"如何构建 / 刷新插件", "cmd/truss/assets/dsh-hooks/index.js", "go build", "truss hook install --host dsh", "不需要 pnpm install", "already-installed", "unaddressable", "remove_bundle", "fiberPhase=active", "restart-required"} {
		if !strings.Contains(string(prompt), want) {
			t.Fatalf("DSH setup prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestBridgeVersionRuntimeAndFallback(t *testing.T) {
	fallback := "0.4.0-rc.2"
	t.Setenv("DSH_INSTALL_DIR", "")
	if got := BridgeVersion(""); got != fallback {
		t.Fatalf("BridgeVersion empty env=%q, want fallback %q", got, fallback)
	}
	t.Setenv("DSH_INSTALL_DIR", filepath.Join(t.TempDir(), "missing"))
	if got := BridgeVersion(""); got != fallback {
		t.Fatalf("BridgeVersion missing runtime=%q, want fallback %q", got, fallback)
	}
	invalid := t.TempDir()
	if err := os.WriteFile(filepath.Join(invalid, "package.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_INSTALL_DIR", invalid)
	if got := BridgeVersion(""); got != fallback {
		t.Fatalf("BridgeVersion invalid runtime=%q, want fallback %q", got, fallback)
	}
	blank := t.TempDir()
	if err := os.WriteFile(filepath.Join(blank, "package.json"), []byte(`{"version":"  "}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_INSTALL_DIR", blank)
	if got := BridgeVersion(""); got != fallback {
		t.Fatalf("BridgeVersion blank runtime=%q, want fallback %q", got, fallback)
	}
	valid := t.TempDir()
	if err := os.WriteFile(filepath.Join(valid, "package.json"), []byte(`{"version":"0.5.0-test"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_INSTALL_DIR", valid)
	if got := BridgeVersion(""); got != "0.5.0-test" {
		t.Fatalf("BridgeVersion runtime=%q, want 0.5.0-test", got)
	}
}

func TestWriteDshBundlesRejectEmptyScripts(t *testing.T) {
	dir := t.TempDir()
	if err := writeDshHookBundle(filepath.Join(dir, "hook"), filepath.Join(dir, "truss.exe"), filepath.Join(dir, "data"), filepath.Join(dir, "instances"), nil); err == nil {
		t.Fatal("writeDshHookBundle should reject an empty native hook script")
	}
	if err := writeDshRouterBundle(filepath.Join(dir, "router"), filepath.Join(dir, "truss.exe"), "0.4.0-rc.2", filepath.Join(dir, "instances"), nil); err == nil {
		t.Fatal("writeDshRouterBundle should reject an empty router script")
	}
}

func TestInstallDSHHooksPropagatesEmptyBundleErrors(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "truss.exe")
	data := t.TempDir()
	registry := t.TempDir()
	if _, err := InstallDSHHooks(exe, data, "0.4.0-rc.2", registry, nil, []byte("router")); err == nil {
		t.Fatal("InstallDSHHooks should fail when the native hook script is empty")
	}
	if _, err := InstallDSHHooks(exe, data, "0.4.0-rc.2", registry, []byte("hook"), nil); err == nil {
		t.Fatal("InstallDSHHooks should fail when the router script is empty")
	}
}
