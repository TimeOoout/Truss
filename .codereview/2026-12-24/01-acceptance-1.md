# 2026-12-24 验收记录 · CR-371～CR-374

- 被评审基线：`b3bb903`（`v2.7.0-alpha`）
- 修复提交：`ccc19c9`（`fix: 修复 CR-371～CR-374（异步占位、admin token 持久化、工作台会话落盘与撤销竞态）`，17 个文件，+886/-28）
- 验收日期：2026-12-25
- 验收结论：**通过（CR-371～CR-374 全部 4 条）**；无遗留给后续轮次的 backlog 项（CR-373 已修，不再入 P3 backlog）。

## 验证方式与证据

- 独立验收：将工作区快进到固定提交 `ccc19c9`（验收开始时工作区干净），逐条核对「原始触发路径是否闭合」与「修复是否引入新回归」，并审阅全部新增/修改的生产代码、回归测试、文档与台账变更。
- 静态复核：
  - `git show ccc19c9` 覆盖 4 条修复的全部生产文件（`internal/app/{admin_token.go,app.go,workflow_async.go}`、`internal/adapters/httpapi/workbench.go`）、3 个测试文件、文档（`docs/workbench.md`、`.devnote/0099-workbench-and-workb.md`、`ROADMAP.md`）与 `.codereview/2026-12-24/` 记录；
  - `gofmt -l internal/app internal/adapters/httpapi` 无输出；
  - `python3 -m py_compile sdk/python/truss_sdk.py` 通过；
  - 核对 `host.CanonicalProjectRoot` / `host.ProjectIDFor` 与 `ProjectRegistry.Ensure` 的项目 ID 派生一致（均为 canonical `truss.project` 路径 sha256 前 16 hex），异步入口写入目录与 fork/项目 runtime 相同；
  - 核对 `cmd/truss/plugin.go:51` 与 `internal/adapters/mcp/write_tools.go:365` 的 project.token 陈旧判断依赖 `admin.token.ModTime > project.token.ModTime`，`ensureAdminToken` 每次启动重写文件刷新 mtime，保留该机制。
- 运行验证（本验收机：Linux amd64，Go 1.27.0，Python 3.14.8）：
  - `go vet ./...` 通过；
  - `go test -count=1 ./...` 全部包通过（含 `internal/app`、`internal/adapters/httpapi`、`internal/services/runhost`、`internal/platform/runtime` 等）；
  - `go test -race -count=1 ./internal/app ./internal/adapters/httpapi ./internal/services/runhost` 通过；
  - `GOOS=linux go build ./...` 与 `GOOS=windows go build ./...` 通过；
  - `python3 truss-plugins/timeooout-cr-ledger/cr_ledger.py render && check` 通过（`rounds=19, findings=366, fixed=312, p3_backlog=22, policy_blockers=0`）；
  - `records-validate` 通过（验收更新后复核）。
- 环境说明：未启动宿主做浏览器/CLI 运行态 smoke；修复方 `01-fix-report.md` 记录 default workflow `20261224-155110-ba5a` 通过并重建 `dist/Still_Here-v2.7.0-alpha-truss.exe`，本验收以固定提交代码、回归测试与实际运行的 Go 测试/vet/双平台构建结果为准。

## 逐条验收

- **CR-371 通过**：`startProjectWorkflowAsync` 在主 stack `Store.RunsDir==""` 且 `DataDir!=""` 时，用 `host.CanonicalProjectRoot(dir)` 解析目标项目、`host.ProjectIDFor(pjDir)` 计算项目 ID，把本次 `runHost(false).Store.RunsDir` 指向 `runstore.ProjectRunsDir(dataDir, projectID)`（即 `<dataDir>/projects/<id>/runs/workflows`）；`StartAsync` 的 starting 预写、超时 `Get` 与 `markAsyncStartFailed` 均落在该 Store，与 worker 进入 fork/项目 runtime `Run` 后写入的目录一致。解析失败时保持原有行为（worker 早失败经 errCh 返回）。回归：`TestCR371AsyncStartPersistsStartingPlaceholderWithMainStackWiring` 按生产接线只设置主 stack `dataDir`，持有项目 `RunMu` 阻塞 worker，断言 3 秒超时后返回 `status=starting` + runId、`st.getRun` 可查、占位文件落在 `data/projects/<pc.ID>/runs/workflows/<runId>/run.json`，释放后记录变为 `succeeded` 且活动 run 注销。
- **CR-372 通过**：新增 `ensureAdminToken(path)`：已有非空 `admin.token` 时复用同一值、重写文件刷新 mtime 并收紧为 0600；仅在文件缺失、为空或用户显式替换/删除后启动时生成新 token（旧 session 因指纹不匹配自然失效）；`app.Run` 改用该 helper，不再每次启动无条件 `host.NewToken()`。`newWorkbench` 用复用的 token 计算 `adminFp`，`loadLocked` 在重启后可加载同 token 签发的持久化会话；显式轮换后旧会话被拒。CLI/MCP 的 project.token 陈旧判断仍因 mtime 刷新而触发对新宿主重新 ensure。回归：`TestEnsureAdminTokenPersistsAcrossStarts`（两次调用同 token、mtime 刷新、显式替换后轮换）与 `TestWorkbenchSessionsReloadOnlyWithSameAdminToken`（同 token 重载成功、不同 token 拒绝）；文档 `docs/workbench.md` 与 0099 实施记录已同步“已有非空 token 复用、显式删除/替换才轮换”。
- **CR-373 通过**：`workbenchManager` 增加 `lastSaved` 与 `saveThrottledLocked`；`withAuth` 的例行 `lastSeen`/`idleExpires` 滑动更新仍每请求更新内存，但落盘改为最多每 60 秒一次（`wbSaveEvery`），不再在持锁时每请求 `MarshalIndent` + 临时文件 + rename；登录（ticket/manual token）、logout、lookup 与 withAuth 的过期清理仍调用 `saveLocked` 立即落盘。回归：`TestWorkbenchWithAuthThrottlesSessionPersistence` 对同一 cookie 连发 5 个 GET 断言 `saveCount` 不变，将 `lastSaved` 拨出窗口后再请求断言仅写一次；既有登录/CSRF/logout 测试继续通过。
- **CR-374 通过**：`withAuth` 重新加锁后先取 `cur := w.sessions[s.idHash]`，若 `cur == nil` 或 idle/absolute 已过期，则（存在时）删除会话并立即 `saveLocked`，解锁后以未注入 `X-Truss-Token` / `wbCtxKey` 的原请求调用 `next`，不再按管理员放行；只有 `cur` 存在且未过期才注入 admin 凭据并调用下游。`afterLookup` 仅作为测试缝（生产为 nil）。回归：`TestWorkbenchSessionDeletedAfterLookupLosesAdminIdentity` 在 lookup→relock 间删除会话，断言下游收到的 `X-Truss-Token` 为空且无令牌 handler 返回 401；正常会话、CSRF、logout 流程由既有 `TestWorkbenchTicketCookieCSRFAndSnapshot` 覆盖。

## 验收结论与收口

- CR-371～CR-374 全部修复到位、回归测试覆盖各原始触发路径，未发现阻塞性回归；本轮按 `accepted` 收口：`round.json` 更新为 `status=accepted`、`headCommit=ccc19c9`、4 条 findings 均为 `fixed`（disposition「已修，验收通过」，evidence 指向本文件），补充 `acceptance`（`outcome=accepted`）；台账 `.codereview/ledger.json` 对应 round `closed=true`、状态更新为验收通过，findings 记 `acceptanceText=通过`、`acceptanceEvidence=2026-12-24/01-acceptance-1.md`；`ROADMAP.md` 的 `latestCommit` 更新为 `ccc19c9`。
- 后续观察（非缺陷、不改变验收结论）：
  - CR-373 的 60 秒节流意味着进程异常退出时，磁盘上的 `lastSeen`/滑动过期时间最多落后 60 秒；对 30 天滑动期限影响可忽略，且文档已说明“最多每分钟落盘一次”。
  - `ensureAdminToken` 在已有 `admin.token` 不可读时返回错误并阻止启动（fail-closed）；与之前“无条件覆盖写入”相比更保守，属可接受行为。
