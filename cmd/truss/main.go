// Command truss 是 Truss 桌面微内核框架的入口。
//
// 设计约束见 CONVENTIONS.md：核心只保留入口、调度、通信与生命周期管理，
// 业务能力全部外置为插件。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/TimeOoout/truss/internal/app"
)

// version 由构建时通过 -ldflags "-X main.version=..." 注入。
var version = "dev"

func main() {
	addr := flag.String("addr", "127.0.0.1:8420", "HTTP 监听地址")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Run(ctx, app.Config{Addr: *addr, Version: version}); err != nil {
		fmt.Fprintln(os.Stderr, "truss:", err)
		os.Exit(1)
	}
}
