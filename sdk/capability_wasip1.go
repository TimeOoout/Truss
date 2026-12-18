//go:build wasip1

// 本文件（capability_wasip1.go）：wasm 的 SDK 能力桥（M10 第二版）。
//
// 工具里调用 ReadFile/WriteFile 时，向 stdout 写一行宿主能力请求：
//
//	{"host_id":1,"capability":"fs.read","args":{"path":"plugin:data/x"}}
//
// 宿主 runtime.Wasm 在等工具应答的循环里处理该请求，把 {host_id,data|error} 写回 stdin。
// wasm 第一版只桥接 fs.read/fs.write；Call / 事件总线 / DataDir 仍是显式不支持（返回错误）。
//
// truss: v2.1.0-alpha
package sdk

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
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

// DataDir 在 wasm 第一版不可用（无插件目录 preopen）。
func DataDir(ctx context.Context) (string, error) {
	return "", errors.New("sdk: wasm 模式暂不支持 DataDir")
}

// Call 经 stdio 能力桥调用另一插件工具（宿主注入 plugin.call 处理；深度按外层 1 计，第一版不传嵌套深度）。
func Call(ctx context.Context, plugin, tool string, input []byte) ([]byte, error) {
	_ = ctx
	if len(input) == 0 {
		input = []byte("null")
	}
	raw, err := wasmHostCapability("plugin.call", map[string]string{
		"target": plugin, "tool": tool, "input": string(input),
	})
	if err != nil {
		return nil, err
	}
	return []byte(raw), nil
}

// Publish 在 wasm 第一版不可用。
func Publish(ctx context.Context, topic string, data []byte) error {
	return errors.New("sdk: wasm 模式暂不支持事件总线")
}

// Subscribe 在 wasm 第一版不可用。
func Subscribe(ctx context.Context, topic string, handler func(ctx context.Context, data []byte) error) error {
	return errors.New("sdk: wasm 模式暂不支持事件总线")
}
