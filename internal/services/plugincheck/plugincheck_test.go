// 本文件（plugincheck_test.go）：plugincheck 的 SCHEMA-001/DOC/SIZE 规则与 plugin-check builtin 测试。
// SCHEMA-002（项目级 config 覆盖值类型）的用例在 config_test.go。
//
// truss: v2.7.12-alpha

package plugincheck

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/workflow"
)

const validDemoManifest = `{
  "name": "demo",
  "version": "1.0.0",
  "publisher": "local",
  "tools": [
    {
      "name": "echo",
      "description": "Echo the message back to the caller",
      "inputSchema": {
        "type": "object",
        "properties": {
          "message": {"type": "string", "description": "Text to echo"}
        },
        "required": ["message"]
      },
      "outputSchema": {"type": "object"}
    }
  ]
}`

func writeFixture(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func violationPaths(rep Report, rule string) map[string]Violation {
	out := map[string]Violation{}
	for _, v := range rep.Violations {
		if v.RuleID == rule {
			out[v.Path] = v
		}
	}
	return out
}

func requireViolation(t *testing.T, rep Report, rule, pathPart, msgPart string) Violation {
	t.Helper()
	for _, v := range rep.Violations {
		if v.RuleID != rule {
			continue
		}
		if strings.Contains(v.Path, pathPart) && strings.Contains(v.Message, msgPart) {
			if v.Fix == "" {
				t.Errorf("%s 违规应带修复建议: %s", rule, v.String())
			}
			return v
		}
	}
	t.Errorf("缺少违规: rule=%s path~%q message~%q; 实际=%v", rule, pathPart, msgPart, rep.Violations)
	return Violation{}
}

func TestFirstPartyPluginManifestsPassSchema(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Check(root)
	if err != nil {
		t.Fatalf("Check(repo root): %v", err)
	}
	if rep.Stats.Manifests < 3 {
		t.Fatalf("应至少扫描到 3 个第一方 plugin.json，实际 %d", rep.Stats.Manifests)
	}
	for _, v := range rep.Violations {
		if v.RuleID != RuleSchema && v.RuleID != RuleConfigOverride {
			continue
		}
		if strings.HasPrefix(v.Path, "truss-plugins/") || strings.HasPrefix(v.Path, "plugins/") {
			t.Errorf("仓库内 plugin.json 不应有 schema 违规: %s", v.String())
		}
	}
}

func TestSchema001ToolDescriptionAndSchemaShape(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "truss-plugins/demo/plugin.json", `{
  "name": "demo",
  "tools": [
    {
      "name": "node-desc",
      "inputSchema": {"type": "array"},
      "outputSchema": {"type": "object"}
    },
    {
      "name": "string-schema",
      "description": "has schemas of the wrong kind",
      "inputSchema": "not-an-object",
      "outputSchema": {"properties": {}}
    },
    {
      "name": "ok",
      "description": "fully valid",
      "inputSchema": {"type": "object"},
      "outputSchema": {"type": "object"}
    }
  ]
}`)
	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep.OK {
		t.Fatal("存在 SCHEMA-001 error 时 Report.OK 应为 false")
	}
	file := "truss-plugins/demo/plugin.json"
	requireViolation(t, rep, RuleSchema, file+"#tools[0].description", "node-desc")
	requireViolation(t, rep, RuleSchema, file+"#tools[0].inputSchema.type", "object")
	requireViolation(t, rep, RuleSchema, file+"#tools[1].inputSchema", "JSON object")
	requireViolation(t, rep, RuleSchema, file+"#tools[1].outputSchema.type", "object")
	for _, v := range rep.Violations {
		if strings.Contains(v.Path, "tools[2]") {
			t.Errorf("合法工具不应报违规: %s", v.String())
		}
		if v.Severity != SeverityError {
			t.Errorf("SCHEMA 违规应为 error: %s", v.String())
		}
	}
}

func TestSchema001PropertyDescriptionsRequiredAndTypes(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "truss-plugins/demo/plugin.json", `{
  "tools": [
    {
      "name": "configure",
      "description": "has schema field problems",
      "inputSchema": {
        "type": "object",
        "properties": {
          "target": {"type": "string"},
          "mode": {"type": "text", "description": "bad type"},
          "count": {"description": "missing type"},
          "nested": {
            "type": "object",
            "description": "nested object",
            "properties": {
              "inner": {"type": "string"}
            }
          }
        },
        "required": ["target", "ghost"]
      },
      "outputSchema": {
        "type": "object",
        "properties": {"ok": {"type": "boolean"}},
        "required": ["ok"]
      }
    }
  ]
}`)
	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	file := "truss-plugins/demo/plugin.json"
	requireViolation(t, rep, RuleSchema, file+"#tools[0].inputSchema.properties.target.description", "target")
	requireViolation(t, rep, RuleSchema, file+"#tools[0].inputSchema.properties.mode.type", "text")
	requireViolation(t, rep, RuleSchema, file+"#tools[0].inputSchema.properties.count.type", "count")
	requireViolation(t, rep, RuleSchema, file+"#tools[0].inputSchema.properties.nested.properties.inner.description", "inner")
	requireViolation(t, rep, RuleSchema, file+"#tools[0].inputSchema.required", "ghost")
	requireViolation(t, rep, RuleSchema, file+"#tools[0].outputSchema.properties.ok.description", "ok")

	for _, v := range rep.Violations {
		if v.RuleID != RuleSchema {
			continue
		}
		for _, good := range []string{
			"properties.target.type", "properties.mode.description",
			"properties.nested.description", "properties.nested.type",
			"outputSchema.properties.ok.type",
		} {
			if strings.Contains(v.Path, good) && !strings.Contains(good, "required") {
				t.Errorf("已合规的字段不应报违规: %s", v.String())
			}
		}
	}
	if len(rep.Errors()) != 6 {
		t.Errorf("应恰好 6 个 SCHEMA-001 error，实际 %d: %v", len(rep.Errors()), rep.Violations)
	}
}

func TestSchema001PropertiesAndRequiredShapes(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "truss-plugins/demo/plugin.json", `{
  "tools": [
    {"name": "a", "description": "d", "inputSchema": {"type": "object", "properties": ["x"]}, "outputSchema": {"type": "object"}},
    {"name": "b", "description": "d", "inputSchema": {"type": "object", "required": "x"}, "outputSchema": {"type": "object"}},
    {"name": "c", "description": "d", "inputSchema": {"type": "object", "required": ["x"]}, "outputSchema": {"type": "object"}},
    {"name": "d", "description": "d", "inputSchema": {"type": "object", "properties": {"x": "not-an-object"}}, "outputSchema": {"type": "object"}},
    {"name": "e", "description": "d", "inputSchema": {"type": "object", "properties": {"x": {"type": "string", "description": "ok"}}, "required": ["x"]}, "outputSchema": {"type": "object"}}
  ]
}`)
	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	file := "truss-plugins/demo/plugin.json"
	requireViolation(t, rep, RuleSchema, file+"#tools[0].inputSchema.properties", "properties 必须是 JSON object")
	requireViolation(t, rep, RuleSchema, file+"#tools[1].inputSchema.required", "required 必须是字符串数组")
	requireViolation(t, rep, RuleSchema, file+"#tools[2].inputSchema.required", `"x"`)
	requireViolation(t, rep, RuleSchema, file+"#tools[3].inputSchema.properties.x", "JSON object")
	for _, v := range rep.Violations {
		if strings.Contains(v.Path, "tools[4]") {
			t.Errorf("合法 schema 不应报违规: %s", v.String())
		}
	}
	if len(rep.Errors()) != 4 {
		t.Errorf("应恰好 4 个 SCHEMA-001 error，实际 %d: %v", len(rep.Errors()), rep.Violations)
	}
}

func TestSchema001ManifestParseToolsShapeAndBOM(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		path string
	}{
		{"bad json", `{not json`, "truss-plugins/demo/plugin.json"},
		{"top-level array", `[]`, "truss-plugins/demo/plugin.json"},
		{"tools object", `{"tools": {}}`, "truss-plugins/demo/plugin.json#tools"},
		{"tool scalar", `{"tools": ["x"]}`, "truss-plugins/demo/plugin.json#tools[0]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, "truss-plugins/demo/plugin.json", tc.raw)
			rep, err := Check(root)
			if err != nil {
				t.Fatal(err)
			}
			if rep.OK {
				t.Fatalf("非法清单应使 OK=false: %v", rep.Violations)
			}
			got := violationPaths(rep, RuleSchema)
			if _, ok := got[tc.path]; !ok {
				t.Fatalf("缺少路径 %q 的 SCHEMA-001 违规，实际 %v", tc.path, rep.Violations)
			}
			if rep.Stats.Manifests != 1 {
				t.Fatalf("Manifests=%d, want 1", rep.Stats.Manifests)
			}
		})
	}

	// build 容忍 UTF-8 BOM，schema 检查同样不能因 BOM 误报。
	root := t.TempDir()
	writeFixture(t, root, "truss-plugins/demo/plugin.json", "\xEF\xBB\xBF"+validDemoManifest)
	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || len(rep.Violations) != 0 {
		t.Fatalf("带 BOM 的合法清单应通过: %v", rep.Violations)
	}
}

func TestCheckEmptyProjectAndMissingDirs(t *testing.T) {
	root := t.TempDir()
	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || len(rep.Violations) != 0 || rep.Stats.Manifests != 0 {
		t.Fatalf("空项目应无违规: %+v", rep)
	}
	if _, err := Check(filepath.Join(root, "does-not-exist")); err == nil {
		t.Fatal("不存在的根目录应返回 error")
	}
}

func TestManifestScanSkipsIgnoredDirs(t *testing.T) {
	root := t.TempDir()
	bad := `{"tools":[{"name":"bad"}]}`
	for _, rel := range []string{
		".truss/x/plugin.json",
		".cache/x/plugin.json",
		".git/x/plugin.json",
		".goSDK/x/plugin.json",
		"plugins/.truss/x/plugin.json",
		"plugins/vendor/x/plugin.json",
		"plugins/node_modules/x/plugin.json",
		"plugins/dist/x/plugin.json",
		"plugins/goSDK/x/plugin.json",
		"plugins/testdata/x/plugin.json",
		"plugins/site/x/plugin.json",
		"truss-plugins/.hidden/x/plugin.json",
		"truss-plugins/fixtures/x/plugin.json",
		"truss-plugins/__pycache__/x/plugin.json",
		"site/x/plugin.json",
	} {
		writeFixture(t, root, rel, bad)
	}
	writeFixture(t, root, "truss-plugins/ok/plugin.json", validDemoManifest)
	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK {
		t.Fatalf("忽略目录里的清单不应被检查: %v", rep.Violations)
	}
	if rep.Stats.Manifests != 1 {
		t.Fatalf("Manifests=%d, want 1: %v", rep.Stats.Manifests, rep.Violations)
	}
}

func TestCheckRootManifestAndConfiguredDirs(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "plugin.json", validDemoManifest)
	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK || rep.Stats.Manifests != 1 {
		t.Fatalf("根 plugin.json 应被扫描: %+v", rep)
	}

	writeFixture(t, root, "extra/x/plugin.json", `{"tools":[{"name":"bad"}]}`)
	rep, err = Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Stats.Manifests != 1 || !rep.OK {
		t.Fatalf("默认不应扫描 extra/: %+v", rep)
	}

	rep, err = CheckWithOptions(root, Options{PluginDirs: []string{"extra"}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Stats.Manifests != 2 || rep.OK {
		t.Fatalf("配置目录 extra/ 应被扫描并报错: %+v", rep)
	}
	requireViolation(t, rep, RuleSchema, "extra/x/plugin.json#tools[0].description", "bad")

	absExtra := filepath.Join(root, "extra")
	rep, err = CheckWithOptions(root, Options{PluginDirs: []string{absExtra, "extra"}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Stats.Manifests != 2 {
		t.Fatalf("重复配置的目录应去重: manifests=%d", rep.Stats.Manifests)
	}

	if _, err := CheckWithOptions(root, Options{PluginDirs: []string{"missing-dir"}}); err == nil {
		t.Fatal("显式配置但不存在的目录应返回 error")
	}
}

func TestDoc001ExportedSymbols(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "svc/good.go", `package svc

// Answer is the documented constant.
const Answer = 42

// Value is the documented variable.
var Value = 1

// First and Second are documented together.
var First, Second = 1, 2

// Grouped constants share the declaration-level doc comment.
const (
	GroupA = 1
	GroupB = 2
)

const (
	// PairDocA and PairDocB share the first-spec doc comment (common Go grouping style).
	PairDocA = 1
	PairDocB = 2
)

// Grouped types share the declaration-level doc comment.
type (
	GroupTypeA struct{}
	GroupTypeB struct{}
)

// Thing is a documented type.
type Thing struct{}

// Do is a documented method.
func (t *Thing) Do() {}

// Good is a documented function.
func Good() {}
`)
	writeFixture(t, root, "svc/bad.go", `package svc

func Missing() {}

type Bare int

const Loose = 1

var Global = 2

const (
	GroupBadA = 1
	GroupBadB = 2
)

func (t *Thing) NoDoc() {}

type hidden struct{}

func (hidden) ExportedMethod() {}
`)
	writeFixture(t, root, "svc/generated.go", `// Code generated by testgen. DO NOT EDIT.

package svc

func Generated() {}
`)
	writeFixture(t, root, "svc/bad_test.go", `package svc

func ExportedTestHelper() {}
`)
	writeFixture(t, root, "vendor/dep/dep.go", `package dep

func DepUndocumented() {}
`)
	writeFixture(t, root, ".hidden/hidden.go", `package hidden

func HiddenUndocumented() {}
`)
	writeFixture(t, root, "testdata/fixture.go", `package fixture

func FixtureUndocumented() {}
`)
	writeFixture(t, root, "fixtures/fixture.go", `package fixtures

func FixturesUndocumented() {}
`)
	writeFixture(t, root, "site/undoc.go", `package site

func SiteUndocumented() {}
`)

	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK {
		t.Fatalf("DOC-001 只是 warning，不应让 OK=false: %v", rep.Errors())
	}
	docs := violationPaths(rep, RuleDocComment)
	for _, want := range []string{"Missing", "Bare", "Loose", "Global", "GroupBadA", "GroupBadB", "NoDoc"} {
		found := false
		for path, v := range docs {
			if strings.HasPrefix(path, "svc/bad.go:") && strings.Contains(v.Message, want) {
				found = true
				if v.Severity != SeverityWarning {
					t.Errorf("DOC-001 应为 warning: %s", v.String())
				}
			}
		}
		if !found {
			t.Errorf("缺少 DOC-001 违规（符号 %s）: %v", want, rep.Violations)
		}
	}
	if len(docs) != 7 {
		t.Errorf("应恰好 7 条 DOC-001，实际 %d: %v", len(docs), rep.Violations)
	}
	for _, v := range rep.Violations {
		if v.RuleID != RuleDocComment {
			t.Errorf("该夹具只应产生 DOC-001: %s", v.String())
		}
		if strings.Contains(v.Message, "ExportedMethod") {
			t.Errorf("未导出接收者的方法不应要求 doc comment: %s", v.String())
		}
		for _, covered := range []string{"GroupA", "GroupB", "GroupTypeA", "GroupTypeB", "PairDocA", "PairDocB"} {
			if strings.Contains(v.Message, covered) && !strings.Contains(v.Message, "GroupBad") {
				t.Errorf("GenDecl 组级注释应覆盖组内符号 %s: %s", covered, v.String())
			}
		}
		if strings.Contains(v.Path, "good.go") || strings.Contains(v.Path, "generated.go") {
			t.Errorf("已注释/生成文件不应报 DOC-001: %s", v.String())
		}
	}
	if rep.Stats.GoFiles != 3 {
		t.Errorf("GoFiles=%d, want 3（good/bad/generated；测试、vendor、site、隐藏与夹具目录除外）", rep.Stats.GoFiles)
	}
}

func TestSize001ThresholdsAndExemptions(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "pkg/over_lines.go", "package pkg\n"+strings.Repeat("// filler\n", 800)) // 801 行
	writeFixture(t, root, "pkg/over_bytes.go", "package pkg\n"+strings.Repeat("// "+strings.Repeat("x", 96)+"\n", 400))
	writeFixture(t, root, "pkg/exact.go", "package pkg\n"+strings.Repeat("// line\n", 799)) // 恰好 800 行
	writeFixture(t, root, "pkg/long.py", strings.Repeat("# line\n", 900))
	writeFixture(t, root, "pkg/over_test.go", "package pkg\n"+strings.Repeat("// test\n", 805))
	writeFixture(t, root, "node_modules/big.js", strings.Repeat("// big\n", 900))
	writeFixture(t, root, ".hidden/big.py", strings.Repeat("# big\n", 900))
	writeFixture(t, root, "testdata/big.go", "package testdata\n"+strings.Repeat("// big\n", 900))
	writeFixture(t, root, "fixtures/big.ts", strings.Repeat("// big\n", 900))
	writeFixture(t, root, "site/assets/big.js", strings.Repeat("// big\n", 900))
	writeFixture(t, root, "pkg/app.min.js", strings.Repeat("// big\n", 900))
	writeFixture(t, root, "pkg/generated.go", "// Code generated by tool. DO NOT EDIT.\n\npackage pkg\n"+strings.Repeat("// big\n", 900))

	rep, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK {
		t.Fatalf("SIZE-001 只是 warning，不应让 OK=false: %v", rep.Errors())
	}
	sizes := violationPaths(rep, RuleFileSize)
	want := []string{"pkg/over_lines.go", "pkg/over_bytes.go", "pkg/long.py", "pkg/over_test.go"}
	for _, path := range want {
		if _, ok := sizes[path]; !ok {
			t.Errorf("缺少 SIZE-001 违规: %s; 实际 %v", path, rep.Violations)
		}
	}
	if len(sizes) != len(want) {
		t.Errorf("SIZE-001 数量=%d, want %d: %v", len(sizes), len(want), rep.Violations)
	}
	if _, ok := sizes["pkg/exact.go"]; ok {
		t.Error("恰好 800 行且小于 25KB 的文件不应报 SIZE-001")
	}
	for _, generated := range []string{"site/assets/big.js", "pkg/app.min.js", "pkg/generated.go"} {
		if _, ok := sizes[generated]; ok {
			t.Errorf("生成物 %s 不应报 SIZE-001", generated)
		}
	}
	for _, v := range sizes {
		if v.Severity != SeverityWarning || v.Fix == "" {
			t.Errorf("SIZE-001 应为带修复建议的 warning: %s", v.String())
		}
	}
	if !strings.Contains(sizes["pkg/over_lines.go"].Message, "801 行") {
		t.Errorf("行数违规消息应包含行数: %s", sizes["pkg/over_lines.go"].Message)
	}
	if !strings.Contains(sizes["pkg/over_bytes.go"].Message, "字节") {
		t.Errorf("字节违规消息应包含字节数: %s", sizes["pkg/over_bytes.go"].Message)
	}
	if rep.Stats.SourceFiles != 5 {
		t.Errorf("SourceFiles=%d, want 5（4 个违规 + exact.go；site、生成物、忽略目录与夹具除外）", rep.Stats.SourceFiles)
	}
}

func TestBuiltinsPluginCheckWarningsOnlySucceeds(t *testing.T) {
	fn := Builtins()["plugin-check"]
	if fn == nil {
		t.Fatal("Builtins() 必须包含 plugin-check")
	}
	root := t.TempDir()
	writeFixture(t, root, "truss-plugins/demo/plugin.json", validDemoManifest)
	writeFixture(t, root, "svc/undoc.go", "package svc\n\nfunc Exported() {}\n")

	raw, err := fn(context.Background(), workflow.Env{ProjectRoot: root})
	if err != nil {
		t.Fatalf("只有 warning 时 builtin 应成功: %v", err)
	}
	var out struct {
		OK       bool        `json:"ok"`
		Root     string      `json:"root"`
		Errors   []Violation `json:"errors"`
		Warnings []Violation `json:"warnings"`
		Stats    Stats       `json:"stats"`
	}
	if uerr := json.Unmarshal(raw, &out); uerr != nil {
		t.Fatalf("plugin-check 输出不是合法 JSON: %v: %s", uerr, raw)
	}
	if !out.OK {
		t.Error("warnings-only 输出 ok 应为 true")
	}
	if out.Root != filepath.ToSlash(root) {
		t.Errorf("root=%q, want %q", out.Root, filepath.ToSlash(root))
	}
	if len(out.Errors) != 0 {
		t.Errorf("errors 应为空: %v", out.Errors)
	}
	if len(out.Warnings) != 1 || out.Warnings[0].RuleID != RuleDocComment {
		t.Fatalf("warnings 应含 1 条 DOC-001: %v", out.Warnings)
	}
	if !strings.Contains(string(raw), `"warnings":[`) || !strings.Contains(string(raw), `"errors":[]`) {
		t.Errorf("成功输出应始终带 warnings/errors 数组: %s", raw)
	}
	if out.Stats.Manifests != 1 || out.Stats.GoFiles != 1 {
		t.Errorf("stats 不对: %+v", out.Stats)
	}

	// 全绿项目也应带空 warnings 数组。
	clean := t.TempDir()
	writeFixture(t, clean, "truss-plugins/demo/plugin.json", validDemoManifest)
	raw, err = fn(context.Background(), workflow.Env{ProjectRoot: clean})
	if err != nil {
		t.Fatalf("全绿 builtin 应成功: %v", err)
	}
	if !strings.Contains(string(raw), `"ok":true`) || !strings.Contains(string(raw), `"warnings":[]`) {
		t.Errorf("全绿输出的形状不对: %s", raw)
	}
}

func TestBuiltinsPluginCheckFailsWithAllErrors(t *testing.T) {
	fn := Builtins()["plugin-check"]
	root := t.TempDir()
	writeFixture(t, root, "truss-plugins/bad/plugin.json", `{
  "name": "bad",
  "publisher": "local",
  "config": {"port": {"type": "number", "description": "Listen port"}},
  "tools": [
    {"name": "a", "inputSchema": {"type": "object", "properties": {"x": {"type": "string"}}}, "outputSchema": {"type": "object"}},
    {"name": "b", "inputSchema": {"type": "object"}, "outputSchema": {"type": "object"}}
  ]
}`)
	writeFixture(t, root, "truss.project/project.json", `{
  "schemaVersion": "twc/v1",
  "plugins": {"local/bad": {"version": "1.0.0", "config": {"port": "8080"}}}
}`)
	writeFixture(t, root, "svc/undoc.go", "package svc\n\nfunc Exported() {}\n")

	_, err := fn(context.Background(), workflow.Env{ProjectRoot: root})
	if err == nil {
		t.Fatal("存在 SCHEMA error 时 builtin 必须失败")
	}
	msg := err.Error()
	for _, want := range []string{
		"plugin-check 失败",
		"SCHEMA-001",
		"SCHEMA-002",
		"truss-plugins/bad/plugin.json#tools[0].description",
		"truss-plugins/bad/plugin.json#tools[1].description",
		"truss-plugins/bad/plugin.json#tools[0].inputSchema.properties.x.description",
		"truss.project/project.json#plugins.local/bad.config.port",
		"修复:",
		"DOC-001", // warning 也随失败文本给出，便于一次修完
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("错误文本缺少 %q:\n%s", want, msg)
		}
	}

	// 根目录为空时给出明确错误，而不是静默通过。
	if _, emptyErr := fn(context.Background(), workflow.Env{}); emptyErr == nil || !strings.Contains(emptyErr.Error(), "ProjectRoot") {
		t.Errorf("空 ProjectRoot 应报可操作错误，实际 %v", emptyErr)
	}
}

func TestBuiltinsPluginCheckPluginDirsInput(t *testing.T) {
	fn := Builtins()["plugin-check"]
	root := t.TempDir()
	writeFixture(t, root, "extra/x/plugin.json", `{"tools":[{"name":"bad"}]}`)

	_, err := fn(context.Background(), workflow.Env{
		ProjectRoot: root,
		Inputs:      map[string]json.RawMessage{"pluginDirs": json.RawMessage(`["extra"]`)},
	})
	if err == nil || !strings.Contains(err.Error(), "extra/x/plugin.json#tools[0].description") {
		t.Fatalf("pluginDirs 输入应扩展扫描目录: %v", err)
	}

	_, err = fn(context.Background(), workflow.Env{
		ProjectRoot: root,
		Inputs:      map[string]json.RawMessage{"pluginDirs": json.RawMessage(`"extra"`)},
	})
	if err == nil || !strings.Contains(err.Error(), "pluginDirs 必须是字符串数组") {
		t.Fatalf("pluginDirs 类型错误应报可操作错误: %v", err)
	}

	_, err = fn(context.Background(), workflow.Env{
		ProjectRoot: root,
		Inputs:      map[string]json.RawMessage{"pluginDirs": json.RawMessage(`["missing"]`)},
	})
	if err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("缺失的配置目录应报错: %v", err)
	}
}
