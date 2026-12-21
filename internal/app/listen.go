// 本文件（listen.go）：单实例锁与端口回退监听。
//
// 技术路线：数据目录下 .lock 记 PID（O_EXCL 创建）；启动时若 PID 已死则清锁。
// 端口被占用时顺延最多 2 个端口，保证本机能起来。
//
// truss: v1.0.9-rc.3

package app

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// lockDataDir 在数据目录上建一个实例锁。
//
// 为什么需要：两个 truss 进程写同一个 index.json 会互相覆盖，
// 而且插件目录也会互相删除——IDE 里跑着一个、命令行又起一个就是这种场面。
//
// 取舍：进程被强杀时锁文件会残留，所以错误信息里给出路径与 PID，
// 明确告诉用户"确认没有实例后可以手动删"。不做自动清理——
// 猜错一次就会让两个进程同时跑，代价比手动删文件大。
func lockDataDir(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}

	path := filepath.Join(dir, ".lock")

	// 进程被强杀时锁会残留：先看持有者是否还活着，死了就清掉重来。
	if b, err := os.ReadFile(path); err == nil {
		v := strings.TrimSpace(string(b))
		if v == "" {
			// 空锁只有在超过 5 秒仍未写入 PID 时才视为残锁，避免删掉另一个进程刚 O_EXCL 建出的空文件（CR-202）。
			if fi, serr := os.Stat(path); serr == nil && time.Since(fi.ModTime()) > 5*time.Second {
				_ = os.Remove(path)
			}
		} else if pid, perr := strconv.Atoi(v); perr == nil && pid > 0 && !processAlive(pid) {
			_ = os.Remove(path)
		}
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if os.IsExist(err) {
			pid := "未知"
			if b, readErr := os.ReadFile(path); readErr == nil {
				if v := strings.TrimSpace(string(b)); v != "" {
					pid = v
				}
			}
			return nil, fmt.Errorf(
				"数据目录已被另一个 truss 进程占用（%s，PID=%s）；确认没有实例在跑之后，删除该锁文件再启动",
				path, pid)
		}
		return nil, fmt.Errorf("创建实例锁失败: %w", err)
	}

	_, _ = fmt.Fprintf(f, "%d", os.Getpid())
	_ = f.Close()

	return func() { _ = os.Remove(path) }, nil
}

// listenWithFallback 监听 addr；端口被占用时在同一主机上顺延最多 2 个端口。
//
// 只顺延端口，不改主机：把 127.0.0.1 换成 0.0.0.0 属于安全降级，绝不能自动做。
func listenWithFallback(addr string) (net.Listener, string, error) {
	ln, err := net.Listen("tcp", addr)
	if err == nil {
		return ln, dialListenerAddr(ln), nil
	}

	host, portStr, splitErr := net.SplitHostPort(addr)
	if splitErr != nil {
		return nil, "", fmt.Errorf("listen %s: %w", addr, err)
	}
	port, convErr := strconv.Atoi(portStr)
	if convErr != nil {
		return nil, "", fmt.Errorf("listen %s: %w", addr, err)
	}

	for i := 1; i <= 2; i++ {
		cand := net.JoinHostPort(host, strconv.Itoa(port+i))
		if l, e := net.Listen("tcp", cand); e == nil {
			return l, dialListenerAddr(l), nil
		}
	}
	return nil, "", fmt.Errorf("listen %s: %w（已尝试顺延 2 个端口）", addr, err)
}

func dialListenerAddr(ln net.Listener) string {
	if a, ok := ln.Addr().(*net.TCPAddr); ok {
		if a.IP.IsUnspecified() {
			return net.JoinHostPort("127.0.0.1", strconv.Itoa(a.Port))
		}
		return a.String()
	}
	return ln.Addr().String()
}
