//go:build !wasip1

// 本文件（capability.go）：插件侧的 sdk.ReadFile / WriteFile 等能力调用。
//
// 对外是普通函数，内部从 ctx 取宿主句柄：调用处干净，测试时可以往 ctx 里塞假宿主，不依赖全局状态。
//
// truss: v2.0.0-alpha

package sdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// host 是插件对宿主能力网关的句柄。
//
// 地址与令牌都来自宿主注入的环境变量：令牌防止同机其它进程冒充插件
// 调用宿主的能力接口。
type host struct {
	name  string // 插件名，宿主用它查能力策略
	addr  string
	token string
	dir   string // 插件数据目录（宿主分配）
}

// ErrNoHost 表示当前 ctx 里没有宿主句柄（通常是在测试或直接调用时漏了注入）。
var ErrNoHost = errors.New("sdk: 当前上下文没有宿主句柄")

type hostKey struct{}

// hostFrom 从 ctx 取宿主句柄。
func hostFrom(ctx context.Context) (*host, error) {
	h, ok := ctx.Value(hostKey{}).(*host)
	if !ok || h == nil {
		return nil, ErrNoHost
	}
	return h, nil
}

// withHost 把宿主句柄放进 ctx。
func withHost(ctx context.Context, h *host) context.Context {
	return context.WithValue(ctx, hostKey{}, h)
}

// newHost 从环境变量构造宿主句柄。
func newHost() *host {
	return &host{
		name:  os.Getenv("TRUSS_PLUGIN_NAME"),
		addr:  os.Getenv("TRUSS_HOST_ADDR"),
		token: os.Getenv("TRUSS_HOST_TOKEN"),
		dir:   os.Getenv("TRUSS_PLUGIN_DATA"),
	}
}

// callHost 调用一个能力，返回结果 JSON。
func callHost(ctx context.Context, capability string, args map[string]any) ([]byte, error) {
	h, err := hostFrom(ctx)
	if err != nil {
		return nil, err
	}
	if h.addr == "" {
		return nil, errors.New("sdk: 未设置 TRUSS_HOST_ADDR")
	}

	body, err := json.Marshal(map[string]any{
		"plugin":     h.name,
		"capability": capability,
		"args":       args,
	})
	if err != nil {
		return nil, err
	}

	// 超时可由宿主通过 TRUSS_CALL_TIMEOUT 覆盖（形如 10s），默认 30 秒。
	timeout := 30 * time.Second
	if v := os.Getenv("TRUSS_CALL_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			timeout = d
		}
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost,
		"http://"+h.addr+"/v1/capability", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Truss-Token", h.token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sdk: 调用能力 %s 失败: %w", capability, err)
	}
	defer resp.Body.Close()

	var out struct {
		Data  json.RawMessage `json:"data"`
		Error string          `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Error != "" {
		return nil, fmt.Errorf("sdk: %s", out.Error)
	}
	return out.Data, nil
}

// capabilityForPath 根据逻辑根前缀选择能力名：workspace:/project:/run: 各自独立，其余走 fs.*。
func capabilityForPath(path, fsCap, workspaceCap, projectCap, runCap string) string {
	switch {
	case strings.HasPrefix(path, "workspace:"):
		return workspaceCap
	case strings.HasPrefix(path, "project:"):
		return projectCap
	case strings.HasPrefix(path, "run:"):
		return runCap
	}
	return fsCap
}

// ReadFile 读逻辑根下的文件（缺省 plugin: 插件数据目录；workspace: 需 workspace.read）。
func ReadFile(ctx context.Context, path string) ([]byte, error) {
	raw, err := callHost(ctx, capabilityForPath(path, "fs.read", "workspace.read", "project.read", "run.read"), map[string]any{"path": path})
	if err != nil {
		return nil, err
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return []byte(s), nil
}

// WriteFile 写逻辑根下的文件（缺省 plugin: 插件数据目录；workspace: 需 workspace.write）。
func WriteFile(ctx context.Context, path string, data []byte) error {
	_, err := callHost(ctx, capabilityForPath(path, "fs.write", "workspace.write", "project.write", "run.write"), map[string]any{
		"path": path,
		"data": string(data),
	})
	return err
}

// DataDir 返回宿主分配给这个插件的数据目录。
func DataDir(ctx context.Context) (string, error) {
	h, err := hostFrom(ctx)
	if err != nil {
		return "", err
	}
	return h.dir, nil
}

// callDepthKey 是 SDK 侧的工具调用嵌套深度（来自宿主 /call 的 X-Truss-Call-Depth）。
type callDepthKey struct{}

func withCallDepth(ctx context.Context, depth int) context.Context {
	return context.WithValue(ctx, callDepthKey{}, depth)
}

func callDepth(ctx context.Context) int {
	if v, ok := ctx.Value(callDepthKey{}).(int); ok {
		return v
	}
	return 0
}

// Call 通过宿主代理调用一个已声明依赖边上的插件工具（M22，需要 manifest 声明 plugin.call 能力）。
// plugin 是插件短名（依赖声明里的 name）；input 与返回值都是原始 JSON。
func Call(ctx context.Context, plugin, tool string, input []byte) ([]byte, error) {
	h, err := hostFrom(ctx)
	if err != nil {
		return nil, err
	}
	if h.addr == "" {
		return nil, errors.New("sdk: 未设置 TRUSS_HOST_ADDR")
	}
	if strings.TrimSpace(plugin) == "" || strings.TrimSpace(tool) == "" {
		return nil, errors.New("sdk: Call 需要目标插件名和工具名")
	}
	if len(input) == 0 {
		input = []byte("{}")
	}
	body, err := json.Marshal(map[string]any{
		"target": plugin,
		"tool":   tool,
		"input":  json.RawMessage(input),
	})
	if err != nil {
		return nil, err
	}
	timeout := 30 * time.Second
	if v := os.Getenv("TRUSS_CALL_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			timeout = d
		}
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost,
		"http://"+h.addr+"/v1/plugin/call", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Truss-Token", h.token)
	req.Header.Set("X-Truss-Call-Depth", strconv.Itoa(callDepth(ctx)+1))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sdk: 调用插件 %s.%s 失败: %w", plugin, tool, err)
	}
	defer resp.Body.Close()
	var out struct {
		Data  json.RawMessage `json:"data"`
		Error string          `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Error != "" {
		return nil, fmt.Errorf("sdk: %s", out.Error)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sdk: 插件调用返回状态码 %d", resp.StatusCode)
	}
	return []byte(out.Data), nil
}
