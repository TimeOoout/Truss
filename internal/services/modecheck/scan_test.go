// 本文件（scan_test.go）：glob/import 匹配、跳过目录、Truss import 分类与违规排序的边界测试。
//
// truss: v2.7.12-alpha
package modecheck

import (
	"reflect"
	"testing"
)

func TestMatchGlob(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"plugins/**", "plugins/a.go", true},
		{"plugins/**", "plugins/a/b.go", true},
		{"plugins/**", "pluginx/a.go", false},
		{"plugins/*", "plugins/a.go", true},
		{"plugins/*", "plugins/a/b.go", false},
		{"**/*.go", "main.go", true},
		{"**/*.go", "a/b/main.go", true},
		{"**/*.go", "a/b/main.txt", false},
		{"cmd/**/main.go", "cmd/main.go", true},
		{"cmd/**/main.go", "cmd/a/b/main.go", true},
		{"cmd/**/main.go", "cmd/a/b/other.go", false},
		{"c?d/main.go", "cmd/main.go", true},
		{"c?d/main.go", "cd/main.go", false},
		{`cmd\**`, "cmd/app/main.go", true},
		{"./cmd/**", "cmd/app/main.go", true},
		{"cmd//**", "cmd/app/main.go", true},
		{"cmd/**", `cmd\app\main.go`, true},
		{"../outside/**", "cmd/a.go", false},
		{"/abs/**", "abs/a.go", false},
		{"C:/abs/**", "abs/a.go", false},
		{"", "main.go", false},
	}
	for _, tc := range cases {
		if got := matchGlob(tc.pattern, tc.path); got != tc.want {
			t.Errorf("matchGlob(%q, %q)=%v，期望 %v", tc.pattern, tc.path, got, tc.want)
		}
	}
	if matchAnyGlob(nil, "main.go") {
		t.Error("空 patterns 不应命中")
	}
	if !matchAnyGlob([]string{"", "cmd/**"}, "cmd/main.go") {
		t.Error("空/非法模式应被忽略，合法模式仍应命中")
	}
}

func TestImportPathForbidden(t *testing.T) {
	cases := []struct {
		pattern    string
		importPath string
		want       bool
	}{
		{"github.com/TimeOoout/truss/internal", "github.com/TimeOoout/truss/internal", true},
		{"github.com/TimeOoout/truss/internal", "github.com/TimeOoout/truss/internal/host", true},
		{"github.com/TimeOoout/truss/internal", "github.com/TimeOoout/truss/internalx", false},
		{"github.com/TimeOoout/truss/internal/**", "github.com/TimeOoout/truss/internal", true},
		{"github.com/TimeOoout/truss/internal/**", "github.com/TimeOoout/truss/internal/host/sub", true},
		{"github.com/TimeOoout/truss/internal/**", "github.com/TimeOoout/truss/internals/x", false},
		{"github.com/TimeOoout/truss/*", "github.com/TimeOoout/truss/sdk", true},
		{"github.com/TimeOoout/truss/*", "github.com/TimeOoout/truss/sdk/sub", false},
		{"github.com/TimeOoout/truss/**", "github.com/TimeOoout/truss/twc/project", true},
		{"example.com/foo/", "example.com/foo", true},
		{"example.com/foo/", "example.com/foo/bar", true},
		{`example.com\forbidden\**`, "example.com/forbidden/x", true},
		{"example.com/f?o/x", "example.com/foo/x", true},
		{"", "example.com/foo", false},
		{"../x", "x", false},
		{"/abs", "abs/x", false},
	}
	for _, tc := range cases {
		if got := importPathForbidden(tc.pattern, tc.importPath); got != tc.want {
			t.Errorf("importPathForbidden(%q, %q)=%v，期望 %v", tc.pattern, tc.importPath, got, tc.want)
		}
	}
}

func TestExtractGoImportsFallback(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{name: "单行 import", src: "import \"example.com/x\"\n", want: []string{"example.com/x"}},
		{name: "别名 import", src: "import alias \"example.com/y\"\n", want: []string{"example.com/y"}},
		{name: "单行块内多路径", src: "import ( \"example.com/a\"; \"example.com/b\" )\n", want: []string{"example.com/a", "example.com/b"}},
		{name: "多行块 raw string 与注释", src: "package p\nimport (\n\t_ `example.com/c` // comment\n", want: []string{"example.com/c"}},
		{name: "普通代码不含 import", src: "package p\n\nconst s = \"example.com/not-import\"\n", want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := extractGoImports("broken.go", []byte(tc.src))
			var paths []string
			for _, imp := range got {
				paths = append(paths, imp.Path)
				if imp.Line <= 0 {
					t.Errorf("import %q 缺少行号", imp.Path)
				}
			}
			if !reflect.DeepEqual(paths, tc.want) {
				t.Fatalf("imports=%v，期望 %v", paths, tc.want)
			}
		})
	}
}

func TestTrussImportClassification(t *testing.T) {
	if !isTrussInternalImport("github.com/TimeOoout/truss/internal/host") {
		t.Error("internal 子包应识别为 Truss internal")
	}
	if !isTrussInternalImport("github.com/TimeOoout/truss/internal") {
		t.Error("internal 根包应识别为 Truss internal")
	}
	if isTrussInternalImport("github.com/TimeOoout/truss/internals/x") {
		t.Error("internals 不应误判为 internal")
	}
	if !isTrussModuleImport("github.com/TimeOoout/truss/sdk") {
		t.Error("公开 SDK 应识别为 Truss 模块 import")
	}
	if !isTrussModuleImport("github.com/TimeOoout/truss") {
		t.Error("模块根应识别为 Truss 模块 import")
	}
	if isTrussModuleImport("github.com/TimeOoout/trussx") {
		t.Error("trussx 不应误判为 Truss 模块 import")
	}
	if got := cleanImportPath(` github.com/TimeOoout/truss\sdk `); got != "github.com/TimeOoout/truss/sdk" {
		t.Errorf("cleanImportPath 结果=%q", got)
	}
}

func TestSkipScanDir(t *testing.T) {
	skip := []string{".git", ".truss", ".cache", ".goSDK", "_ignored", "vendor", "node_modules", "dist", "truss.project", "testdata"}
	for _, name := range skip {
		if !skipScanDir(name) {
			t.Errorf("skipScanDir(%q) 应为 true", name)
		}
	}
	for _, name := range []string{"cmd", "internal", "pkg", "plugins", "sdk", "host"} {
		if skipScanDir(name) {
			t.Errorf("skipScanDir(%q) 应为 false（不得漏扫源码）", name)
		}
	}
}

func TestDisplayPatternsAndUniqueStrings(t *testing.T) {
	got := displayPatterns([]string{`cmd\**`, "example.com/foo/", "../bad", "cmd/**"})
	want := []string{"cmd/**", "example.com/foo", "cmd/**"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("displayPatterns=%v，期望 %v", got, want)
	}
	if d := displayPattern("example.com/foo/"); d != "example.com/foo" {
		t.Errorf("displayPattern 末尾 / 未清理: %q", d)
	}
	if d := displayPattern("cmd\\**"); d != "cmd/**" {
		t.Errorf("displayPattern Windows 反斜杠未归一化: %q", d)
	}
	if d := displayPattern("../bad"); d != "../bad" {
		t.Errorf("非法模式应原样展示: %q", d)
	}
	if got := uniqueStrings([]string{"a", "b", "a", "c", "b"}); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("uniqueStrings=%v", got)
	}
	if uniqueStrings(nil) != nil {
		t.Error("uniqueStrings(nil) 应返回 nil")
	}
}

func TestSortViolationsOrdersAndDedupes(t *testing.T) {
	vs := []Violation{
		{RuleID: "GOV-002", Path: "b.go", Message: "m2"},
		{RuleID: "EMBED-002", Path: "truss.project/embed.json", Message: "m3"},
		{RuleID: "GOV-001", Path: "a.go", Message: "m1"},
		{RuleID: "GOV-001", Path: "a.go", Message: "m1"},
		{RuleID: "GOV-001", Path: "a.go", Message: "m0"},
	}
	got := sortViolations(vs)
	want := []string{"EMBED-002|truss.project/embed.json|m3", "GOV-001|a.go|m0", "GOV-001|a.go|m1", "GOV-002|b.go|m2"}
	if len(got) != len(want) {
		t.Fatalf("sortViolations 长度=%d，期望 %d: %+v", len(got), len(want), got)
	}
	for i, v := range got {
		if key := v.RuleID + "|" + v.Path + "|" + v.Message; key != want[i] {
			t.Errorf("sorted[%d]=%s，期望 %s", i, key, want[i])
		}
	}
	if sortViolations(nil) != nil {
		t.Error("sortViolations(nil) 应返回 nil")
	}
	// 输入切片不应被修改顺序。
	if vs[0].RuleID != "GOV-002" {
		t.Error("sortViolations 不应原地排序调用方切片")
	}
}
