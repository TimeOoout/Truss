// 本文件（workflow_async.go）：app 的 MCP/外部执行器异步 run 入口薄适配。
//
// forced run id、后台 goroutine、等待首份 run.json 的逻辑在 internal/services/runhost.StartAsync。
//
// truss: v2.5.8-alpha
package app

import (
	"context"
)

func (s *stack) startProjectWorkflowAsync(ctx context.Context, dir, workflowID string) (any, error) {
	return s.runHost(false).StartAsync(ctx, dir, workflowID)
}
