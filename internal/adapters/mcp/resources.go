// 本文件（resources.go）：MCP resources —— 内嵌 schema / guide / rule / doc 文档按需读取（M31）。
//
// resources/list 列出固定 URI（schema / guide）与 contractdocs 的全部 truss://doc/<topic>；
// resources/read 读取内嵌 docs/*.md，不访问任意文件路径。
//
// truss: v2.7.5-alpha
package mcp

import (
	"fmt"
	"strings"

	"github.com/TimeOoout/truss/internal/support/contractdocs"
)

type resourceDef struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`

	// topic / file 只用于服务端定位内嵌文档，不进入 JSON。
	topic string
	file  string
}

var fixedResources = []resourceDef{
	{URI: "truss://schema/twc", Name: "TWC L1 schema", Description: "project / workspace / workflow 契约与 P-*/W-* 规则", MimeType: "text/markdown", file: "twc-schemas.md"},
	{URI: "truss://schema/plugin-manifest", Name: "Plugin manifest schema", Description: "plugin.json 字段与 M-* 规则", MimeType: "text/markdown", file: "manifest.md"},
	{URI: "truss://guide/plugin", Name: "写插件指南", Description: "manifest、SDK 能力、入口与限制", MimeType: "text/markdown", topic: "plugin"},
	{URI: "truss://guide/plugin-ui", Name: "插件 Web UI 指南", Description: "静态资源、ticket/cookie、postMessage bridge 与 CSP", MimeType: "text/markdown", topic: "plugin-ui"},
	{URI: "truss://guide/workbench", Name: "工作台指南", Description: "登录、快照、控制操作、SSE 与自动刷新", MimeType: "text/markdown", topic: "workbench"},
	{URI: "truss://guide/workflow", Name: "workflow 指南", Description: "workflow JSON、decision 节点与检查点", MimeType: "text/markdown", topic: "workflow"},
	{URI: "truss://guide/quickstart", Name: "Quickstart", Description: "单 exe 开始项目", MimeType: "text/markdown", topic: "quickstart"},
	{URI: "truss://guide/agent-hooks", Name: "Agent hooks 指南", Description: "hook 与 decision 交互", MimeType: "text/markdown", topic: "agent-hooks"},
	{URI: "truss://guide/dsh-plugin", Name: "DSH 插件指南", Description: "DSH 插件 / bundle 编写、安装与排查", MimeType: "text/markdown", topic: "dsh-plugin"},
	{URI: "truss://guide/cli", Name: "CLI 与 HTTP 对照", Description: "truss 命令与宿主 HTTP 端点对照", MimeType: "text/markdown", topic: "cli"},
	{URI: "truss://guide/mcp", Name: "MCP 指南", Description: "MCP 工具清单、写工具边界与文档资源入口", MimeType: "text/markdown", topic: "mcp"},
	{URI: "truss://guide/architecture", Name: "架构指南", Description: "架构、包结构与边界", MimeType: "text/markdown", topic: "architecture"},
	{URI: "truss://guide/templates", Name: "项目模板指南", Description: "project init 模板接口", MimeType: "text/markdown", topic: "templates"},
	{URI: "truss://guide/notes", Name: "随笔", Description: "临时、尚未规划的想法池（不承诺路线）", MimeType: "text/markdown", topic: "notes"},
}

func resourcesList() any {
	resources := append([]resourceDef{}, fixedResources...)
	for _, t := range contractdocs.Topics() {
		resources = append(resources, resourceDef{
			URI:         "truss://doc/" + t.ID,
			Name:        "docs/" + t.ID,
			Description: t.Description,
			MimeType:    "text/markdown",
			topic:       t.ID,
		})
	}
	return map[string]any{"resources": resources}
}

func resourcesRead(params []byte) (any, *rpcError) {
	var p struct {
		URI string `json:"uri"`
	}
	if err := decodeStrict(params, &p); err != nil {
		return nil, &rpcError{Code: -32602, Message: "Invalid params: 需要 {uri}"}
	}
	uri := strings.TrimSpace(p.URI)
	if strings.HasPrefix(uri, "truss://rule/") {
		id := strings.TrimPrefix(uri, "truss://rule/")
		text, err := contractdocs.Explain(id)
		if err != nil {
			return nil, &rpcError{Code: -32602, Message: err.Error()}
		}
		return resourceContent(uri, text), nil
	}
	if topic, ok := strings.CutPrefix(uri, "truss://doc/"); ok {
		text, err := contractdocs.ReadTopic(topic)
		if err != nil {
			return nil, &rpcError{Code: -32602, Message: err.Error()}
		}
		return resourceContent(uri, text), nil
	}
	for _, r := range fixedResources {
		if r.URI != uri {
			continue
		}
		var text string
		var err error
		if r.file != "" {
			text, err = contractdocs.ReadFile(r.file)
		} else {
			text, err = contractdocs.ReadTopic(r.topic)
		}
		if err != nil {
			return nil, &rpcError{Code: -32603, Message: err.Error()}
		}
		return resourceContent(uri, text), nil
	}
	return nil, &rpcError{Code: -32602, Message: fmt.Sprintf(
		"未知 resource %q；可用 truss://doc/<topic>（topic: %s），或调用 resources/list 查看固定资源",
		uri, contractdocs.TopicIDs())}
}

func resourceContent(uri, text string) any {
	return map[string]any{"contents": []map[string]any{{
		"uri": uri, "mimeType": "text/markdown", "text": text,
	}}}
}
