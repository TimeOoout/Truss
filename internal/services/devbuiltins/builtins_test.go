// 本文件（builtins_test.go）：devbuiltins doc-sync 内置任务集成测试。
//
// truss: v2.5.8-alpha
package devbuiltins

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/workflow"
)

func TestDocSyncBuiltin(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	fn := Builtins()["doc-sync"]
	if fn == nil {
		t.Fatal("doc-sync builtin 未注册")
	}
	out, err := fn(context.Background(), workflow.Env{ProjectRoot: root})
	if err != nil {
		t.Fatalf("doc-sync builtin 失败: %v", err)
	}
	if !strings.Contains(string(out), "\"ok\":true") {
		t.Fatalf("doc-sync 应返回 ok:true: %s", out)
	}
}
