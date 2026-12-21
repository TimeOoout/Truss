package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/workflow"
)

func TestDevnoteCheckAndIndex(t *testing.T) {
	root := t.TempDir()
	readme := "# .devnote\n\n## 索引（按时间）\n\n| 日期 | 编号 | 标题 | 状态 | 对应里程碑 |\n|---|---|---|---|---|\n\n## 什么时候不写这里\n\n- test\n"
	writeTestFile(t, filepath.Join(root, ".devnote", "README.md"), readme)
	valid := "# 0085 测试决策\n\n- 日期：2026-12-22\n- 状态：已定\n- 对应里程碑：M-test\n\n## 背景\n\n背景内容。\n\n## 备选方案\n\n方案 A / B。\n\n## 决策\n\n选 A。\n\n## 后果\n\n需要维护。\n"
	writeTestFile(t, filepath.Join(root, ".devnote", "0085-test.md"), valid)
	env := workflow.Env{ProjectRoot: root}
	tasks := builtinTasks()
	if _, err := tasks["devnote-check"](context.Background(), env); err != nil {
		t.Fatalf("valid devnote rejected: %v", err)
	}
	if _, err := tasks["devnote-index"](context.Background(), env); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".devnote", "README.md"))
	if !strings.Contains(string(raw), "[0085](0085-test.md)") || !strings.Contains(string(raw), "| 2026-12-22 | [0085]") {
		t.Fatalf("index not rebuilt: %s", raw)
	}
	bad := strings.Replace(valid, "## 后果", "## 没有后果", 1)
	writeTestFile(t, filepath.Join(root, ".devnote", "0086-bad.md"), strings.Replace(bad, "# 0085", "# 0086", 1))
	if _, err := tasks["devnote-check"](context.Background(), env); err == nil || !strings.Contains(err.Error(), "后果") {
		t.Fatalf("missing required section should fail: %v", err)
	}
}

func TestCRFormatCheckRequiresReadmeAndResult(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".codereview", "2026-12-22-01")
	writeTestFile(t, filepath.Join(dir, "README.md"), "# CR round\n\nfindings and notes.\n")
	writeTestFile(t, filepath.Join(dir, "RESULT.md"), "# 修复结果\n\nall fixed in this round.\n")
	env := workflow.Env{ProjectRoot: root}
	tasks := builtinTasks()
	if _, err := tasks["cr-format"](context.Background(), env); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "RESULT.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := tasks["cr-format"](context.Background(), env); err == nil || !strings.Contains(err.Error(), "RESULT.md") {
		t.Fatalf("missing RESULT.md should fail cr-format: %v", err)
	}
}

func TestRepositoryDevnotesPassFormatCheck(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".devnote", "README.md")); err != nil {
		t.Skip("not in repository checkout")
	}
	if _, err := builtinTasks()["devnote-check"](context.Background(), workflow.Env{ProjectRoot: root}); err != nil {
		t.Fatalf("repository devnotes do not pass devnote-check: %v", err)
	}
}
