// 本文件（workflow_concurrent.go）：M35 builtin-only workflow 的项目 fork runtime 装配。
//
// fork 只保存 dispatch/生命周期字段；实际 run 执行由 runhost.Service.Run 统一完成。
//
// truss: v2.5.8-alpha
package app

import (
	"github.com/TimeOoout/truss/internal/runstore"
)

func (s *stack) forkForProject(ctx *projectContext) *stack {
	rt := newStack(s.reg, s.hostAddr, s.logf)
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
