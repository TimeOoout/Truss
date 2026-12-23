// 本文件（workflow_fix_test.go）：M25 fix builtin（gofmt）测试。
//
// truss: v2.1.1-alpha
package devbuiltins

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunGoFmtFix(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "a.go")
	if err := os.WriteFile(bad, []byte("package p\nfunc F(){println(\"x\")}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".hidden"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden", "b.go"), []byte("package p\nfunc G(){}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runGoFmtFix(context.Background(), dir)
	if err != nil {
		t.Fatalf("runGoFmtFix: %v", err)
	}
	if !strings.Contains(string(out), "a.go") {
		t.Fatalf("fix 输出应列出 a.go: %s", out)
	}
	got, _ := os.ReadFile(bad)
	if !strings.Contains(string(got), "func F() {") {
		t.Fatalf("a.go 未被 gofmt: %s", got)
	}
	hidden, _ := os.ReadFile(filepath.Join(dir, ".hidden", "b.go"))
	if strings.Contains(string(hidden), "func G() {") {
		t.Fatal("隐藏目录不应被 fix 修改")
	}
}
