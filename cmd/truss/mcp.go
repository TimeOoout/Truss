// 本文件（mcp.go）：`truss mcp` 子命令 —— 以 stdio 运行只读 MCP 治理面。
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

	"github.com/TimeOoout/truss/internal/mcp"
)

func runMCP(args []string) int {
	fs := flag.NewFlagSet("truss mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dataDir := fs.String("data", ".truss", "数据目录（status / logs 读取用）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := mcp.Serve(ctx, os.Stdin, os.Stdout, mcp.Config{Version: version, DataDir: *dataDir}); err != nil {
		fmt.Fprintln(os.Stderr, "truss mcp:", err)
		return 1
	}
	return 0
}
