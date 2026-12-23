// 本文件（wiring_test.go）：0093 重构接线门禁（RunDir、EnsureRunDir、Service 必填端口）。
//
// truss: v2.5.8-alpha

package repocheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

func parseProdFiles(t *testing.T, root string) map[string]*ast.File {
	t.Helper()
	out := map[string]*ast.File{}
	fset := token.NewFileSet()
	for _, path := range goFiles(t, root) {
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		rel, _ := filepath.Rel(root, path)
		out[filepath.ToSlash(rel)] = f
	}
	return out
}

// TestWorkflowRunCallSitesProvideRunDir enforces the 0093 explicit RunDir contract.
func TestWorkflowRunCallSitesProvideRunDir(t *testing.T) {
	root := repoRoot(t)
	for rel, f := range parseProdFiles(t, root) {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || id.Name != "workflow" || sel.Sel.Name != "Run" {
				return true
			}
			if len(call.Args) < 3 {
				t.Errorf("%s: workflow.Run 缺少 Options 参数", rel)
				return true
			}
			lit, ok := call.Args[2].(*ast.CompositeLit)
			if !ok {
				t.Errorf("%s: workflow.Run 的 Options 必须是字面量以便检查 RunDir", rel)
				return true
			}
			hasRunDir := false
			for _, elt := range lit.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.Ident)
				if ok && key.Name == "RunDir" {
					hasRunDir = true
				}
			}
			if !hasRunDir {
				t.Errorf("%s: workflow.Run 的 Options 必须显式设置 RunDir（0093/CR-355）", rel)
			}
			return true
		})
	}
}

func callParents(f *ast.File) map[ast.Node]ast.Node {
	parents := map[ast.Node]ast.Node{}
	var stack []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if len(stack) > 0 {
			parents[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
		return true
	})
	return parents
}

// TestEnsureRunDirResultUsed forbids creating a run directory and throwing the result away.
func TestEnsureRunDirResultUsed(t *testing.T) {
	root := repoRoot(t)
	for rel, f := range parseProdFiles(t, root) {
		parents := callParents(f)
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || id.Name != "runstore" || sel.Sel.Name != "EnsureRunDir" {
				return true
			}
			if _, discarded := parents[call].(*ast.ExprStmt); discarded {
				t.Errorf("%s: runstore.EnsureRunDir 返回值不可丢弃（0093/CR-355）", rel)
			}
			return true
		})
	}
}

// TestRunhostServiceHostWiring enforces required Service fields, Validate, and old fallback removal.
func TestRunhostServiceHostWiring(t *testing.T) {
	root := repoRoot(t)
	files := parseProdFiles(t, root)
	for rel, f := range files {
		if !strings.HasPrefix(rel, "twc/workflow/") && !strings.HasPrefix(rel, "internal/services/runhost/") {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "WorkspaceRoot" {
				t.Errorf("%s: 生产 workflow/runhost 不得重新引入 WorkspaceRoot 隐式落盘 fallback（0093）", rel)
			}
			return true
		})
	}

	hasValidate := false
	hasValidateCall := false
	for rel, f := range files {
		if !strings.HasPrefix(rel, "internal/services/runhost/") {
			continue
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if fn.Name.Name == "Validate" {
				hasValidate = true
			}
			if fn.Name.Name == "Run" {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Validate" {
						hasValidateCall = true
					}
					return true
				})
			}
		}
	}
	if !hasValidate || !hasValidateCall {
		t.Errorf("runhost.Service 必须有 Validate 且在 Run 启动前调用（0093）")
	}

	foundHostService := false
	for rel, f := range files {
		if !strings.HasPrefix(rel, "internal/app/") {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			sel, ok := lit.Type.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || id.Name != "runhost" || sel.Sel.Name != "Service" {
				return true
			}
			foundHostService = true
			keys := map[string]bool{}
			for _, elt := range lit.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					if key, ok := kv.Key.(*ast.Ident); ok {
						keys[key.Name] = true
					}
				}
			}
			if !keys["DataDir"] || !keys["Store"] {
				t.Errorf("%s: runhost.Service 宿主构造必须填写 DataDir 与 Store（0093）", rel)
			}
			return true
		})
	}
	if !foundHostService {
		t.Fatal("未找到 app 的 runhost.Service 宿主构造")
	}
}
