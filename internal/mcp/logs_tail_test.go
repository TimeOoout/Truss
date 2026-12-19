package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CR-207 回归：offset 恰好落在行首（前一字节是换行）时不能丢第一行。
func TestLogsToolKeepsFirstLineAtExactTailBoundary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".log", "s1", "events.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const tail = 256 << 10
	head := strings.Repeat("h", tail-1) + "\n"
	first := `{"n":0}` + "\n"
	prefix := `{"n":1,"pad":"`
	suffix := `"}` + "\n"
	pad := tail - len(first) - len(prefix) - len(suffix)
	second := prefix + strings.Repeat("x", pad) + suffix
	if len(head) != tail || len(first)+len(second) != tail {
		t.Fatalf("构造长度错误: head=%d tail=%d", len(head), len(first)+len(second))
	}
	if err := os.WriteFile(path, []byte(head+first+second), 0o644); err != nil {
		t.Fatal(err)
	}

	s := &server{cfg: Config{DataDir: dir}}
	got, err := s.logsTool(json.RawMessage(`{"lines":50}`))
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	events := m["events"].([]json.RawMessage)
	if len(events) != 2 {
		t.Fatalf("events = %d, want 2（首行被丢？）: %s", len(events), fmt.Sprint(events))
	}
	var v struct {
		N int `json:"n"`
	}
	if err := json.Unmarshal(events[0], &v); err != nil || v.N != 0 {
		t.Fatalf("第一行 = %s, want n=0 (%v)", events[0], err)
	}
}
