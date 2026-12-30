// 本文件（scan.go）：构建期 AST 扫描，产出 observed.capabilitiesUsed。
//
// 技术路线：递归遍历 .go 文件（跳过隐藏目录与 _test.go），按文件的 sdk 导入别名匹配调用；
// 空切片=扫过没有能力调用，nil=没扫（unverified）。
//
// truss: v2.7.9-alpha

package build

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// sdkImportPath 是 SDK 的导入路径；扫描时按实际别名匹配。
const sdkImportPath = "github.com/TimeOoout/truss/sdk"

// capabilityFns 是 SDK 函数到能力名的映射。
//
// 只覆盖会越过插件目录的函数：DataDir 只返回路径，不产生 IO。
var capabilityFns = map[string]string{
	"ReadFile":  "fs.read",
	"WriteFile": "fs.write",
	"OpenFile":  "fs.read",
	"Stat":      "fs.stat",
	"List":      "fs.list",
	"Call":      "plugin.call",
	"Publish":   "bus.publish",
	"Subscribe": "bus.subscribe",
}

// ScanCapabilities 扫描插件源码，返回实际用到的宿主能力（CR-067）。
//
// 存在的原因：`observed` 是"构建期看到的事实"，而构建期是**唯一能看到源码**的时机
// ——安装包里只有 manifest 与产物。不在这里扫，就永远补不回来。
//
// 递归遍历子目录：多文件插件经常把工具拆到 tools/ 之类的地方，
// 只扫顶层会漏掉它们（读源码的能力调用就查不出来）。
//
// 返回空切片表示"扫描了、没有能力调用"；返回 nil 表示"没扫描"（调用方应标 unverified）。
func ScanCapabilities(dir string) ([]string, error) {
	found := map[string]bool{}

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// 跳过隐藏目录（.git、.truss 等）：它们不是插件源码的一部分。
			if path != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		return scanFile(path, found, nil)
	})
	if err != nil {
		return nil, fmt.Errorf("build: 扫描源码失败: %w", err)
	}

	out := make([]string, 0, len(found))
	for c := range found {
		out = append(out, c)
	}
	sort.Strings(out)
	return out, nil
}

// scanFile 扫一个 .go 文件里对 SDK 能力的调用。
func scanFile(path string, found map[string]bool, refs map[string]bool) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return fmt.Errorf("build: 解析 %s 失败: %w", filepath.Base(path), err)
	}

	alias := sdkAlias(file)
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); !ok || id.Name != alias {
			return true
		}
		if cap, ok := capabilityFns[sel.Sel.Name]; ok {
			found[cap] = true
		}
		// sdk.Call(ctx, "target", ...) 的静态字符串目标记入 pluginRefs（G-004/G-005 证据）。
		if sel.Sel.Name == "Call" && refs != nil && len(call.Args) > 1 {
			if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if v, uerr := strconv.Unquote(lit.Value); uerr == nil && v != "" {
					refs[v] = true
				}
			}
		}
		return true
	})
	return nil
}

// sdkAlias 返回 SDK 在当前文件里的本地名字（未导入时给默认值）。
func sdkAlias(f *ast.File) string {
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || path != sdkImportPath {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return "sdk"
	}
	return "sdk"
}

// ScanPluginRefs 扫描 sdk.Call 的静态字符串目标，产出 observed.pluginRefs。
func ScanPluginRefs(dir string) ([]string, error) {
	found := map[string]bool{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if path != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		return scanFile(path, map[string]bool{}, found)
	})
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(found))
	for r := range found {
		out = append(out, r)
	}
	sort.Strings(out)
	return out, nil
}
