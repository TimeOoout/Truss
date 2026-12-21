# 第十四轮 CR 独立复验（第二轮）

- **被验收提交**：`dff333a`
- **结论**：**暂缓闭合（仅剩 CR-321 阻塞）**。
- **已验证通过**：CR-314～320、CR-298～313 的修复与 0082 切片 1/2 核心项。
  - CR-314：async 接受 roundId/fencing 并注入上下文，MCP schema 已补；无凭据 active round 返回 409。
  - CR-315：预生成 runId、按 runId 查询、channel 回传错误，不再全局 diff；但存在 CR-321 竞态。
  - CR-316：run 入口 pc.ActMu + pendingRuns++，round 侧检查 active run+pendingRuns；准入读 dataDir 权威。
  - CR-317：Claude Stop 输出 block JSON。
  - CR-318：准入/运行使用 dataDir/projects/<id>/rounds.json，本地 mirror 仅兼容。
  - CR-319：quickstart 不再生成 truss.workspace，workspace.go 已删除。
  - CR-320：补齐 async 凭据解析、dataDir 准入、Claude Stop、runtime generation 等回归。
  - CR-298：RuntimeStale 删除，runtimeGen 对比；旧 runtime 活动 run 保留 token 路由。

## 阻塞项

- **CR-321 [P1] 快速 workflow 的异步启动返回假失败**
  - 场景：quickstart 项目 + active round + 正确 roundId/fencing，POST /v1/project/run/async。
  - 实测 HTTP 409 `{"error":"工作流已结束但未找到 run ..."}`，但 `truss run list` 中该 run 实际 succeeded。
  - 根因：循环先 getRun 查不到（毫秒级 builtin 尚未落盘 run.json），goroutine 保存后向 errCh 发送 nil；select 收到 errCh 后未重新 getRun，就直接按“未找到 run”报错。
  - 修复要求：errCh == nil 时再查一次 getRun；或者先同步创建/占位 run 记录再返回 runId。必须补 fast workflow active round 的回归测试。

## 非阻塞残余

- **CR-322 [P3]** 异步 3 秒超时后 goroutine 继续运行，调用方可能重试产生额外 run；建议返回已预分配 runId/允许查询状态而非只报超时（backlog）。
- 旧 runtime 回收时机：无活动 run 后进程/scheduler 可能多驻留一段；已补 retire 分支，但可继续观察。
- 外部 project token 持久性：宿主重启后内存 token map 为空，旧 token 403，需 admin ensure；CLI/MCP 已自动 ensure。
- 缺并发 round start vs run start 压力回归、异步快速流程回归（CR-321 根因）。
- 兼容镜像 `.truss/rounds.json` 仍由 host 回写作为只读导出，后续考虑移除。
