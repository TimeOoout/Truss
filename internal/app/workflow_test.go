// 本文件（workflow_test.go）：runProject 与 builtin 任务的集成测试（M21）。
//
// truss: v2.0.0-alpha

package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/registry"
	"github.com/TimeOoout/truss/internal/workflow"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestRunProjectBuiltinOnly 验证 runProject 能跑只含 builtin 节点的工作流（无需插件/运行时）。
func TestRunProjectBuiltinOnly(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)

	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflow.dag.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)

	res, err := st.runProject(context.Background(), proj)
	if err != nil {
		t.Fatalf("runProject: %v", err)
	}
	if res == nil {
		t.Fatal("应返回运行结果")
	}
}

// TestRunProjectActivationFails 验证项目引用的插件未安装时激活检查（P-018）会先失败。
func TestRunProjectActivationFails(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"],"plugins":{"github.com/timeooout/ghost":{"version":"1.0.0"}}}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflow.dag.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"x","plugin":"github.com/timeooout/ghost","tool":"T"}]}`)

	if _, err := st.runProject(context.Background(), proj); err == nil || !strings.Contains(err.Error(), "P-018") {
		t.Fatalf("缺插件应被 P-018 拦截，实际: %v", err)
	}
}

// TestDocSyncBuiltin 验证 doc-sync builtin 会在仓库根跑 repocheck 并成功返回。
func TestDocSyncBuiltin(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	fn := builtinTasks()["doc-sync"]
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
