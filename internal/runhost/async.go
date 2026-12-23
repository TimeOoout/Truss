// 本文件（async.go）：MCP/外部执行器的非阻塞 workflow run 入口（CR-300/314/315）。
//
// host 预留 runId → 后台执行 → 只等待该 run 的 run.json 出现，返回它自己的 runId/当前状态；
// 启动错误通过 channel 返回，不再用全局 run diff，也不再有 started:true/starting 的假成功。
//
// truss: v2.5.7-alpha
package runhost

import (
	"context"
	"fmt"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
)

type forcedRunIDKey struct{}

func WithForcedRunID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, forcedRunIDKey{}, id)
}

func ForcedRunIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(forcedRunIDKey{}).(string)
	return id
}

func (s *Service) StartAsync(ctx context.Context, dir, workflowID string) (any, error) {
	runID := s.newRunID()
	runCtx := WithForcedRunID(context.WithoutCancel(ctx), runID)
	errCh := make(chan error, 1)
	go func() {
		_, err := s.RunWorkflow(runCtx, dir, workflowID)
		errCh <- err
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if rec, err := s.Store.Get(runID); err == nil {
			return asyncRunResult(rec), nil
		}
		select {
		case err := <-errCh:
			if err == nil {
				// CR-321：fast workflow 可能先保存 run.json、再发 nil；先重新查一次再判断失败。
				if rec, gerr := s.Store.Get(runID); gerr == nil {
					return asyncRunResult(rec), nil
				}
				err = fmt.Errorf("工作流已结束但未找到 run %s", runID)
			}
			return nil, err
		case <-time.After(20 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("启动 workflow 超时（runId=%s）", runID)
		}
	}
}

func asyncRunResult(rec runstore.Record) map[string]any {
	out := map[string]any{"runId": rec.RunID, "status": rec.Status, "projectRoot": rec.ProjectRoot}
	if rec.PendingDecision != nil {
		out["pendingDecision"] = rec.PendingDecision
	}
	return out
}
