//go:build wasip1

// 本文件（serve_wasip1.go）：wasip1 产物的传输层 —— stdin/stdout NDJSON（M10 第一版）。
//
// 宿主 runtime.Wasm 用 wazero 启动本模块，写到 stdin 的请求行形如：
//
//	{"id":1,"method":"Echo","data":{...}}
//
// 应答行写到 stdout：
//
//	{"id":1,"data":{...}} 或 {"id":1,"error":"..."}
//
// 启动时先写一行 {"truss":"ready","tools":[...]}。工具调用与 ReadFile/WriteFile/Stat/List/Call/事件总线/DataDir
// 经宿主 stdio 能力桥/WASI 环境可用；HTTP 栈不在 wasm 里。
//
// truss: v2.1.1-alpha
package sdk

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
)

type wasmRequest struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Data   json.RawMessage `json:"data"`
	Depth  int             `json:"depth,omitempty"`
}

// wasmCurrentDepth 是当前工具调用的宿主嵌套深度（0=最外层），供 sdk.Call 传 depth+1。
var wasmCurrentDepth int

type wasmResponse struct {
	ID    uint64          `json:"id"`
	Data  json.RawMessage `json:"data,omitempty"`
	Error string          `json:"error,omitempty"`
}

// Serve 在 wasip1 上阻塞读 stdin 的请求行并写 stdout 应答行。
func Serve(p Plugin) {
	tools := make(map[string]Tool, len(p.Tools))
	names := make([]string, 0, len(p.Tools))
	for _, t := range p.Tools {
		tools[t.Name] = t
		names = append(names, t.Name)
	}
	initWasmIO()
	if p.Startup != nil {
		if err := p.Startup(context.Background()); err != nil {
			fmt.Fprintf(os.Stderr, "sdk: 启动钩子失败: %v\n", err)
		}
	}
	ready, _ := json.Marshal(map[string]any{"truss": "ready", "tools": names})
	ready = append(ready, '\n')
	if _, err := wasmIO.out.Write(ready); err != nil {
		return
	}
	if err := wasmIO.out.Flush(); err != nil {
		return
	}
	defer wasmIO.out.Flush()
	for {
		line, err := wasmIO.in.ReadBytes('\n')
		if len(line) > 0 {
			var req wasmRequest
			if jerr := json.Unmarshal(line, &req); jerr != nil {
				// 无效行不终止进程：写回一个 id=0 的错误，调用方会看到协议错误。
				_ = json.NewEncoder(wasmIO.out).Encode(wasmResponse{Error: "请求不是合法 JSON: " + jerr.Error()})
				_ = wasmIO.out.Flush()
				continue
			}
			resp := wasmResponse{ID: req.ID}
			if req.Method == "__truss_event" {
				wasmCurrentDepth = req.Depth
				n, evErr := deliverWasmEvent(context.Background(), req.Data)
				if evErr != nil {
					resp.Error = evErr.Error()
				} else {
					resp.Data = json.RawMessage(fmt.Sprintf(`{"delivered":%d}`, n))
				}
			} else if req.Method == "__ping" {
				resp.Data = json.RawMessage(`{"ok":true}`)
			} else if tool, ok := tools[req.Method]; ok && tool.Run != nil {
				wasmCurrentDepth = req.Depth
				data := []byte(req.Data)
				if len(data) == 0 {
					data = []byte("null")
				}
				outData, runErr := tool.Run(context.Background(), data)
				if runErr != nil {
					resp.Error = runErr.Error()
				} else {
					if len(outData) == 0 {
						outData = []byte("null")
					}
					resp.Data = json.RawMessage(outData)
				}
			} else {
				resp.Error = fmt.Sprintf("未知工具 %q", req.Method)
			}
			_ = json.NewEncoder(wasmIO.out).Encode(resp)
			_ = wasmIO.out.Flush()
		}
		if err != nil {
			return
		}
	}
}
