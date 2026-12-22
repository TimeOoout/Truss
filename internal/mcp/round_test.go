// 本文件（round_test.go）：MCP round_start / round_finish 工具测试。
//
// truss: v2.2.0-alpha
package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMCPRoundTools(t *testing.T) {
	root := t.TempDir()
	pj := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(pj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pj, "project.json"), []byte(`{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pj, "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pj, "workflows/default.json"), []byte(`{"schemaVersion":"twc/v1","nodes":[{"id":"build","builtin":"project-check"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"node": "build", "dir": root})
	res, err := roundStartTool(raw)
	if err != nil {
		t.Fatal(err)
	}
	_ = res
	// finish 需要 round id；再从磁盘读（state 文件由 round.Start 写）
	rawState, err := os.ReadFile(filepath.Join(root, ".truss", "rounds.json"))
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Round struct {
			ID           string `json:"id"`
			FencingToken uint64 `json:"fencingToken"`
		} `json:"round"`
	}
	if err := json.Unmarshal(rawState, &st); err != nil {
		t.Fatal(err)
	}
	if st.Round.ID == "" {
		t.Fatal("start 未写 round id")
	}
	stateRaw, _ := json.Marshal(map[string]any{"dir": root})
	if got, err := roundStateTool(stateRaw); err != nil {
		t.Fatalf("round_state: %v", err)
	} else if got == nil {
		t.Fatal("round_state 应返回状态")
	}
	renewRaw, _ := json.Marshal(map[string]any{"round": st.Round.ID, "fencing": st.Round.FencingToken, "dir": root})
	if _, err := roundRenewTool(renewRaw); err != nil {
		t.Fatalf("round_renew: %v", err)
	}
	finRaw, _ := json.Marshal(map[string]any{"round": st.Round.ID, "fencing": st.Round.FencingToken, "outcome": "ok", "summary": "done", "dir": root})
	if _, err := roundFinishTool(finRaw); err != nil {
		t.Fatalf("round_finish: %v", err)
	}
}
