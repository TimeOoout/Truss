# 第十五轮修复结果：0084 Goal 循环 CR-323～CR-332

- 被评审基线：`bd36554`
- 本轮修复提交：见 git log（CR-323～330/332 修复批次）
- 结论：**独立复验待进行**；CR-331 P3 入 backlog。

## 逐条处置

- **CR-323 [P1] 已修**：新增 `roundStartLocked` / `roundFinishLocked`（统一检查 active run / pendingRuns、restore/mirror round 状态、publishActivityForRoot）。goalStart 自动 round、阶段推进 round finish/start、goal finish/abort/blocked 清理均走该入口。补测试：active run 时 goal start 被拒；goal start 后 activity 立即包含 roundId。
- **CR-324 [P1] 已修**：goal finish/abort 与 blocked 状态收口时关闭当前 stage round（outcome=failed）。补测试：abort 后 round.ReadState Round=nil，随后可以重新 goal start。
- **CR-325 [P1] 已修**：新增 `goalAcceptanceError`，`goal check` 按 stage.AcceptanceNodes 检查 run.Result.Steps 必须为 `ok`；缺失、skipped、failed 均判验收失败，不推进。补测试：`onFailure: skip` 的未知 builtin 不通过验收，stage 保持 running 且 Evidence 为空。
- **CR-326 [P2] 已修（按拒绝策略）**：inline workflow stage 在 goal start 校验阶段明确拒绝（A 只支持引用 project workflow）；移除 goal check inline `runBuiltinOnlyWorkflow` 绕过路径。
- **CR-327 [P2] 已修**：下一阶段不可用 / workflow sha 不一致 / 下一阶段 round 启动失败时直接 `goal=blocked` + FinishReason，不再停留在已成功且 round 已结束的状态。
- **CR-328 [P2] 已修**：`projectContext.GoalMu` 串行化所有 Goal 动作（包括长耗时 goal check 与 abort/finish），实现项目级 single-flight。
- **CR-329 [P2] 已修**：Stop hook 遇到宿主不可达/检查 HTTP 错误改为 allow + 指引（先启动/检查宿主、goal status/check），不再伪装成验收失败并 block；更新回归测试。
- **CR-330 [P2] 已修**：预算语义对齐并在 devnote 记录：`Attempts` = 当前阶段尝试数（auto-start 预留 1，每失败 +1，超过 MaxRetriesPerRound+1 视为该阶段重试耗尽）；`TotalRounds` = 已消费的尝试配额（首次 auto-start 预留 1，retry check 额外消耗 1；超 MaxRounds 时 precheck 直接 blocked 并清理 round）。补 maxRounds=1 retry 边界测试。
- **CR-331 [P3] 押后**：digest 扫描根相对路径排除/错误记录/范围限制留后续 backlog。
- **CR-332 [P3] 已修**：goal 文件写入失败回滚 round（outcome=failed）；删除 `projectGoalAction` 中 check 死分支；`goalContext` 对 currentStage 越界增加保护。

## 验证基线

- 待本批修改后重跑：gofmt、go vet、go test ./...、构建；结果追加在本文件。

## 复验基线（本批修复）

- gofmt 无输出；go vet ./... 通过；go test ./... 472 pass（390 顶层 + 82 子测试，3 环境 skip）；构建 13,323,776 B（v2.5.7-alpha）。
- 新增/更新回归：TestGoalStartRejectedWhileActiveRun、TestGoalCheckSkippedAcceptanceNodeDoesNotAdvance、TestGoalTotalRoundsBudgetCountsRetryAttempt；TestGoalStateStartStatusContextAbort 增加 activity 即时发布、abort 清 round、abort 后新 goal 可启动断言；Stop hook 宿主不可用改 allow 的断言已更新。
- 未运行 -race（本机无 gcc），接受独立复验。

## CR-333 补修

- 成功推进下一阶段前检查 active.TotalRounds >= MaxRounds；已满则 blocked/FinishReason=goal 总轮次预算耗尽，不启动 next round；最后阶段恰好用满仍 done。
- 新增 TestGoalMaxRoundsBlocksSuccessfulStageAdvance（maxRounds=1 两成功阶段→blocked、stage2 无 RoundID、Round=nil）与 TestGoalMaxRoundsExactLastStageCanCompleteDone（maxRounds=2 两阶段→done，TotalRounds=2）。
- 基线：go test ./... 474 pass（392 顶层 + 82 子测试，3 环境 skip）；go vet 通过；gofmt 无输出；构建 13,324,288 B。
- 待下一轮独立复验。

## 最终独立验收通过（03-acceptance-1.md）

- 提交 ca3b31b 复核通过：CR-333 修复正确，边界回归与全部基线通过；0084 方案A 切片1–3 通过独立验收，阻塞项清零。
- 第十五轮 2026-12-22-01 已闭合；CR-331 P3 保留 backlog（ownerRound=template-and-usage-optimization）。
- 文档补充：活动 run 存在时 goal abort/finish 返回错误并保持 running，需先结束 run；后续模板与使用流程优化不扩 inline/子workflow嵌套/并发goal。
