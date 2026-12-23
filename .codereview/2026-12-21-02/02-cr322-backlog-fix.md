# CR-322 backlog 清理记录（待独立复验）

- 开始清理时 main：`d03fc1d`
- Finding：CR-322 P3 — 异步 3 秒超时后 goroutine 继续运行，重试可能产生额外 run
- 责任轮次：`template-and-usage-optimization`

## 修复

- **预写可查询占位记录**：`StartAsync` 分配 runId 后先写 `run.json`：`status=starting`、canonical `projectRoot`、`startedAt` 与解析后的 `inputs`；项目 token 的 `GET /v1/runs/{id}` 在后台真正进入 `Run` 之前即可查询，不会遇到 404。
- **等待窗口超时不再报错丢 runId**：3 秒（`asyncStartWait`，测试可缩短）内 run 状态仍未离开 `starting`，返回该 run 的既有结构 `{runId, status:"starting", projectRoot}` 且 `error=nil`；HTTP `/v1/project/run/async` 返回 200 + 该 runId。调用方轮询同一 runId 即可，不应重试新建 run。
- **后台正常推进**：worker 的 `Run` 照旧保存 running/waiting/succeeded/failed 覆盖占位；`StartAsync` 在等待窗口内看到终态或 running/waiting 即返回对应快照，CR-321 的快速流程重查逻辑保留（并拒绝仍为 starting 的伪终态）。
- **启动早错不丢**：`RunWorkflow` 在 `Run` 写记录前返回错误时，先通过 channel 把原错误返回给仍在等待的调用方，再把仍为 `starting` 的占位记录标为 `failed`（`finishedAt`、`error="异步启动失败: ..."`）；超时后离开的调用方可通过 `run get` 看到失败原因。
- **崩溃恢复**：`RecoverInterruptedRuns` 把 `starting` 与 running/waiting 一样标为 failed（宿主重启中断），避免占位记录永久 starting。

## 回归测试

- `TestStartAsyncTimeoutReturnsQueryableStartingRunID`：缩短等待窗口 + 阻塞 worker，超时返回 `runId=run-slow/status=starting`；`Store.Get` 已可读且 root 为 canonical project root；释放 worker 后同 ID 变为 running。
- `TestStartAsyncEarlyFailureMarksPlaceholderFailed`：早错仍返回原 error；占位记录最终 failed 且有 finishedAt/error。
- `TestRecoverInterruptedStartingRun`：宿主重启恢复 starting → failed。
- 原 `TestStartAsyncUsesForcedRunIDAndReturnsRecord`、CR-321 快速流程与 async HTTP round credentials 测试继续通过。

## 文档

- `docs/mcp.md`：修正过期描述（workflow_run 实为异步端点，返回预分配 runId/状态；starting 时应 `run_get` 轮询，不重试）。
- `docs/cli.md`：补 `POST /v1/project/run/async` 对照与 starting 语义。
- `docs/quickstart.md`：补超时仍返回同一 runId + status=starting 的调用约定。

## 验证

- `gofmt`、`go test ./...`、`go vet ./...`、`GOOS=linux go build ./...` 通过。
- default workflow 全节点通过：代码/文档提交前 run `20261223-150927-7311`，台账/记录收口后最终 run `20261223-151005-2308`。

台账状态：CR-322 标为 `fixed`（待独立复验），`BACKLOG.md` 中移除；原 `2026-12-21-02` 轮原始 finding 记录保留不改。
