// 本文件（godoc.go）：DOC-001 —— Go 导出符号缺 doc comment 的轻量扫描（go/parser，不做类型检查）。
//
// 覆盖范围：导出函数、导出方法（接收者类型也导出时）、导出类型、导出常量与变量。
// 豁免：_test.go、生成代码（`// Code generated ... DO NOT EDIT.`，用 ast.IsGenerated 判定）、
// 隐藏目录、vendor/node_modules/dist/goSDK、testdata/fixtures。
//
// truss: v2.7.12-alpha

package plugincheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const fixDocComment = "在声明前添加以符号名开头的 doc comment（// Foo ...），说明契约、边界、错误语义与副作用；生成代码在文件头加 `// Code generated ... DO NOT EDIT.` 可豁免"

// scanGoDocs 遍历项目内的 Go 文件并收集 DOC-001 warning。
//
// 解析失败的文件静默跳过：那属于编译问题，由 go test / go vet 报告，plugincheck 不重复处理。
func scanGoDocs(absRoot string, rep *Report) error {
	return filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if path != absRoot && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		// Go 工具链忽略 _ 或 . 开头的文件：它们不是项目 API。
		if strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("读取 %s 失败: %w", relPath(absRoot, path), err)
		}
		fset := token.NewFileSet()
		file, perr := parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)
		if perr != nil {
			return nil
		}
		rep.Stats.GoFiles++
		if ast.IsGenerated(file) {
			return nil
		}
		collectUndocumented(file, fset, relPath(absRoot, path), rep)
		return nil
	})
}

// collectUndocumented 扫描一个已解析文件里的顶层声明，报告缺少 doc comment 的导出符号。
func collectUndocumented(file *ast.File, fset *token.FileSet, rel string, rep *Report) {
	add := func(pos token.Pos, message string) {
		rep.Violations = append(rep.Violations, Violation{
			RuleID:   RuleDocComment,
			Severity: SeverityWarning,
			Path:     fmt.Sprintf("%s:%d", rel, fset.Position(pos).Line),
			Message:  message,
			Fix:      fixDocComment,
		})
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if !ast.IsExported(d.Name.Name) {
				continue
			}
			if d.Recv != nil {
				recv := receiverTypeName(d.Recv)
				// 未导出接收者上的方法不属于公开契约（外部无法命名该类型）。
				if recv == "" || !ast.IsExported(recv) {
					continue
				}
				if d.Doc == nil {
					add(d.Pos(), fmt.Sprintf("导出方法 %s.%s 缺少 doc comment", recv, d.Name.Name))
				}
				continue
			}
			if d.Doc == nil {
				add(d.Pos(), fmt.Sprintf("导出函数 %s 缺少 doc comment", d.Name.Name))
			}
		case *ast.GenDecl:
			switch d.Tok {
			case token.TYPE:
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok || !ast.IsExported(ts.Name.Name) {
						continue
					}
					if docForSpec(ts.Doc, d.Doc, len(d.Specs)) == nil {
						add(ts.Pos(), fmt.Sprintf("导出类型 %s 缺少 doc comment", ts.Name.Name))
					}
				}
			case token.CONST, token.VAR:
				keyword := "常量"
				if d.Tok == token.VAR {
					keyword = "变量"
				}
				for _, spec := range d.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					var names []string
					for _, n := range vs.Names {
						if ast.IsExported(n.Name) {
							names = append(names, n.Name)
						}
					}
					if len(names) == 0 {
						continue
					}
					if docForSpec(vs.Doc, d.Doc, len(d.Specs)) == nil {
						add(vs.Pos(), fmt.Sprintf("导出%s %s 缺少 doc comment", keyword, strings.Join(names, "、")))
					}
				}
			}
		}
	}
}

// docForSpec 返回 spec 的有效 doc comment：单 spec 声明沿用 GenDecl 的注释（golint 约定），
// 多 spec 分组声明要求每个 spec 自带注释。
func docForSpec(specDoc, declDoc *ast.CommentGroup, specs int) *ast.CommentGroup {
	if specDoc != nil {
		return specDoc
	}
	if specs == 1 {
		return declDoc
	}
	return nil
}

// receiverTypeName 提取方法接收者的类型名（处理指针、泛型实例化括号）。
func receiverTypeName(recv *ast.FieldList) string {
	if recv == nil || len(recv.List) == 0 {
		return ""
	}
	expr := recv.List[0].Type
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.ParenExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		default:
			if id, ok := expr.(*ast.Ident); ok {
				return id.Name
			}
			return ""
		}
	}
}
