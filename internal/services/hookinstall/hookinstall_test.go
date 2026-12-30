// 本文件（hookinstall_test.go）：hook 事件清理/安装结果与版本解析的直接单测。
//
// truss: v2.7.9-alpha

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
	res, err := InstallDSHHooks(exe, data, "0.4.0-rc.1", t.TempDir(), []byte("console.log('router')\n"))
	if err != nil {
		t.Fatal(err)
	}
	if res.HooksAdded != 5 || res.BridgeVersion != "0.4.0-rc.1" || res.RegistryDir == "" || res.BundleDir == "" || res.RouterBundleDir == "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	raw, err := os.ReadFile(res.SettingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"UserPromptSubmit"`) || !strings.Contains(string(raw), "--route-by-project") {
		t.Fatalf("unexpected DSH settings: %s", raw)
	}
	for _, p := range []string{filepath.Join(res.BundleDir, "package.json"), filepath.Join(res.RouterBundleDir, "index.js"), res.PromptPath} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing generated file %s: %v", p, err)
		}
	}
}
