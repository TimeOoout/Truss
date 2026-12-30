// 本文件（projectcatalog_test.go）：离线项目摘要与项目 ID 参数解析的直接单测。
//
// truss: v2.7.9-alpha

package projectcatalog

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/storage/projectstore"
)

func TestOfflineSummariesAndResolveProjectIDArg(t *testing.T) {
	root := t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pjDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	id := projectstore.ProjectIDFor(pjDir)
	if err := projectstore.WriteProjectRegistration(data, id, "tok", root); err != nil {
		t.Fatal(err)
	}
	sums := OfflineSummaries(data)
	if len(sums) != 1 || sums[0].ID != id || !sums[0].Registered || !sums[0].HasToken || sums[0].Root != root || sums[0].PjDir != pjDir {
		t.Fatalf("OfflineSummaries=%+v", sums)
	}
	if got, err := ResolveProjectIDArg("project:" + id); err != nil || got != id {
		t.Fatalf("ResolveProjectIDArg(project:id)=%q,%v", got, err)
	}
	if got, err := ResolveProjectIDArg(id); err != nil || got != id {
		t.Fatalf("ResolveProjectIDArg(id)=%q,%v", got, err)
	}
	if _, err := ResolveProjectIDArg(""); err == nil {
		t.Fatal("empty arg should fail")
	}
	if _, err := ResolveProjectIDArg("project:xyz"); err == nil {
		t.Fatal("invalid project id should fail")
	}
}
