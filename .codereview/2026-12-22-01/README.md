# 第十五轮：0084 Goal 循环独立 CR（2026-12-22）

- 被评审提交：`bd36554`
- 基线：go test ./... 全过；go test -race ./internal/app ./cmd/truss ./internal/mcp ./internal/httpapi 通过
- 结论：Goal 切片 1–3 原型路径可跑，但状态机/Host 治理层存在实质问题，**暂不建议通过 0084 独立验收**；先修 CR-323/324/325（P1），再补 CR-326–329（P2）。

## Findings

- **CR-323 [P1] Goal 绕过 Host round 服务与 Run/Round 互斥**
  - goalStart/阶段推进/abort/finish 直接 round.StartWithWorkflow/FinishWithHandoff，未检查活动 run/pendingRuns，也未 publish activity；活动 run 时可创建 round，activity 快照不一致。建议走同一 Host round 服务入口并补测试。
- **CR-324 [P1] abort/finish/blocked 不清理 active round**
  - 只改 goal 状态；残留 active round 阻塞下一次 goal start/普通 round；建议 finish outcome=failed/aborted 并补 abort→新 goal 回归。
- **CR-325 [P1] 验收节点未参与判定，onFailure: skip 可推进 goal**
  - 只看 rec.Status==succeeded；workflow.Run 对 onFailure: skip 的失败节点返回 nil 且 run succeeded；AcceptanceNodes 未在 check 校验。建议检查 Steps 必须为 ok（failed/skipped 均失败）并补 skip 测试。
- **CR-326 [P2] Inline stage 不可用且绕过互斥**
  - 首阶段 inline round.StartWithWorkflow("inline") 找不到 workflows/inline.json；后续 inline 阶段推进只写 LastError；goal check 的 inline 分支绕过准入/RunMu。建议完整实现或 goal start 明确拒绝 inline。
- **CR-327 [P2] 下一阶段启动失败时状态机卡在已成功+round 已结束**
  - sha 不一致/inline/启动失败只 NoProgress++，currentStage 不变且 stage 仍 succeeded；下次 check 重复执行已结束 round；应直接 blocked/needs-human 或迁移提示。
- **CR-328 [P2] 并发 goal check 无 single-flight**
  - check 在 ActMu 外运行且无 checking 标志/锁；两个 Stop hook 可重复跑同一阶段 run；建议项目级 goal 检查锁/CAS，冲突 409/等待，并补并发测试。
- **CR-329 [P2] Stop hook 把宿主不可达/HTTP 错误当验收失败并 block**
  - hookCheckGoal 任意 error → block + "验收检查失败"；宿主不可用应提示启动宿主并允许停止或有限重试。
- **CR-330 [P2] 预算/尝试次数语义与文档不一致**
  - TotalRounds 只在成功推进时 ++，单 stage 失败重试碰不到 MaxRounds=15；Attempts 初始 1、大于 MaxRetriesPerRound+1 才 blocked；需对齐“每阶段最多重试 3 次/失败轮计入总轮次”口径并补边界测试。
- **CR-331 [P3] goalProjectDigest 扫描不可靠**
  - 跳过任意层级名为 runs/shared/.git/.truss 的目录；忽略 os.ReadFile/Walk 错误；每次 check 全量扫描。建议只排除项目根相对路径、记录遍历错误、限制范围。
- **CR-332 [P3] 其他小问题**
  - goalStart 先启动 round 再原子写 goal，写失败留孤儿 active round；case "check" 分支为死代码；goal context/next 对 currentStage 越界无保护。

## 测试缺口（原报告）

新增测试集中状态/动作/快照/Stop gate happy path；缺 abort 清理 round、goalStart vs active run、并发 goal check、inline stage、onFailure:skip 验收失败、宿主不可用 Stop hook、预算边界。

补充一致性（迁移）：
round 2026-12-22-01
- CR-333
