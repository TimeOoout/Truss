# 第十八轮修复报告（CR-371～CR-374）

- 轮次：`2026-12-24`
- 基线：`b3bb903`（`v2.7.0-alpha`）
- 状态：**已修，独立验收通过**（见 `01-acceptance-1.md`；原 `README.md` / `RESULT.md` 保留未修评审记录）
- 范围：只改 CR-371～CR-374 及对应回归测试/文档，未改版本号

## CR-371 [P1] 异步启动 starting 占位写不进主栈 Store

- 根因：主 stack 只有 `dataDir`，`runsDir` 为空；`runStore.Save` 在 `Root()==""` 时静默 no-op，worker 尚未进入 Run 时超时 `Store.Get` 找不到占位。
- 修复：`startProjectWorkflowAsync` 在启动前用 `host.CanonicalProjectRoot(dir)` 解析目标项目，按 `host.ProjectIDFor(pjDir)` 将本次 `runHost(false).Store.RunsDir` 指到 `runstore.ProjectRunsDir(dataDir, projectID)`；初始预写、超时读取、失败标记与 worker 后续写入同一项目目录。
- 回归：`TestCR371AsyncStartPersistsStartingPlaceholderWithMainStackWiring` 按生产接线只设主 stack `dataDir`；先持有项目 `RunMu` 让 worker 无法进入 Run，断言异步入口在 3s 超时后返回 `status=starting` + runId，占位文件已落在项目 runs/workflows 且可查，释放后记录变为 succeeded。

## CR-372 [P2] admin token 每次启动重新生成导致会话跨重启失效

- 修复：新增 `ensureAdminToken(path)`；`admin.token` 已存在且非空时复用同一值并收紧为 0600；每次启动仍重写文件刷新 mtime（CLI/MCP 的 project.token 陈旧判断依赖 admin.token 更新，以便对新宿主重新 ensure 项目 token，避免稳定 token 后 CLI run 403）；仅首次缺失、空文件或用户停宿主后显式替换/删除再启动才生成新 token（旧 session 因指纹不匹配自然失效）。`app.Run` 改用该 helper。
- 回归：`TestEnsureAdminTokenPersistsAcrossStarts` 验证重启复用与显式替换；`TestWorkbenchSessionsReloadOnlyWithSameAdminToken` 验证同 token 重载会话成功、不同 token 被拒。

## CR-373 [P3] 工作台每个认证请求持锁同步重写 session 文件

- 修复：`workbenchManager` 记录 `lastSaved`；routine 的 `lastSeen`/`idleExpires` 滑动更新改走 `saveThrottledLocked`（默认 60 秒窗口，内存状态仍每请求更新）；登录、logout、过期清理用 `saveLocked` 立即落盘。`saveCount` 仅用于回归观测。
- 回归：`TestWorkbenchWithAuthThrottlesSessionPersistence` 对同一合法 cookie 连发 5 个 GET，断言节流窗口内 saveCount 不变；把 lastSaved 拨出窗口后再请求断言只写一次。

## CR-374 [P2] lookup→relock 间会话被删除仍注入 admin 身份

- 修复：`withAuth` 重新加锁后再次确认 `cur != nil` 且未过期；若会话已在窗口内被 logout/清理，直接走未注入 `X-Truss-Token` 的 `next`（会话缺失/过期不再被认证）。同时删除过期会话时立即落盘。
- 回归：`TestWorkbenchSessionDeletedAfterLookupLosesAdminIdentity` 用 `afterLookup` 测试缝在 lookup 与 relock 间删除 session，断言下游拿不到 admin token 且无 token 的 handler 返回 401；正常会话/CSRF/logout 流程由既有 `TestWorkbenchTicketCookieCSRFAndSnapshot` 覆盖。

## 验证记录

- `go test -count=1 ./...` 通过
- `go vet ./...` 通过
- `GOOS=linux go build ./...` 通过
- default workflow `20261224-155110-ba5a` 通过
- 已重建 `dist/Still_Here-v2.7.0-alpha-truss.exe`
- 独立复验：尚未执行，round 保持 open，`round.json` findings 仍为 deferred；ledger 仅标记本修复报告后的待复验状态。
