// 本文件（workflow_async.go）：MCP/外部执行器的非阻塞 workflow run 入口（CR-300）。
//
// 返回已创建的 runId 与当前状态，不等待 decision；调用方随后用 run_get/run_answer 驱动。
//
// truss: v2.5.7-alpha
package app

import (
	"context"
	"time"
)

func (s *stack) startProjectWorkflowAsync(ctx context.Context, dir, workflowID string) (any, error) {
	before := map[string]bool{}
	for _, r := range s.listRuns() {
		before[r.RunID] = true
	}
	go func() {
		_, _ = s.runProjectWorkflow(context.WithoutCancel(ctx), dir, workflowID)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, r := range s.listRuns() {
			if before[r.RunID] {
				continue
			}
			out := map[string]any{"runId": r.RunID, "status": r.Status, "projectRoot": r.ProjectRoot}
			if r.PendingDecision != nil {
				out["pendingDecision"] = r.PendingDecision
			}
			return out, nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return map[string]any{"started": true, "status": "starting"}, nil
}
