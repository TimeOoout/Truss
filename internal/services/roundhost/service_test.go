// 本文件（service_test.go）：roundhost round action/run 准入的独立测试（临时项目 + 真 round.Store）。
//
// truss: v2.6.1-alpha

package roundhost

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/twc/round"
)

func roundhostTestProject(t *testing.T) (root, data string) {
	t.Helper()
	root = t.TempDir()
	pjDir := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(filepath.Join(pjDir, "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pjDir, "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pjDir, "workflows", "default.json"), []byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"check","builtin":"project-check"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(t.TempDir(), "data")
}

func TestCheckRunAdmissionRequiresMatchingCredentials(t *testing.T) {
	root, data := roundhostTestProject(t)
	store, err := round.OpenStore(root, data)
	if err != nil {
		t.Fatal(err)
	}
	start, err := store.Start("check")
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckRunAdmission(root, data, RunCredentials{}); err == nil {
		t.Fatal("missing credentials should block run")
	}
	if err := CheckRunAdmission(root, data, RunCredentials{RoundID: start.Round.ID, Fencing: start.Round.FencingToken}); err != nil {
		t.Fatalf("matching credentials should pass: %v", err)
	}
}

func TestServiceActionStartBlockedByPortsAndPublishes(t *testing.T) {
	root, data := roundhostTestProject(t)
	blocked := true
	published := 0
	svc := &Service{
		DataDir: data,
		Root:    root,
		HasActiveRun: func(string) bool {
			return blocked
		},
		PublishActivity: func(string) { published++ },
	}
	payload := map[string]any{"workflow": "default", "node": "check", "sessionId": "session-a"}
	if _, err := svc.Action("start", payload); err == nil || !strings.Contains(err.Error(), "项目有活动 run") {
		t.Fatalf("active run port should block start: %v", err)
	}
	blocked = false
	got, err := svc.Action("start", payload)
	if err != nil {
		t.Fatal(err)
	}
	res, ok := got.(round.StartResult)
	if !ok || res.Round.ID == "" || res.Round.OwnerSessionID != "session-a" || published != 1 {
		t.Fatalf("start result/activity wrong: %#v published=%d", got, published)
	}
	st, err := svc.Action("state", nil)
	if err != nil {
		t.Fatal(err)
	}
	if state, ok := st.(stateWithReadRounds); !ok || state.Round == nil || state.Round.ID != res.Round.ID {
		t.Fatalf("state action wrong: %#v", st)
	}
}
