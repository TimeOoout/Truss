// 本文件（hook_route.go）：`truss hook` 的项目/会话路由 dispatcher。
//
// 路由优先级：显式 hook.json > 实例注册表。命中的路由会用对应实例的
// exe + dataDir + projectDir 启动子进程（--route-by-session），原样转发 stdin/
// stdout/stderr 与退出码。旧的 --route-by-session 调用也做同样的隐式路由，
// 这样升级前已安装的 DSH bridge 不必先重启即可按项目分流；子进程通过
// TRUSS_HOOK_ROUTED 避免递归。
//
// truss: v2.7.7-alpha

package main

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

const hookProjectRoutedEnv = "TRUSS_HOOK_ROUTED"

type hookChildInvocation struct {
	Exe    string
	Args   []string
	Env    []string
	Stdin  []byte
	Stdout io.Writer
	Stderr io.Writer
}

var runHookChild = runHookChildProcess

func runHookChildProcess(inv hookChildInvocation) (int, error) {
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

func hookChildEnv(base []string) []string {
	out := make([]string, 0, len(base)+1)
	prefix := hookProjectRoutedEnv + "="
	for _, item := range base {
		if strings.HasPrefix(strings.ToUpper(item), strings.ToUpper(prefix)) {
			continue
		}
		out = append(out, item)
	}
	return append(out, hookProjectRoutedEnv+"=1")
}

func currentHookExe() (string, error) {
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

// resolveHookRoute 先读显式配置，再查实例注册表。均未命中时返回 (nil, nil)。
func resolveHookRoute(start string) (*dshProjectRoute, error) {
	explicit, err := discoverDSHProjectRoute(start)
	if err != nil {
		return nil, err
	}
	if explicit != nil {
		return explicit, nil
	}
	return resolveInstanceRoute(start)
}

func hookEventRouteStart(ev hookEvent) string {
	if s := strings.TrimSpace(ev.Dir); s != "" {
		return s
	}
	if s := strings.TrimSpace(ev.Cwd); s != "" {
		return s
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return ""
}

func buildHookChildInvocation(route *dshProjectRoute, host, fallbackExe, fallbackDataDir, fallbackProjectDir string, raw []byte, stdout, stderr io.Writer) (hookChildInvocation, error) {
	inv := hookChildInvocation{Stdin: raw, Stdout: stdout, Stderr: stderr, Env: hookChildEnv(os.Environ())}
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
		exe, err = currentHookExe()
		if err != nil {
			return inv, fmt.Errorf("无法确定 dispatcher 可执行文件: %w", err)
		}
	}
	if strings.TrimSpace(dataDir) == "" {
		dataDir = defaultDataDir()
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

func forwardHookInvocation(inv hookChildInvocation) (int, error) {
	if strings.TrimSpace(inv.Exe) == "" {
		return 1, fmt.Errorf("hook dispatcher 目标 exe 为空")
	}
	code, err := runHookChild(inv)
	if err != nil {
		return code, fmt.Errorf("执行 %s 失败: %w", inv.Exe, err)
	}
	return code, nil
}

func forwardHookToRoute(route *dshProjectRoute, host, fallbackDataDir, fallbackProjectDir string, raw []byte, stdout, stderr io.Writer) (int, error) {
	inv, err := buildHookChildInvocation(route, host, "", fallbackDataDir, fallbackProjectDir, raw, stdout, stderr)
	if err != nil {
		return 1, err
	}
	return forwardHookInvocation(inv)
}

// runProjectHookDispatcher 处理 --route-by-project：无显式配置/注册表命中时，
// 回退到 dispatcher 自身 exe 与 --data 指定的兜底 dataDir（兼容旧全局配置）。
func runProjectHookDispatcher(host, flagDir, fallbackDataDir string, stdin io.Reader, stdout, stderr io.Writer) int {
	raw, err := io.ReadAll(io.LimitReader(stdin, 1<<20))
	if err != nil {
		fmt.Fprintln(stderr, "truss hook: 读取 stdin 失败:", err)
		return 1
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		fmt.Fprintln(stderr, "truss hook: --route-by-project 需要从 stdin 读取含 cwd 的事件 JSON")
		return 2
	}
	var ev hookEvent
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
	route, err := resolveHookRoute(start)
	if err != nil {
		fmt.Fprintln(stderr, "truss hook:", err)
		return 1
	}
	if route == nil {
		fallbackProject := ""
		if strings.TrimSpace(flagDir) != "" {
			fallbackProject = flagDir
		}
		code, err := forwardHookToRoute(nil, host, fallbackDataDir, fallbackProject, raw, stdout, stderr)
		if err != nil {
			fmt.Fprintln(stderr, "truss hook:", err)
			return 1
		}
		return code
	}
	code, err := forwardHookToRoute(route, host, fallbackDataDir, "", raw, stdout, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "truss hook:", err)
		return 1
	}
	return code
}

// maybeRouteHookBySession 为旧的 --route-by-session 全局命令提供隐式项目路由。
// 返回 handled=false 时调用方继续原进程内 hook 逻辑。
func maybeRouteHookBySession(raw []byte, ev hookEvent, host, fallbackDataDir string, stdout, stderr io.Writer) (handled bool, code int, err error) {
	if strings.TrimSpace(os.Getenv(hookProjectRoutedEnv)) != "" {
		return false, 0, nil
	}
	start := hookEventRouteStart(ev)
	if start == "" {
		return false, 0, nil
	}
	route, err := resolveHookRoute(start)
	if err != nil {
		return false, 1, err
	}
	if route == nil {
		return false, 0, nil
	}
	if len(raw) == 0 {
		raw, err = json.Marshal(ev)
		if err != nil {
			return false, 1, err
		}
	}
	code, err = forwardHookToRoute(route, host, fallbackDataDir, "", raw, stdout, stderr)
	return true, code, err
}
