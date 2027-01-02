// 本文件（embedded_test.go）：EMBED-001（宿主 import Truss internal）与 EMBED-002（embed.json v1）测试。
//
// truss: v2.7.12-alpha
package modecheck

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEmbeddedPassesWithValidConfig(t *testing.T) {
	root := newProject(t, ModeEmbedded)
	writeFixtureFile(t, root, embedFileRel, validEmbedJSON)
	writeFixtureFile(t, root, "main.go", goSource("fmt", "github.com/TimeOoout/truss/sdk"))
	writeFixtureFile(t, root, "host/adapter/run.go", goSource("github.com/TimeOoout/truss/sdk/runtime"))
	writeFixtureFile(t, root, "host/adapter/run_test.go", goSource("github.com/TimeOoout/truss/sdk"))
	// 非 framework 的插件 schema / 注释风格：embedded 不应强制检查。
	writeFixtureFile(t, root, "plugins/p/plugin.json", `{}`)
	writeFixtureFile(t, root, "internal/host/host.go", "package host\n\nfunc Handler() {}\n")

	rep := Check(root)
	if !rep.OK || rep.Status != StatusOK || rep.Mode != ModeEmbedded || rep.Skipped {
		t.Fatalf("embedded 合法项目应通过: %+v", rep)
	}
	if len(rep.Violations) != 0 {
		t.Fatalf("不应产生违规: %s", formatViolations(rep.Violations))
	}
	if !equalStrings(rep.Rules, []string{RuleEmbedInternalImport, RuleEmbedConfig}) {
		t.Fatalf("rules=%v", rep.Rules)
	}
	if rep.GoFiles != 4 || rep.Imports != 4 {
		t.Fatalf("扫描统计 GoFiles=%d Imports=%d，期望 4/4", rep.GoFiles, rep.Imports)
	}

	out, err := callModeBoundary(t, root)
	if err != nil {
		t.Fatalf("embedded 合法项目 builtin 不应报错: %v", err)
	}
	var got Report
	if uerr := json.Unmarshal(out, &got); uerr != nil {
		t.Fatalf("builtin 输出不是合法 JSON: %v\n%s", uerr, out)
	}
	if !got.OK || got.Mode != ModeEmbedded || got.Status != StatusOK {
		t.Fatalf("builtin 摘要不符合预期: %+v", got)
	}
	if !strings.Contains(string(out), `"goFiles":4`) || !strings.Contains(string(out), `"imports":4`) {
		t.Errorf("builtin 摘要缺少扫描统计: %s", out)
	}
}

func TestEmbeddedDetectsInternalImports(t *testing.T) {
	aliasSource := `package fixture

import trussInternal "github.com/TimeOoout/truss/internal/host"

var _ = trussInternal.X
`
	cases := []struct {
		name       string
		rel        string
		src        string
		wantImport string
	}{
		{
			name:       "顶层 main.go（与公开 import 并存）",
			rel:        "main.go",
			src:        goSource("fmt", "github.com/TimeOoout/truss/internal/host"),
			wantImport: "github.com/TimeOoout/truss/internal/host",
		},
		{
			name:       "嵌套路径（Windows 下仍输出 / 分隔路径）",
			rel:        "host/adapter/run.go",
			src:        goSource("github.com/TimeOoout/truss/internal/host"),
			wantImport: "github.com/TimeOoout/truss/internal/host",
		},
		{
			name:       "测试文件也属于宿主 Go 代码",
			rel:        "host/adapter/run_test.go",
			src:        goSource("github.com/TimeOoout/truss/internal/host"),
			wantImport: "github.com/TimeOoout/truss/internal/host",
		},
		{
			name:       "别名 import 同样命中",
			rel:        "cmd/tool/main.go",
			src:        aliasSource,
			wantImport: "github.com/TimeOoout/truss/internal/host",
		},
		{
			name:       "internal 根包同样命中",
			rel:        "main.go",
			src:        goSource("github.com/TimeOoout/truss/internal"),
			wantImport: "github.com/TimeOoout/truss/internal",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newProject(t, ModeEmbedded)
			writeFixtureFile(t, root, embedFileRel, validEmbedJSON)
			writeFixtureFile(t, root, tc.rel, tc.src)

			rep := Check(root)
			if rep.OK || rep.Status != StatusFailed || rep.Mode != ModeEmbedded {
				t.Fatalf("internal import 应导致失败: %+v", rep)
			}
			if len(rep.Violations) != 1 {
				t.Fatalf("应恰有 1 条 EMBED-001 违规，实际 %d: %s", len(rep.Violations), formatViolations(rep.Violations))
			}
			assertViolationsWellFormed(t, rep.Violations)
			v := rep.Violations[0]
			if v.RuleID != RuleEmbedInternalImport || v.Path != tc.rel {
				t.Fatalf("违规=%+v，期望 EMBED-001 路径 %q", v, tc.rel)
			}
			for _, want := range []string{tc.wantImport, "internal 边界", "第 "} {
				if !strings.Contains(v.Message, want) {
					t.Errorf("message 缺少 %q: %s", want, v.Message)
				}
			}

			out, err := callModeBoundary(t, root)
			if err == nil {
				t.Fatalf("builtin 应失败，实际输出: %s", out)
			}
			if out != nil {
				t.Errorf("失败时不应返回 JSON 输出: %s", out)
			}
			for _, want := range []string{"EMBED-001", tc.rel, tc.wantImport, "修复"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("builtin 错误缺少 %q: %v", want, err)
				}
			}
		})
	}
}

func TestEmbeddedParserIgnoresCommentsStringsAndNonGoFiles(t *testing.T) {
	root := newProject(t, ModeEmbedded)
	writeFixtureFile(t, root, embedFileRel, validEmbedJSON)
	writeFixtureFile(t, root, "main.go", `package fixture

// import _ "github.com/TimeOoout/truss/internal/host"
import _ "github.com/TimeOoout/truss/sdk"

const fake1 = "github.com/TimeOoout/truss/internal/host"
const fake2 = `+"`github.com/TimeOoout/truss/internal/other`"+`
const fake3 = "github.com/TimeOoout/truss/internal/"
`)
	writeFixtureFile(t, root, "notes.txt", "import \"github.com/TimeOoout/truss/internal/host\"\n")
	writeFixtureFile(t, root, "script.py", "import truss.internal\n")

	rep := Check(root)
	if !rep.OK || len(rep.Violations) != 0 {
		t.Fatalf("注释/字符串/非 Go 文件中的文本不应触发 EMBED-001: %+v\n%s", rep, formatViolations(rep.Violations))
	}
	if rep.GoFiles != 1 || rep.Imports != 1 {
		t.Fatalf("扫描统计 GoFiles=%d Imports=%d，期望 1/1", rep.GoFiles, rep.Imports)
	}
}

func TestEmbeddedMalformedGoFileFallsBackToImportScan(t *testing.T) {
	t.Run("语法损坏但含 internal import 仍命中 EMBED-001", func(t *testing.T) {
		root := newProject(t, ModeEmbedded)
		writeFixtureFile(t, root, embedFileRel, validEmbedJSON)
		// 缺少 package 行且 import 块未闭合：parser 失败，兜底逐行扫描仍应发现 internal import。
		writeFixtureFile(t, root, "broken.go", "import (\n\t_ \"github.com/TimeOoout/truss/internal/host\"\n")

		rep := Check(root)
		if rep.OK || rep.Status != StatusFailed {
			t.Fatalf("损坏文件中的 internal import 仍应被拦截: %+v", rep)
		}
		if rep.Error != "" {
			t.Fatalf("兜底扫描不应返回运行错误: %q", rep.Error)
		}
		if len(rep.Violations) != 1 || !hasViolation(rep.Violations, RuleEmbedInternalImport, "broken.go", "github.com/TimeOoout/truss/internal/host") {
			t.Fatalf("应报 EMBED-001 @ broken.go: %s", formatViolations(rep.Violations))
		}
		if !strings.Contains(rep.Violations[0].Message, "第 2 行") {
			t.Errorf("兜底扫描应给出 import 行号: %s", rep.Violations[0].Message)
		}
		out, err := callModeBoundary(t, root)
		if err == nil || out != nil || !strings.Contains(err.Error(), "EMBED-001") {
			t.Fatalf("builtin 应失败并含 EMBED-001: out=%s err=%v", out, err)
		}
	})
	t.Run("语法损坏但只有公开 import 时不误报、不因语法失败", func(t *testing.T) {
		root := newProject(t, ModeEmbedded)
		writeFixtureFile(t, root, embedFileRel, validEmbedJSON)
		writeFixtureFile(t, root, "broken.go", "package fixture\n\nimport (\n\t_ \"github.com/TimeOoout/truss/sdk\"\n")

		rep := Check(root)
		if !rep.OK || rep.Status != StatusOK || len(rep.Violations) != 0 {
			t.Fatalf("只有公开 import 的损坏文件不应触发 EMBED-001 或运行错误: %+v\n%s", rep, formatViolations(rep.Violations))
		}
	})
}

func TestEmbeddedSkipsHiddenVendorGeneratedDirs(t *testing.T) {
	root := newProject(t, ModeEmbedded)
	writeFixtureFile(t, root, embedFileRel, validEmbedJSON)
	writeFixtureFile(t, root, "main.go", goSource("fmt"))

	bad := goSource("github.com/TimeOoout/truss/internal/host")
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
		"_ignored_file.go",
		".hidden_file.go",
	} {
		writeFixtureFile(t, root, rel, bad)
	}

	rep := Check(root)
	if !rep.OK || len(rep.Violations) != 0 {
		t.Fatalf("被跳过目录/文件中的 import 不应触发 EMBED-001: %+v\n%s", rep, formatViolations(rep.Violations))
	}
	if rep.GoFiles != 1 || rep.Imports != 1 {
		t.Fatalf("只应扫描 main.go: GoFiles=%d Imports=%d", rep.GoFiles, rep.Imports)
	}
}

func TestEmbeddedEmbedConfigValidation(t *testing.T) {
	const base = `{"schemaVersion":"twc/v1","trussVersion":"v2.7.12-alpha","dataDir":"data","port":0}`
	cases := []struct {
		name         string
		content      string
		missing      bool
		wantOK       bool
		wantFrags    []string
		minViolation int
	}{
		{
			name:    "合法完整配置",
			content: validEmbedJSON,
			wantOK:  true,
		},
		{
			name:    "合法最小配置（省略 runtimeVariant 与 lifecycle）",
			content: base,
			wantOK:  true,
		},
		{
			name:    "空 runtimeVariant 等同默认 cli-only",
			content: `{"schemaVersion":"twc/v1","trussVersion":"v","runtimeVariant":"","dataDir":"data","port":0}`,
			wantOK:  true,
		},
		{
			name:    "full + 字符串 lifecycle + 最大端口",
			content: `{"schemaVersion":"twc/v1","trussVersion":"2.7.12","runtimeVariant":"full","dataDir":"./data","port":65535,"lifecycle":"manual"}`,
			wantOK:  true,
		},
		{
			name:    "空对象 lifecycle 合法",
			content: `{"schemaVersion":"twc/v1","trussVersion":"v","runtimeVariant":"full","dataDir":"d","port":8080,"lifecycle":{}}`,
			wantOK:  true,
		},
		{
			name:      "缺少 embed.json",
			missing:   true,
			wantFrags: []string{"缺少 truss.project/embed.json"},
		},
		{
			name:      "空文件",
			content:   "",
			wantFrags: []string{"为空"},
		},
		{
			name:      "仅空白",
			content:   "  \n\t",
			wantFrags: []string{"为空"},
		},
		{
			name:      "顶层 null",
			content:   "null",
			wantFrags: []string{"顶层必须是 JSON 对象"},
		},
		{
			name:      "顶层数组",
			content:   "[]",
			wantFrags: []string{"顶层必须是 JSON 对象"},
		},
		{
			name:      "JSON 语法错误",
			content:   "{",
			wantFrags: []string{"解析失败"},
		},
		{
			name:      "结尾多余内容",
			content:   base + ` {"extra":1}`,
			wantFrags: []string{"解析失败", "多余内容"},
		},
		{
			name:      "未知字段被严格拒绝",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"d","port":0,"workbench":true}`,
			wantFrags: []string{"解析失败", "unknown field"},
		},
		{
			name:      "缺少 schemaVersion",
			content:   `{"trussVersion":"v","dataDir":"d","port":0}`,
			wantFrags: []string{"schemaVersion"},
		},
		{
			name:      "schemaVersion 版本错误",
			content:   `{"schemaVersion":"twc/v2","trussVersion":"v","dataDir":"d","port":0}`,
			wantFrags: []string{"schemaVersion", "twc/v1"},
		},
		{
			name:      "schemaVersion 为 null",
			content:   `{"schemaVersion":null,"trussVersion":"v","dataDir":"d","port":0}`,
			wantFrags: []string{"schemaVersion", "null"},
		},
		{
			name:      "缺少 trussVersion",
			content:   `{"schemaVersion":"twc/v1","dataDir":"d","port":0}`,
			wantFrags: []string{"trussVersion"},
		},
		{
			name:      "trussVersion 为空",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"","dataDir":"d","port":0}`,
			wantFrags: []string{"trussVersion"},
		},
		{
			name:      "trussVersion 仅空白",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"   ","dataDir":"d","port":0}`,
			wantFrags: []string{"trussVersion"},
		},
		{
			name:      "trussVersion 为 null",
			content:   `{"schemaVersion":"twc/v1","trussVersion":null,"dataDir":"d","port":0}`,
			wantFrags: []string{"trussVersion", "null"},
		},
		{
			name:      "缺少 dataDir",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","port":0}`,
			wantFrags: []string{"dataDir"},
		},
		{
			name:      "dataDir 为空",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"  ","port":0}`,
			wantFrags: []string{"dataDir"},
		},
		{
			name:      "dataDir 为 null",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":null,"port":0}`,
			wantFrags: []string{"dataDir", "null"},
		},
		{
			name:      "runtimeVariant 非法",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","runtimeVariant":"wasm","dataDir":"d","port":0}`,
			wantFrags: []string{"runtimeVariant", "wasm"},
		},
		{
			name:      "runtimeVariant 大小写严格",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","runtimeVariant":"CLI-ONLY","dataDir":"d","port":0}`,
			wantFrags: []string{"runtimeVariant", "CLI-ONLY"},
		},
		{
			name:      "runtimeVariant 为 null",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","runtimeVariant":null,"dataDir":"d","port":0}`,
			wantFrags: []string{"runtimeVariant", "null"},
		},
		{
			name:      "缺少 port",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"d"}`,
			wantFrags: []string{"port", "缺少"},
		},
		{
			name:      "port 为负",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"d","port":-1}`,
			wantFrags: []string{"port", "-1"},
		},
		{
			name:      "port 超上限",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"d","port":65536}`,
			wantFrags: []string{"port", "65536"},
		},
		{
			name:      "port 为字符串（严格拒绝）",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"d","port":"8080"}`,
			wantFrags: []string{"解析失败", "port"},
		},
		{
			name:      "port 为小数",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"d","port":1.5}`,
			wantFrags: []string{"解析失败", "port"},
		},
		{
			name:      "port 为 null",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"d","port":null}`,
			wantFrags: []string{"port", "null"},
		},
		{
			name:      "lifecycle 非法数字",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"d","port":0,"lifecycle":7}`,
			wantFrags: []string{"lifecycle"},
		},
		{
			name:      "lifecycle 非法数组",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"d","port":0,"lifecycle":[]}`,
			wantFrags: []string{"lifecycle"},
		},
		{
			name:      "lifecycle 非法布尔",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"d","port":0,"lifecycle":false}`,
			wantFrags: []string{"lifecycle"},
		},
		{
			name:      "lifecycle 为 null",
			content:   `{"schemaVersion":"twc/v1","trussVersion":"v","dataDir":"d","port":0,"lifecycle":null}`,
			wantFrags: []string{"lifecycle", "null"},
		},
		{
			name:         "多个字段同时非法时一次报出",
			content:      `{"schemaVersion":"twc/v1","dataDir":"d","port":70000}`,
			wantFrags:    []string{"trussVersion", "port", "70000"},
			minViolation: 2,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := newProject(t, ModeEmbedded)
			if !tc.missing {
				writeFixtureFile(t, root, embedFileRel, tc.content)
			}
			rep := Check(root)
			if tc.wantOK {
				if !rep.OK || rep.Status != StatusOK || len(rep.Violations) != 0 {
					t.Fatalf("合法 embed.json 应通过: %+v\n%s", rep, formatViolations(rep.Violations))
				}
				if out, err := callModeBoundary(t, root); err != nil || len(out) == 0 {
					t.Fatalf("合法 embed.json builtin 应成功: out=%s err=%v", out, err)
				}
				return
			}

			if rep.OK || rep.Status != StatusFailed {
				t.Fatalf("非法 embed.json 应失败: %+v", rep)
			}
			if len(rep.Violations) == 0 {
				t.Fatalf("应产生 EMBED-002 违规; Error=%q", rep.Error)
			}
			if tc.minViolation > 0 && len(rep.Violations) < tc.minViolation {
				t.Fatalf("应至少产生 %d 条违规，实际 %d: %s", tc.minViolation, len(rep.Violations), formatViolations(rep.Violations))
			}
			assertViolationsWellFormed(t, rep.Violations)
			for _, v := range rep.Violations {
				if v.RuleID != RuleEmbedConfig || v.Path != embedFileRel {
					t.Errorf("违规应为 EMBED-002 @ %s，实际 %+v", embedFileRel, v)
				}
			}
			text := formatViolations(rep.Violations)
			for _, frag := range tc.wantFrags {
				if !strings.Contains(text, frag) {
					t.Errorf("违规说明缺少 %q:\n%s", frag, text)
				}
			}

			out, err := callModeBoundary(t, root)
			if err == nil {
				t.Fatalf("非法 embed.json builtin 应失败，实际输出: %s", out)
			}
			if out != nil {
				t.Errorf("失败时不应返回 JSON 输出: %s", out)
			}
			for _, want := range append([]string{"EMBED-002", embedFileRel, "修复"}, tc.wantFrags...) {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("builtin 错误缺少 %q: %v", want, err)
				}
			}
		})
	}
}
