// 本文件（domain_test.go）：goalservice 纯领域测试（项目 digest / 验收判定）。
//
// truss: v2.5.8-alpha

package goalservice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/workflow"
)

func TestProjectDigestChangesAndExcludesTruss(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	d1 := GoalProjectDigest(root)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	d2 := GoalProjectDigest(root)
	if d1 == d2 {
		t.Fatal("digest should change when project file changes")
	}
	if err := os.MkdirAll(filepath.Join(root, ".truss"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".truss", "state"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if d3 := GoalProjectDigest(root); d3 != d2 {
		t.Fatal(".truss should be excluded from project digest")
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
}
