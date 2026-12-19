//go:build wasip1

// 本文件（capability_wasip1.go）：wasm 的 SDK 能力桥（M10 第二版）。
//
// 工具里调用 ReadFile/WriteFile 时，向 stdout 写一行宿主能力请求：
//
//	{"host_id":1,"capability":"fs.read","args":{"path":"plugin:data/x"}}
//
// 宿主 runtime.Wasm 在等工具应答的循环里处理该请求，把 {host_id,data|error} 写回 stdin。
// 桥接 fs.read/write/stat/list、plugin.call、bus.publish/subscribe；DataDir 读 TRUSS_PLUGIN_DATA。
//
// truss: v2.2.0-alpha
package sdk

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
)

var wasmIO = struct {
	mu   sync.Mutex
	in   *bufio.Reader
	out  *bufio.Writer
	next uint64
}{}

func initWasmIO() {
	wasmIO.in = bufio.NewReader(os.Stdin)
	wasmIO.out = bufio.NewWriter(os.Stdout)
}

func wasmHostCapability(capability string, args map[string]string) (json.RawMessage, error) {
	wasmIO.mu.Lock()
	defer wasmIO.mu.Unlock()
	if wasmIO.in == nil {
		return nil, errors.New("sdk: wasm 传输层未初始化")
	}
	wasmIO.next++
	id := wasmIO.next
	req, _ := json.Marshal(map[string]any{"host_id": id, "capability": capability, "args": args})
	req = append(req, '\n')
	if _, err := wasmIO.out.Write(req); err != nil {
		return nil, err
	}
	if err := wasmIO.out.Flush(); err != nil {
		return nil, err
	}
	line, err := wasmIO.in.ReadBytes('\n')
	if err != nil {
		return nil, fmt.Errorf("sdk: 读宿主能力应答失败: %w", err)
	}
	var resp struct {
		HostID uint64          `json:"host_id"`
		Data   json.RawMessage `json:"data"`
		Error  string          `json:"error"`
	}
	if err := json.Unmarshal(line, &resp); err != nil {
		return nil, fmt.Errorf("sdk: 宿主能力应答不是合法 JSON: %w", err)
	}
	if resp.HostID != id {
		return nil, fmt.Errorf("sdk: 宿主能力应答 id 不匹配: got %d want %d", resp.HostID, id)
	}
	if resp.Error != "" {
		return nil, errors.New(resp.Error)
	}
	return resp.Data, nil
}

// ReadFile 通过宿主能力网关读逻辑根文件（统一 fs.read）。
func ReadFile(ctx context.Context, path string) ([]byte, error) {
	_ = ctx
	raw, err := wasmHostCapability("fs.read", map[string]string{"path": path})
	if err != nil {
		return nil, err
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return nil, fmt.Errorf("sdk: fs.read 应答不是字符串: %w", err)
	}
	return []byte(text), nil
}

// WriteFile 通过宿主能力网关写逻辑根文件（统一 fs.write）。
func WriteFile(ctx context.Context, path string, data []byte) error {
	_ = ctx
	_, err := wasmHostCapability("fs.write", map[string]string{"path": path, "data": string(data)})
	return err
}

// Stat 查询逻辑根文件信息（经宿主能力桥 fs.stat）。
func Stat(ctx context.Context, path string) (FileInfo, error) {
	_ = ctx
	var info FileInfo
	raw, err := wasmHostCapability("fs.stat", map[string]string{"path": path})
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return info, fmt.Errorf("sdk: fs.stat 响应不是合法 JSON: %w", err)
	}
	return info, nil
}

// List 列出逻辑根目录项名字（经宿主能力桥 fs.list）。
func List(ctx context.Context, path string) ([]string, error) {
	_ = ctx
	raw, err := wasmHostCapability("fs.list", map[string]string{"path": path})
	if err != nil {
		return nil, err
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil {
		return nil, fmt.Errorf("sdk: fs.list 响应不是合法 JSON: %w", err)
	}
	return names, nil
}

// DataDir 返回宿主通过 WASI 环境注入的插件数据目录（不 preopen 目录本身）。
func DataDir(ctx context.Context) (string, error) {
	_ = ctx
	dir := os.Getenv("TRUSS_PLUGIN_DATA")
	if dir == "" {
		return "", errors.New("sdk: 宿主未注入 TRUSS_PLUGIN_DATA")
	}
	return dir, nil
}

// Call 经 stdio 能力桥调用另一插件工具（宿主注入 plugin.call 处理；深度按外层 1 计，第一版不传嵌套深度）。
func Call(ctx context.Context, plugin, tool string, input []byte) ([]byte, error) {
	_ = ctx
	if len(input) == 0 {
		input = []byte("null")
	}
	raw, err := wasmHostCapability("plugin.call", map[string]string{
		"target": plugin, "tool": tool, "input": string(input), "depth": strconv.Itoa(wasmCurrentDepth + 1),
	})
	if err != nil {
		return nil, err
	}
	return []byte(raw), nil
}

// wasmEventHandlers 是 wasip1 进程内的 topic → handler 表（订阅宿主事件总线）。
var wasmEventHandlers = struct {
	mu      sync.Mutex
	byTopic map[string][]func(context.Context, []byte) error
}{byTopic: map[string][]func(context.Context, []byte) error{}}

// Publish 经 stdio 能力桥向宿主事件总线发布一条 JSON 事件（要求宿主允许 bus.publish）。
func Publish(ctx context.Context, topic string, data []byte) error {
	_ = ctx
	if len(data) == 0 {
		data = []byte("null")
	}
	if !json.Valid(data) {
		return errors.New("sdk: Publish data 必须是合法 JSON")
	}
	_, err := wasmHostCapability("bus.publish", map[string]string{"topic": topic, "data": string(data)})
	return err
}

// Subscribe 经 stdio 能力桥向宿主登记 topic，并在本进程保存 handler（要求宿主允许 bus.subscribe）。
func Subscribe(ctx context.Context, topic string, handler func(ctx context.Context, data []byte) error) error {
	_ = ctx
	if handler == nil {
		return errors.New("sdk: Subscribe 需要 handler")
	}
	if _, err := wasmHostCapability("bus.subscribe", map[string]string{"topic": topic}); err != nil {
		return err
	}
	wasmEventHandlers.mu.Lock()
	wasmEventHandlers.byTopic[topic] = append(wasmEventHandlers.byTopic[topic], handler)
	wasmEventHandlers.mu.Unlock()
	return nil
}

// deliverWasmEvent 处理宿主 __truss_event 工具调用，按 topic 调本进程注册的 handler。
func deliverWasmEvent(ctx context.Context, payload json.RawMessage) (int, error) {
	var ev struct {
		Topic string          `json:"topic"`
		Data  json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(payload, &ev); err != nil {
		return 0, fmt.Errorf("sdk: 事件载荷不是合法 JSON: %w", err)
	}
	wasmEventHandlers.mu.Lock()
	hs := append([]func(context.Context, []byte) error(nil), wasmEventHandlers.byTopic[ev.Topic]...)
	wasmEventHandlers.mu.Unlock()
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
