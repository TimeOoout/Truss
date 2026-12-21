//go:build wasip1

// 本文件（capability_wasip1.go）：wasm 的 SDK 能力桥（M10 第二版）。
//
// 工具里调用 ReadFile/WriteFile 时，向 stdout 写一行宿主能力请求：
//
//	{"host_id":1,"capability":"fs.read","args":{"path":"plugin:data/x"}}
//
// 宿主 runtime.Wasm 在等工具应答的循环里处理该请求，把 {host_id,data|error} 写回 stdin。
// 桥接旧 fs.read/write/stat/list、句柄式只读 fs.open/read/close（handle 表在宿主 wasm 实例内）、
// plugin.call、bus.publish/subscribe；DataDir 读 TRUSS_PLUGIN_DATA。
//
// truss: v2.3.0-alpha
package sdk

import (
	"bufio"
	"context"
	"encoding/base64"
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

// RequestPermission 申请一个当前 allowlist 未允许、但 manifest 已声明的能力。
// wasm 侧把 permission.request 作为 host_id 能力请求发给宿主，返回 approval JSON。
func RequestPermission(ctx context.Context, capabilityName, reason string) (json.RawMessage, error) {
	return wasmHostCapability("permission.request", map[string]string{
		"capability": capabilityName,
		"reason":     reason,
	})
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

// FileHandle 是 wasip1 实例内由宿主 fs.open 返回的只读文件句柄。
//
// 句柄只在打开它的那次 wasm 实例、那个插件内有效：其它插件/实例、关闭后或伪造的 handle
// 都会被宿主拒绝；实例超时、Stop 退出时宿主也会关闭并清空全部句柄。
type FileHandle uint64

// OpenFile 通过宿主能力桥按逻辑根白名单打开只读文件（mode 目前只支持 "r"）。
// 打开不读文件内容，因此不受旧的整文件 16 MiB 上限限制；分块读取用 FileHandle.ReadAt。
func OpenFile(ctx context.Context, path, mode string) (FileHandle, error) {
	_ = ctx
	raw, err := wasmHostCapability("fs.open", map[string]string{"path": path, "mode": mode})
	if err != nil {
		return 0, err
	}
	var resp struct {
		Handle uint64 `json:"handle"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return 0, fmt.Errorf("sdk: fs.open 应答不是合法 JSON: %w", err)
	}
	if resp.Handle == 0 {
		return 0, errors.New("sdk: fs.open 应答缺少有效 handle")
	}
	return FileHandle(resp.Handle), nil
}

// ReadAt 从句柄读取从 offset 开始、最多 limit 字节的数据。
// eof 只有在读操作遇到文件末尾时才为 true；恰好读满最后一块时为 false，需再读一次得到空数据+true。
// data 在 wire 上是 base64；本方法返回解码后的原始字节。
func (h FileHandle) ReadAt(ctx context.Context, offset int64, limit int) ([]byte, bool, error) {
	_ = ctx
	if h == 0 {
		return nil, false, errors.New("sdk: 文件句柄无效")
	}
	raw, err := wasmHostCapability("fs.read", map[string]string{
		"handle": strconv.FormatUint(uint64(h), 10),
		"offset": strconv.FormatInt(offset, 10),
		"limit":  strconv.Itoa(limit),
	})
	if err != nil {
		return nil, false, err
	}
	var resp struct {
		Data string `json:"data"`
		EOF  bool   `json:"eof"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, false, fmt.Errorf("sdk: fs.read 应答不是合法 JSON: %w", err)
	}
	data, err := base64.StdEncoding.DecodeString(resp.Data)
	if err != nil {
		return nil, false, fmt.Errorf("sdk: fs.read 的 data 不是合法 base64: %w", err)
	}
	return data, resp.EOF, nil
}

// Close 关闭句柄；重复关闭或关闭不属于当前实例的 handle 会得到宿主错误。
func (h FileHandle) Close(ctx context.Context) error {
	_ = ctx
	if h == 0 {
		return errors.New("sdk: 文件句柄无效")
	}
	raw, err := wasmHostCapability("fs.close", map[string]string{
		"handle": strconv.FormatUint(uint64(h), 10),
	})
	if err != nil {
		return err
	}
	var resp struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return fmt.Errorf("sdk: fs.close 应答不是合法 JSON: %w", err)
	}
	if !resp.OK {
		return errors.New("sdk: fs.close 未确认关闭")
	}
	return nil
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
