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
	"sync"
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

// ReadFile 读逻辑根下的文件（缺省 plugin: 插件数据目录；workspace:/project:/run: 需要对应根能力）。
// 能力名统一发 fs.read；具体逻辑根需要的能力由宿主的 capForRoot 按 path 前缀决定（CR-097）。
func ReadFile(ctx context.Context, path string) ([]byte, error) {
	raw, err := callHost(ctx, "fs.read", map[string]any{"path": path})
	if err != nil {
		return nil, err
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return []byte(s), nil
}

// RequestPermission 向宿主申请一个当前 allowlist 未允许、但 manifest 已声明的能力。
// 返回宿主登记的 approval JSON；实际授权仍需 agent/human 通过审批通道决定。
func RequestPermission(ctx context.Context, capabilityName, reason string) (json.RawMessage, error) {
	h, err := hostFrom(ctx)
	if err != nil {
		return nil, err
	}
	if h.addr == "" {
		return nil, errors.New("sdk: 未设置 TRUSS_HOST_ADDR")
	}
	body, err := json.Marshal(map[string]any{"capability": capabilityName, "reason": reason})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+h.addr+"/v1/permissions/request", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Truss-Token", h.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sdk: 申请权限 %s 失败: %w", capabilityName, err)
	}
	defer resp.Body.Close()
	var out struct {
		Approval json.RawMessage `json:"approval"`
		Error    string          `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Error != "" {
		return nil, fmt.Errorf("sdk: %s", out.Error)
	}
	return out.Approval, nil
}

// WriteFile 写逻辑根下的文件（缺省 plugin: 插件数据目录；workspace:/project:/run: 需要对应根能力）。
// 能力名统一发 fs.write；具体逻辑根需要的能力由宿主的 capForRoot 按 path 前缀决定（CR-097）。
func WriteFile(ctx context.Context, path string, data []byte) error {
	_, err := callHost(ctx, "fs.write", map[string]any{
		"path": path,
		"data": string(data),
	})
	return err
}

// Stat 查询逻辑根文件信息（fs.stat）。
func Stat(ctx context.Context, path string) (FileInfo, error) {
	var info FileInfo
	out, err := callHost(ctx, "fs.stat", map[string]any{"path": path})
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return info, fmt.Errorf("sdk: fs.stat 响应不是合法 JSON: %w", err)
	}
	return info, nil
}

// List 列出逻辑根目录项名字（fs.list）。
func List(ctx context.Context, path string) ([]string, error) {
	out, err := callHost(ctx, "fs.list", map[string]any{"path": path})
	if err != nil {
		return nil, err
	}
	var names []string
	if err := json.Unmarshal(out, &names); err != nil {
		return nil, fmt.Errorf("sdk: fs.list 响应不是合法 JSON: %w", err)
	}
	return names, nil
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
// 注意（CR-110）：不要在 Startup 钩子里调用 Call——宿主 Open 仍持有 openMu 等待本插件健康检查，会自阻塞超时。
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

// eventToolName 是 SDK 自动处理的保留工具名，和 internal/support/bus.EventToolName 一致；用户工具不应使用该名字。
const eventToolName = "__truss_event"

var eventHandlers = struct {
	sync.Mutex
	byTopic map[string][]func(context.Context, []byte) error
}{byTopic: map[string][]func(context.Context, []byte) error{}}

// postHost 向宿主事件总线端点发请求并解 {data,error}；超时沿用 TRUSS_CALL_TIMEOUT（默认 30s）。
func postHost(ctx context.Context, h *host, path string, payload any) (json.RawMessage, error) {
	if h.addr == "" {
		return nil, errors.New("sdk: 未设置 TRUSS_HOST_ADDR")
	}
	body, err := json.Marshal(payload)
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
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, "http://"+h.addr+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Truss-Token", h.token)
	req.Header.Set("X-Truss-Call-Depth", strconv.Itoa(callDepth(ctx))) // 由宿主投递计 +1，SDK 不额外加（CR-200）
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sdk: 请求 %s 失败: %w", path, err)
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
		return nil, fmt.Errorf("sdk: %s 返回状态码 %d", path, resp.StatusCode)
	}
	return out.Data, nil
}

// Publish 向 topic 发布一条 JSON 事件（要求宿主允许 bus.publish；data 必须是合法 JSON）。
// 投递是同步的：所有订阅者的 __truss_event 处理完成后才返回；任一订阅者失败则返回错误（其它订阅者仍会收到）。
func Publish(ctx context.Context, topic string, data []byte) error {
	h, err := hostFrom(ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(topic) == "" {
		return errors.New("sdk: Publish 需要 topic")
	}
	if len(data) == 0 {
		data = []byte("null")
	}
	if !json.Valid(data) {
		return errors.New("sdk: Publish data 必须是合法 JSON")
	}
	_, err = postHost(ctx, h, "/v1/bus/publish", map[string]any{"topic": topic, "data": json.RawMessage(data)})
	return err
}

// Subscribe 向宿主登记 topic 订阅，并在本进程注册事件处理函数（要求宿主允许 bus.subscribe）。
// handler 收到事件 data 的原始 JSON；可在 Startup 钩子里调用（只做注册，不触发宿主 Open）。
func Subscribe(ctx context.Context, topic string, handler func(ctx context.Context, data []byte) error) error {
	h, err := hostFrom(ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(topic) == "" {
		return errors.New("sdk: Subscribe 需要 topic")
	}
	if handler == nil {
		return errors.New("sdk: Subscribe 需要 handler")
	}
	if _, err := postHost(ctx, h, "/v1/bus/subscribe", map[string]any{"topic": topic}); err != nil {
		return err
	}
	eventHandlers.Lock()
	eventHandlers.byTopic[topic] = append(eventHandlers.byTopic[topic], handler)
	eventHandlers.Unlock()
	return nil
}

// deliverEvent 是宿主 __truss_event 工具的本地处理：按 topic 调本进程注册的所有 handler。
func deliverEvent(ctx context.Context, payload json.RawMessage) (int, error) {
	var ev struct {
		Topic string          `json:"topic"`
		Data  json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return 0, fmt.Errorf("sdk: 事件载荷不是合法 JSON: %w", err)
	}
	eventHandlers.Lock()
	hs := append([]func(context.Context, []byte) error(nil), eventHandlers.byTopic[ev.Topic]...)
	eventHandlers.Unlock()
	data := []byte(ev.Data)
	if len(data) == 0 {
		data = []byte("null")
	}
	for _, h := range hs {
		if err := h(ctx, data); err != nil {
			return 0, err
		}
	}
	return len(hs), nil
}
