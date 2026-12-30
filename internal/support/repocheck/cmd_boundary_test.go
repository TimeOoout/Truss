// 本文件（cmd_boundary_test.go）：0112 slice 0 —— cmd/truss 的 import 边界与迁移债务基线。
//
// cmd/truss 只应做参数/IO/输出胶水；领域逻辑迁入 internal/* 服务层。
// 允许的包族固定，迁移期债务（当前为 internal/host）精确登记，切片完成后删除；
// 新增未登记的 internal 顶层包或直接依赖 adapters/httpapi 会失败。
//
// truss: v2.7.9-alpha

package repocheck

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var cmdTrussAllowedExact = map[string]bool{
	"internal/app":          true,
	"internal/adapters/mcp": true, // 仅 truss mcp 入口胶水
	"truss-plugins":         true,
	"templates":             true,
}

var cmdTrussAllowedPrefixes = []string{
	"internal/contract/",
	"internal/services/",
	"internal/storage/",
	"internal/platform/",
	"internal/support/",
	"twc/",
	"sdk/",
	"truss-plugins/",
	"templates/",
}

// cmdTrussBaselineDebt 是 slice 0 登记的迁移债务：只允许这些精确包暂时存在，
// 完成对应切片后必须从表中删除（见 .devnote/0112 的迁移切片）。
var cmdTrussBaselineDebt = map[string]string{
	"internal/host": "0112 slice 1/2 完成后移除：project_registry.go 下沉到 projectstore/projectcatalog",
}

func cmdTrussImportIssue(rel string, debt map[string]string) string {
	if rel == "internal/adapters/httpapi" {
		return "HTTP 入口只应由 internal/app 装配，cmd/truss 不得直接依赖"
	}
	if _, ok := debt[rel]; ok {
		return ""
	}
	if cmdTrussAllowedExact[rel] {
		return ""
	}
	for _, prefix := range cmdTrussAllowedPrefixes {
		if strings.HasPrefix(rel, prefix) {
			return ""
		}
	}
	return "不在 cmd/truss 允许的 import 边界内（internal/app、internal/adapters/mcp、internal/{contract,services,storage,platform,support}/*、twc/*、sdk/*、truss-plugins、templates；迁移债务仅限 cmdTrussBaselineDebt）"
}

func cmdTrussModuleImports(t *testing.T, root string) ([]string, map[string]bool) {
	t.Helper()
	dir := filepath.Join(root, "cmd", "truss")
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("cmd/truss/%s: %v", e.Name(), err)
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasPrefix(p, modulePath+"/") {
				seen[p] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, seen
}

func TestCmdTrussImportBoundary(t *testing.T) {
	root := repoRoot(t)
	imports, seen := cmdTrussModuleImports(t, root)
	for _, imp := range imports {
		rel := strings.TrimPrefix(imp, modulePath+"/")
		if issue := cmdTrussImportIssue(rel, cmdTrussBaselineDebt); issue != "" {
			t.Errorf("cmd/truss imports %s: %s", rel, issue)
		}
	}
	for debt, note := range cmdTrussBaselineDebt {
		if !seen[modulePath+"/"+debt] {
			t.Errorf("cmd/truss 已不再 import %s，请从 cmdTrussBaselineDebt 删除该项（%s）", debt, note)
		}
	}
}

func TestCmdTrussImportIssueTable(t *testing.T) {
	debt := map[string]string{"internal/host": "slice 1"}
	cases := []struct {
		rel  string
		debt map[string]string
		want string
	}{
		{"internal/app", nil, ""},
		{"internal/adapters/mcp", nil, ""},
		{"internal/adapters/httpapi", nil, "HTTP"},
		{"internal/host", debt, ""},
		{"internal/host", nil, "不在 cmd/truss"},
		{"internal/services/instanceregistry", nil, ""},
		{"internal/storage/projectstore", nil, ""},
		{"internal/contract/records", nil, ""},
		{"internal/support/contractdocs", nil, ""},
		{"internal/platform/datadir", nil, ""},
		{"twc/project", nil, ""},
		{"sdk/python", nil, ""},
		{"truss-plugins", nil, ""},
		{"templates", nil, ""},
		{"internal/unknown", nil, "不在 cmd/truss"},
		{"internal/adapters/other", nil, "不在 cmd/truss"},
	}
	for _, tc := range cases {
		got := cmdTrussImportIssue(tc.rel, tc.debt)
		if tc.want == "" && got != "" {
			t.Errorf("%s: want allowed, got %q", tc.rel, got)
		}
		if tc.want != "" && !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want contains %q", tc.rel, got, tc.want)
		}
	}
}
