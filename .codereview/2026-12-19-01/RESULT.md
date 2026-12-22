# 第八轮 CR 修复记录（v2.2.1-beta.1）

- **CR-147/P0 已修**：`round.FinishFenced` / `FinishWithHandoff` 强制 round id 非空且 fencingToken 非 0；CLI `-fencing` 必填（0 拒绝）；测试改用带 token 的 finish。
- **CR-148/P0 已修**：round state 读改写加跨进程 `O_EXCL rounds.lock`（3s 超时），Start / Finish 都持锁；新增 `TestConcurrentStartOnlyOneSucceeds`（8 并发只 1 成功）。
- **CR-149/P1 已修**：`plugins/dev-workflow/plugin.py` 所有工具用 `checked()`，非 0 退出抛 RuntimeError；workflow 节点失败不再被当 `ok:true`，CI 自检不再假绿。
- **CR-150/P1 已修**：`runTWC` 顶层加入 `truss twc context` 分发，新增 `runTWCContext`。
- **CR-151/P2 已修**：MCP `round_finish` schema 补齐 fencing / artifacts / next / openQuestions，required round+fencing；测试更新。
- **CR-152/P3 已修**：`ContextPack` 不再忽略 `load` 错误。
- **CR-153/P2 已修**：`repo_workflow_selfcheck.py` 使用 `.cache/pywf-selfcheck-<pid>` 独立临时目录，复跑不再复用旧插件 data。
- **CR-154/P2 已修**：`docs/demo.md`、`docs/architecture.md` 更新「服务端不注入 token / Host 白名单」说明。
- **CR-155/P3 已修（主要）**：architecture M30/MCP 能力描述、README MCP 描述、file header 说明更新。
- **CR-156/P3 已修**：`newID` 检查 `crypto/rand.Read` 错误并返回 error；`Start` 传播错误。

验证：`go test -count=1 ./...` 362 pass（287 顶层 + 75 子测试）+ 1 skip，`go vet` 通过，build 12,311,040 B（版本 v2.2.1-beta.1）。

补充一致性（迁移）：
round 2026-12-19-01
- CR-157
- CR-158
- CR-159
