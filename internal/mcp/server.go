// Package mcp 提供 Truss 的 MCP（Model Context Protocol）治理面。
//
// 传输：MCP stdio —— 换行分隔（或直接拼接）的 JSON-RPC 2.0 消息，stdin 进、stdout 出；
// stdout 只写协议消息，诊断信息写 stderr（由调用方负责）。
// 能力：initialize / ping / tools/list / tools/call；默认只读工具 + round 检查点写；
// 显式 -allow-write 时再暴露具名写工具（workflow_run / run_answer / twc_plan·apply / plugin lifecycle），
// 这些工具通过运行中的宿主 HTTP 执行，不暴露任意文件写或 shell。
//
// 本文件（server.go）：JSON-RPC 2.0 传输与 MCP 方法分发。
//
// truss: v2.0.0-alpha
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Config 是 MCP server 的只读配置。
type Config struct {
	Version    string
	DataDir    string // 默认 .truss，用于 status / logs 读取
	Addr       string // 运行中宿主地址（写工具使用；默认 127.0.0.1:7777）
	AllowWrite bool   // 显式授权后才暴露写工具
}

type server struct {
	cfg Config
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// 支持的 MCP 协议版本（服务器声明自己支持的；客户端请求在其中则原样回显）。
var supportedProtocols = []string{"2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25"}

// maxRPCMessageBytes 是单条 JSON-RPC 消息（一行）的字节上限（CR-104）。
const maxRPCMessageBytes = 2 << 20

// Serve 从 in 读取换行分隔的 JSON-RPC 消息并把响应写到 out，直到 EOF 或 ctx 取消。
func Serve(ctx context.Context, in io.Reader, out io.Writer, cfg Config) error {
	if cfg.Version == "" {
		cfg.Version = "dev"
	}
	if cfg.DataDir == "" {
		cfg.DataDir = ".truss"
	}
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:7777"
	}
	s := &server{cfg: cfg}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64*1024), maxRPCMessageBytes)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)

	for sc.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			// 无法解析的请求：按 JSON-RPC 回 parse error（id 为 null）。
			_ = enc.Encode(rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"),
				Error: &rpcError{Code: -32700, Message: "Parse error"}})
			continue
		}
		if len(req.ID) == 0 {
			// notification（如 notifications/initialized、notifications/cancelled）：不回复。
			continue
		}
		resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
		res, rerr := s.handle(ctx, req.Method, req.Params)
		if rerr != nil {
			resp.Error = rerr
		} else {
			resp.Result = res
		}
		if err := enc.Encode(resp); err != nil {
			return fmt.Errorf("mcp: 写响应失败: %w", err)
		}
	}
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("mcp: 单条消息超过 %d 字节或读取失败: %w", maxRPCMessageBytes, err)
	}
	return nil
}

func (s *server) handle(ctx context.Context, method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(params, &p)
		ver := "2024-11-05"
		for _, v := range supportedProtocols {
			if p.ProtocolVersion == v {
				ver = v
				break
			}
		}
		return map[string]any{
			"protocolVersion": ver,
			"capabilities": map[string]any{
				"tools":     map[string]any{"listChanged": false},
				"resources": map[string]any{"listChanged": false, "subscribe": false},
			},
			"serverInfo": map[string]any{"name": "truss", "version": s.cfg.Version},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": toolDefinitions(s.cfg.AllowWrite)}, nil
	case "resources/list":
		return resourcesList(), nil
	case "resources/read":
		return resourcesRead(params)
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
			return nil, &rpcError{Code: -32602, Message: "Invalid params: 需要 name 与 arguments"}
		}
		args := p.Arguments
		if len(args) == 0 || string(args) == "null" {
			args = json.RawMessage("{}")
		}
		out, err := s.callTool(ctx, p.Name, args)
		if err != nil {
			if errors.Is(err, errUnknownTool) {
				return nil, &rpcError{Code: -32602, Message: err.Error()}
			}
			return toolTextResult(err.Error(), true), nil
		}
		raw, merr := json.MarshalIndent(out, "", "  ")
		if merr != nil {
			return nil, &rpcError{Code: -32603, Message: "结果序列化失败: " + merr.Error()}
		}
		return toolTextResult(string(raw), false), nil
	default:
		return nil, &rpcError{Code: -32601, Message: "Method not found: " + method}
	}
}

// toolContent 是 MCP tool result 的 content item（text 类型）。
type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// toolResult 是 tools/call 的结果形状。
type toolResult struct {
	Content []toolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

func toolTextResult(text string, isErr bool) toolResult {
	return toolResult{Content: []toolContent{{Type: "text", Text: text}}, IsError: isErr}
}
