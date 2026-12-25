// 本文件（workbench_mask_test.go）：0101 工作台插件配置摘要的敏感值脱敏回归。
//
// truss: v2.7.0-beta

package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/services/hookconfig"
)

func TestMaskConfigValueMasksSensitiveKeys(t *testing.T) {
	raw := json.RawMessage(`{"name":"demo","apiKey":"secret-api","nested":{"password":"secret-pass","count":3},"list":[{"token":"secret-token"},{"ok":"plain"}]}`)
	got, ok := maskConfigValue("", raw).(map[string]any)
	if !ok {
		t.Fatalf("mask result type: %#v", got)
	}
	if got["name"] != "demo" || got["apiKey"] != "***" {
		t.Fatalf("top-level mask wrong: %#v", got)
	}
	nested := got["nested"].(map[string]any)
	if nested["password"] != "***" || nested["count"].(float64) != 3 {
		t.Fatalf("nested mask wrong: %#v", nested)
	}
	list := got["list"].([]any)
	if list[0].(map[string]any)["token"] != "***" || list[1].(map[string]any)["ok"] != "plain" {
		t.Fatalf("array nested mask wrong: %#v", list)
	}
}

func TestWorkbenchHooksViewMarshalsEmbeddedResolvedFields(t *testing.T) {
	raw, err := json.Marshal(workbenchHooksView{
		Resolved: hookconfig.Resolved{Effective: map[string]string{"sessionStartIntro": "hi"}, Sources: map[string]string{"sessionStartIntro": "default"}},
		Install:  map[string]any{"claudeCode": map[string]any{"installed": false}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"effective"`, `"sessionStartIntro"`, `"install"`, `"claudeCode"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("workbench hooks JSON missing %s: %s", want, raw)
		}
	}
}
