// 本文件（serve.go）：`truss serve`（前台/daemon）与 `truss stop` —— 后台宿主、PID 与日志（M33）。
//
// truss: v2.7.11-alpha
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/TimeOoout/truss/internal/platform/datadir"
)

func hostHealthy(addr string) bool {
	if strings.TrimSpace(addr) == "" {
		addr = "127.0.0.1:7777"
	}
	client := &http.Client{Timeout: 400 * time.Millisecond}
	resp, err := client.Get(hostBaseURL(addr) + "/healthz")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func waitHostHealthy(addr string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if hostHealthy(addr) {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

func daemonPaths(dataDir string) (data, pid, log string) {
	data = effectiveDataDir(dataDir)
	return data, filepath.Join(data, "truss.pid"), filepath.Join(data, "truss.log")
}

const serveUsage = "用法: truss serve [-addr 地址] [-data 目录] [-idle-timeout 时长] [-daemon|-stop] [-repl=true|false] [-require-local-auth]"

var errServeExtraArgs = errors.New("truss serve: unexpected arguments")

// serveFlags 是 `truss serve` 的解析结果，单独抽出便于单测 flag 透传。
type serveFlags struct {
	Addr             string
	DataDir          string
	Idle             time.Duration
	Daemon           bool
	Stop             bool
	Repl             bool
	RequireLocalAuth bool
}

func parseServeFlags(args []string) (serveFlags, error) {
	fs := flag.NewFlagSet("truss serve", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var f serveFlags
	fs.StringVar(&f.Addr, "addr", "127.0.0.1:7777", "HTTP 监听地址")
	fs.StringVar(&f.DataDir, "data", defaultDataDir(), "数据目录（默认 exe 同级 .truss）")
	fs.DurationVar(&f.Idle, "idle-timeout", 30*time.Minute, "空闲回收阈值（0 关闭）")
	fs.BoolVar(&f.Daemon, "daemon", false, "脱离终端在后台启动宿主；PID/日志写入 data 目录")
	fs.BoolVar(&f.Stop, "stop", false, "停止当前 dataDir 下的宿主（前台或 -daemon，等价 truss stop）")
	fs.BoolVar(&f.Repl, "repl", stdinIsTerminal(), "前台启动时提供交互 REPL（终端默认）")
	fs.BoolVar(&f.RequireLocalAuth, "require-local-auth", false, "要求本机访问工作台/插件 UI 也必须登录（禁用本机免登录）")
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	if fs.NArg() != 0 {
		return f, errServeExtraArgs
	}
	return f, nil
}

func runServe(args []string) int {
	f, err := parseServeFlags(args)
	if err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		if err == errServeExtraArgs {
			fmt.Fprintln(os.Stderr, serveUsage)
		}
		return 2
	}
	if f.Stop {
		return stopHost(f.DataDir)
	}
	if f.Daemon {
		return startDaemonWith(f.Addr, f.DataDir, f.Idle, f.RequireLocalAuth)
	}
	return runHost(hostOptions{Addr: f.Addr, DataDir: f.DataDir, Idle: f.Idle, Repl: f.Repl, RequireLocalAuth: f.RequireLocalAuth})
}

func runStop(args []string) int {
	fs := flag.NewFlagSet("truss stop", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dataDir := fs.String("data", defaultDataDir(), "数据目录（读取 truss.pid）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "用法: truss stop [-data 目录]")
		return 2
	}
	return stopHost(*dataDir)
}

func startDaemon(addr, dataDir string, idle time.Duration) int {
	return startDaemonWith(addr, dataDir, idle, false)
}

func startDaemonWith(addr, dataDir string, idle time.Duration, requireLocalAuth bool) int {
	data, pidPath, logPath := daemonPaths(dataDir)
	if _, err := datadir.Ensure(data); err != nil {
		fmt.Fprintln(os.Stderr, "truss serve -daemon:", err)
		return 1
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "truss serve -daemon:", datadir.AddHint(err, data))
		return 1
	}
	unlockStart, err := acquireDaemonStartLock(data, 10*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss serve -daemon:", datadir.AddHint(err, data))
		return 1
	}
	defer unlockStart()
	addrPath := filepath.Join(data, "truss.addr")
	if raw, err := os.ReadFile(pidPath); err == nil {
		pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
		if actual, ok := daemonAddrHealthy(addrPath); ok {
			fmt.Fprintf(os.Stderr, "truss serve -daemon: 已有宿主运行（pid=%d, addr=%s）\n", pid, actual)
			return 1
		}
		// 真实地址文件可能记录 fallback 端口；PID 仍是当前 truss 也视为已有 daemon，不能清理它的文件。
		if processImageMatches(pid) {
			fmt.Fprintf(os.Stderr, "truss serve -daemon: 已有宿主运行（pid=%d），未删除 PID/addr 文件\n", pid)
			return 1
		}
		_ = os.Remove(pidPath) // PID 已不在或已不是 truss，才视为过期
	}
	// 没有 PID 文件但 truss.addr 指向健康 daemon，同样不能覆盖它的 addr 文件。
	if actual, ok := daemonAddrHealthy(addrPath); ok {
		fmt.Fprintf(os.Stderr, "truss serve -daemon: 已有宿主运行（addr=%s）\n", actual)
		return 1
	}
	if hostHealthy(addr) {
		fmt.Fprintf(os.Stderr, "truss serve -daemon: 地址 %s 已有宿主响应\n", addr)
		return 1
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss serve -daemon:", err)
		return 1
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss serve -daemon:", datadir.AddHint(err, data))
		return 1
	}
	args := daemonServeArgs(addr, data, idle, false, requireLocalAuth)
	cmd := exec.Command(exe, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	detachProcess(cmd)
	if err := cmd.Start(); err != nil {
		logFile.Close()
		fmt.Fprintln(os.Stderr, "truss serve -daemon:", err)
		return 1
	}
	pid := cmd.Process.Pid
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(pid)+"\n"), 0o644); err != nil {
		_ = cmd.Process.Kill()
		logFile.Close()
		fmt.Fprintln(os.Stderr, "truss serve -daemon: 写 PID 失败:", datadir.AddHint(err, data))
		return 1
	}
	actual, ready := waitDaemonReady(addrPath, addr, 8*time.Second, func() bool { return processImageMatches(pid) })
	if rawPID, rerr := os.ReadFile(pidPath); rerr != nil || strings.TrimSpace(string(rawPID)) != strconv.Itoa(pid) {
		ready = false
	}
	if !ready {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if rawPID, rerr := os.ReadFile(pidPath); rerr == nil && strings.TrimSpace(string(rawPID)) == strconv.Itoa(pid) {
			_ = os.Remove(pidPath)
		}
		_ = os.Remove(addrPath)
		_ = logFile.Close()
		fmt.Fprintf(os.Stderr, "truss serve -daemon: 宿主未在 8s 内就绪；查看日志 %s\n", logPath)
		return 1
	}
	_ = cmd.Process.Release()
	_ = logFile.Close()
	fmt.Printf("Truss 已在后台启动\n  pid: %d\n  addr: %s\n  log: %s\n  stop: truss stop -data %s\n", pid, actual, logPath, dataDir)
	return 0
}

// daemonServeArgs 构造 daemon 子进程的 serve 参数；-require-local-auth 显式透传，
// 保证后台与前台的本机免登录行为一致。
func daemonServeArgs(addr, data string, idle time.Duration, repl, requireLocalAuth bool) []string {
	return []string{
		"serve", "-addr", addr, "-data", data,
		"-idle-timeout", idle.String(), "-repl=" + strconv.FormatBool(repl),
		"-require-local-auth=" + strconv.FormatBool(requireLocalAuth),
	}
}

func acquireDaemonStartLock(data string, timeout time.Duration) (func(), error) {
	path := filepath.Join(data, "daemon.start.lock")
	deadline := time.Now().Add(timeout)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
			_ = f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !os.IsExist(err) {
			return nil, fmt.Errorf("获取 daemon 启动锁失败: %w", err)
		}
		if raw, rerr := os.ReadFile(path); rerr == nil {
			if pid, perr := strconv.Atoi(strings.TrimSpace(string(raw))); perr == nil && pid > 0 && !processImageMatches(pid) {
				_ = os.Remove(path)
				continue
			}
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("另一个 truss serve 正在启动（锁 %s）", path)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func daemonAddrHealthy(addrPath string) (string, bool) {
	raw, err := os.ReadFile(addrPath)
	if err != nil {
		return "", false
	}
	actual := strings.TrimSpace(string(raw))
	if actual == "" || !hostHealthy(actual) {
		return "", false
	}
	return actual, true
}

func waitDaemonReady(addrPath, fallback string, timeout time.Duration, alive func() bool) (string, bool) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if alive != nil && !alive() {
			return fallback, false
		}
		if raw, err := os.ReadFile(addrPath); err == nil {
			actual := strings.TrimSpace(string(raw))
			if actual != "" && waitHostHealthy(actual, 300*time.Millisecond) {
				return actual, true
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	return fallback, false
}

func stopHost(dataDir string) int {
	data, pidPath, _ := daemonPaths(dataDir)
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss stop: 没有找到 PID 文件（前台或 -daemon 宿主启动后都会写 <data>/truss.pid；先 truss serve）:", err)
		return 1
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		fmt.Fprintln(os.Stderr, "truss stop: PID 文件非法:", pidPath)
		return 1
	}
	addrRaw, err := os.ReadFile(filepath.Join(data, "truss.addr"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "truss stop: 缺少 truss.addr，无法确认宿主身份:", err)
		return 1
	}
	addr := strings.TrimSpace(string(addrRaw))
	if addr == "" {
		fmt.Fprintln(os.Stderr, "truss stop: truss.addr 为空")
		return 1
	}
	body, _ := json.Marshal(map[string]int{"pid": pid})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := &hostHTTP{addr: addr, dataDir: data}
	code, raw, err := client.request(ctx, http.MethodPost, "/v1/admin/stop", body, "application/json")
	if err != nil {
		if !processImageMatches(pid) {
			_ = os.Remove(pidPath)
			_ = os.Remove(filepath.Join(filepath.Dir(pidPath), "truss.addr"))
			fmt.Printf("Truss 宿主未运行（已清理过期 PID/addr，pid=%d）\n", pid)
			return 0
		}
		fmt.Fprintln(os.Stderr, "truss stop: 无法连接当前 dataDir 的宿主:", err)
		return 1
	}
	if code < 200 || code >= 300 {
		fmt.Fprintln(os.Stderr, "truss stop: 宿主拒绝停止:", strings.TrimSpace(string(raw)))
		return 1
	}
	for i := 0; i < 50 && processImageMatches(pid); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if processImageMatches(pid) {
		fmt.Fprintf(os.Stderr, "truss stop: 等待宿主退出超时（pid=%d），未删除 PID/addr 文件\n", pid)
		return 1
	}
	_ = os.Remove(pidPath)
	_ = os.Remove(filepath.Join(filepath.Dir(pidPath), "truss.addr"))
	fmt.Printf("已停止 Truss 宿主（pid=%d）\n", pid)
	return 0
}
