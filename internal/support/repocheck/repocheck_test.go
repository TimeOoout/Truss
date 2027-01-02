// 本文件（repocheck_test.go）：把"文档里的约定"变成机器可判定的门禁。
//
// 背景（审计 2026-12-17 A2/A6/D7）：文件头完整性、文档版本一致性、包依赖方向
// 以前只写在 CONVENTIONS / architecture.md 里，没有任何执行点；换会话、换环境就会失守。
//
// 检查项：
//  1. 所有非测试 Go 文件都有 `// truss: vX` 文件头，且在 package 子句之前；
//  2. 含 //go:build 的文件必须把 build tag 放最前，空行后接头（审计 A2a 的规则缺口）；
//  3. 文档头的「对应版本」存在且是合法版本号（*不*要求等于 ROADMAP 当前版本——
//     它记录的是最后实质编辑 / 核对这个文件的版本，见 ROADMAP §0.1）；
//  4. README 的包结构列全 internal 下所有包（审计 A4）；
//  5. docs/architecture.md 的依赖表与代码实际 import 一致（审计 A3）；
//  6. 仓库自己的 truss.project/ 通过 project check（TWC L1 自举）；
//  7. 仓库自己的 truss.workspace/ 通过 workspace check（含引用项目级联检查）。
//
// 运行：`go test ./internal/support/repocheck`（也包含在 `go test ./...` 中）。
//
// truss: v2.7.11-alpha

package repocheck

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
	"github.com/TimeOoout/truss/twc/workspace"
)

const modulePath = "github.com/TimeOoout/truss"

// repoRoot 从当前目录向上找 go.mod。
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("找不到仓库根目录（go.mod）")
		}
		dir = parent
	}
}

// skipDir 判断遍历时是否跳过。
func skipDir(name string) bool {
	switch name {
	case ".git", ".goSDK", ".cache", ".temp", ".truss", "dist", ".toolchain", "bin":
		return true
	}
	return strings.HasPrefix(name, ".") && name != "."
}

// goFiles 列出仓库里所有非测试 .go 文件（跳过隐藏目录与构建产物）。
func goFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".go") && !strings.HasSuffix(d.Name(), "_test.go") {
			out = append(out, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// normalizeCRLF 让仓库门禁的文本正则不受 Windows checkout 的 CRLF 影响。
func normalizeCRLF(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

var headerRE = regexp.MustCompile(`(?m)^// truss: v[0-9]+\.[0-9]+\.[0-9]+-(alpha|beta(\.\d+)?|rc(\.\d+)?|release)$`)

// TestFileHeaders 检查文件头与 build tag 顺序。
func TestFileHeaders(t *testing.T) {
	root := repoRoot(t)
	for _, path := range goFiles(t, root) {
		rel, _ := filepath.Rel(root, path)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := normalizeCRLF(string(raw))

		pkgIdx := regexp.MustCompile(`(?m)^package `).FindStringIndex(text)
		if pkgIdx == nil {
			t.Errorf("%s: 找不到 package 子句", rel)
			continue
		}
		headerIdx := headerRE.FindStringIndex(text)
		if headerIdx == nil {
			t.Errorf("%s: 缺少 `// truss: vX` 文件头", rel)
			continue
		}
		if headerIdx[0] > pkgIdx[0] {
			t.Errorf("%s: 文件头必须在 package 子句之前", rel)
		}

		if strings.HasPrefix(text, "//go:build") {
			// 审计 A2a：build tag 必须第一行，空行后接头。
			lines := strings.Split(text, "\n")
			if !strings.HasPrefix(lines[0], "//go:build ") {
				t.Errorf("%s: build tag 必须在第一行", rel)
			}
			if len(lines) < 3 || strings.TrimSpace(lines[1]) != "" {
				t.Errorf("%s: build tag 后需要一个空行再接头", rel)
			}
			if headerIdx[0] < len(lines[0])+2 {
				t.Errorf("%s: 文件头必须在 build tag 之后", rel)
			}
		}
	}
}

// TestDocsVersion 检查仓库入口文档与 docs/ 下所有 Markdown 都有合法的「对应版本」头。
// 版本号记录最后实质编辑 / 核对版本，不要求等于当前版本（ROADMAP §0.1）。
func TestDocsVersion(t *testing.T) {
	root := repoRoot(t)
	re := regexp.MustCompile(`(?m)^>\s*对应版本：\s*` + "`?" + `(v[0-9]+\.[0-9]+\.[0-9]+[-a-zA-Z0-9.]*)`)
	docs, err := os.ReadDir(filepath.Join(root, "docs"))
	if err != nil {
		t.Fatal(err)
	}
	rels := []string{"README.md", "CONVENTIONS.md"}
	for _, e := range docs {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			rels = append(rels, filepath.ToSlash(filepath.Join("docs", e.Name())))
		}
	}
	for _, rel := range rels {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		lines := strings.Split(normalizeCRLF(string(raw)), "\n")
		if len(lines) > 20 {
			lines = lines[:20]
		}
		if re.FindStringSubmatch(strings.Join(lines, "\n")) == nil {
			t.Errorf("%s: 前 20 行缺少「> 对应版本：v...」或版本号非法", rel)
		}
	}
}

// TestReadmePackages 检查 README 的包结构列全了 internal 下的包。
func TestReadmePackages(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := normalizeCRLF(string(raw))
	start := strings.Index(text, "## 结构")
	if start < 0 {
		t.Fatal("README 缺少「## 结构」")
	}
	rest := text[start:]
	end := strings.Index(rest[len("## 结构"):], "\n## ")
	if end < 0 {
		t.Fatal("README 的「## 结构」小节没有结束标记")
	}
	section := rest[:len("## 结构")+end]

	for _, pkg := range goPackageDirs(t, root, "internal") {
		if !strings.Contains(section, pkg+"/") {
			t.Errorf("README 包结构缺少 %s", pkg)
		}
	}
	for _, pkg := range goPackageDirs(t, root, "twc") {
		if !strings.Contains(section, pkg+"/") {
			t.Errorf("README 包结构缺少 %s", pkg)
		}
	}
}

// goPackageDirs 返回 top 下含 Go 文件的包目录（相对仓库根的斜杠路径）。
func goPackageDirs(t *testing.T, root, top string) []string {
	t.Helper()
	seen := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		rel, rerr := filepath.Rel(root, filepath.Dir(path))
		if rerr != nil {
			return rerr
		}
		seen[filepath.ToSlash(rel)] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(seen))
	for pkg := range seen {
		out = append(out, pkg)
	}
	sort.Strings(out)
	return out
}

// actualDeps 返回包路径（internal/x、twc/x 或 sdk）实际 import 的内包短名集合。
// internal 下的包用短名；twc 下的包用 "twc/<name>"（避免与 internal 短名混淆）；sdk 视作顶层包。
func actualDeps(t *testing.T, root, pkgPath string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	dir := filepath.Join(root, filepath.FromSlash(pkgPath))
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		for _, imp := range f.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasPrefix(path, modulePath+"/internal/") {
				out[strings.TrimPrefix(path, modulePath+"/internal/")] = true
			} else if strings.HasPrefix(path, modulePath+"/twc/") {
				out[strings.TrimPrefix(path, modulePath+"/")] = true
			}
		}
	}
	return out
}

// TestArchitectureDeps 检查 docs/architecture.md 的依赖表与代码一致（含 core 的 twc 包）。
func TestArchitectureDeps(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "docs/architecture.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := normalizeCRLF(string(raw))
	sec := strings.Index(text, "## 3. 包结构")
	if sec < 0 {
		t.Fatal("architecture.md 缺少「## 3. 包结构」")
	}
	rest := text[sec:]
	next := strings.Index(rest[len("## 3. 包结构"):], "\n## ")
	if next < 0 {
		t.Fatal("architecture.md 包结构小节没有结束标记")
	}
	section := rest[:len("## 3. 包结构")+next]

	rowRE := regexp.MustCompile("(?m)^\\| `(internal/[a-z0-9/]+|twc/[a-z0-9/]+|sdk)`(?:（公开）)? \\|[^|]*\\| ([^|]+) \\|\\s*$")
	rows := rowRE.FindAllStringSubmatch(section, -1)
	if len(rows) < 10 {
		t.Fatalf("architecture.md 依赖表解析到的行太少：%d", len(rows))
	}
	seen := map[string]bool{}
	for _, m := range rows {
		pkgPath, depsCell := m[1], strings.TrimSpace(m[2])
		seen[pkgPath] = true

		want := map[string]bool{}
		for _, tok := range strings.Split(depsCell, ",") {
			tok = strings.TrimSpace(tok)
			if tok == "" || tok == "标准库" {
				continue
			}
			want[tok] = true
		}
		got := actualDeps(t, root, pkgPath)

		for dep := range want {
			if !got[dep] {
				t.Errorf("architecture.md: %s 写了依赖 %s，代码里没有 import", pkgPath, dep)
			}
		}
		for dep := range got {
			if !want[dep] {
				t.Errorf("architecture.md: %s 实际 import 了 %s，但依赖表没写", pkgPath, dep)
			}
		}
	}

	for _, pkgPath := range goPackageDirs(t, root, "internal") {
		if !seen[pkgPath] {
			t.Errorf("architecture.md 依赖表缺少 %s", pkgPath)
		}
	}
	for _, pkgPath := range goPackageDirs(t, root, "twc") {
		if !seen[pkgPath] {
			t.Errorf("architecture.md 依赖表缺少 %s", pkgPath)
		}
	}
	if !seen["sdk"] {
		t.Error("architecture.md 依赖表缺少 sdk")
	}
}

// TestRepoProjectSpec 用仓库自己的 truss.project/ 做 TWC L1 自举检查。
func TestRepoProjectSpec(t *testing.T) {
	root := repoRoot(t)
	dir, err := project.FindProjectRoot(root)
	if err != nil {
		t.Fatalf("找不到仓库的 truss.project: %v", err)
	}
	if rep := project.CheckProjectDir(dir); !rep.OK {
		t.Fatalf("仓库自身的 truss.project 检查失败: %v", rep.Violations)
	}
}

// TestRepoWorkspaceSpec 用仓库自己的 truss.workspace/ 做工作区自举检查。
func TestRepoWorkspaceSpec(t *testing.T) {
	root := repoRoot(t)
	dir, err := workspace.FindWorkspaceRoot(root)
	if err != nil {
		t.Fatalf("找不到仓库的 truss.workspace: %v", err)
	}
	if rep := workspace.CheckDir(dir); !rep.OK {
		t.Fatalf("仓库自身的 truss.workspace 检查失败: %v", rep.Violations)
	}
}
