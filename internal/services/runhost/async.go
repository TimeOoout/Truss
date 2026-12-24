// 本文件（async.go）：MCP/外部执行器的非阻塞 workflow run 入口（CR-300/314/315）。
//
// host 预留 runId → 预写 starting run.json → 后台执行 → 返回它自己的 runId/当前状态；
// 启动超过等待窗口时仍返回该 runId 与 status=starting（可从 GET /v1/runs/{id} 查询），
// 调用方无需因超时重试而创建额外 run。启动错误通过 channel 返回。
//
// truss: v2.5.9-alpha
package runhost

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/TimeOoout/truss/internal/storage/runstore"
	"github.com/TimeOoout/truss/twc/project"
)

type forcedRunIDKey struct{}

var asyncStartWait = 3 * time.Second

func WithForcedRunID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, forcedRunIDKey{}, id)
}

func ForcedRunIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(forcedRunIDKey{}).(string)
	return id
}

func (s *Service) StartAsync(ctx context.Context, dir, workflowID string) (any, error) {
	runID := s.newRunID()
	baseCtx := WithForcedRunID(context.WithoutCancel(ctx), runID)
	// Pre-write a queryable starting record with the canonical project root so a
	// project token can GET /v1/runs/{id} even before the worker reaches Run.
	initial := runstore.Record{
		RunID:       runID,
		ProjectRoot: asyncProjectRoot(dir),
		Status:      "starting",
		StartedAt:   s.now().UTC(),
		Inputs:      s.inputs(baseCtx),
	}
	if err := s.Store.Save(initial); err != nil {
		return nil, fmt.Errorf("预写异步 run 初始记录失败（runId=%s）: %w", runID, err)
	}
	runCtx, cancel := context.WithCancel(baseCtx)
	if s.RegisterCancel != nil {
		s.RegisterCancel(runID, cancel)
	}
	errCh := make(chan error, 1)
	go func() {
		defer func() {
			if s.UnregisterCancel != nil {
				s.UnregisterCancel(runID)
			}
			cancel()
		}()
		_, err := s.RunWorkflow(runCtx, dir, workflowID)
		if err != nil {
			// Send the error before marking the placeholder failed: the waiter
			// checks errCh first, preserving the synchronous early-error result
			// while a timed-out caller can still observe status=failed later.
			errCh <- err
			s.markAsyncStartFailed(runID, err)
			return
		}
		errCh <- err
	}()
	// Wait for the worker result or the bounded startup window. Do NOT race the
	// channel against polling run.json: on an early failure the worker sends on
	// errCh before marking the placeholder failed, so a poll can observe the
	// placeholder's "failed" status after the select missed errCh and return
	// (failed result, nil error), losing the original startup error (CI race).
	timer := time.NewTimer(asyncStartWait)
	defer timer.Stop()
	for {
		select {
		case err := <-errCh:
			return s.finishAsyncStart(runID, err)
		case <-timer.C:
			// The deadline and an error enqueue can race; check errCh once more
			// before returning the queryable snapshot.
			select {
			case err := <-errCh:
				return s.finishAsyncStart(runID, err)
			default:
			}
			rec, err := s.Store.Get(runID)
			if err != nil {
				return nil, fmt.Errorf("启动 workflow 超时且无法读取初始 run 记录（runId=%s）: %w", runID, err)
			}
			// status=starting is a success with the preallocated runId; pollers
			// can call GET /v1/runs/{id} instead of submitting a duplicate run.
			return asyncRunResult(rec), nil
		}
	}
}

func (s *Service) finishAsyncStart(runID string, runErr error) (any, error) {
	if runErr == nil {
		// CR-321：fast workflow 可能先保存 run.json、再发 nil；先重新查一次再判断失败。
		if rec, err := s.Store.Get(runID); err == nil && rec.Status != "starting" {
			return asyncRunResult(rec), nil
		}
		runErr = fmt.Errorf("工作流已结束但未写入终态 run %s", runID)
		s.markAsyncStartFailed(runID, runErr)
	}
	return nil, runErr
}

func (s *Service) markAsyncStartFailed(runID string, cause error) {
	rec, err := s.Store.Get(runID)
	if err != nil || rec.Status != "starting" {
		return
	}
	now := s.now().UTC()
	rec.Status = "failed"
	rec.FinishedAt = &now
	rec.Error = "异步启动失败: " + cause.Error()
	_ = s.Store.Save(rec)
}

func asyncProjectRoot(dir string) string {
	pjDir, err := project.FindProjectRoot(dir)
	if err != nil {
		return dir
	}
	return filepath.Dir(project.CanonicalProjectDir(pjDir))
}

func asyncRunResult(rec runstore.Record) map[string]any {
	out := map[string]any{"runId": rec.RunID, "status": rec.Status, "projectRoot": rec.ProjectRoot}
	if rec.PendingDecision != nil {
		out["pendingDecision"] = rec.PendingDecision
	}
	return out
}
