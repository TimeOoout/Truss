// 本文件（host.go）：宿主进程启动（默认入口与 `truss serve` 共用），含可选交互 REPL（M33）。
//
// truss: v2.5.3-alpha
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/TimeOoout/truss/internal/app"
)

type hostOptions struct {
	Addr    string
	DataDir string
	Idle    time.Duration
	Repl    bool
}

func runHost(opts hostOptions) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dataDir := effectiveDataDir(opts.DataDir)
	addrReady := make(chan string, 1)
	onReady := func(actual string) {
		select {
		case addrReady <- actual:
		default:
		}
		_ = os.WriteFile(filepath.Join(dataDir, "truss.addr"), []byte(actual+"\n"), 0o644)
	}
	if opts.Repl {
		go runREPLReady(ctx, stop, opts.Addr, addrReady, dataDir)
	}
	if err := app.Run(ctx, app.Config{Addr: opts.Addr, Version: version, DataDir: opts.DataDir, IdleTimeout: opts.Idle, OnReady: onReady, BuiltinBundleIDs: builtinBundleIDs(), BuiltinBundleZip: builtinBundleZip}); err != nil {
		fmt.Fprintln(os.Stderr, "truss:", err)
		return 1
	}
	return 0
}
