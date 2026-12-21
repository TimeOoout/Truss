# 第十三轮 CR RESULT（2026-12-21-01 · v2.5.6-beta.1）

对应：[README.md](README.md) · 评审版本 `v2.5.6-beta.1` · 修复状态：**修复进行中（findings 待处理）**。

本轮独立评审归档 CR-230～CR-262（P1 5 / P2 18 / P3 10，全部 open）；本文件将随修复逐条更新。

## CI 修复记录

- 2026-12-21：`ensureProjectContext` 对已存在项目上下文不再写 `ctx.Spec`（消除与并发 `forkForProject` 的数据竞争）。
- 2026-12-21：插件工具调用超时从 runtime 默认 30s 调到 2 分钟（CI 冷缓存 `cross-build` 曾 30s deadline exceeded）。
- 2026-12-21：补本轮 RESULT.md，满足默认 workflow 的 `cr-fix` 记录门禁。

## 验证

- 待逐条修复后重新运行完整验证并记录。

## 修复状态

- 本轮 findings 均为 open：待逐条处理；完成后再更新对应 ledger 状态与验收记录，不提前宣称验收通过。

## 第一批修复（2026-12-21）

| ID | 状态 | 修复 |
|---|---|---|
| CR-230 | 已修（待复验） | handleCapability 每请求复制 deps；routed Host 写入本地 d.Host，不再写闭包共享 deps。 |
| CR-231 | 已修（待复验） | 项目 runtime refresh 改为在 projectsMu 下只标记 RuntimeStale；不在锁内等待 runMu/Stop，下一次 run 在项目 RunMu 下重建。 |
| CR-232 | 已修（待复验） | 主 stack stop/stopAll/reapIdle/close/stopPlugin 统一遍历项目 runtime stacks，停止/回收项目 scheduler。 |
| CR-233 | 已修（待复验） | root activeRunIDs 汇总主栈/runtime/fork 的活动 run；maintainRunsCache 统一使用全局 preserve。 |
| CR-234 | 已修（待复验） | 宿主生成 approval.token；审批 actor 由 X-Truss-Approval-Token 派生，admin/project token 默认 agent，不再信任请求体 by；CLI human 通道读取 approval.token。 |
| CR-236 | 已修（待复验） | handleCapability 在解码 body 前把 token 路由到具体 Host，解析不到 host 显式 403，不再回退主 Host。 |
| CR-237 | 已修（待复验） | answerRun 通过 findRunRoot 搜索运行记录实际所在 root 并写入该 run 的 decision 目录。 |
| CR-238 | 已修（待复验） | 项目 context 增加 RunMu；builtin-only 与插件 workflow 都按项目串行。 |
| CR-245 | 已修（待复验） | approval CLI 支持 flag 在位置 id 后（reorderValueFlags）；REPL 把 host flags 注入 approval 子命令之后。 |
| CR-249 | 已修（待复验） | reload 只标记 stale，不下 sched.Stop；新 run 在 pc.RunMu 下获取/重建 runtime，避免拿到已停旧 scheduler。 |
| CR-252 | 已修（待复验） | decision answer 原子 rename + O_EXCL claim；Ask 重置时清理 claim；并发冲突返回错误。 |
| CR-253 | 已修（待复验） | builtin-only 分支调用 maintainRunsCache，共享全局 preserve 的缓存清理。 |

验证：go test ./... 426 pass；go vet ./... 通过；构建 13,099,008 B（v2.5.6-beta.1）。
