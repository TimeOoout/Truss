// 本文件（workflow_concurrent.go）：M35 builtin-only workflow 的项目 fork runtime 装配。
//
// fork 只保存 dispatch/生命周期字段；实际 run 执行由 runhost.Service.Run 统一完成。
//
// truss: v2.5.8-alpha
package app

import (
	"github.com/TimeOoout/truss/internal/storage/runstore"
)

func (s *stack) forkForProject(ctx *projectContext) *stack {
	rt := newStack(s.reg, s.hostAddr, s.logf)
	// 项目上下文的 Runtime/RuntimeGen 由主栈项目注册表保护：fork 必须共享同一把锁与同一份视图。
	rt.projects = s.rootStack().projectReg()
	if s.root != nil {
		rt.root = s.root
	} else {
		rt.root = s
	}
	rt.dataDir = s.dataDir
	rt.ownContext = ctx
	if s.dataDir != "" {
		rt.runsDir = runstore.ProjectRunsDir(s.dataDir, ctx.ID)
	}
	rt.toolchainRoot = s.toolchainRoot
	rt.idleTimeout = s.idleTimeout
	rt.newRuntime = s.newRuntime
	return rt
}
