// 本文件（modecheck_test.go）：mode-boundary builtin 注册、模式分派、缺省/非法 developmentMode 与取消测试。
//
// truss: v2.7.12-alpha
package modecheck

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/workflow"
)

func TestBuiltinsRegistersModeBoundary(t *testing.T) {
	bs := Builtins()
	fn, ok := bs[BuiltinName]
	if !ok || fn == nil {
		t.Fatalf("Builtins() 必须注册 %q，实际 keys=%v", BuiltinName, mapKeys(bs))
	}
	if len(bs) != 1 {
		t.Fatalf("Builtins() 只应注册 %q，实际 keys=%v", BuiltinName, mapKeys(bs))
	}

	root := newProject(t, ModeFramework)
	out, err := fn(context.Background(), workflow.Env{ProjectRoot: root})
	if err != nil {
		t.Fatalf("framework 模式 builtin 不应报错: %v", err)
	}
	var rep Report
	if uerr := json.Unmarshal(out, &rep); uerr != nil {
		t.Fatalf("builtin 成功输出不是合法 JSON: %v\n%s", uerr, out)
	}
	if rep.Builtin != BuiltinName || !rep.OK || rep.Mode != ModeFramework || rep.Status != StatusSkipped || !rep.Skipped {
		t.Fatalf("framework 摘要不符合预期: %+v", rep)
	}
}

func mapKeys(m map[string]workflow.Builtin) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func TestFrameworkModeSkipsWithoutEnforcingBoundaries(t *testing.T) {
	root := newProject(t, ModeFramework)
	// framework 下即使存在 internal import、坏的 embed.json / architecture.json，本 builtin 也不报错。
	writeFixtureFile(t, root, "main.go", goSource("github.com/TimeOoout/truss/internal/host"))
	writeFixtureFile(t, root, "truss.project/embed.json", "{ not json")
	writeFixtureFile(t, root, "truss.project/architecture.json", "{ not json")

	rep := Check(root)
	if !rep.OK || rep.Status != StatusSkipped || !rep.Skipped || rep.Mode != ModeFramework {
		t.Fatalf("framework 应 skipped/ok，实际: %+v", rep)
	}
	if len(rep.Violations) != 0 {
		t.Fatalf("framework 不应产生违规: %s", formatViolations(rep.Violations))
	}
	if len(rep.Rules) != 0 || rep.GoFiles != 0 || rep.Imports != 0 {
		t.Fatalf("framework 不应执行 embedded/governance 规则或扫描: %+v", rep)
	}
	for _, want := range []string{"arch-check", "plugin-check", "decision-gate", "review-gate"} {
		if !strings.Contains(rep.Reason, want) {
			t.Errorf("framework skip reason 缺少 %q: %s", want, rep.Reason)
		}
	}

	out, err := callModeBoundary(t, root)
	if err != nil {
		t.Fatalf("framework builtin 不应报错: %v", err)
	}
	text := string(out)
	for _, want := range []string{`"mode":"framework"`, `"status":"skipped"`, `"skipped":true`, `"ok":true`} {
		if !strings.Contains(text, want) {
			t.Errorf("framework 输出缺少 %s: %s", want, text)
		}
	}
}

func TestDevelopmentModeNormalizationAndDefaults(t *testing.T) {
	cases := []struct {
		name       string
		projectRaw string
		embed      bool
		wantMode   string
		wantStatus string
		wantRules  []string
	}{
		{
			name:       "大小写空白规范化为 embedded",
			projectRaw: `{"schemaVersion":"twc/v1","name":"fixture","developmentMode":"  Embedded  "}`,
			embed:      true,
			wantMode:   ModeEmbedded,
			wantStatus: StatusOK,
			wantRules:  []string{RuleEmbedInternalImport, RuleEmbedConfig},
		},
		{
			name:       "大写 GOVERNANCE",
			projectRaw: `{"schemaVersion":"twc/v1","name":"fixture","developmentMode":"GOVERNANCE"}`,
			wantMode:   ModeGovernance,
			wantStatus: StatusOK,
		},
		{
			name:       "大小写空白规范化为 framework",
			projectRaw: `{"schemaVersion":"twc/v1","name":"fixture","developmentMode":" Framework "}`,
			wantMode:   ModeFramework,
			wantStatus: StatusSkipped,
		},
		{
			name:       "空字符串按 governance",
			projectRaw: `{"schemaVersion":"twc/v1","name":"fixture","developmentMode":""}`,
			wantMode:   ModeGovernance,
			wantStatus: StatusOK,
		},
		{
			name:       "null 按 governance",
			projectRaw: `{"schemaVersion":"twc/v1","name":"fixture","developmentMode":null}`,
			wantMode:   ModeGovernance,
			wantStatus: StatusOK,
		},
		{
			name:       "缺少字段按 governance，未知字段被宽松忽略",
			projectRaw: `{"schemaVersion":"twc/v1","name":"fixture","acceptance":["ok"],"futureField":{"x":1}}`,
			wantMode:   ModeGovernance,
			wantStatus: StatusOK,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFixtureFile(t, root, projectFileRel, tc.projectRaw)
			if tc.embed {
				writeFixtureFile(t, root, embedFileRel, validEmbedJSON)
			}
			rep := Check(root)
			if !rep.OK || rep.Mode != tc.wantMode || rep.Status != tc.wantStatus {
				t.Fatalf("模式规范化结果不符合预期: %+v", rep)
			}
			if len(rep.Violations) != 0 {
				t.Fatalf("不应产生违规: %s", formatViolations(rep.Violations))
			}
			if !equalStrings(rep.Rules, tc.wantRules) {
				t.Fatalf("rules=%v，期望 %v", rep.Rules, tc.wantRules)
			}
		})
	}
}

func TestInvalidDevelopmentModeAndProjectJSON(t *testing.T) {
	cases := []struct {
		name        string
		projectRaw  string
		wantRule    string
		wantMode    string
		wantMessage string
	}{
		{name: "非法字符串", projectRaw: `{"developmentMode":"fusion"}`, wantRule: RuleModeInvalid, wantMode: "fusion", wantMessage: "非法"},
		{name: "拼写错误不静默回退", projectRaw: `{"developmentMode":" embed "}`, wantRule: RuleModeInvalid, wantMode: "embed", wantMessage: "非法"},
		{name: "数字不是字符串", projectRaw: `{"developmentMode":123}`, wantRule: RuleModeInvalid, wantMessage: "必须是字符串"},
		{name: "布尔不是字符串", projectRaw: `{"developmentMode":true}`, wantRule: RuleModeInvalid, wantMessage: "必须是字符串"},
		{name: "数组不是字符串", projectRaw: `{"developmentMode":["embedded"]}`, wantRule: RuleModeInvalid, wantMessage: "必须是字符串"},
		{name: "JSON 语法错误", projectRaw: `{"developmentMode":`, wantRule: RuleProjectParse, wantMessage: "解析失败"},
		{name: "空文件", projectRaw: "", wantRule: RuleProjectParse, wantMessage: "为空"},
		{name: "顶层 null", projectRaw: "null", wantRule: RuleProjectParse, wantMessage: "顶层必须是 JSON 对象"},
		{name: "顶层数组", projectRaw: "[]", wantRule: RuleProjectParse, wantMessage: "顶层必须是 JSON 对象"},
		{name: "结尾多余内容", projectRaw: `{"developmentMode":"embedded"} {"x":1}`, wantRule: RuleProjectParse, wantMessage: "多余内容"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFixtureFile(t, root, projectFileRel, tc.projectRaw)

			rep := Check(root)
			if rep.OK || rep.Status != StatusFailed {
				t.Fatalf("非法 project.json 应失败，实际: %+v", rep)
			}
			if rep.Mode != tc.wantMode {
				t.Fatalf("mode=%q，期望 %q", rep.Mode, tc.wantMode)
			}
			if len(rep.Violations) == 0 || !hasViolation(rep.Violations, tc.wantRule, "project.json", tc.wantMessage) {
				t.Fatalf("缺少 %s/%s 违规: %s", tc.wantRule, tc.wantMessage, formatViolations(rep.Violations))
			}
			assertViolationsWellFormed(t, rep.Violations)

			out, err := callModeBoundary(t, root)
			if err == nil {
				t.Fatalf("builtin 应失败，实际成功输出: %s", out)
			}
			if out != nil {
				t.Errorf("失败时 builtin 不应返回 JSON 输出，实际: %s", out)
			}
			for _, want := range []string{tc.wantRule, "project.json", "修复"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("builtin 错误缺少 %q: %v", want, err)
				}
			}
		})
	}
}

func TestInvalidProjectRoot(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	rep := Check(missing)
	if rep.OK || rep.Status != StatusFailed || !strings.Contains(rep.Error, "读取项目根") {
		t.Fatalf("不存在的项目根应报运行错误: %+v", rep)
	}
	out, err := callModeBoundary(t, missing)
	if err == nil || out != nil || !strings.Contains(err.Error(), "读取项目根") {
		t.Fatalf("builtin 应报读取项目根错误: out=%s err=%v", out, err)
	}

	fileRoot := filepath.Join(t.TempDir(), "project-file")
	if werr := os.WriteFile(fileRoot, []byte("x"), 0o644); werr != nil {
		t.Fatal(werr)
	}
	rep = Check(fileRoot)
	if rep.OK || rep.Status != StatusFailed || !strings.Contains(rep.Error, "不是目录") {
		t.Fatalf("项目根为文件时应报错: %+v", rep)
	}
}

func TestRunModeBoundaryHelper(t *testing.T) {
	root := newProject(t, ModeGovernance)
	out, err := RunModeBoundary(root)
	if err != nil {
		t.Fatalf("RunModeBoundary 成功路径不应报错: %v", err)
	}
	var rep Report
	if uerr := json.Unmarshal(out, &rep); uerr != nil {
		t.Fatalf("RunModeBoundary 输出不是合法 JSON: %v", uerr)
	}
	if !rep.OK || rep.Mode != ModeGovernance || rep.Status != StatusOK {
		t.Fatalf("RunModeBoundary 摘要不符合预期: %+v", rep)
	}

	bad := newProject(t, ModeEmbedded)
	out, err = RunModeBoundary(bad)
	if err == nil || out != nil {
		t.Fatalf("embedded 缺 embed.json 时 RunModeBoundary 应失败: out=%s err=%v", out, err)
	}
	if !strings.Contains(err.Error(), RuleEmbedConfig) {
		t.Fatalf("RunModeBoundary 错误应含 EMBED-002: %v", err)
	}
}

func TestCheckContextCanceled(t *testing.T) {
	root := newProject(t, ModeEmbedded)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	rep := CheckContext(ctx, root)
	if rep.OK || rep.Status != StatusFailed || !strings.Contains(rep.Error, "取消") {
		t.Fatalf("已取消上下文应返回失败并说明取消: %+v", rep)
	}
	out, err := RunModeBoundaryContext(ctx, root)
	if err == nil || out != nil {
		t.Fatalf("已取消上下文 builtin 应失败: out=%s err=%v", out, err)
	}
}

func TestViolationString(t *testing.T) {
	v := Violation{
		RuleID:   RuleEmbedConfig,
		Severity: SeverityError,
		Path:     embedFileRel,
		Message:  "缺少 port",
		Fix:      "补充 port",
	}
	got := v.String()
	for _, want := range []string{"error", "EMBED-002", "truss.project/embed.json", "缺少 port", "修复：补充 port"} {
		if !strings.Contains(got, want) {
			t.Errorf("Violation.String() 缺少 %q: %s", want, got)
		}
	}
}
