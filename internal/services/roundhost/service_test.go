// 本文件（service_test.go）：roundhost round action/run 准入的独立测试（临时项目 + 真 round.Store）。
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
	if err := CheckRunAdmission(root, data, RunCredentials{RoundID: start.Round.ID, Fencing: start.Round.FencingToken, Workflow: start.Round.Workflow}); err != nil {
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

func TestServiceActionFinishReadRoundWithoutFencing(t *testing.T) {
	root, data := roundhostTestProject(t)
	blocked := false
	published := 0
	reconciles := 0
	svc := &Service{
		DataDir:      data,
		Root:         root,
		HasActiveRun: func(string) bool { return blocked },
		Reconcile: func(*round.Store) error {
			reconciles++
			return nil
		},
		PublishActivity: func(string) { published++ },
	}
	got, err := svc.Action("start", map[string]any{"workflow": "default", "node": "check", "sessionId": "reader-a", "access": "read"})
	if err != nil {
		t.Fatal(err)
	}
	readRes, ok := got.(round.StartResult)
	if !ok || readRes.Round.Access != round.AccessRead || readRes.Round.FencingToken != 0 {
		t.Fatalf("read start result wrong: %#v", got)
	}
	published = 0
	blocked = true // 活动 run 不应阻塞 read round 的显式释放
	got, err = svc.Action("finish", map[string]any{"round": readRes.Round.ID, "fencing": 0, "summary": "", "outcome": "ok"})
	if err != nil {
		t.Fatalf("read round finish 不应要求 fencing 或被 active run 阻塞: %v", err)
	}
	done, ok := got.(round.Round)
	if !ok || done.ID != readRes.Round.ID || done.Status != "finished" || done.FinishedAt == nil {
		t.Fatalf("read round finish result wrong: %#v", got)
	}
	if published != 1 || reconciles != 0 {
		t.Fatalf("read finish should publish once and not reconcile: published=%d reconciles=%d", published, reconciles)
	}
	st, err := svc.Action("state", nil)
	if err != nil {
		t.Fatal(err)
	}
	state, ok := st.(stateWithReadRounds)
	if !ok || len(state.ReadRounds) != 0 || state.Round != nil {
		t.Fatalf("finished read round must not be live: %#v", st)
	}
	// 重复 finish 幂等。
	again, err := svc.Action("finish", map[string]any{"round": readRes.Round.ID})
	if err != nil {
		t.Fatalf("repeated read finish should be idempotent: %v", err)
	}
	if r2, ok := again.(round.Round); !ok || r2.Status != "finished" || r2.FinishedAt == nil || !r2.FinishedAt.Equal(*done.FinishedAt) {
		t.Fatalf("repeated read finish result wrong: %#v", again)
	}
	// write round finish 行为不变：仍要求 fencing，且与 read finish 互不干扰。
	blocked = false
	got, err = svc.Action("start", map[string]any{"workflow": "default", "node": "check", "sessionId": "writer", "access": "write"})
	if err != nil {
		t.Fatal(err)
	}
	writeRes, ok := got.(round.StartResult)
	if !ok || writeRes.Round.Access != round.AccessWrite {
		t.Fatalf("write start result wrong: %#v", got)
	}
	if _, err := svc.Action("finish", map[string]any{"round": writeRes.Round.ID, "summary": "done"}); err == nil || !strings.Contains(err.Error(), "fencing") {
		t.Fatalf("write round finish without fencing must still fail: %v", err)
	}
	reconciles = 0 // 上面的失败 finish 在 fencing 校验前已触发一次 reconcile；只统计成功 finish。
	got, err = svc.Action("finish", map[string]any{"round": writeRes.Round.ID, "fencing": writeRes.Round.FencingToken, "summary": "done", "outcome": "ok"})
	if err != nil {
		t.Fatalf("write round finish with fencing failed: %v", err)
	}
	if fr, ok := got.(round.FinishResult); !ok || fr.Round.ID != writeRes.Round.ID || fr.Round.Status != "finished" {
		t.Fatalf("write finish result wrong: %#v", got)
	}
	if reconciles != 1 {
		t.Fatalf("write finish should reconcile once: reconciles=%d", reconciles)
	}
}
