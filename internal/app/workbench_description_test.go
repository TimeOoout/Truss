// 本文件（workbench_description_test.go）：0117 工作台 snapshot 的 workflow 用途说明（description）。
//
// 覆盖：文件 description 优先、缺省回退内置默认说明、未知 id 保持空字符串、
// 既有 projectId / project / id / workflow 字段保留、旧无 description 文件仍可读取。
//
// truss: v2.7.11-alpha

package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/services/projecttemplates"
	"github.com/TimeOoout/truss/internal/storage/registry"
)

func TestWorkbenchSnapshotWorkflowDescriptions(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	proj := filepath.Join(root, "demo")
	pjDir := filepath.Join(proj, "truss.project")
	wfDir := filepath.Join(pjDir, "workflows")
	writeTestFile(t, filepath.Join(pjDir, "project.json"),
		`{"schemaVersion":"twc/v1","name":"demo","description":"d","acceptance":["ok"]}`)

	const fileDesc = "只在发布前运行：先检查契约再人工确认"
	writeTestFile(t, filepath.Join(wfDir, "default.json"),
		`{"schemaVersion":"twc/v1","description":"`+fileDesc+`","nodes":[{"id":"check","builtin":"project-check"}]}`)
	// 旧文件：没有 description，应按 id 回退内置说明。
	writeTestFile(t, filepath.Join(wfDir, "devnote.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)
	// 空白 description 视为空，同样回退。
	writeTestFile(t, filepath.Join(wfDir, "cr.json"),
		`{"schemaVersion":"twc/v1","description":"   ","nodes":[{"id":"check","builtin":"project-check"}]}`)
	// 未知 id 且无 description：保持空字符串，由前端显示“未填写用途说明”。
	writeTestFile(t, filepath.Join(wfDir, "custom.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`)

	id := host.ProjectIDFor(pjDir)
	writeTestFile(t, filepath.Join(data, "projects", id, "root.txt"), proj)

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
		Workflows []map[string]any `json:"workflows"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	byID := map[string]map[string]any{}
	for _, wf := range snap.Workflows {
		wfID, _ := wf["id"].(string)
		byID[wfID] = wf
	}
	if len(snap.Workflows) != 4 {
		t.Fatalf("应列出 4 条 workflow（含旧无 description 文件），实际 %d: %s", len(snap.Workflows), raw)
	}

	// 文件 description 优先，且既有字段原样保留。
	def := byID["default"]
	if def == nil {
		t.Fatalf("snapshot 缺少 default workflow: %s", raw)
	}
	if def["description"] != fileDesc {
		t.Fatalf("description 应取自文件，got %v", def["description"])
	}
	if def["projectId"] != id || def["project"] != "demo" || def["id"] != "default" {
		t.Fatalf("既有字段应保留: %v", def)
	}
	wfObj, ok := def["workflow"].(map[string]any)
	if !ok || wfObj["description"] != fileDesc {
		t.Fatalf("原始 workflow 定义应保留 description: %v", def["workflow"])
	}

	// 旧无 description 文件回退内置默认说明；snapshot 仍可读取。
	dev := byID["devnote"]
	if dev == nil {
		t.Fatalf("snapshot 缺少旧无 description 的 devnote workflow: %s", raw)
	}
	wantDev := projecttemplates.WorkflowDescription("devnote")
	if wantDev == "" || dev["description"] != wantDev {
		t.Fatalf("devnote description 应回退内置说明 %q，got %v", wantDev, dev["description"])
	}
	cr := byID["cr"]
	if cr == nil || cr["description"] != projecttemplates.WorkflowDescription("cr") {
		t.Fatalf("空白 description 应回退内置说明: %v", cr)
	}

	// 未知 id 无内置回退：空字符串而不是缺字段。
	custom := byID["custom"]
	if custom == nil {
		t.Fatalf("snapshot 缺少 custom workflow: %s", raw)
	}
	got, ok := custom["description"]
	if !ok || got != "" {
		t.Fatalf("未知 id 的 description 应为空字符串，got %#v", got)
	}
}
