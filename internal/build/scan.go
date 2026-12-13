package build

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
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
}

// ScanCapabilities 扫描插件源码，返回实际用到的宿主能力（CR-067）。
//
// 存在的原因：`observed` 是"构建期看到的事实"，而构建期是**唯一能看到源码**的时机
// ——安装包里只有 manifest 与产物。不在这里扫，就永远补不回来。
//
// 返回空切片表示"扫描了、没有能力调用"；返回 nil 表示"没扫描"（调用方应标 unverified）。
func ScanCapabilities(dir string) ([]string, error) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("build: 扫描源码失败: %w", err)
	}

	found := map[string]bool{}
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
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
				return true
			})
		}
	}

	out := make([]string, 0, len(found))
	for c := range found {
		out = append(out, c)
	}
	sort.Strings(out)
	return out, nil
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
