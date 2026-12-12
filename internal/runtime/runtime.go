// Package runtime 定义插件运行时的统一抽象，并提供 External（子进程）实现。
//
// 设计要点：
//
//   - 接口只有四个方法，调度层只依赖它，不关心插件是 WASM 还是子进程；
//   - 调用载荷统一用 JSON（json.RawMessage），宿主不做业务解析；
//   - 所有方法都接受 context，超时由调用方控制。
//
// 这一层刻意不碰文件系统、不碰权限——"插件能做什么"由能力网关决定，
// 运行时只负责"把插件跑起来并转发调用"。
// 本文件（runtime.go）：定义 Runtime 接口与调用协议（/health、/call）。
//
// truss: v1.0.9-beta.2
package runtime

import (
	"context"
	"encoding/json"
	"errors"
)

// Runtime 是插件运行时的统一接口。
//
// 生命周期：Start → （Health / Call）* → Stop。
// Health 与 Call 只在 Start 成功之后才有意义。
type Runtime interface {
	// Start 启动插件并等待它就绪。返回 nil 表示可以开始调用。
	Start(ctx context.Context) error

	// Health 探活。调度层在启动后继插件前会调用它。
	Health(ctx context.Context) error

	// Call 调用插件的一个工具方法。in 与返回值都是原始 JSON，
	// 宿主不解释其结构——结构由 Manifest 里的 inputSchema / outputSchema 描述。
	Call(ctx context.Context, method string, in json.RawMessage) (json.RawMessage, error)

	// Stop 停止插件并释放资源。可重复调用（幂等）。
	Stop(ctx context.Context) error
}

// 运行时错误。上层（调度 / Gate）据此区分失败原因，不要靠字符串匹配。
var (
	ErrAlreadyStarted = errors.New("runtime: 插件已经启动")
	ErrNotStarted     = errors.New("runtime: 插件尚未启动")
	ErrStopped        = errors.New("runtime: 插件已经停止")
	ErrTimeout        = errors.New("runtime: 操作超时")
	ErrUnhealthy      = errors.New("runtime: 健康检查失败")

	// ErrNotRestartable 表示这个运行时实例已经失败过，不能再启动。
	//
	// 运行时被设计成一次性对象：Start/Stop 的生命周期内只有一次启动机会。
	// 需要重启时由上层重新构造一个实例——这样 cmd、addr、exited 等状态
	// 都不必支持复用，也就不会出现「重启时 close 已关闭的 channel」这类问题。
	ErrNotRestartable = errors.New("runtime: 运行时实例已失效，请重新创建")
)

// 协议路径（v1 固定）。
//
// 之所以固定而不是让 Manifest 配：路径是可执行契约的一部分，
// 允许插件自定义只会让 SDK 与运行时之间的约定变复杂，收益接近于零。
const (
	PathHealth = "/health"
	PathCall   = "/call"
)

// CallRequest 是宿主发给插件的调用载荷。
type CallRequest struct {
	Method string          `json:"method"`
	Data   json.RawMessage `json:"data,omitempty"`
}

// CallResponse 是插件返回的载荷。
//
// 用 Error 字段而不是 HTTP 状态码表达业务错误：插件内部抛出异常时
// 仍然返回 200，由调用方根据 Error 判断——这样不会和传输层错误混淆。
type CallResponse struct {
	Data  json.RawMessage `json:"data,omitempty"`
	Error string          `json:"error,omitempty"`
}
