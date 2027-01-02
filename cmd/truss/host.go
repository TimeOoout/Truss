// 本文件（host.go）：宿主进程启动（默认入口与 `truss serve` 共用），含可选交互 REPL（M33）。
//
// truss: v2.7.11-alpha
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/TimeOoout/truss/internal/app"
	"github.com/TimeOoout/truss/internal/platform/datadir"
)

type hostOptions struct {
	Addr             string
	DataDir          string
	Idle             time.Duration
	Repl             bool
	RequireLocalAuth bool
}

func runHost(opts hostOptions) int {
	return runHostWith(opts, app.Run)
}

// hostRunner 是 app.Run 的测试缝：不启动真实宿主也能验证 PID 文件生命周期。
type hostRunner func(context.Context, app.Config) error

// runHostWith 启动宿主并维护 <data>/truss.pid，使 `truss stop` 对前台宿主同样生效。
//
// PID 在 OnReady 写入：此时 app.Run 已拿到 dataDir 单实例锁并绑定监听地址，
// 第二个宿主启动失败时不会覆盖正在运行宿主的 PID 文件（daemon 父进程先写的也是同一 child pid）。
// 退出时仅当文件内容仍是自己的 pid 才删除。
func runHostWith(opts hostOptions, run hostRunner) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dataDir := effectiveDataDir(opts.DataDir)
	pidPath := filepath.Join(dataDir, "truss.pid")
	addrReady := make(chan string, 1)
	onReady := func(actual string) error {
		var regErr error
		if err := writeOwnHostPID(pidPath); err != nil {
			fmt.Fprintln(os.Stderr, "truss: 警告: 写宿主 PID 失败:", err)
		}
		select {
		case addrReady <- actual:
		default:
		}
		if err := os.WriteFile(filepath.Join(dataDir, "truss.addr"), []byte(actual+"\n"), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "truss: 警告: 写宿主地址失败:", err)
		}
		if _, err := registerHostInstance(dataDir, actual); err != nil {
			fmt.Fprintln(os.Stderr, "truss: 警告: 写实例注册失败:", err)
			regErr = fmt.Errorf("写实例注册失败: %w", err)
		}
		return regErr
	}
	if opts.Repl {
		go runREPLReady(ctx, stop, opts.Addr, addrReady, dataDir)
	}
	defer removeOwnHostPID(pidPath)
	if err := run(ctx, app.Config{Addr: opts.Addr, Version: version, DataDir: opts.DataDir, IdleTimeout: opts.Idle, OnReady: onReady, BuiltinBundleIDs: builtinBundleIDs(), BuiltinBundleZip: builtinBundleZip, RequireLocalAuth: opts.RequireLocalAuth}); err != nil {
		fmt.Fprintln(os.Stderr, "truss:", err)
		return 1
	}
	return 0
}

// writeOwnHostPID writes the current process PID to <data>/truss.pid.
func writeOwnHostPID(pidPath string) error {
	dataDir := filepath.Dir(pidPath)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return datadir.AddHint(fmt.Errorf("创建数据目录失败: %w", err), dataDir)
	}
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
		return datadir.AddHint(fmt.Errorf("写宿主 PID 失败: %w", err), dataDir)
	}
	return nil
}

// removeOwnHostPID removes <data>/truss.pid only when it still records this process's PID.
func removeOwnHostPID(pidPath string) {
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		return
	}
	if strings.TrimSpace(string(raw)) != strconv.Itoa(os.Getpid()) {
		return
	}
	_ = os.Remove(pidPath)
}
