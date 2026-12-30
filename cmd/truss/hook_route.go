// 本文件（hook_route.go）：`truss hook` 路由 dispatcher 的 CLI 薄包装。
//
// dispatcher/子进程调用计划的实现在 internal/services/dshroute；这里只保留
// hookEvent 到路线起点/原始 JSON 的 glue，以及测试可替换的子进程执行入口。
//
// truss: v2.7.9-alpha

package main

import (
	"io"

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

func forwardHookInvocation(inv hookChildInvocation) (int, error) {
	return dshroute.ForwardInvocation(inv, runHookChild)
}

// runProjectHookDispatcher 处理 --route-by-project：无显式配置/注册表命中时，
// 回退到 dispatcher 自身 exe 与 --data 指定的兜底 dataDir（兼容旧全局配置）。
func runProjectHookDispatcher(host, flagDir, fallbackDataDir string, stdin io.Reader, stdout, stderr io.Writer) int {
	return dshroute.RunProjectHookDispatcher(host, flagDir, fallbackDataDir, defaultDataDir(), stdin, stdout, stderr, forwardHookInvocation)
}
