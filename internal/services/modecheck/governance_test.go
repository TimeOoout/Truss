// 本文件（governance_test.go）：GOV-001（自定义 importRules）与 GOV-002（forbidTrussRuntime）测试。
//
// truss: v2.7.12-alpha
package modecheck

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGovernanceNoArchitecturePasses(t *testing.T) {
	root := newProject(t, ModeGovernance)
	// 未配置 architecture.json 时不扫描、不报错，即使存在 Truss 运行时/SDK import。
	writeFixtureFile(t, root, "main.go", goSource("github.com/TimeOoout/truss/sdk"))
	writeFixtureFile(t, root, "internal/x/x.go", goSource("github.com/TimeOoout/truss/internal/host"))

	rep := Check(root)
	if !rep.OK || rep.Status != StatusOK || rep.Mode != ModeGovernance || rep.Skipped {
		t.Fatalf("governance 无 architecture.json 应通过: %+v", rep)
	}
	if len(rep.Violations) != 0 {
		t.Fatalf("不应产生违规: %s", formatViolations(rep.Violations))
	}
	if len(rep.Rules) != 0 || rep.GoFiles != 0 || rep.Imports != 0 || rep.ImportRules != 0 || rep.ForbidTrussRuntime {
		t.Fatalf("无配置时不应执行规则或扫描: %+v", rep)
	}
	if !strings.Contains(rep.Reason, "architecture.json") || !strings.Contains(rep.Reason, "无配置") {
		t.Fatalf("应说明无配置直接通过: %s", rep.Reason)
	}

	out, err := callModeBoundary(t, root)
	if err != nil {
		t.Fatalf("builtin 不应报错: %v", err)
	}
	var got Report
	if uerr := json.Unmarshal(out, &got); uerr != nil {
		t.Fatalf("builtin 输出不是合法 JSON: %v\n%s", uerr, out)
	}
	if !got.OK || got.Status != StatusOK || got.Mode != ModeGovernance {
		t.Fatalf("builtin 摘要不符合预期: %+v", got)
	}
}

func TestMissingProjectJSONDefaultsToGovernance(t *testing.T) {
	// 没有 project.json：有效模式按 governance；没有 architecture.json 时无配置通过。
	root := t.TempDir()
	writeFixtureFile(t, root, "main.go", goSource("github.com/TimeOoout/truss/internal/host"))
	rep := Check(root)
	if !rep.OK || rep.Mode != ModeGovernance || rep.Status != StatusOK || len(rep.Violations) != 0 {
		t.Fatalf("缺少 project.json 且无配置时应按 governance 通过: %+v", rep)
	}

	// 同一缺省项目配置 forbidTrussRuntime 后，GOV-002 仍须生效（不能因 project.json 缺失而跳过）。
	writeFixtureFile(t, root, architectureFileRel, `{"governance":{"forbidTrussRuntime":true}}`)
	writeFixtureFile(t, root, "main.go", goSource("github.com/TimeOoout/truss/sdk"))
	rep = Check(root)
	if rep.OK || rep.Status != StatusFailed || rep.Mode != ModeGovernance {
		t.Fatalf("缺省 governance + forbidTrussRuntime 应拦截公开运行时 import: %+v", rep)
	}
	if len(rep.Violations) != 1 || !hasViolation(rep.Violations, RuleGovTrussRuntime, "main.go", "github.com/TimeOoout/truss/sdk") {
		t.Fatalf("应报 GOV-002: %s", formatViolations(rep.Violations))
	}
}

func TestGovernanceForbidTrussRuntime(t *testing.T) {
	root := newProject(t, ModeGovernance)
	writeFixtureFile(t, root, architectureFileRel, `{"schemaVersion":"twc/v1","governance":{"forbidTrussRuntime":true}}`)
	writeFixtureFile(t, root, "cmd/app/main.go", goSource(
		"fmt",
		"github.com/TimeOoout/truss/sdk",
		"github.com/TimeOoout/truss/twc/project",
	))
	// 测试文件不算生产代码。
	writeFixtureFile(t, root, "cmd/app/main_test.go", goSource("github.com/TimeOoout/truss/sdk"))
	// internal 命中交给 EMBED/ARCH，GOV-002 只报告非 internal 的公开运行时/SDK。
	writeFixtureFile(t, root, "cmd/app/internal.go", goSource("github.com/TimeOoout/truss/internal/host"))

	rep := Check(root)
	if rep.OK || rep.Status != StatusFailed || rep.Mode != ModeGovernance {
		t.Fatalf("应拦截生产代码里的 Truss 运行时/SDK: %+v", rep)
	}
	if !equalStrings(rep.Rules, []string{RuleGovTrussRuntime}) {
		t.Fatalf("rules=%v，期望 [GOV-002]", rep.Rules)
	}
	if !rep.ForbidTrussRuntime || rep.ImportRules != 0 {
		t.Fatalf("摘要应反映 forbidTrussRuntime=true 且无 importRules: %+v", rep)
	}
	if rep.GoFiles != 2 || rep.Imports != 4 {
		t.Fatalf("GoFiles=%d Imports=%d，期望 2/4（跳过 _test.go）", rep.GoFiles, rep.Imports)
	}
	if len(rep.Violations) != 2 {
		t.Fatalf("应恰有 2 条 GOV-002，实际 %d: %s", len(rep.Violations), formatViolations(rep.Violations))
	}
	assertViolationsWellFormed(t, rep.Violations)
	for _, v := range rep.Violations {
		if v.RuleID != RuleGovTrussRuntime || v.Path != "cmd/app/main.go" {
			t.Errorf("违规=%+v，期望 GOV-002 @ cmd/app/main.go", v)
		}
	}
	if !hasViolation(rep.Violations, RuleGovTrussRuntime, "main.go", "github.com/TimeOoout/truss/sdk") ||
		!hasViolation(rep.Violations, RuleGovTrussRuntime, "main.go", "github.com/TimeOoout/truss/twc/project") {
		t.Fatalf("应分别报告 sdk 与 twc/project import: %s", formatViolations(rep.Violations))
	}
	for _, unwanted := range []string{"main_test.go", "internal.go"} {
		if hasViolation(rep.Violations, RuleGovTrussRuntime, unwanted, "") {
			t.Errorf("不应报告 %s: %s", unwanted, formatViolations(rep.Violations))
		}
	}

	out, err := callModeBoundary(t, root)
	if err == nil {
		t.Fatalf("builtin 应失败，实际输出: %s", out)
	}
	for _, want := range []string{"GOV-002", "cmd/app/main.go", "github.com/TimeOoout/truss/sdk", "forbidTrussRuntime", "修复"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("builtin 错误缺少 %q: %v", want, err)
		}
	}
}

func TestGovernanceForbidTrussRuntimeExclusions(t *testing.T) {
	root := newProject(t, ModeGovernance)
	writeFixtureFile(t, root, architectureFileRel, `{"governance":{"forbidTrussRuntime":true}}`)
	writeFixtureFile(t, root, "cmd/app/main.go", goSource("fmt"))

	bad := goSource("github.com/TimeOoout/truss/sdk")
	for _, rel := range []string{
		".hidden/bad.go",
		".truss/gen.go",
		".cache/gen.go",
		".goSDK/src/bad.go",
		"_ignored/bad.go",
		"vendor/example.com/x/x.go",
		"node_modules/pkg/bad.go",
		"dist/gen.go",
		"truss.project/gen.go",
		"testdata/fixture.go",
		"pkg/vendor/bad.go",
		"pkg/generated_test.go",
		"_ignored_file.go",
		".hidden_file.go",
	} {
		writeFixtureFile(t, root, rel, bad)
	}

	rep := Check(root)
	if !rep.OK || rep.Status != StatusOK || len(rep.Violations) != 0 {
		t.Fatalf("被排除目录/测试文件中的 import 不应触发 GOV-002: %+v\n%s", rep, formatViolations(rep.Violations))
	}
	if rep.GoFiles != 1 || rep.Imports != 1 {
		t.Fatalf("只应扫描生产文件 cmd/app/main.go: GoFiles=%d Imports=%d", rep.GoFiles, rep.Imports)
	}
}

func TestGovernanceForbidTrussRuntimeInternalDelegated(t *testing.T) {
	root := newProject(t, ModeGovernance)
	// internal 的 importRules 与 forbidTrussRuntime 同时存在时，internal 命中不重复报 GOV-001/GOV-002。
	writeFixtureFile(t, root, architectureFileRel, `{
		"schemaVersion": "twc/v1",
		"governance": {"forbidTrussRuntime": true},
		"importRules": [{"from": ["cmd/**"], "forbid": ["github.com/TimeOoout/truss/internal/**"], "message": "internal 规则"}]
	}`)
	writeFixtureFile(t, root, "cmd/app/main.go", goSource("github.com/TimeOoout/truss/internal/host"))

	rep := Check(root)
	if !rep.OK || rep.Status != StatusOK || len(rep.Violations) != 0 {
		t.Fatalf("internal 命中应留给 EMBED/ARCH，不在 governance 报 GOV-001/GOV-002: %+v\n%s", rep, formatViolations(rep.Violations))
	}
	if !equalStrings(rep.Rules, []string{RuleGovArchImport, RuleGovTrussRuntime}) {
		t.Fatalf("rules=%v，期望 [GOV-001 GOV-002]（规则评估了但 internal 不报）", rep.Rules)
	}
	if rep.GoFiles != 1 || rep.Imports != 1 {
		t.Fatalf("扫描统计不符合预期: %+v", rep)
	}
}

func TestGovernanceForbidTrussRuntimeNotConfigured(t *testing.T) {
	const importRuleOnly = `{"importRules":[{"from":["cmd/**"],"forbid":["example.com/forbidden/**"],"message":"禁止 example"}]}`
	cases := []struct {
		name     string
		arch     string
		missing  bool
		wantRule []string
	}{
		{name: "未配置 architecture.json", missing: true},
		{name: "空对象 architecture.json", arch: `{}`},
		{name: "只有 schemaVersion", arch: `{"schemaVersion":"twc/v1"}`},
		{name: "forbidTrussRuntime=false", arch: `{"governance":{"forbidTrussRuntime":false}}`},
		{name: "governance 空对象", arch: `{"governance":{}}`},
		{name: "只有 importRules 时不做 GOV-002 扫描", arch: importRuleOnly, wantRule: []string{RuleGovArchImport}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newProject(t, ModeGovernance)
			// 生产代码 import Truss SDK；未开启 forbidTrussRuntime 时应允许。
			writeFixtureFile(t, root, "main.go", goSource("github.com/TimeOoout/truss/sdk"))
			if !tc.missing {
				writeFixtureFile(t, root, architectureFileRel, tc.arch)
			}
			rep := Check(root)
			if !rep.OK || rep.Status != StatusOK || len(rep.Violations) != 0 {
				t.Fatalf("未开启 forbidTrussRuntime 时应通过: %+v\n%s", rep, formatViolations(rep.Violations))
			}
			if !equalStrings(rep.Rules, tc.wantRule) {
				t.Fatalf("rules=%v，期望 %v", rep.Rules, tc.wantRule)
			}
			if rep.ForbidTrussRuntime {
				t.Fatalf("forbidTrussRuntime 应为 false: %+v", rep)
			}
			if !tc.missing && len(tc.wantRule) == 0 && !strings.Contains(rep.Reason, "未配置 importRules") {
				t.Fatalf("应说明没有需要执行的规则: %s", rep.Reason)
			}
		})
	}
}

func TestGovernanceImportRules(t *testing.T) {
	root := newProject(t, ModeGovernance)
	writeFixtureFile(t, root, architectureFileRel, `{
		"schemaVersion": "twc/v1",
		"mode": "governance",
		"importRules": [
			{
				"from": ["cmd/**"],
				"forbid": ["example.com/forbidden/**", "legacy.local/lib"],
				"message": "禁止依赖 legacy 包"
			},
			{
				"from": ["plugins/**", "sdk/**"],
				"forbid": ["github.com/TimeOoout/truss/internal/**"],
				"message": "插件/SDK 只能依赖公开契约"
			},
			{
				"from": ["cmd/**"],
				"forbid": ["github.com/TimeOoout/truss/**"],
				"message": "禁止依赖 Truss 运行时"
			}
		]
	}`)
	// 命中规则 0（通配）与规则 2（Truss 公共包，非 internal）。
	writeFixtureFile(t, root, "cmd/app/main.go", goSource(
		"fmt",
		"example.com/forbidden/x",
		"github.com/TimeOoout/truss/sdk",
	))
	// 命中规则 0（无通配前缀）；internal import 被规则 1/2 命中但按边界留空。
	writeFixtureFile(t, root, "cmd/app/sub/legacy.go", goSource(
		"legacy.local/lib/sub",
		"github.com/TimeOoout/truss/internal/host",
	))
	// 测试文件不参与 GOV-001（与 ARCH-001 一致），即使命中也跳过。
	writeFixtureFile(t, root, "cmd/app/sub/legacy_test.go", goSource("example.com/forbidden/x"))
	// sdk/plugins 只命中 internal 规则，而 internal 命中不在 governance 报告。
	writeFixtureFile(t, root, "sdk/client.go", goSource("github.com/TimeOoout/truss/internal/host"))
	writeFixtureFile(t, root, "plugins/p/plugin.go", goSource("github.com/TimeOoout/truss/internal/host"))
	// 不在 from 范围内的文件即使 import 被禁止包也不报。
	writeFixtureFile(t, root, "pkg/other/other.go", goSource("example.com/forbidden/x"))
	// sdk 下 import 公开契约：规则 1 只禁 internal，不应报。
	writeFixtureFile(t, root, "sdk/public.go", goSource("github.com/TimeOoout/truss/sdk"))
	// cmd 下 import 未禁止包：不应报。
	writeFixtureFile(t, root, "cmd/app/safe.go", goSource("fmt", "example.com/allowed/x"))

	rep := Check(root)
	if rep.OK || rep.Status != StatusFailed || rep.Mode != ModeGovernance {
		t.Fatalf("importRules 命中应失败: %+v", rep)
	}
	if !equalStrings(rep.Rules, []string{RuleGovArchImport}) {
		t.Fatalf("rules=%v，期望 [GOV-001]", rep.Rules)
	}
	if rep.ImportRules != 3 || rep.ForbidTrussRuntime {
		t.Fatalf("摘要应反映 3 条 importRules 且未开 forbidTrussRuntime: %+v", rep)
	}
	if rep.GoFiles != 7 || rep.Imports != 11 {
		t.Fatalf("GoFiles=%d Imports=%d，期望 7/11（跳过 _test.go）", rep.GoFiles, rep.Imports)
	}
	if len(rep.Violations) != 3 {
		t.Fatalf("应恰有 3 条 GOV-001，实际 %d: %s", len(rep.Violations), formatViolations(rep.Violations))
	}
	assertViolationsWellFormed(t, rep.Violations)
	for _, v := range rep.Violations {
		if v.RuleID != RuleGovArchImport {
			t.Errorf("违规应为 GOV-001: %+v", v)
		}
	}
	wantHits := []struct {
		path, importPath, ruleMsg, forbid string
	}{
		{"cmd/app/main.go", "example.com/forbidden/x", "禁止依赖 legacy 包", "example.com/forbidden/**"},
		{"cmd/app/main.go", "github.com/TimeOoout/truss/sdk", "禁止依赖 Truss 运行时", "github.com/TimeOoout/truss/**"},
		{"cmd/app/sub/legacy.go", "legacy.local/lib/sub", "禁止依赖 legacy 包", "legacy.local/lib"},
	}
	for _, want := range wantHits {
		ok := false
		for _, v := range rep.Violations {
			if v.Path == want.path &&
				strings.Contains(v.Message, want.importPath) &&
				strings.Contains(v.Message, want.ruleMsg) &&
				strings.Contains(v.Message, want.forbid) {
				ok = true
				break
			}
		}
		if !ok {
			t.Errorf("缺少命中 %s import %s 的违规:\n%s", want.path, want.importPath, formatViolations(rep.Violations))
		}
	}
	// internal 命中不在 governance 报告；未命中 from 的文件不报。
	for _, v := range rep.Violations {
		if strings.Contains(v.Message, "github.com/TimeOoout/truss/internal/host") {
			t.Errorf("internal import 不应报 GOV-001: %+v", v)
		}
		if v.Path == "pkg/other/other.go" || v.Path == "sdk/client.go" || v.Path == "plugins/p/plugin.go" ||
			v.Path == "sdk/public.go" || v.Path == "cmd/app/safe.go" || v.Path == "cmd/app/sub/legacy_test.go" {
			t.Errorf("不应报告 %s: %+v", v.Path, v)
		}
	}

	out, err := callModeBoundary(t, root)
	if err == nil {
		t.Fatalf("builtin 应失败，实际输出: %s", out)
	}
	for _, want := range []string{"GOV-001", "cmd/app/main.go", "example.com/forbidden/x", "禁止依赖 legacy 包", "修复"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("builtin 错误缺少 %q: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "internal/host") {
		t.Errorf("builtin 错误不应包含 internal 命中: %v", err)
	}
}

func TestGovernanceImportRulesWindowsPaths(t *testing.T) {
	root := newProject(t, ModeGovernance)
	// architecture 中 Windows 风格反斜杠模式应归一化为 `/` 后匹配；文件路径输出也用 `/`。
	writeFixtureFile(t, root, architectureFileRel, `{"schemaVersion":"twc/v1","importRules":[{"from":["cmd\\**"],"forbid":["example.com\\forbidden\\**"],"message":"Windows 路径规则"}]}`)
	writeFixtureFile(t, root, "cmd/win/main.go", goSource("example.com/forbidden/x", "example.com/allowed/x"))
	writeFixtureFile(t, root, "pkg/other/other.go", goSource("example.com/forbidden/x"))

	rep := Check(root)
	if rep.OK || rep.Status != StatusFailed {
		t.Fatalf("Windows 反斜杠规则应命中: %+v", rep)
	}
	if len(rep.Violations) != 1 {
		t.Fatalf("应恰有 1 条违规，实际 %d: %s", len(rep.Violations), formatViolations(rep.Violations))
	}
	v := rep.Violations[0]
	if v.RuleID != RuleGovArchImport || v.Path != "cmd/win/main.go" {
		t.Fatalf("违规=%+v，期望 GOV-001 @ cmd/win/main.go（/ 分隔）", v)
	}
	for _, want := range []string{"example.com/forbidden/x", "Windows 路径规则", "cmd/**"} {
		if !strings.Contains(v.Message, want) {
			t.Errorf("message 缺少 %q: %s", want, v.Message)
		}
	}
	if strings.Contains(v.Message, "example.com/allowed/x") {
		t.Errorf("允许的 import 不应出现在 message: %s", v.Message)
	}
}

func TestGovernanceArchitectureParseErrors(t *testing.T) {
	cases := []struct {
		name    string
		content string
		frag    string
	}{
		{name: "空文件", content: "", frag: "为空"},
		{name: "JSON 语法错误", content: "{", frag: "解析失败"},
		{name: "顶层 null", content: "null", frag: "顶层必须是 JSON 对象"},
		{name: "顶层数组", content: "[]", frag: "顶层必须是 JSON 对象"},
		{name: "结尾多余内容", content: `{"schemaVersion":"twc/v1"} {"extra":1}`, frag: "多余内容"},
		{name: "importRules 类型错误", content: `{"importRules":"nope"}`, frag: "解析失败"},
		{name: "forbidTrussRuntime 类型错误", content: `{"governance":{"forbidTrussRuntime":"yes"}}`, frag: "解析失败"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newProject(t, ModeGovernance)
			writeFixtureFile(t, root, architectureFileRel, tc.content)
			writeFixtureFile(t, root, "main.go", goSource("fmt"))

			rep := Check(root)
			if rep.OK || rep.Status != StatusFailed {
				t.Fatalf("无法解析的 architecture.json 应失败而不是静默放行: %+v", rep)
			}
			if len(rep.Violations) != 1 || !hasViolation(rep.Violations, RuleArchitectureParse, architectureFileRel, tc.frag) {
				t.Fatalf("应报 ARCH-000（%s）: %s", tc.frag, formatViolations(rep.Violations))
			}
			assertViolationsWellFormed(t, rep.Violations)
			if rep.GoFiles != 0 || len(rep.Rules) != 0 {
				t.Fatalf("配置解析失败时不应扫描/执行规则: %+v", rep)
			}

			out, err := callModeBoundary(t, root)
			if err == nil || out != nil {
				t.Fatalf("builtin 应失败: out=%s err=%v", out, err)
			}
			for _, want := range []string{"ARCH-000", architectureFileRel, "修复"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("builtin 错误缺少 %q: %v", want, err)
				}
			}
		})
	}
}

func TestGovernanceArchitectureLenientUnknownFields(t *testing.T) {
	root := newProject(t, ModeGovernance)
	// modecheck 宽松解析 architecture.json：未知字段交给 arch-check/ARCH-000；这里仍执行已知规则。
	writeFixtureFile(t, root, architectureFileRel, `{
		"schemaVersion": "twc/v1",
		"mode": "governance",
		"unknownTop": 123,
		"governance": {"forbidTrussRuntime": true, "extraGovernance": "x"},
		"importRules": [{"from": ["cmd/**"], "forbid": ["example.com/forbidden/**"], "message": "禁止 example", "extraRule": true}],
		"guards": {"review": {"maxFiles": 10}}
	}`)
	writeFixtureFile(t, root, "cmd/app/main.go", goSource("example.com/forbidden/x", "github.com/TimeOoout/truss/sdk"))

	rep := Check(root)
	if rep.OK || rep.Status != StatusFailed {
		t.Fatalf("未知字段不应阻止已知规则执行，且应命中两条规则: %+v", rep)
	}
	if !equalStrings(rep.Rules, []string{RuleGovArchImport, RuleGovTrussRuntime}) {
		t.Fatalf("rules=%v，期望 [GOV-001 GOV-002]", rep.Rules)
	}
	if len(rep.Violations) != 2 {
		t.Fatalf("应恰有 2 条违规，实际 %d: %s", len(rep.Violations), formatViolations(rep.Violations))
	}
	if !hasViolation(rep.Violations, RuleGovArchImport, "cmd/app/main.go", "example.com/forbidden/x") ||
		!hasViolation(rep.Violations, RuleGovTrussRuntime, "cmd/app/main.go", "github.com/TimeOoout/truss/sdk") {
		t.Fatalf("违规不符合预期: %s", formatViolations(rep.Violations))
	}
}
