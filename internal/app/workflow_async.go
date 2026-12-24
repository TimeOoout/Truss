// 本文件（workflow_async.go）：app 的 MCP/外部执行器异步 run 入口薄适配。
//
// forced run id、后台 goroutine、等待首份 run.json 的逻辑在 internal/services/runhost.StartAsync。
//
// truss: v2.5.8-alpha
package app

import (
	"context"

	"github.com/TimeOoout/truss/internal/host"
	"github.com/TimeOoout/truss/internal/storage/runstore"
)

func (s *stack) startProjectWorkflowAsync(ctx context.Context, dir, workflowID string) (any, error) {
	svc := s.runHost(false)
	// 主 stack 没有自己的 runsDir；starting 占位必须写到目标项目 runtime 将来
	// 写入的同一个 <data>/projects/<id>/runs/workflows，否则超时分支 Get 不到。
	if svc.Store.RunsDir == "" && svc.DataDir != "" {
		if _, pjDir, err := host.CanonicalProjectRoot(dir); err == nil {
			svc.Store.RunsDir = runstore.ProjectRunsDir(svc.DataDir, host.ProjectIDFor(pjDir))
		}
	}
	return svc.StartAsync(ctx, dir, workflowID)
}
