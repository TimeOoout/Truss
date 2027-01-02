// 本文件（projecttemplates_test.go）：项目骨架生成、workflow 行渲染与文件系统 helper 的直接单测。
//
// truss: v2.7.9-alpha

package projecttemplates

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/project"
)

func TestDefaultProjectAndWorkspaceBytes(t *testing.T) {
	var spec map[string]any
	if err := json.Unmarshal(DefaultProjectBytes("demo"), &spec); err != nil {
		t.Fatal(err)
	}
	if spec["schemaVersion"] != "twc/v1" || spec["name"] != "demo" || spec["failurePolicy"] != "abort" {
		t.Fatalf("unexpected project bytes: %v", spec)
	}
	if ws := NewWorkspaceBytes("demo", nil); !strings.Contains(string(ws), `"truss.workspace/v1"`) && !strings.Contains(string(ws), `"schemaVersion"`) {
		t.Fatalf("unexpected workspace bytes: %s", ws)
	}
}

func TestNewProjectFilesRendersAgentAndWorkflows(t *testing.T) {
	wf := []byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"project-check","builtin":"project-check"}]}`)
	files, err := NewProjectFiles("demo", []string{"dev"}, nil, false, "hello {{name}}", func(id string) ([]byte, error) {
		if id != "dev" {
			t.Fatalf("unexpected workflow id %q", id)
		}
		return wf, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(files["AGENTS.md"]); got != "hello demo" {
		t.Fatalf("AGENTS.md=%q", got)
	}
	if string(files["truss.project/workflows/dev.json"]) != string(wf) {
		t.Fatal("workflow file not written")
	}
	if !strings.Contains(string(files["ROADMAP.md"]), "truss.project/workflows/dev.json") {
		t.Fatalf("ROADMAP missing workflow row: %s", files["ROADMAP.md"])
	}
	if _, ok := files["truss.project/project.json"]; !ok {
		t.Fatal("project.json missing")
	}
}

func TestNewProjectDefaultWorkflowHasDescription(t *testing.T) {
	files, err := NewProjectFiles("demo", nil, nil, false, "hello {{name}}", func(id string) ([]byte, error) {
		t.Fatalf("unexpected workflow id %q", id)
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := files["truss.project/workflows/default.json"]
	if string(raw) != DefaultWorkflowJSON {
		t.Fatalf("默认 workflow 应使用 DefaultWorkflowJSON: %s", raw)
	}
	dag, vs := project.ParseWorkflowDAG(raw)
	if dag == nil || len(vs) != 0 {
		t.Fatalf("默认 workflow 应合法: %v", vs)
	}
	if strings.TrimSpace(dag.Description) == "" {
		t.Fatal("默认 workflow 应带用途说明")
	}
}

func TestWorkflowDescriptionBuiltinFallbacks(t *testing.T) {
	for _, id := range []string{"default", "devnote", "cr", "page", "release"} {
		desc := WorkflowDescription(id)
		if strings.TrimSpace(desc) == "" {
			t.Fatalf("WorkflowDescription(%q) 应有内置回退说明", id)
		}
	}
	if got := WorkflowDescription("custom"); got != "" {
		t.Fatalf("未知 workflow id 应返回空字符串，实际 %q", got)
	}
}

func TestCommitNewDirAndTemplateProjectName(t *testing.T) {
	base := t.TempDir()
	tmp := filepath.Join(base, "tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(base, "dest")
	if err := commitNewDir(tmp, dest, false, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("dest not created: %v", err)
	}
	// 目标非空且没有 force 时必须拒绝；force 时通过注入的写入函数落盘。
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "keep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := commitNewDir(tmp, dest, false, map[string][]byte{"a": []byte("1")}, func(string, map[string][]byte) error {
		t.Fatal("write should not be called without force")
		return nil
	}); err == nil {
		t.Fatal("non-empty target without force should fail")
	}
	called := false
	if err := commitNewDir(tmp, dest, true, map[string][]byte{"a": []byte("1")}, func(root string, files map[string][]byte) error {
		called = true
		return os.WriteFile(filepath.Join(root, "a"), files["a"], 0o644)
	}); err != nil || !called {
		t.Fatalf("force write failed: called=%v err=%v", called, err)
	}
	if got := templateProjectName("My Project!"); got != "my-project" {
		t.Fatalf("templateProjectName=%q", got)
	}
	if got := templateProjectName(""); got != "project" {
		t.Fatalf("templateProjectName(empty)=%q", got)
	}
}
