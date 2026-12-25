// 本文件（hookconfig_test.go）：0101 Hook 模板配置 schema/校验/合并/原子读写/渲染测试。
//
// truss: v2.7.0-beta

package hookconfig

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadMergePriorityAndExplicitEmpty(t *testing.T) {
	data, root := t.TempDir(), t.TempDir()
	if err := SaveFile(GlobalPath(data), map[string]string{
		"sessionStartIntro": "G {{workflow_ids}}",
		"postToolVerify":    "",
	}); err != nil {
		t.Fatal(err)
	}
	if err := SaveFile(ProjectPath(root), map[string]string{
		"sessionStartIntro": "P {{project_name}}",
		"preToolNoRound":    "project block {{hook_event}}",
	}); err != nil {
		t.Fatal(err)
	}
	r := Load(data, root)
	if len(r.Warnings) != 0 {
		t.Fatalf("valid layers should not warn: %v", r.Warnings)
	}
	if r.Effective["sessionStartIntro"] != "P {{project_name}}" || r.Sources["sessionStartIntro"] != "project" {
		t.Fatalf("project must outrank global: %q source=%q", r.Effective["sessionStartIntro"], r.Sources["sessionStartIntro"])
	}
	if r.Effective["postToolVerify"] != "" || r.Sources["postToolVerify"] != "global" {
		t.Fatalf("explicit empty global override must clear the section: %q source=%q", r.Effective["postToolVerify"], r.Sources["postToolVerify"])
	}
	if r.Effective["preToolNoRound"] != "project block {{hook_event}}" || r.Sources["preToolNoRound"] != "project" {
		t.Fatalf("project override wrong: %q/%q", r.Effective["preToolNoRound"], r.Sources["preToolNoRound"])
	}
	if r.Sources["stopRoundOpen"] != "default" || r.Effective["stopRoundOpen"] != r.Defaults["stopRoundOpen"] {
		t.Fatal("unconfigured key must fall back to built-in default")
	}
	if got := Render(r.Effective["preToolNoRound"], map[string]string{"hook_event": "pre-tool"}); got != "project block pre-tool" {
		t.Fatalf("render mismatch: %q", got)
	}
	if err := ResetFile(ProjectPath(root)); err != nil {
		t.Fatal(err)
	}
	r = Load(data, root)
	if r.Sources["preToolNoRound"] != "default" || r.Sources["sessionStartIntro"] != "global" {
		t.Fatalf("reset must restore inheritance: %+v", r.Sources)
	}
}

func TestValidatePromptsRejectsUnknownAndOversize(t *testing.T) {
	if err := ValidatePrompts(map[string]string{"unknownKey": "x"}); err == nil {
		t.Fatal("unknown template key must fail")
	}
	if err := ValidatePrompts(map[string]string{"preToolNoRound": "{{unknown_param}}"}); err == nil {
		t.Fatal("unknown placeholder must fail")
	}
	if err := ValidatePrompts(map[string]string{"preToolNoRound": strings.Repeat("x", MaxTemplateSize+1)}); err == nil {
		t.Fatal("oversize template must fail")
	}
	if err := ValidatePrompts(map[string]string{"preToolNoRound": "{{project_name}} {{goal_id}}"}); err != nil {
		t.Fatalf("allowed placeholders should validate: %v", err)
	}
}

func TestInvalidFileFallsBackWithWarningAndSaveDoesNotBreakOldFile(t *testing.T) {
	data, root := t.TempDir(), t.TempDir()
	if err := SaveFile(GlobalPath(data), map[string]string{"preToolNoRound": "VALID"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveFile(GlobalPath(data), map[string]string{"preToolNoRound": "{{bad_param}}"}); err == nil {
		t.Fatal("invalid save must be rejected before replacing old config")
	}
	r := Load(data, root)
	if r.Global.Error != "" || r.Effective["preToolNoRound"] != "VALID" {
		t.Fatalf("invalid save must not corrupt old file: %+v", r.Global)
	}
	if err := os.WriteFile(GlobalPath(data), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	r = Load(data, root)
	if len(r.Warnings) == 0 || r.Global.Error == "" || r.Effective["preToolNoRound"] != r.Defaults["preToolNoRound"] {
		t.Fatalf("broken hand-edited config must fall back with warning: warnings=%v global=%+v", r.Warnings, r.Global)
	}
	if len(r.Defaults) != len(Keys) {
		t.Fatalf("defaults must cover all keys: %d/%d", len(r.Defaults), len(Keys))
	}
}

func TestCR380ParseScopeRejectsTrailingJSON(t *testing.T) {
	base := `{"schema":"truss.hook-config/v1","version":1,"prompts":{"preToolNoRound":"ok"}}`
	if _, err := parseScope([]byte(base + " \n\t\r\n")); err != nil {
		t.Fatalf("trailing whitespace must be accepted: %v", err)
	}
	for _, suffix := range []string{"{}", `{"prompts":{}}`, "[]", `"x"`, "123", "true", "null", "not-json!!!", "{"} {
		t.Run(strings.ReplaceAll(suffix, "/", "_"), func(t *testing.T) {
			if _, err := parseScope([]byte(base + "\n" + suffix)); err == nil {
				t.Fatalf("trailing token %q must be rejected", suffix)
			}
		})
	}
	data := t.TempDir()
	full := `{"schema":"truss.hook-config/v1","version":1,"prompts":{"preToolNoRound":"OVERRIDE"}}` + `{}`
	if err := os.MkdirAll(filepath.Dir(GlobalPath(data)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(GlobalPath(data), []byte(full), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Load(data, "")
	if r.Global.Error == "" || len(r.Warnings) == 0 {
		t.Fatalf("readScope must record error and warnings for trailing JSON: %+v", r.Global)
	}
	if r.Effective["preToolNoRound"] != r.Defaults["preToolNoRound"] {
		t.Fatalf("invalid trailing config must fall back to default, got %q", r.Effective["preToolNoRound"])
	}
}

func TestCR381SaveOverwriteAndResetIdempotent(t *testing.T) {
	data, root := t.TempDir(), t.TempDir()
	gp := GlobalPath(data)
	if err := SaveFile(gp, map[string]string{"preToolNoRound": "v1"}); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := SaveFile(gp, map[string]string{"preToolNoRound": "v2 {{project_name}}"}); err != nil {
		t.Fatalf("atomic overwrite save: %v", err)
	}
	r := Load(data, "")
	if r.Global.Prompts["preToolNoRound"] != "v2 {{project_name}}" {
		t.Fatalf("overwrite must replace old content: %+v", r.Global)
	}
	pp := ProjectPath(root)
	if err := SaveFile(pp, map[string]string{"sessionStartIntro": "P1"}); err != nil {
		t.Fatalf("project first save: %v", err)
	}
	if err := SaveFile(pp, map[string]string{"sessionStartIntro": "P2"}); err != nil {
		t.Fatalf("project overwrite save: %v", err)
	}
	if err := ResetFile(gp); err != nil {
		t.Fatalf("reset global: %v", err)
	}
	if err := ResetFile(gp); err != nil {
		t.Fatalf("second reset global must be idempotent nil: %v", err)
	}
	if err := ResetFile(pp); err != nil {
		t.Fatalf("reset project: %v", err)
	}
	if _, err := os.Stat(gp); !os.IsNotExist(err) {
		t.Fatalf("global file must be removed after reset: %v", err)
	}
}

func mustSymlink(t *testing.T, oldname, newname string) {
	t.Helper()
	if err := os.Symlink(oldname, newname); err != nil {
		t.Skipf("cannot create symlink (requires Developer Mode/admin on Windows): %v", err)
	}
}

func TestCR381SaveAndResetRejectParentSymlinkEscape(t *testing.T) {
	for _, scope := range []string{"global", "project"} {
		t.Run(scope, func(t *testing.T) {
			allowed := t.TempDir()
			outside := t.TempDir()
			// 外部目录预先放一个哨兵配置，测试结束后必须原样保留。
			outCfg := filepath.Join(outside, "config.json")
			if scope == "project" {
				outCfg = filepath.Join(outside, "hooks.json")
			}
			if err := os.WriteFile(outCfg, []byte("SENTINEL_OUTSIDE"), 0o644); err != nil {
				t.Fatal(err)
			}

			var targetPath, linkParent string
			if scope == "global" {
				targetPath = GlobalPath(allowed)
				linkParent = filepath.Join(allowed, "hooks")
			} else {
				targetPath = ProjectPath(allowed)
				linkParent = filepath.Join(allowed, "truss.project")
			}
			mustSymlink(t, outside, linkParent)

			if err := SaveFile(targetPath, map[string]string{"preToolNoRound": "HACK"}); err == nil {
				t.Fatal("SaveFile through symlink parent directory must fail")
			}
			gotOut, rerr := os.ReadFile(outCfg)
			if rerr != nil || string(gotOut) != "SENTINEL_OUTSIDE" {
				t.Fatalf("outside sentinel file modified/removed via parent symlink: content=%q err=%v", string(gotOut), rerr)
			}
			if _, err := os.Stat(filepath.Join(outside, "config.json")); err != nil && scope == "global" {
				t.Fatalf("outside config.json missing: %v", err)
			}
			if err := ResetFile(targetPath); err == nil {
				t.Fatal("ResetFile through symlink parent directory must fail closed")
			}
			if gotOut, _ = os.ReadFile(outCfg); string(gotOut) != "SENTINEL_OUTSIDE" {
				t.Fatalf("outside sentinel deleted/modified by ResetFile: %q", string(gotOut))
			}
		})
	}
}

func TestCR381SaveAndResetRejectTargetFileSymlink(t *testing.T) {
	data := t.TempDir()
	outside := t.TempDir()
	outFile := filepath.Join(outside, "target.json")
	if err := os.WriteFile(outFile, []byte("OUTSIDE_TARGET"), 0o644); err != nil {
		t.Fatal(err)
	}
	gp := GlobalPath(data)
	if err := SaveFile(gp, map[string]string{"preToolNoRound": "NORMAL"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(gp); err != nil {
		t.Fatal(err)
	}
	mustSymlink(t, outFile, gp)
	if err := SaveFile(gp, map[string]string{"preToolNoRound": "HACK"}); err == nil {
		t.Fatal("SaveFile over symlink target must be rejected")
	}
	if got, _ := os.ReadFile(outFile); string(got) != "OUTSIDE_TARGET" {
		t.Fatalf("outside target modified via symlink: %q", string(got))
	}
	if err := ResetFile(gp); err == nil {
		t.Fatal("ResetFile on symlink target must fail closed")
	}
	if got, err := os.ReadFile(outFile); err != nil || string(got) != "OUTSIDE_TARGET" {
		t.Fatalf("outside target removed via ResetFile: %q err=%v", string(got), err)
	}
}

func TestCR381JunctionParentRejectedOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("junction test is Windows-specific")
	}
	for _, scope := range []string{"global", "project"} {
		t.Run(scope, func(t *testing.T) {
			allowed := t.TempDir()
			outside := t.TempDir()
			outFile := "config.json"
			if scope == "project" {
				outFile = "hooks.json"
			}
			outCfg := filepath.Join(outside, outFile)
			if err := os.WriteFile(outCfg, []byte("SENTINEL_JUNCTION"), 0o644); err != nil {
				t.Fatal(err)
			}
			var targetPath, linkParent string
			if scope == "global" {
				targetPath = GlobalPath(allowed)
				linkParent = filepath.Join(allowed, "hooks")
			} else {
				targetPath = ProjectPath(allowed)
				linkParent = filepath.Join(allowed, "truss.project")
			}
			out, err := exec.Command("cmd.exe", "/c", "mklink", "/J", linkParent, outside).CombinedOutput()
			if err != nil {
				t.Fatalf("mklink /J failed: %v (%s)", err, string(out))
			}
			if err := SaveFile(targetPath, map[string]string{"preToolNoRound": "ESCAPED"}); err == nil {
				t.Fatal("SaveFile through external junction parent must fail")
			}
			if got, _ := os.ReadFile(outCfg); string(got) != "SENTINEL_JUNCTION" {
				t.Fatalf("external file modified via junction SaveFile: %q", string(got))
			}
			if err := ResetFile(targetPath); err == nil {
				t.Fatal("ResetFile through external junction parent must fail")
			}
			if got, err := os.ReadFile(outCfg); err != nil || string(got) != "SENTINEL_JUNCTION" {
				t.Fatalf("external file removed/modified via junction ResetFile: %q err=%v", string(got), err)
			}
		})
	}
}
