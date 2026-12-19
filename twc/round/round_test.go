// 本文件（round_test.go）：M30 第一片 round start/finish/stateVersion 测试。
//
// truss: v2.2.0-alpha
package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	pj := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pj, "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pj, "workflow.dag.json"), []byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"build","builtin":"project-check"},{"id":"other","builtin":"project-check"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestRoundStartFinish(t *testing.T) {
	root := mkProject(t)
	start, err := Start(root, "build")
	if err != nil {
		t.Fatal(err)
	}
	if start.Context.StateVersion != 0 || start.Round.Node != "build" {
		t.Fatalf("start 结果不对: %+v", start)
	}
	if _, err := Start(root, "other"); err == nil {
		t.Fatal("已有 active round 时再次 start 应失败")
	}
	fin, err := Finish(root, start.Round.ID, "ok", "done")
	if err != nil {
		t.Fatal(err)
	}
	if fin.State.StateVersion != 1 || fin.Round.Status != "finished" || fin.Round.Outcome != "ok" {
		t.Fatalf("finish 结果不对: %+v", fin)
	}
	if _, err := Finish(root, start.Round.ID, "ok", "again"); err == nil {
		t.Fatal("没有 active round 时 finish 应失败")
	}
}

func TestRoundFinishRequiresStartAndVersion(t *testing.T) {
	root := mkProject(t)
	if _, err := Finish(root, "", "ok", ""); err == nil || !strings.Contains(err.Error(), "没有进行中") {
		t.Fatalf("未 start 的 finish 应失败: %v", err)
	}
	start, err := Start(root, "build")
	if err != nil {
		t.Fatal(err)
	}
	st, _ := load(root)
	st.StateVersion = 5
	st.Round.BaseVersion = 0
	if err := save(root, st); err != nil {
		t.Fatal(err)
	}
	if _, err := Finish(root, start.Round.ID, "ok", ""); err == nil || !strings.Contains(err.Error(), "stateVersion 冲突") {
		t.Fatalf("stateVersion 冲突应拒绝 finish: %v", err)
	}
}

func TestRoundRejectsUnknownNode(t *testing.T) {
	root := mkProject(t)
	if _, err := Start(root, "missing"); err == nil {
		t.Fatal("未知 workflow 节点应被拒绝")
	}
}
