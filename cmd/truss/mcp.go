// 本文件（mcp.go）：`truss mcp` 子命令 —— 以 stdio 运行 MCP 治理面（默认只读；-allow-write 启用具名写工具）。
//
// truss: v2.0.0-alpha
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/TimeOoout/truss/internal/adapters/mcp"
)

func runMCP(args []string) int {
	fs := flag.NewFlagSet("truss mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dataDir := fs.String("data", defaultDataDir(), "数据目录（status / logs 读取用）")
	addr := fs.String("addr", "", "运行中的宿主地址（MCP 写工具使用；默认读 <data>/truss.addr，否则 127.0.0.1:7777）")
	allowWrite := fs.Bool("allow-write", false, "显式启用 MCP 写工具（workflow/answer/plan/plugin lifecycle）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	*addr = resolveHostAddr(*addr, *dataDir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := mcp.Serve(ctx, os.Stdin, os.Stdout, mcp.Config{Version: version, DataDir: *dataDir, Addr: *addr, AllowWrite: *allowWrite}); err != nil {
		fmt.Fprintln(os.Stderr, "truss mcp:", err)
		return 1
	}
	return 0
}
