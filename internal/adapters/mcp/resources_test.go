// 本文件（resources_test.go）：MCP resources 的发现、读取与错误测试。
package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/TimeOoout/truss/internal/support/contractdocs"
)

type resourceListResult struct {
	Resources []resourceDef `json:"resources"`
}

type resourceReadResult struct {
	Contents []struct {
		URI      string `json:"uri"`
		MimeType string `json:"mimeType"`
		Text     string `json:"text"`
	} `json:"contents"`
}

func listedResources(t *testing.T) map[string]resourceDef {
	t.Helper()
	raw, err := json.Marshal(resourcesList())
	if err != nil {
		t.Fatalf("resources/list 序列化失败: %v", err)
	}
	var out resourceListResult
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("resources/list 结果不合法: %v", err)
	}
	byURI := make(map[string]resourceDef, len(out.Resources))
	for _, r := range out.Resources {
		if r.URI == "" || r.Name == "" || r.Description == "" || r.MimeType == "" {
			t.Fatalf("resource 定义不完整: %+v", r)
		}
		if _, dup := byURI[r.URI]; dup {
			t.Fatalf("resources/list 重复 URI: %s", r.URI)
		}
		byURI[r.URI] = r
	}
	return byURI
}

func readResourceText(t *testing.T, uri string) string {
	t.Helper()
	params, err := json.Marshal(map[string]string{"uri": uri})
	if err != nil {
		t.Fatal(err)
	}
	raw, rerr := resourcesRead(params)
	if rerr != nil {
		t.Fatalf("resources/read %s: %+v", uri, rerr)
	}
	b, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("resources/read %s 序列化失败: %v", uri, err)
	}
	var out resourceReadResult
	if err := json.Unmarshal(b, &out); err != nil || len(out.Contents) != 1 {
		t.Fatalf("resources/read %s 结果不合法: %s (%v)", uri, b, err)
	}
	c := out.Contents[0]
	if c.URI != uri || c.MimeType != "text/markdown" || strings.TrimSpace(c.Text) == "" {
		t.Fatalf("resources/read %s 内容不完整: uri=%q mime=%q textLen=%d", uri, c.URI, c.MimeType, len(c.Text))
	}
	return c.Text
}

func TestMCPResourcesListDiscoversDocs(t *testing.T) {
	listed := listedResources(t)
	for _, r := range fixedResources {
		if _, ok := listed[r.URI]; !ok {
			t.Fatalf("resources/list 缺固定资源 %s", r.URI)
		}
	}
	for _, uri := range []string{
		"truss://guide/cli", "truss://guide/mcp", "truss://guide/architecture",
		"truss://guide/templates", "truss://guide/notes",
	} {
		if _, ok := listed[uri]; !ok {
			t.Fatalf("resources/list 缺 guide %s", uri)
		}
	}
	topics := contractdocs.Topics()
	for _, topic := range topics {
		uri := "truss://doc/" + topic.ID
		r, ok := listed[uri]
		if !ok {
			t.Fatalf("resources/list 缺文档入口 %s", uri)
		}
		if r.Description != topic.Description {
			t.Fatalf("%s 描述应来自 contractdocs: got %q want %q", uri, r.Description, topic.Description)
		}
	}
	if len(listed) != len(fixedResources)+len(topics) {
		t.Fatalf("resources/list 数量=%d, want %d（固定 %d + doc 专题 %d）",
			len(listed), len(fixedResources)+len(topics), len(fixedResources), len(topics))
	}
}

func TestMCPResourcesReadFixedAndDoc(t *testing.T) {
	for _, r := range fixedResources {
		text := readResourceText(t, r.URI)
		if strings.TrimSpace(text) == "" {
			t.Fatalf("%s 内容为空", r.URI)
		}
	}
	if text := readResourceText(t, "truss://rule/P-026"); !strings.Contains(text, "P-026") {
		t.Fatalf("rule resource 未返回规则: %s", text)
	}
	for _, id := range []string{"cli", "mcp"} {
		want, err := contractdocs.ReadTopic(id)
		if err != nil {
			t.Fatalf("contractdocs.ReadTopic(%q): %v", id, err)
		}
		if got := readResourceText(t, "truss://doc/"+id); got != want {
			t.Fatalf("truss://doc/%s 内容应与 truss docs %s 一致", id, id)
		}
	}
	for _, topic := range contractdocs.Topics() {
		if text := readResourceText(t, "truss://doc/"+topic.ID); strings.TrimSpace(text) == "" {
			t.Fatalf("truss://doc/%s 内容为空", topic.ID)
		}
	}
}

func TestMCPResourcesUnknownErrors(t *testing.T) {
	// 未知 doc topic 的错误应指出可用 topic。
	_, rerr := resourcesRead([]byte(`{"uri":"truss://doc/nope"}`))
	if rerr == nil || rerr.Code != -32602 || !strings.Contains(rerr.Message, "未知文档专题") || !strings.Contains(rerr.Message, "cli") {
		t.Fatalf("未知 doc topic 错误不清晰: %+v", rerr)
	}
	for _, uri := range []string{"truss://doc/", "truss://guide/nope", "truss://nope", "truss://rule/not-a-rule"} {
		if _, rerr := resourcesRead([]byte(`{"uri":"` + uri + `"}`)); rerr == nil {
			t.Fatalf("resources/read %s 应报错", uri)
		}
	}
	if _, rerr := resourcesRead([]byte(`{"uri":`)); rerr == nil {
		t.Fatal("非法 params 应报错")
	}
}

func TestMCPResourcesOverProtocol(t *testing.T) {
	resps := runTestServer(t, Config{Version: "test"},
		`{"jsonrpc":"2.0","id":1,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/read","params":{"uri":"truss://doc/mcp"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"truss://doc/nope"}}`)
	if len(resps) != 3 {
		t.Fatalf("期望 3 条响应，实际 %d", len(resps))
	}
	var list resourceListResult
	if resps[0].Error != nil || json.Unmarshal(resps[0].Result, &list) != nil {
		t.Fatalf("resources/list 协议失败: %+v", resps[0].Error)
	}
	found := false
	for _, r := range list.Resources {
		if r.URI == "truss://doc/cli" {
			found = true
		}
	}
	if !found {
		t.Fatal("resources/list 协议结果缺 truss://doc/cli")
	}
	var read resourceReadResult
	if resps[1].Error != nil || json.Unmarshal(resps[1].Result, &read) != nil || len(read.Contents) != 1 || !strings.Contains(read.Contents[0].Text, "MCP") {
		t.Fatalf("resources/read truss://doc/mcp 协议失败: %+v", resps[1].Error)
	}
	if resps[2].Error == nil || resps[2].Error.Code != -32602 {
		t.Fatalf("未知 doc 应返回 JSON-RPC -32602: %+v", resps[2].Error)
	}
}
