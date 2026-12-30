// 本文件（docs_drift_test.go）：架构文档与已落地运行时事实的轻量漂移守卫。
//
// truss: v2.7.9-alpha

package repocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchitectureDocNoStaleWorkspaceClaims(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "architecture.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, stale := range []string{"首次启动自动创建", "默认工作区，与 .truss 同级"} {
		if strings.Contains(text, stale) {
			t.Errorf("docs/architecture.md 仍含过时表述 %q：0082 后 app 不发现/创建默认工作区", stale)
		}
	}
	if !strings.Contains(text, "app 不发现/创建默认工作区") {
		t.Error("docs/architecture.md 应明确 0082 后 app 不发现/创建默认工作区")
	}
}
