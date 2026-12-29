// 本文件（server_test.go）：只读 MCP server 的协议与工具测试。
//
// truss: v2.7.6-alpha
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type testResp struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

func runTestServer(t *testing.T, cfg Config, messages ...string) []testResp {
	t.Helper()
	in := strings.Join(messages, "\n") + "\n"
	var out bytes.Buffer
	if err := Serve(context.Background(), strings.NewReader(in), &out, cfg); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	var resps []testResp
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var r testResp
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("响应不是 JSON: %v: %s", err, line)
		}
		resps = append(resps, r)
	}
	return resps
}

func TestInitializeListAndNotifications(t *testing.T) {
	resps := runTestServer(t, Config{Version: "test"},
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`)
	if len(resps) != 3 {
		t.Fatalf("通知不应有响应，期望 3 条，实际 %d", len(resps))
	}
	var init struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name string `json:"name"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(resps[0].Result, &init); err != nil || init.ProtocolVersion != "2024-11-05" || init.ServerInfo.Name != "truss" {
		t.Fatalf("initialize 结果不对: %s (%v)", resps[0].Result, err)
	}
	var list struct {
		Tools []toolDef `json:"tools"`
	}
	if err := json.Unmarshal(resps[1].Result, &list); err != nil || len(list.Tools) != 15 {
		t.Fatalf("tools/list 应有 15 个工具: %s (%v)", resps[1].Result, err)
	}
	names := map[string]bool{}
	for _, tl := range list.Tools {
		names[tl.Name] = true
	}
	for _, want := range []string{"project_check", "check", "repair", "status", "logs", "round_start", "round_finish", "round_state", "round_journal", "round_renew", "twc_context", "plugin_list", "plugin_describe"} {
		if !names[want] {
			t.Fatalf("tools/list 缺工具 %s", want)
		}
	}
}

func toolCallText(t *testing.T, resp testResp) (string, bool) {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("意外 JSON-RPC 错误: %+v", resp.Error)
	}
	var r toolResult
	if err := json.Unmarshal(resp.Result, &r); err != nil || len(r.Content) == 0 {
		t.Fatalf("tools/call 结果不合法: %s (%v)", resp.Result, err)
	}
	return r.Content[0].Text, r.IsError
}

func TestToolsCheckProjectAndErrors(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "truss.project")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(proj, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proj, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("project.json", `{"schemaVersion":"twc/v1","name":"p","description":"d","acceptance":["ok"]}`)
	write("workflows/default.json", `{"schemaVersion":"twc/v1","nodes":[{"id":"c","builtin":"project-check"}]}`)

	resps := runTestServer(t, Config{Version: "test", DataDir: filepath.Join(root, ".truss")},
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"check","arguments":{"manifests":[]}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"project_check","arguments":{"dir":"`+strings.ReplaceAll(proj, `\`, `\\`)+`"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"status","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"logs","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"nope","arguments":{}}}`)
	if len(resps) != 5 {
		t.Fatalf("期望 5 条响应，实际 %d", len(resps))
	}
	text, isErr := toolCallText(t, resps[0])
	if isErr || !strings.Contains(text, `"ok": true`) {
		t.Fatalf("check 空集合应 ok: %s isErr=%v", text, isErr)
	}
	text, isErr = toolCallText(t, resps[1])
	if isErr || !strings.Contains(text, `"ok": true`) {
		t.Fatalf("project_check 应通过: %s isErr=%v", text, isErr)
	}
	if _, isErr = toolCallText(t, resps[2]); isErr {
		t.Fatal("status 不应报错")
	}
	if text, isErr = toolCallText(t, resps[3]); isErr || !strings.Contains(text, `"events": []`) {
		t.Fatalf("logs 空目录应返回空事件: %s isErr=%v", text, isErr)
	}
	if resps[4].Error == nil || resps[4].Error.Code != -32602 {
		t.Fatalf("未知工具应返回 -32602: %+v", resps[4].Error)
	}
}

func TestStatusDoesNotCreatePluginDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.json"), []byte(`{"version":"v2","records":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	resps := runTestServer(t, Config{Version: "test", DataDir: dir},
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"status","arguments":{}}}`)
	if len(resps) != 1 {
		t.Fatalf("期望 1 条响应: %d", len(resps))
	}
	if text, isErr := toolCallText(t, resps[0]); isErr || !strings.Contains(text, `"installed": []`) {
		t.Fatalf("status 应返回空列表: %s isErr=%v", text, isErr)
	}
	if _, err := os.Stat(filepath.Join(dir, ".plugin")); err == nil {
		t.Fatal("status 不应创建 .plugin 目录（CR-104 只读）")
	}
}
