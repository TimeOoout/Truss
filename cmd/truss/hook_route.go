// 本文件（hook_route.go）：`truss hook` 路由 dispatcher 的 CLI 薄包装。
//
// dispatcher/子进程调用计划的实现在 internal/services/dshroute；这里只保留
// hookEvent 到路线起点/原始 JSON 的 glue，以及测试可替换的子进程执行入口。
//
// truss: v2.7.9-alpha

package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/TimeOoout/truss/internal/services/dshroute"
)

const hookProjectRoutedEnv = dshroute.HookProjectRoutedEnv

type hookChildInvocation = dshroute.HookChildInvocation

var runHookChild = dshroute.RunHookChildProcess

func currentHookExe() (string, error) {
	return dshroute.CurrentHookExe()
}

// resolveHookRoute 先读显式配置，再查实例注册表。均未命中时返回 (nil, nil)。
func resolveHookRoute(start string) (*dshProjectRoute, error) {
	return dshroute.ResolveHookRoute(start)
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

func forwardHookInvocation(inv hookChildInvocation) (int, error) {
	return dshroute.ForwardInvocation(inv, runHookChild)
}

// runProjectHookDispatcher 处理 --route-by-project：无显式配置/注册表命中时，
// 回退到 dispatcher 自身 exe 与 --data 指定的兜底 dataDir（兼容旧全局配置）。
func runProjectHookDispatcher(host, flagDir, fallbackDataDir string, stdin io.Reader, stdout, stderr io.Writer) int {
	return dshroute.RunProjectHookDispatcher(host, flagDir, fallbackDataDir, defaultDataDir(), stdin, stdout, stderr, forwardHookInvocation)
}

// maybeRouteHookBySession 为旧的 --route-by-session 全局命令提供隐式项目路由。
// 返回 handled=false 时调用方继续原进程内 hook 逻辑。
func maybeRouteHookBySession(raw []byte, ev hookEvent, host, fallbackDataDir string, stdout, stderr io.Writer) (handled bool, code int, err error) {
	if len(raw) == 0 {
		raw, err = json.Marshal(ev)
		if err != nil {
			return false, 1, err
		}
	}
	return dshroute.MaybeRouteHookBySession(raw, hookEventRouteStart(ev), host, fallbackDataDir, defaultDataDir(), stdout, stderr, forwardHookInvocation)
}
