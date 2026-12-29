// 本文件（write_tools.go）：MCP 写工具（显式 -allow-write 启用）。
//
// 只通过运行中的 Truss 宿主 HTTP 端点做具名写操作：workflow_run / run_answer / twc plan·apply /
// plugin lifecycle。不暴露任意文件写或 shell；没有 -allow-write 时这些工具既不在列表中也不可调用。
//
// truss: v2.7.4-alpha
package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/platform/datadir"
	"github.com/TimeOoout/truss/twc/project"
)

func (s *server) hostDo(ctx context.Context, method, path string, body []byte, contentType string, wait bool, project ...string) (any, error) {
	addr := strings.TrimSpace(s.cfg.Addr)
	if addr == "" {
		addr = "127.0.0.1:7777"
	}
	if !strings.HasPrefix(addr, "http://") && !strings.HasPrefix(addr, "https://") {
		addr = "http://" + addr
	}
	var token string
	if len(project) > 0 && strings.TrimSpace(project[0]) != "" {
		pt, perr := s.projectTokenForHost(ctx, project[0])
		if perr != nil {
			return nil, perr
		}
		token = pt
	} else {
		rawToken, rerr := os.ReadFile(filepath.Join(s.cfg.DataDir, "admin.token"))
		if rerr != nil {
			return nil, datadir.AddHint(fmt.Errorf("读取管理员令牌失败（先启动 truss？）: %w", rerr), s.cfg.DataDir)
		}
		token = strings.TrimSpace(string(rawToken))
	}
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, addr+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Truss-Token", strings.TrimSpace(token))
	if path == "/v1/plugins/call" {
		req.Header.Set("X-Truss-Caller", "mcp")
	}
	if len(project) > 0 && strings.TrimSpace(project[0]) != "" {
		req.Header.Set("X-Truss-Project", strings.TrimSpace(project[0]))
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	if wait {
		client.Timeout = 0
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		msg := strings.TrimSpace(e.Error)
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		return nil, fmt.Errorf("宿主返回 %d: %s", resp.StatusCode, msg)
	}
	if len(raw) == 0 {
		return map[string]any{"ok": true}, nil
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{"raw": string(raw)}, nil
	}
	return out, nil
}

func writeJSONBody(v any) ([]byte, error) { return json.Marshal(v) }

func writeID(raw json.RawMessage) (id, node, answer string, runErr error) {
	var args struct {
		Run    string `json:"run"`
		ID     string `json:"id"`
		Node   string `json:"node"`
		Answer string `json:"answer"`
	}
	if err := decodeStrict(raw, &args); err != nil {
		return "", "", "", fmt.Errorf("参数不合法: %w", err)
	}
	id = strings.TrimSpace(args.Run)
	if id == "" {
		id = strings.TrimSpace(args.ID)
	}
	return id, args.Node, args.Answer, nil
}

func (s *server) writeTool(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	switch name {
	case "plugin_call":
		var args struct {
			Plugin string          `json:"plugin"`
			Tool   string          `json:"tool"`
			Input  json.RawMessage `json:"input"`
		}
		if err := decodeStrict(raw, &args); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		if strings.TrimSpace(args.Plugin) == "" || strings.TrimSpace(args.Tool) == "" {
			return nil, fmt.Errorf("plugin_call 需要 plugin 与 tool")
		}
		input := args.Input
		if len(input) == 0 || string(input) == "null" {
			input = json.RawMessage("{}")
		}
		body, _ := writeJSONBody(map[string]any{"plugin": args.Plugin, "tool": args.Tool, "input": input})
		return s.hostDo(ctx, http.MethodPost, "/v1/plugins/call", body, "application/json", false)
	case "workflow_run":
		var args struct {
			Dir      string                     `json:"dir"`
			Workflow string                     `json:"workflow"`
			RoundID  string                     `json:"roundId"`
			Fencing  uint64                     `json:"fencing"`
			Inputs   map[string]json.RawMessage `json:"inputs"`
		}
		if err := decodeStrict(raw, &args); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		dir, err := resolveMCPProjectDir(args.Dir)
		if err != nil {
			return nil, err
		}
		body, _ := writeJSONBody(map[string]any{"dir": dir, "workflow": args.Workflow, "roundId": args.RoundID, "fencing": args.Fencing, "inputs": args.Inputs})
		return s.hostDo(ctx, http.MethodPost, "/v1/project/run/async", body, "application/json", false, dir)
	case "run_list":
		var args struct{}
		if err := decodeStrict(raw, &args); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		dir, err := resolveMCPProjectDir("")
		if err != nil {
			return nil, err
		}
		return s.hostDo(ctx, http.MethodGet, "/v1/runs", nil, "", false, dir)
	case "run_get":
		id, _, _, err := writeID(raw)
		if err != nil {
			return nil, err
		}
		if id == "" {
			return nil, fmt.Errorf("run_get 需要 id")
		}
		dir, err := resolveMCPProjectDir("")
		if err != nil {
			return nil, err
		}
		return s.hostDo(ctx, http.MethodGet, "/v1/runs/"+url.PathEscape(id), nil, "", false, dir)
	case "run_answer":
		id, node, answer, err := writeID(raw)
		if err != nil {
			return nil, err
		}
		if id == "" || strings.TrimSpace(node) == "" {
			return nil, fmt.Errorf("run_answer 需要 run（或 id）与 node")
		}
		body, _ := writeJSONBody(map[string]any{"node": node, "answer": answer})
		dir, err := resolveMCPProjectDir("")
		if err != nil {
			return nil, err
		}
		return s.hostDo(ctx, http.MethodPost, "/v1/runs/"+url.PathEscape(id)+"/answer", body, "application/json", false, dir)
	case "twc_plan", "twc_apply":
		var args struct {
			Provider    string `json:"provider"`
			Intent      string `json:"intent"`
			Workflow    string `json:"workflow"`
			Dir         string `json:"dir"`
			Apply       bool   `json:"apply"`
			MaxAttempts int    `json:"maxAttempts"`
		}
		if err := decodeStrict(raw, &args); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		if strings.TrimSpace(args.Intent) == "" {
			return nil, fmt.Errorf("twc_plan 需要 intent")
		}
		request := map[string]any{"intent": args.Intent}
		if strings.TrimSpace(args.Workflow) != "" {
			request["workflow"] = args.Workflow
		}
		if args.MaxAttempts > 0 {
			request["limits"] = map[string]any{"maxAttempts": args.MaxAttempts}
		}
		apply := args.Apply || name == "twc_apply"
		dir, derr := resolveMCPProjectDir(args.Dir)
		if derr != nil {
			return nil, derr
		}
		body, _ := writeJSONBody(map[string]any{"provider": args.Provider, "request": request, "apply": apply, "dir": dir})
		return s.hostDo(ctx, http.MethodPost, "/v1/twc/plan", body, "application/json", true, dir)
	case "plugin_open", "plugin_close":
		var args struct {
			ID string `json:"id"`
		}
		if err := decodeStrict(raw, &args); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		if strings.TrimSpace(args.ID) == "" {
			return nil, fmt.Errorf("%s 需要 id", name)
		}
		path := "/v1/plugins/" + url.PathEscape(args.ID) + "/open"
		if name == "plugin_close" {
			path = "/v1/plugins/" + url.PathEscape(args.ID) + "/close"
		}
		return s.hostDo(ctx, http.MethodPost, path, nil, "", false)
	case "plugin_uninstall":
		var args struct {
			ID string `json:"id"`
		}
		if err := decodeStrict(raw, &args); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		if strings.TrimSpace(args.ID) == "" {
			return nil, fmt.Errorf("plugin_uninstall 需要 id")
		}
		return s.hostDo(ctx, http.MethodDelete, "/v1/plugins/"+url.PathEscape(args.ID), nil, "", false)
	case "plugin_install":
		var args struct {
			Path string `json:"path"`
		}
		if err := decodeStrict(raw, &args); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		if strings.TrimSpace(args.Path) == "" {
			return nil, fmt.Errorf("plugin_install 需要 path（本地 zip 路径）")
		}
		rawZip, err := os.ReadFile(args.Path)
		if err != nil {
			return nil, fmt.Errorf("读取插件包失败: %w", err)
		}
		return s.hostDo(ctx, http.MethodPost, "/v1/plugins/install", rawZip, "application/zip", false)
	case "approval_list":
		var args struct {
			Status  string `json:"status"`
			Project string `json:"project"`
		}
		if err := decodeStrict(raw, &args); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		path := "/v1/approvals"
		if strings.TrimSpace(args.Status) != "" {
			path += "?status=" + url.QueryEscape(strings.TrimSpace(args.Status))
		}
		project, perr := resolveMCPProjectDir(args.Project)
		if perr != nil {
			return nil, perr
		}
		return s.hostDo(ctx, http.MethodGet, path, nil, "", false, project)
	case "approval_answer":
		var args struct {
			ID       string `json:"id"`
			Decision string `json:"decision"`
			Scope    string `json:"scope"`
			Reason   string `json:"reason"`
			Project  string `json:"project"`
		}
		if err := decodeStrict(raw, &args); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		if strings.TrimSpace(args.ID) == "" || strings.TrimSpace(args.Decision) == "" {
			return nil, fmt.Errorf("approval_answer 需要 id 与 decision（approve / deny）")
		}
		body, _ := writeJSONBody(map[string]any{"decision": args.Decision, "scope": args.Scope, "reason": args.Reason})
		project, perr := resolveMCPProjectDir(args.Project)
		if perr != nil {
			return nil, perr
		}
		return s.hostDo(ctx, http.MethodPost, "/v1/approvals/"+url.PathEscape(args.ID)+"/decision", body, "application/json", false, project)
	case "goal_action":
		var args struct {
			Action  string         `json:"action"`
			Dir     string         `json:"dir"`
			Payload map[string]any `json:"payload"`
		}
		if err := decodeStrict(raw, &args); err != nil {
			return nil, fmt.Errorf("参数不合法: %w", err)
		}
		args.Action = strings.TrimSpace(args.Action)
		switch args.Action {
		case "start", "status", "context", "next", "check", "finish", "abort":
		default:
			return nil, fmt.Errorf("goal_action 不支持 action %q", args.Action)
		}
		dir, derr := resolveMCPProjectDir(args.Dir)
		if derr != nil {
			return nil, derr
		}
		payload := args.Payload
		if payload == nil {
			payload = map[string]any{}
		}
		payload["dir"] = dir
		body, _ := writeJSONBody(payload)
		return s.hostDo(ctx, http.MethodPost, "/v1/project/goal/"+args.Action, body, "application/json", false, dir)
	default:
		return nil, fmt.Errorf("%w: %s", errUnknownTool, name)
	}
}

func resolveMCPProjectDir(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		return wd, nil
	}
	return filepath.Abs(dir)
}

func canonicalMCPProjectDir(pjDir string) string {
	if abs, err := filepath.Abs(pjDir); err == nil {
		pjDir = abs
	}
	if real, err := filepath.EvalSymlinks(pjDir); err == nil {
		pjDir = real
	}
	return filepath.Clean(pjDir)
}

// projectTokenForHost 为 MCP 项目作用域解析 project token；缺失/过期时通过 admin ensure 重建（0082 route B）。
func (s *server) projectTokenForHost(ctx context.Context, dir string) (string, error) {
	pjDir, err := project.FindProjectRoot(dir)
	if err != nil {
		return "", err
	}
	pjDir = canonicalMCPProjectDir(pjDir)
	sum := sha256.Sum256([]byte(pjDir))
	id := hex.EncodeToString(sum[:8])
	tf := filepath.Join(s.cfg.DataDir, "projects", id, "project.token")
	if pi, perr := os.Stat(tf); perr == nil {
		stale := false
		if ai, aerr := os.Stat(filepath.Join(s.cfg.DataDir, "admin.token")); aerr == nil && ai.ModTime().After(pi.ModTime()) {
			stale = true
		}
		if !stale {
			if raw, rerr := os.ReadFile(tf); rerr == nil && strings.TrimSpace(string(raw)) != "" {
				return strings.TrimSpace(string(raw)), nil
			}
		}
	}
	adminRaw, err := os.ReadFile(filepath.Join(s.cfg.DataDir, "admin.token"))
	if err != nil {
		return "", datadir.AddHint(fmt.Errorf("读取管理员令牌失败（先启动 truss？）: %w", err), s.cfg.DataDir)
	}
	addr := strings.TrimSpace(s.cfg.Addr)
	if addr == "" {
		addr = "127.0.0.1:7777"
	}
	if !strings.HasPrefix(addr, "http://") && !strings.HasPrefix(addr, "https://") {
		addr = "http://" + addr
	}
	addr = strings.TrimRight(addr, "/")
	body, _ := json.Marshal(map[string]string{"dir": pjDir})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addr+"/v1/admin/projects/ensure", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Truss-Token", strings.TrimSpace(string(adminRaw)))
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ensure 项目 token 失败: %s", strings.TrimSpace(string(raw)))
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || strings.TrimSpace(out.Token) == "" {
		return "", fmt.Errorf("ensure 项目 token 响应非法")
	}
	token := strings.TrimSpace(out.Token)
	if err := os.MkdirAll(filepath.Dir(tf), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(tf, []byte(token+"\n"), 0o600); err != nil {
		return "", err
	}
	return token, nil
}

func writeToolDefinitions() []toolDef {
	obj := map[string]any{"type": "object"}
	props := func(m map[string]any, required ...string) map[string]any {
		out := map[string]any{"type": "object", "properties": m}
		if len(required) > 0 {
			out["required"] = required
		}
		return out
	}
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	_ = obj
	return []toolDef{
		{Name: "workflow_run", Description: "写：非阻塞启动项目 workflow（POST /v1/project/run/async），返回 runId/当前状态；active round 内需传 roundId/fencing。", InputSchema: props(map[string]any{"dir": str("项目目录（可选）"), "workflow": str("workflow id（可选；多个时必须指定）"), "roundId": str("可选 active round id"), "fencing": map[string]any{"type": "integer", "description": "可选 active round fencingToken"}, "inputs": map[string]any{"type": "object", "description": "0088 workflow inputs 对象"}})},
		{Name: "run_list", Description: "读：宿主运行历史（GET /v1/runs）。", InputSchema: props(map[string]any{})},
		{Name: "run_get", Description: "读：单个 run 状态 / pendingDecision（GET /v1/runs/{id}）。", InputSchema: props(map[string]any{"id": str("run id")}, "id")},
		{Name: "run_answer", Description: "写：回答等待中的 workflow decision 节点（POST /v1/runs/{id}/answer）。", InputSchema: props(map[string]any{"run": str("run id（或 id）"), "id": str("run id 别名"), "node": str("decision 节点 id"), "answer": str("回答文本")}, "node")},
		{Name: "twc_plan", Description: "读/写：调用 TWC planner（POST /v1/twc/plan）；apply=true 才写回项目。", InputSchema: props(map[string]any{"provider": str("可选 planner provider"), "intent": str("意图"), "workflow": str("目标 workflow id"), "dir": str("目标项目目录"), "apply": map[string]any{"type": "boolean"}, "maxAttempts": map[string]any{"type": "integer"}}, "intent")},
		{Name: "twc_apply", Description: "写：同 twc_plan 并强制 apply=true（候选校验通过后写回项目）。", InputSchema: props(map[string]any{"provider": str("可选 planner provider"), "intent": str("意图"), "workflow": str("目标 workflow id"), "dir": str("目标项目目录"), "maxAttempts": map[string]any{"type": "integer"}}, "intent")},
		{Name: "plugin_install", Description: "写：安装本地 python/exec/wasm 插件 zip（POST /v1/plugins/install）。", InputSchema: props(map[string]any{"path": str("本地 zip 文件路径")}, "path")},
		{Name: "plugin_uninstall", Description: "写：卸载插件（DELETE /v1/plugins/{id}）。", InputSchema: props(map[string]any{"id": str("插件节点 id（name@version）")}, "id")},
		{Name: "plugin_open", Description: "写：按需打开插件及硬依赖闭包。", InputSchema: props(map[string]any{"id": str("插件节点 id（name@version）")}, "id")},
		{Name: "plugin_call", Description: "写：standalone 插件直调（无项目/无 round；管理员 POST /v1/plugins/call）。返回 plugin/version/data。", InputSchema: props(map[string]any{"plugin": str("插件短名或 name@version"), "tool": str("工具名"), "input": map[string]any{"type": "object", "description": "工具 input JSON 对象（默认 {}）"}}, "plugin", "tool")},
		{Name: "plugin_close", Description: "写：关闭插件（含依赖它的运行中插件）。", InputSchema: props(map[string]any{"id": str("插件节点 id（name@version）")}, "id")},
		{Name: "approval_list", Description: "读：列出运行时权限审批（默认全部；status=pending 过滤）。", InputSchema: props(map[string]any{"status": str("可选状态过滤"), "project": str("可选项目目录（多项目上下文）")})},
		{Name: "approval_answer", Description: "写：审批一个 pending 权限申请（POST /v1/approvals/{id}/decision；MCP 通道 actor=agent，human-only 需人类凭据）。", InputSchema: props(map[string]any{"id": str("approval id"), "decision": str("approve / deny"), "scope": str("once / run"), "reason": str("可选理由"), "project": str("可选项目目录（多项目上下文）")}, "id", "decision")},
		{Name: "goal_action", Description: "写：Goal Host API（start/status/context/next/check/finish/abort），payload 为完整 JSON 参数（dir 由 MCP cwd 解析）。", InputSchema: props(map[string]any{"action": str("start/status/context/next/check/finish/abort"), "dir": str("项目目录（可选）"), "payload": map[string]any{"type": "object", "description": "goal 参数，例如 start 的 goal/stages/budget"}}, "action")},
	}
}
