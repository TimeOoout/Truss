// Package sdk 是插件作者面向的 API。
//
// 作者只写业务函数，不写传输层：
//
//	func main() {
//	    sdk.Serve(sdk.Plugin{
//	        Name: "text-tools",
//	        Tools: []sdk.Tool{{Name: "ToUpper", Run: toUpper}},
//	    })
//	}
//
// 同一份代码用 build tags 装配成两种产物：
//   - wasip1：导出 WASM 函数（M10 接入）；
//   - 其它平台：起本机 HTTP 服务，向宿主上报地址。
//
// 本文件（sdk.go）：插件作者面向的 Plugin / Tool 类型定义。
//
// truss: v1.0.9-beta.2
package sdk

import "context"

// Plugin 是一个插件的全部业务能力。
type Plugin struct {
	// Name / Version 会写进清单，建议与 manifest 保持一致。
	Name    string
	Version string

	Tools []Tool

	// Startup 在插件启动时执行一次，拿到的是注入了宿主句柄的 ctx。
	//
	// 存在的理由：启动期也要能用能力（例如恢复状态、追加日志），
	// 而作者在 main 里拿不到宿主句柄。
	Startup func(ctx context.Context) error
}

// Tool 是一个工具（MCP 里的 tool）。
//
// 输入输出都用原始 JSON：SDK 不替作者选序列化方式，
// 也避免把 JSON Schema 的类型系统搬进 Go 结构体。
type Tool struct {
	Name        string
	Description string

	// Run 是业务函数。in 是调用方给的 JSON，返回的 JSON 会原样回传。
	Run func(ctx context.Context, in []byte) ([]byte, error)
}

// FileInfo 是 Stat 返回的逻辑根文件信息（与宿主 fs.stat 的响应一致）。
type FileInfo struct {
	Size  int64 `json:"size"`
	IsDir bool  `json:"isDir"`
}
