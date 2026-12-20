package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/registry"
)

func TestRunProjectSelectsNamedWorkflow(t *testing.T) {
	root := t.TempDir()
	reg, err := registry.Open(filepath.Join(root, ".truss"))
	if err != nil {
		t.Fatal(err)
	}
	st := newStack(reg, "127.0.0.1:9999", nil)
	st.workspaceShared = filepath.Join(root, "shared")
	proj := filepath.Join(root, "proj")
	writeTestFile(t, filepath.Join(proj, "truss.project", "project.json"),
		`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows/default.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"default-check","builtin":"project-check"}]}`)
	writeTestFile(t, filepath.Join(proj, "truss.project", "workflows", "cr.json"),
		`{"schemaVersion":"twc/v1","nodes":[{"id":"cr-check","builtin":"project-check"}]}`)
	if _, err := st.runProjectWorkflow(context.Background(), proj, ""); err == nil || !strings.Contains(err.Error(), "存在多个 workflow") {
		t.Fatalf("多个 workflow 省略选择应明确报错: %v", err)
	}
	res, err := st.runProjectWorkflow(context.Background(), proj, "cr")
	if err != nil {
		t.Fatalf("run named workflow: %v", err)
	}
	raw, _ := json.Marshal(res)
	if !strings.Contains(string(raw), "cr-check") || strings.Contains(string(raw), "default-check") {
		t.Fatalf("应只执行 cr workflow: %s", raw)
	}
}
