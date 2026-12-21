# 第十五轮 CR / 0084 切片 1–3 独立验收（最终，通过）

- 被验收提交：`ca3b31b`（在 CR-333 修复 `c5a81d6` 之上）
- **结论：通过。0084 方案 A 切片 1–3 通过独立验收，阻塞项清零。**

## 复核结果

- CR-333 修复正确：阶段成功且仍有下一阶段时先检查 `TotalRounds >= MaxRounds`；预算已满直接 `blocked`（FinishReason=goal 总轮次预算耗尽），不启动下一阶段 round；最后一阶段恰好用满预算正常 `done`。
- 边界回归通过：
  - `TestGoalMaxRoundsBlocksSuccessfulStageAdvance`：maxRounds=1 + 两阶段均成功，第一轮后 blocked、CurrentStage=0、TotalRounds=1、下一阶段无 round、当前 round 已清理；
  - `TestGoalMaxRoundsExactLastStageCanCompleteDone`：maxRounds=2 + 两阶段，最终 done、TotalRounds=2；
  - 原有 Goal 测试（TestGoalTotalRoundsBudgetCountsRetryAttempt、验收跳过、sha 锁定、活动 run 拒绝、abort 清理等）全部通过。
- 基线：gofmt 无输出、go vet ./... 通过、go test ./... 全过、`go test -race ./internal/app ./cmd/truss ./internal/mcp ./internal/httpapi` 通过。
- `.codereview/2026-22-01/02-acceptance-1.md` 的 CR-333 记录与代码/测试一致。

## 通过范围（0084 方案 A 切片 1–3）

- 引用式 workflow（inline 明确拒绝）
- goal 状态/预算
- 自动 round
- Stop gate
- 验收节点校验
- goal 生命周期与 Host 互斥
- 活动 run 拒绝、abort 清理、sha 锁定、验收跳过、预算边界等回归

## 剩余非阻塞事项

- CR-331 仍为 P3 backlog（digest 扫描路径/错误处理/范围限制）。
- 活动 run 存在时 goal abort/finish 会因 roundFinishLocked 的活动 run 检查返回错误、goal 保持 running；语义为“先结束 run 再 abort/finish”，需在文档/测试中明确（若需要强制 abort 需后续停 run 路径）。
- 仍缺并发 goal check 压力回归（当前由 GoalMu 串行）。
- 后续模板与使用流程优化不要顺带扩 inline、子 workflow 嵌套或并发 goal（按之前约定）。
