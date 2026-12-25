// 本文件（hookconfig_test.go）：0101 Hook 模板配置 schema/校验/合并/原子读写/渲染测试。
//
// truss: v2.7.0-beta

package hookconfig

import (
	"os"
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
