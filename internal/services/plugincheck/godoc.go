// 本文件（godoc.go）：DOC-001 —— Go 导出符号缺 doc comment 的轻量扫描（go/parser，不做类型检查）。
//
// 覆盖范围：导出函数、导出方法（接收者类型也导出时）、导出类型、导出常量与变量。
// 分组声明（GenDecl）的组级 doc comment 覆盖组内全部 spec（如 DevelopmentMode* 常量组、guards 默认值组），
// 避免把 go doc 可见的组注释误报为缺失。
// 豁免：_test.go、生成代码（`// Code generated ... DO NOT EDIT.`，用 ast.IsGenerated 判定）、
// 隐藏目录、vendor/node_modules/dist/goSDK/site、testdata/fixtures。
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
			groupDoc := genDeclGroupDoc(d)
			switch d.Tok {
			case token.TYPE:
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok || !ast.IsExported(ts.Name.Name) {
						continue
					}
					if docForSpec(ts.Doc, groupDoc) == nil {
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
					if docForSpec(vs.Doc, groupDoc) == nil {
						add(vs.Pos(), fmt.Sprintf("导出%s %s 缺少 doc comment", keyword, strings.Join(names, "、")))
					}
				}
			}
		}
	}
}

// genDeclGroupDoc 返回分组声明的组级注释：GenDecl 自身注释优先（如 `// 开发模式取值...` 后的
// const 块）；否则若组内任一 spec 自带注释，也视为整组的说明——仓库常见写法是在组内首个常量/类型上
// 写组说明，例如 DefaultReviewMaxFiles/DefaultReviewMaxChangedLines 与
// BuiltinArchCheck/BuiltinDecisionGate/BuiltinReviewGate（CR-404）。
func genDeclGroupDoc(d *ast.GenDecl) *ast.CommentGroup {
	if d == nil {
		return nil
	}
	if d.Doc != nil && strings.TrimSpace(d.Doc.Text()) != "" {
		return d.Doc
	}
	for _, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.ValueSpec:
			if s.Doc != nil && strings.TrimSpace(s.Doc.Text()) != "" {
				return s.Doc
			}
		case *ast.TypeSpec:
			if s.Doc != nil && strings.TrimSpace(s.Doc.Text()) != "" {
				return s.Doc
			}
		}
	}
	return nil
}

// docForSpec 返回 spec 的有效 doc comment：spec 自带注释优先；否则沿用组级注释。
// 组级注释在 go doc 中覆盖整组（const/var/type 块），因此组内每个导出 spec 都视为已注释；
// 完全没有组注释也没有 spec 注释时返回 nil（CR-404）。
func docForSpec(specDoc, declDoc *ast.CommentGroup) *ast.CommentGroup {
	if specDoc != nil {
		return specDoc
	}
	return declDoc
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
