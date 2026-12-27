// 本文件（resources.go）：MCP resources —— 内嵌 schema / guide / rule 文档按需读取（M31）。
//
// truss: v2.5.1-alpha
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
}

var fixedResources = []resourceDef{
	{"truss://schema/twc", "TWC L1 schema", "project / workspace / workflow 契约与 P-*/W-* 规则", "text/markdown"},
	{"truss://schema/plugin-manifest", "Plugin manifest schema", "plugin.json 字段与 M-* 规则", "text/markdown"},
	{"truss://guide/plugin", "写插件指南", "manifest、SDK 能力、入口与限制", "text/markdown"},
	{"truss://guide/plugin-ui", "插件 Web UI 指南", "静态资源、ticket/cookie、postMessage bridge 与 CSP", "text/markdown"},
	{"truss://guide/workbench", "工作台指南", "登录、快照、控制操作、SSE 与自动刷新", "text/markdown"},
	{"truss://guide/workflow", "workflow 指南", "workflow JSON、decision 节点与检查点", "text/markdown"},
	{"truss://guide/quickstart", "Quickstart", "单 exe 开始项目", "text/markdown"},
	{"truss://guide/agent-hooks", "Agent hooks 指南", "hook 与 decision 交互", "text/markdown"},
}

func resourcesList() any {
	return map[string]any{"resources": fixedResources}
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
	fileByName := map[string]string{}
	for _, r := range fixedResources {
		switch r.URI {
		case "truss://schema/twc":
			fileByName[r.URI] = "twc-schemas.md"
		case "truss://schema/plugin-manifest":
			fileByName[r.URI] = "manifest.md"
		case "truss://guide/plugin":
			fileByName[r.URI] = "plugin"
		case "truss://guide/plugin-ui":
			fileByName[r.URI] = "plugin-ui"
		case "truss://guide/workbench":
			fileByName[r.URI] = "workbench"
		case "truss://guide/workflow":
			fileByName[r.URI] = "workflow"
		case "truss://guide/quickstart":
			fileByName[r.URI] = "quickstart"
		case "truss://guide/agent-hooks":
			fileByName[r.URI] = "agent-hooks"
		}
	}
	key, ok := fileByName[uri]
	if !ok {
		return nil, &rpcError{Code: -32602, Message: fmt.Sprintf("未知 resource %q", uri)}
	}
	var text string
	var err error
	if key == "twc-schemas.md" || key == "manifest.md" {
		text, err = contractdocs.ReadFile(key)
	} else {
		text, err = contractdocs.ReadTopic(key)
	}
	if err != nil {
		return nil, &rpcError{Code: -32603, Message: err.Error()}
	}
	return resourceContent(uri, text), nil
}

func resourceContent(uri, text string) any {
	return map[string]any{"contents": []map[string]any{{
		"uri": uri, "mimeType": "text/markdown", "text": text,
	}}}
}
