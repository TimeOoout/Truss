// 本文件（listen.go）：单实例锁与端口回退监听。
//
// 技术路线：数据目录下 .lock 记 PID（O_EXCL 创建）；启动时若 PID 已死则清锁。
// 端口被占用时顺延最多 2 个端口，保证本机能起来。
//
// truss: v1.0.9-rc.3

package host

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
func LockDataDir(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}

	path := filepath.Join(dir, ".lock")

	// CR-305：O_EXCL 获取；只有通过“原子移走+内容比对”确认仍是同一份过期锁才删除，
	// 避免检查后别人建了新锁又被旧判断删掉，出现两个宿主共用一个 dataDir。
	for attempt := 0; attempt < 5; attempt++ {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintf(f, "%d", os.Getpid())
			_ = f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !os.IsExist(err) {
			return nil, fmt.Errorf("创建实例锁失败: %w", err)
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			if os.IsNotExist(rerr) {
				continue
			}
			return nil, fmt.Errorf("读取实例锁失败: %w", rerr)
		}
		v := strings.TrimSpace(string(raw))
		alive := false
		stale := false
		pidLabel := "未知"
		if v == "" {
			if fi, serr := os.Stat(path); serr == nil {
				stale = time.Since(fi.ModTime()) > 5*time.Second
			}
		} else {
			pidLabel = v
			if pid, perr := strconv.Atoi(v); perr == nil && pid > 0 {
				alive = processAlive(pid)
				stale = !alive
			}
		}
		if !stale {
			if alive {
				return nil, fmt.Errorf("数据目录已被另一个 truss 进程占用（%s，PID=%s）；请用 truss status 查看或 truss stop 停止该实例，不要删除活锁", path, pidLabel)
			}
			return nil, fmt.Errorf("数据目录实例锁正在被其他启动进程持有（%s）；稍后重试", path)
		}
		quarantine := fmt.Sprintf("%s.stale.%d", path, time.Now().UnixNano())
		if rerr := os.Rename(path, quarantine); rerr != nil {
			continue
		}
		got, _ := os.ReadFile(quarantine)
		if string(got) != string(raw) {
			// 在读取与 rename 之间已有新进程写入新锁：放回并重新判断。
			_ = os.Rename(quarantine, path)
			continue
		}
		_ = os.Remove(quarantine)
	}
	return nil, fmt.Errorf("无法获取数据目录实例锁（%s）：并发竞争重试耗尽", path)
}

// listenWithFallback 监听 addr；端口被占用时在同一主机上顺延最多 2 个端口。
//
// 只顺延端口，不改主机：把 127.0.0.1 换成 0.0.0.0 属于安全降级，绝不能自动做。
func ListenWithFallback(addr string) (net.Listener, string, error) {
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
