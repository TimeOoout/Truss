// 本文件（dispatcher.go）：DSH hook dispatcher 与子进程调用计划（0112 slice 3 收尾）。
//
// 路由解析/匹配在 dshroute.go；这里负责读事件、决定兜底、构造子进程调用计划、
// 转发 stdin/stdout/stderr 与退出码。真正的进程执行通过 ForwardFunc 注入，
// 便于 CLI/测试替换；递归守卫由 TRUSS_HOOK_ROUTED 控制。
//
// truss: v2.7.9-alpha

package dshroute

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// HookProjectRoutedEnv 标记子进程已经过 dispatcher 路由，避免递归。
const HookProjectRoutedEnv = "TRUSS_HOOK_ROUTED"

// HookChildInvocation 是传给路由后子进程的完整调用计划。
type HookChildInvocation struct {
	Exe    string
	Args   []string
	Env    []string
	Stdin  []byte
	Stdout io.Writer
	Stderr io.Writer
}

// ForwardFunc 执行一个子进程调用并返回退出码；测试可注入假实现。
type ForwardFunc func(HookChildInvocation) (int, error)

// RunHookChildProcess 启动子进程并转发 IO；子进程非零退出码不算 Go error。
func RunHookChildProcess(inv HookChildInvocation) (int, error) {
	cmd := exec.Command(inv.Exe, inv.Args...)
	cmd.Env = inv.Env
	cmd.Stdin = bytes.NewReader(inv.Stdin)
	cmd.Stdout = inv.Stdout
	cmd.Stderr = inv.Stderr
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 1, err
}

// HookChildEnv 复制环境变量并设置递归守卫。
func HookChildEnv(base []string) []string {
	out := make([]string, 0, len(base)+1)
	prefix := HookProjectRoutedEnv + "="
	for _, item := range base {
		if strings.HasPrefix(strings.ToUpper(item), strings.ToUpper(prefix)) {
			continue
		}
		out = append(out, item)
	}
	return append(out, HookProjectRoutedEnv+"=1")
}

// CurrentHookExe 返回当前可执行文件的绝对路径。
func CurrentHookExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(exe)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

// ResolveHookRoute 先读显式配置，再查实例注册表。均未命中时返回 (nil, nil)。
func ResolveHookRoute(start string) (*Route, error) {
	explicit, err := DiscoverRoute(start)
	if err != nil {
		return nil, err
	}
	if explicit != nil {
		return explicit, nil
	}
	return ResolveInstanceRoute(start)
}

// BuildHookChildInvocation 根据路由（或兜底 exe/dataDir）构造子进程调用计划。
func BuildHookChildInvocation(route *Route, host, fallbackExe, fallbackDataDir, fallbackProjectDir, defaultDataDir string, raw []byte, stdout, stderr io.Writer) (HookChildInvocation, error) {
	inv := HookChildInvocation{Stdin: raw, Stdout: stdout, Stderr: stderr, Env: HookChildEnv(os.Environ())}
	host = strings.TrimSpace(host)
	if host == "" {
		host = "claude-code"
	}
	exe := fallbackExe
	dataDir := fallbackDataDir
	projectDir := fallbackProjectDir
	if route != nil {
		dataDir = route.DataDir
		projectDir = route.ProjectDir
		if strings.TrimSpace(route.TrussExe) != "" {
			exe = route.TrussExe
		}
	}
	if strings.TrimSpace(exe) == "" {
		var err error
		exe, err = CurrentHookExe()
		if err != nil {
			return inv, fmt.Errorf("无法确定 dispatcher 可执行文件: %w", err)
		}
	}
	if strings.TrimSpace(dataDir) == "" {
		dataDir = defaultDataDir
	}
	absExe, err := filepath.Abs(exe)
	if err != nil {
		return inv, err
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		return inv, err
	}
	inv.Exe = filepath.Clean(absExe)
	inv.Args = []string{"hook", "--host", host, "--route-by-session", "--data", filepath.Clean(absData)}
	if strings.TrimSpace(projectDir) != "" {
		absProject, err := filepath.Abs(projectDir)
		if err != nil {
			return inv, err
		}
		inv.Args = append(inv.Args, "--dir", filepath.Clean(absProject))
	}
	return inv, nil
}

// ForwardInvocation 通过注入的执行函数转发子进程调用。
func ForwardInvocation(inv HookChildInvocation, forward ForwardFunc) (int, error) {
	if strings.TrimSpace(inv.Exe) == "" {
		return 1, fmt.Errorf("hook dispatcher 目标 exe 为空")
	}
	code, err := forward(inv)
	if err != nil {
		return code, fmt.Errorf("执行 %s 失败: %w", inv.Exe, err)
	}
	return code, nil
}

// ForwardToRoute 构造调用计划并转发。
func ForwardToRoute(route *Route, host, fallbackDataDir, fallbackProjectDir, defaultDataDir string, raw []byte, stdout, stderr io.Writer, forward ForwardFunc) (int, error) {
	inv, err := BuildHookChildInvocation(route, host, "", fallbackDataDir, fallbackProjectDir, defaultDataDir, raw, stdout, stderr)
	if err != nil {
		return 1, err
	}
	return ForwardInvocation(inv, forward)
}

// RunProjectHookDispatcher 处理 --route-by-project：无显式配置/注册表命中时，
// 回退到 dispatcher 自身 exe 与 --data 指定的兜底 dataDir（兼容旧全局配置）。
func RunProjectHookDispatcher(host, flagDir, fallbackDataDir, defaultDataDir string, stdin io.Reader, stdout, stderr io.Writer, forward ForwardFunc) int {
	raw, err := io.ReadAll(io.LimitReader(stdin, 1<<20))
	if err != nil {
		fmt.Fprintln(stderr, "truss hook: 读取 stdin 失败:", err)
		return 1
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		fmt.Fprintln(stderr, "truss hook: --route-by-project 需要从 stdin 读取含 cwd 的事件 JSON")
		return 2
	}
	var ev struct {
		Cwd string `json:"cwd"`
		Dir string `json:"dir"`
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(raw, &ev); err != nil {
		fmt.Fprintln(stderr, "truss hook: stdin 不是合法 JSON:", err)
		return 2
	}
	start := strings.TrimSpace(flagDir)
	if start == "" {
		start = strings.TrimSpace(ev.Cwd)
	}
	if start == "" {
		start = strings.TrimSpace(ev.Dir)
	}
	if start == "" {
		if wd, wdErr := os.Getwd(); wdErr == nil {
			start = wd
		}
	}
	route, err := ResolveHookRoute(start)
	if err != nil {
		fmt.Fprintln(stderr, "truss hook:", err)
		return 1
	}
	if route == nil {
		fallbackProject := ""
		if strings.TrimSpace(flagDir) != "" {
			fallbackProject = flagDir
		}
		code, err := ForwardToRoute(nil, host, fallbackDataDir, fallbackProject, defaultDataDir, raw, stdout, stderr, forward)
		if err != nil {
			fmt.Fprintln(stderr, "truss hook:", err)
			return 1
		}
		return code
	}
	code, err := ForwardToRoute(route, host, fallbackDataDir, "", defaultDataDir, raw, stdout, stderr, forward)
	if err != nil {
		fmt.Fprintln(stderr, "truss hook:", err)
		return 1
	}
	return code
}

// MaybeRouteHookBySession 为旧的 --route-by-session 全局命令提供隐式项目路由。
// 返回 handled=false 时调用方继续原进程内 hook 逻辑；start 由调用方从事件计算。
func MaybeRouteHookBySession(raw []byte, start, host, fallbackDataDir, defaultDataDir string, stdout, stderr io.Writer, forward ForwardFunc) (handled bool, code int, err error) {
	if strings.TrimSpace(os.Getenv(HookProjectRoutedEnv)) != "" {
		return false, 0, nil
	}
	start = strings.TrimSpace(start)
	if start == "" {
		return false, 0, nil
	}
	route, err := ResolveHookRoute(start)
	if err != nil {
		return false, 1, err
	}
	if route == nil {
		return false, 0, nil
	}
	code, err = ForwardToRoute(route, host, fallbackDataDir, "", defaultDataDir, raw, stdout, stderr, forward)
	return true, code, err
}
