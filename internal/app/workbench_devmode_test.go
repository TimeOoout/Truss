// 本文件（workbench_devmode_test.go）：工作台快照暴露项目 developmentMode（0116 §九）。
//
// 覆盖：注册项目读取 project.json 的 developmentMode 并规范化；缺省旧项目按 governance；
// 已加载的 runtime 项目同样在 projects[] 中带 developmentMode。
//
// truss: v2.7.12-alpha

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/storage/registry"
	"github.com/TimeOoout/truss/twc/project"
)

func TestWorkbenchSnapshotProjectDevelopmentMode(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")

	writeProject := func(dirName, mode string) string {
		proj := filepath.Join(root, dirName)
		pjDir := filepath.Join(proj, "truss.project")
		spec := fmt.Sprintf(`{"schemaVersion":"twc/v1","name":%q,"description":"d","acceptance":["ok"]}`, dirName)
		if mode != "" {
			spec = fmt.Sprintf(`{"schemaVersion":"twc/v1","name":%q,"description":"d","acceptance":["ok"],"developmentMode":%q}`, dirName, mode)
		}
		writeTestFile(t, filepath.Join(pjDir, "project.json"), spec)
		id := host.ProjectIDFor(pjDir)
		writeTestFile(t, filepath.Join(data, "projects", id, "root.txt"), proj)
		return id
	}
	fwID := writeProject("fw-app", project.DevelopmentModeFramework)
	oldID := writeProject("legacy-app", "")

	reg, err := registry.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.dataDir = data
	defer st.stopAll(context.Background())

	snapAny, err := st.workbenchSnapshot()
	if err != nil {
		t.Fatalf("workbenchSnapshot: %v", err)
	}
	raw, err := json.Marshal(snapAny)
	if err != nil {
		t.Fatal(err)
	}
	var snap struct {
		Projects []map[string]any `json:"projects"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, p := range snap.Projects {
		id, _ := p["id"].(string)
		byID[id] = p
	}
	if got := byID[fwID]["developmentMode"]; got != project.DevelopmentModeFramework {
		t.Fatalf("framework 项目 developmentMode=%v（projects=%s）", got, raw)
	}
	if got := byID[oldID]["developmentMode"]; got != project.DevelopmentModeGovernance {
		t.Fatalf("缺省 developmentMode 应按 governance，实际 %v（projects=%s）", got, raw)
	}
}
