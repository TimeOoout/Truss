// 本文件（paths_test.go）：Host 项目路径/ID 规范化独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCanonicalProjectRootAndID(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	gotRoot, gotPjDir, err := CanonicalProjectRoot(filepath.Join(root, "truss.project"))
	if err != nil || gotRoot != CanonicalProjectDir(root) || gotPjDir != CanonicalProjectDir(pjDir) {
		t.Fatalf("canonical root mismatch: root=%q pj=%q err=%v", gotRoot, gotPjDir, err)
	}
	if id := ProjectIDFor(pjDir); len(id) != 16 || id != ProjectIDFor(pjDir) {
		t.Fatalf("project id invalid: %q", id)
	}
	if got := ProjectRootFromTokenDir(pjDir); got != CanonicalProjectDir(root) {
		t.Fatalf("root from token dir = %q", got)
	}
}
