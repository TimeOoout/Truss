// 本文件（admission_test.go）：CR-390 run 准入必须同时匹配 roundId/fencing 与 active round 的 workflow。
//
// truss: v2.7.10-alpha

package roundhost

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/round"
)

func admissionTestProject(t *testing.T) (root, data string) {
	t.Helper()
	root = t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(filepath.Join(pjDir, "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pjDir, "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"default", "page"} {
		if err := os.WriteFile(filepath.Join(pjDir, "workflows", id+".json"), []byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, filepath.Join(t.TempDir(), "data")
}

func TestCheckRunAdmissionMatchesRoundWorkflow(t *testing.T) {
	root, data := admissionTestProject(t)
	store, err := round.OpenStore(root, data)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.StartWithWorkflow("default", "check") // 多 workflow 项目需显式指定
	if err != nil {
		t.Fatal(err)
	}
	if start.Round.Workflow != "default" {
		t.Fatalf("active round workflow=%q want default", start.Round.Workflow)
	}
	good := RunCredentials{RoundID: start.Round.ID, Fencing: start.Round.FencingToken, Workflow: "default"}
	if err := CheckRunAdmission(root, data, good); err != nil {
		t.Fatalf("matching round+fencing+workflow should pass: %v", err)
	}
	for _, tc := range []struct {
		name string
		cred RunCredentials
	}{
		{"mismatched workflow", RunCredentials{RoundID: start.Round.ID, Fencing: start.Round.FencingToken, Workflow: "page"}},
		{"empty workflow", RunCredentials{RoundID: start.Round.ID, Fencing: start.Round.FencingToken}},
		{"wrong round id", RunCredentials{RoundID: "other-round", Fencing: start.Round.FencingToken, Workflow: "default"}},
		{"wrong fencing", RunCredentials{RoundID: start.Round.ID, Fencing: start.Round.FencingToken + 1, Workflow: "default"}},
	} {
		err := CheckRunAdmission(root, data, tc.cred)
		if tc.name == "mismatched workflow" || tc.name == "empty workflow" {
			if err == nil || !strings.Contains(err.Error(), "workflow") {
				t.Fatalf("%s: should reject with workflow hint, got %v", tc.name, err)
			}
			continue
		}
		if err == nil {
			t.Fatalf("%s: should reject", tc.name)
		}
	}
	if err := CheckRunAdmission(root, data, RunCredentials{}); err == nil {
		t.Fatal("missing credentials with active round should block")
	}
}

func TestCheckRunAdmissionNoActiveRoundAllowsAnyWorkflow(t *testing.T) {
	root, data := admissionTestProject(t)
	if err := CheckRunAdmission(root, data, RunCredentials{Workflow: "page"}); err != nil {
		t.Fatalf("no active round should not block: %v", err)
	}
}
