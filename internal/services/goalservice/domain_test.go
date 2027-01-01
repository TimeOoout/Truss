// 本文件（domain_test.go）：goalservice 纯领域测试（项目 digest / 验收判定）。
//
// truss: v2.7.10-alpha

package goalservice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/workflow"
)

func digestOK(t *testing.T, root string) string {
	t.Helper()
	d, err := GoalProjectDigest(root)
	if err != nil {
		t.Fatalf("GoalProjectDigest(%q): %v", root, err)
	}
	return d
}

func TestProjectDigestChangesAndExcludesTruss(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	d1 := digestOK(t, root)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	d2 := digestOK(t, root)
	if d1 == d2 {
		t.Fatal("digest should change when project file changes")
	}
	for _, name := range []string{".truss", ".git", "runs", "shared"} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ignored"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := digestOK(t, root); got != d2 {
			t.Fatalf("root-level %s should be excluded from project digest", name)
		}
	}
	// 只排除项目根相对路径：嵌套同名目录（源码/文档中合法命名）必须进入摘要。
	for _, rel := range []string{
		filepath.Join("docs", "runs", "keep.txt"),
		filepath.Join("docs", "shared", "keep.txt"),
		filepath.Join("docs", ".git", "keep.txt"),
		filepath.Join("docs", ".truss", "keep.txt"),
	} {
		before := digestOK(t, root)
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("nested"), 0o644); err != nil {
			t.Fatal(err)
		}
		if after := digestOK(t, root); after == before {
			t.Fatalf("nested %s must not be excluded from project digest", rel)
		}
	}
}

func TestProjectDigestReturnsTraversalErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if got, err := GoalProjectDigest(missing); err == nil || got != "" {
		t.Fatalf("missing project root should fail, got %q err=%v", got, err)
	}
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := GoalProjectDigest(file); err == nil || got != "" {
		t.Fatalf("file project root should fail, got %q err=%v", got, err)
	}
}

func TestGoalAcceptanceError(t *testing.T) {
	rec := &runstore.Record{Result: &workflow.Result{Steps: []workflow.StepResult{
		{ID: "ok", Status: "ok"},
		{ID: "skipped", Status: "skipped"},
	}}}
	if got := GoalAcceptanceError(rec, []string{"ok"}); got != "" {
		t.Fatalf("ok acceptance got %q", got)
	}
	if got := GoalAcceptanceError(rec, []string{"skipped"}); !strings.Contains(got, "未通过") {
		t.Fatalf("skipped acceptance should fail: %q", got)
	}
	if got := GoalAcceptanceError(rec, []string{"missing"}); !strings.Contains(got, "未执行") {
		t.Fatalf("missing acceptance should fail: %q", got)
	}
	// CR-387：onFailure=skip 的失败节点保留 failed 状态，不能作为验收通过。
	rec.Result.Steps = append(rec.Result.Steps, workflow.StepResult{ID: "failed", Status: "failed", Error: "boom"})
	if got := GoalAcceptanceError(rec, []string{"failed"}); !strings.Contains(got, "未通过") || !strings.Contains(got, "failed") {
		t.Fatalf("failed acceptance should fail: %q", got)
	}
}
