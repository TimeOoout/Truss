# 第十五轮 CR 独立复验（第二轮，CR-333 阻塞）

- 被验收提交：`c5a81d6`
- 基线：gofmt / go vet / go test ./... / go test -race（app、cmd/truss、mcp、httpapi）通过；goal 测试 11 项、hook 测试 6 项通过。
- 复核：
  - CR-323/324/325/326/327/328/329/332 均已正确修复并有回归。
  - CR-331 P3 按计划留 backlog，不阻塞。
  - **CR-330 未完全修复（阻塞）**：重试路径 maxRounds=1 会 blocked，但成功推进阶段绕过总轮次上限。
- 新阻塞：**CR-333 [P2] MaxRounds 对成功推进的阶段不生效**
  - precheck 只在 `stage.Attempts > 1 && TotalRounds >= MaxRounds` 阻止；成功推进时直接 roundStartLocked + TotalRounds++，没有检查上限；postcheck 也要求 Attempts > 1。
  - 临时回归：maxRounds=1、两阶段均 project-check 成功：check1 后 running totalRounds=2 且已启动 s2 round；check2 后 done totalRounds=2，超过 maxRounds=1。
  - 修复要求：启动下一阶段 round 或下一次重试前统一检查 TotalRounds >= MaxRounds；当前阶段首次 round start 已预留 TotalRounds=1；成功后若还有 next stage 且预算已满 → blocked/“goal 总轮次预算耗尽”，不启动 next；最后一阶段恰好用满应正常 done。补 maxRounds=1 两成功阶段 blocked、maxRounds=N 最后一阶段完成 done 的边界测试。
- **结论：暂缓通过（仅剩 CR-333 阻塞）**。修复 CR-333 并补边界测试后可判定 0084 方案 A 切片 1–3 通过本次独立验收。

## 非阻塞观察

- 活动 run 时 abort/finish：closeGoalStageRoundLocked 调 roundFinishLocked 遇独立 run 会返回错误，goal 仍 running；若要求强制 abort 需取消/停 run 路径，否则应在文档/测试写明先结束 run。
- 仍缺并发 goal check 压力回归（GoalMu 串行但无并发测试）。
- CR-331 digest 仍为已登记 P3 backlog。
