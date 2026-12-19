# 05 · 第八轮 CR 修复验收

> 对应评审：[2026-12-19-01/README.md](README.md)
> 评审版本：`v2.2.1-beta.1` → 被验收版本：`v2.2.1-beta.1`（修复 commit `501eb98`）
> 验收基线：`501eb98`（评审基线 `f3fcbc6` 之后的唯一修复提交；开始时工作区干净）
> 方法：代码核对 + `go test` / `go vet` / `gofmt` / project & workspace check / release 构建 + 独立临时探针（已删除）

## 结论

**不通过（新增 P1 回归，CR-157）。**

原来的 P0/P1 主项已修：CR-147（fencing/round id 强制）、CR-148（并发 Start 互斥）、CR-149（工具失败传播）、CR-150（`truss twc context` 路由）均通过复核；但 CR-148 引入的 `O_EXCL rounds.lock` **没有 stale-lock 恢复机制**：进程被强杀/崩溃后锁文件永久保留，之后的 `Start`/`Finish` 会一直等 3 秒然后失败，lease 过期接管也无法执行。

CR-157 是 P1（协议可用性/崩溃恢复）；修掉后可再次验收。其余为 P3 残留，不改变本轮结论。

---

## 逐项验收

| ID | 原评审 | 验收 | 证据/说明 |
|---|---|---|---|
| CR-147 | P0 fencing / round id 可绕过 | **通过** | 临时探针：`FinishWithHandoff(root,"","ok","",0)` 与 `Finish(root, id, ...)` 均拒绝；带 `FencingToken` 的 `FinishFenced` 成功；MCP schema 已加 `round`/`fencing` required |
| CR-148 | P0 并发 Start 都成功 | **通过（主路径），但新增 CR-157** | `TestConcurrentStartOnlyOneSucceeds` 通过；并发 Start 只 1 成功。锁为 `O_EXCL .truss/rounds.lock`（`round.go:135-152`）；stale lock 不能恢复 |
| CR-149 | P1 workflow 失败假绿 | **通过** | `plugins/dev-workflow/plugin.py` 的 `checked()` 对非零退出抛 `RuntimeError`；五个工具均经 `checked`；fresh Python selfcheck 成功 |
| CR-150 | P1 twc context 无路由 | **通过** | `runTWC` 增加 `context` 分支；`truss ... twc context -node check` 现返回 JSON、exit 0 |
| CR-151 | P2 MCP schema 缺字段 | **通过** | `round_finish` schema 已声明 `fencing`、`artifacts`、`next`、`openQuestions`，`required: ["round","fencing"]`；`TestMCPRoundTools` 通过（带 token） |
| CR-152 | P2 ContextPack 忽略错误 | **通过** | `round.go:401` 现返回 `load` 错误（原评审优先级写作 P2；RESULT 写 P3，仅为优先级标签差异） |
| CR-153 | P2 selfcheck 固定 data 复跑 400 | **通过** | 使用 `.cache/pywf-selfcheck-<pid>`；fresh selfcheck 正常跑五节点。注意仍不删除 per-pid 缓存目录（低，未单独开 CR） |
| CR-154 | P2 demo token 安全文档过期 | **通过** | `docs/demo.md`、`docs/architecture.md:242` 已改为用户手填 + Host 白名单；主文档不再声称服务端注入 |
| CR-155 | P3 M30/MCP 文档/头注释过期 | **部分** | 仍有 `README.md:203` "M30 未开始"、`docs/architecture.md:14` "M30 仍是规划"、`ROADMAP.md:220` "lease/fencing 后置 / context pack 裁剪待做"、`localhost.go:3`、`round.go:1`、`twc_round.go:1`、`mcp/tools.go:1` 等旧说法；详见下 |
| CR-156 | P3 newID 忽略 rand 错误 | **通过** | `newID` 现返回 `(string,error)`，`Start` 传播错误 |

## 新增 / 残留

### CR-157（P1）O_EXCL lock 文件在进程崩溃后永久阻塞 round 协议

- **位置**：`twc/round/round.go:135-152`（`acquireStateLock`）、`Start`/`FinishWithHandoff` 的 `defer unlock()`。
- **现象**：锁文件 `.truss/rounds.lock` 用 `O_CREATE|O_EXCL` 创建；正常返回时 `os.Remove(lock)`。若持锁进程被强杀、崩溃或断电，`defer` 不会执行，锁文件留在磁盘；后续 `Start`/`Finish` 每 15ms 重试，3 秒后返回 "round state 被其它会话锁定，稍后重试"，不会再检查 lease，也不会识别 stale lock。错误信息不包含锁路径。
- **证据**（临时探针，已删除）：在测试项目先写 `.truss/rounds.lock`（内容 `stale`），再调用 `Start(root,"build")`：
  ```text
  stale lock: round state 被其它会话锁定，稍后重试
  --- PASS: TestReviewStaleLockBlocks (3.01s)
  ```
  正常无锁 `TestConcurrentStartOnlyOneSucceeds` 通过；stale lock 模式下即使 lease 过期也无法接管。M30 原本用 lease 过期处理崩溃会话，此锁使该恢复路径失效。
- **建议**：不要用仅靠“文件存在”的 O_EXCL 锁，或至少：
  - 锁文件写 PID + 创建时间/随机 owner；超时后允许安全回收（并处理回收竞态）；
  - 更推荐 OS 文件锁（Unix `flock` / Windows `LockFileEx`），进程退出时自动释放；
  - 错误信息给出锁路径与恢复指引，测试覆盖进程被杀后的下一次 Start/接管；
  - 锁获取前/后不要删除他人的锁；重新验收时验证 stale lock + lease 过期接管。

### CR-158（P3）bugs 台账未随 RESULT 回填

- **位置**：`.codereview/bugs/2026-12-19.md`
- **现象**：CR-147～156 在 `.codereview/2026-12-19-01/RESULT.md` 都已声明修复，但台账中仍全部是“修复：待修 / 状态：待修”。上一轮验收把同类问题列为 CR-145；本轮修复提交没有更新台账。
- **建议**：修复轮回填每个 CR 的“修复/状态”，再验收；本轮验收只追加新 CR 条目，不改写原历史记录。

### CR-159（P3）导出的 round.Finish 现在永远失败，注释仍是旧契约

- **位置**：`twc/round/round.go:262-265`
- **现象**：保留的 `Finish(dir, roundID, outcome, summary)` 仍调用 `FinishFenced(...,0)`；新 `FinishWithHandoff` 强制 `fencing != 0`，所以该导出 API 对任何输入都失败。注释仍写“无 fencing 参数，等价 fencing=0 不校验 token；CLI/MCP 应传 token”。
- **建议**：删除或改为需要 fencing 的签名并更新注释；若为了旧调用保留，应明确返回“已废弃，请用 FinishFenced/FinishWithHandoff”，不要留下永远失败的公开入口。
- **备注**：当前仓库内无调用方；CLI/MCP 已走带 token 的路径，因此为 P3。

## 已复核无问题

- `go vet ./...` 通过；`gofmt -l cmd internal twc sdk plugins tools` 无输出。
- `go test ./...`：**361 pass（286 顶层 + 75 子测试）+ 2 skip，0 fail**；2 skip 仍是本机 symlink 权限 / PATH Python（ROADMAP 的 362/1 是含 symlink 用例的口径）。
- `go test -run 'TestConcurrentStartOnlyOneSucceeds|TestRoundFencingAndLeaseExpiry|TestRoundStartFinish' ./twc/round` 通过；`TestMCPRoundTools` 通过。
- release 构建 **12,311,040 B**；`project check .` / `workspace check .` OK；`tools/roundselfcheck` 输出 `TWC ROUND SELF-CHECK OK stateVersion=3 node=check`（随后恢复 `.truss/rounds.json` 并删除新 run 目录）。
- Python selfcheck 在当前源码构建的二进制 + fresh per-pid data 上通过五节点；评审后用过的 cache dir 已删除。
- 临时探针文件已删除；`.truss/rounds.json` 已恢复评审前内容，`git status` 干净。

---

## 验收后动作

- **当前不通过，暂不关闭第八轮 CR，不落 `v2.2.1-beta`。**
- 先修 CR-157（stale lock）；修后重跑本验收的 stale-lock 探针与全量测试，再考虑通过。
- CR-158（台账回填）、CR-155（剩余文档）和 CR-159（过期 `Finish` API）可随下一次修复一并清理。
