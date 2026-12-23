# 2026-12-23-02 验收记录 · CR-361～CR-370

- 被评审基线：`7cafdfd`
- 修复提交：`ae7407e`（`fix: 修复 CR-361–CR-370 并补回归测试`，33 个文件，+1476/-53）
- 验收结论：**通过（CR-361～CR-370 全部 10 条）**；无遗留给后续轮次的 backlog 项。

## 验证方式与证据

- 独立验收：以固定提交 `ae7407e` 为准，逐条核对「原始触发路径是否闭合」与「修复是否引入新回归」，并审阅全部新增/修改的回归测试代码。
- 静态复核通过：
  - `git show ae7407e` 覆盖 10 条修复的全部生产文件与 11 个测试文件；
  - `py -3 -m py_compile sdk/python/truss_sdk.py` 通过（语法与缩进无回归）；
  - 按 `records-validate` 规则复核 `round.json` / `README.md` / `RESULT.md` 一致性；
  - `py -3 truss-plugins/timeooout-cr-ledger/cr_ledger.py render && check` 通过（`rounds=18, findings=362, fixed=305, p3_backlog=25, policy_blockers=0`）。
- 环境说明：本验收机无 Go 工具链（`go` 不在 PATH，亦未发现本地 Go SDK 目录），**未在验收机本地重跑 `go test ./...` / `go vet`**；修复方 `01-fix-report.md` 记录 `gofmt`、`go vet ./...`、`go test ./...`（含 `sdk/python` 真实 Python 子进程测试）、`GOOS=linux go build ./...` 均通过，默认 workflow run `20261223-141615-3861` 全节点通过。逐条验收以修复代码与回归测试代码的静态审阅结论为准，远端 CI 结果作为补充证据。

## 逐条验收

- **CR-361 通过**：`handleBuild` 的 Files 模式在构造 `srcDir`、`os.RemoveAll`、`writeSourceFiles` 之前执行 `checkPublisherPath`（空 publisher 先归一为 `unknown`）；新增 `sourceDirFor` 用 `filepath.Rel` 断言 `srcDir` 位于 `<data>/src` 内；`checkPublisherPath` 补拒空串、`filepath.IsAbs` 与 `filepath.VolumeName`；`parseIdentity` 拒绝 `name="."`；Dir 模式仍在 `outDir` 使用前校验 publisher。回归：`build_security_test.go` 的 `TestBuildFilesRejectsUnsafePublisherBeforeRemoveAll`（data 外哨兵文件未被删除、返回 400）与 `TestCheckPublisherPath`（合法/非法 publisher 表测）。
- **CR-362 通过**：`cmd/truss/hook.go` 的 `guardedToolEvent` 抽出 `simpleShell := !strings.ContainsAny(lower, "&|;<>`$()")`，`truss plugin call` 与只读前缀分支共用该条件；含 `;`、`&&`、管道、`$()` 等元字符的链式命令不再被判为只读，`>\n` 拦截保留。回归：`hook_test.go` 的 `TestHookGuardsBashMCPAndStop` 新增 `cat x; rm -rf y`、`echo hi && del x`、`ls | tee out`、`git status; touch x`、`echo $(touch x)` 必须 `block` 的用例。
- **CR-363 通过**：`sdk/python/truss_sdk.py` 把 `X-Truss-Call-Depth` 解析前移到 `__truss_event` / 工具分流之前，统一写入线程局部 `_call_ctx.depth`，并删除工具分支里的重复解析；事件 handler 内 `publish()` 发送宿主投递时的深度而不再归零。回归：`sdk/python/sdk_event_depth_test.go` 的 `TestPythonSDKEventHandlerCarriesCallDepth`（真实 Python 子进程 + 假宿主 `/v1/bus/publish`，`__truss_event` 以 `X-Truss-Call-Depth: 2` 投递时 handler 内 publish 必须携带深度 `2`）。
- **CR-364 通过**：新增 `internal/platform/runtime/callmarker.go` 的 `WithoutWasmCallMarker(ctx)`（`Value` 对 `wasmCallKey` 返回 nil，其它 value 透传）；`internal/app/bus.go` 自订阅延迟投递 ctx 改为 `runtime.WithoutWasmCallMarker(context.WithoutCancel(childCtx))`，保留调用深度并剥离重入标记，`Wasm.Call` 重入守卫不再误拒延迟自订阅；同步重入守卫本身保留。回归：`callmarker_test.go` 的 `TestWithoutWasmCallMarker`（剥离标记、保留 `CallDepth=2`、原 ctx 不被修改）。
- **CR-365 通过**：`twc/round/recovery.go` 在 `recoverCrashState` 增加“active started round 的 journal 文件存在但 `Journal()` 校验失败”分支：`backupCorruptJournal` 将原字节备份为 `rounds/<id>.json.corrupt-<nano>`，写入合法 `failed` 终态 journal（`Handoff.Summary` 记录损坏与备份路径），清空 `st.Round`、写 `st.Last`、`StateVersion++` 并落盘；`writeJournal` 在 rename 前补 `tmp.Sync()`。回归：`round_test.go` 的 `TestOpenStoreRecoversCorruptActiveJournal`（`{truncated` 注入后 `OpenStore` 恢复为 failed、校验终态 journal/备份文件/`StateVersion+1`、可重新 `Start("other")`）；`round_finish_reconcile_test.go` 相应改为验证恢复语义，并用损坏 `rounds.json` 覆盖 reconcile 失败注入。
- **CR-366 通过**：`capability.go` 的 `Policy.consumeApproved` 返回 `approvals.Consume` 的 bool（不需要消费时返回 true）；`Host.prepare` 只取一次 `runID`，在根/路径校验后检查返回值，返回 false 时给出 `ErrDenied`。回归：`approvals_test.go` 的 `TestOnceApprovalFileCapabilityConcurrentConsume`（32 goroutine 并发读取同一 `scope=once` grant，仅 1 次成功、其余均为 `ErrDenied`）。
- **CR-367 通过**：`router.go` 的 `requireAdminV1GET` 方法条件扩为 `r.Method == http.MethodGet || r.Method == http.MethodHead`，`/v1/` 只读端点对 HEAD 与 GET 同权鉴权。回归：`auth_test.go` 的 `TestAdminV1ReadMiddlewareGuardsHead`（无令牌 GET/HEAD 均 403 且 next 未执行；带令牌均放行）。
- **CR-368 通过**：`install.go` 增加包级 `pluginActivationMu` 与 `installSerialized` / `uninstallSerialized`，把 `install/uninstall → reload 写激活结果 → 读取激活结果` 放入同一临界区；`handleInstall` 使用本次调用返回的激活结果，`handleUninstall` 走 `uninstallSerialized`，`handleBuild` 的安装路径也改用 `installSerialized`，消除跨请求串读。回归：`activation_race_test.go` 的 `TestInstallActivationReadIsSerialized`（并发 install/uninstall 下激活窗口最大并发必须为 1）。
- **CR-369 通过**：`runhost/decision.go` 的 `AnswerRun` 在读取记录后先校验 `rec.Status == "waiting"` 且 `rec.FinishedAt == nil`，否则报错且不写 `.claim` / answer 文件；`runstore/recovery.go` 的 `RecoverInterruptedRuns` 在把 `running`/`waiting` 记录恢复为 `failed` 时清空 `PendingDecision`。回归：`decision_test.go` 的 `TestAnswerRunRejectsTerminalRunWithPendingDecision`（已 failed 且带 `pendingDecision` 的 run 回答被拒、不落 answer 文件）与 `recovery_test.go` 新增的 `PendingDecision == nil` 断言。
- **CR-370 通过**：`runhost/run.go` 在 `RegisterRun` 返回错误时立即将 `rec` 置为 `failed`（记录 `FinishedAt` 与错误文本）持久化，并返回“RoundJournal 登记 run 失败”错误，不再执行 workflow；先注册的 `defer UnregisterRun` 负责清理部分注册。回归：`run_test.go` 的 `TestServiceRunAbortsWhenRegisterRunFails`（builtin 未被执行、unregister 恰好调用一次、failed 记录落盘且错误含原始原因）。

## 验收结论与收口

- CR-361～CR-370 全部修复到位、回归测试覆盖各原始触发路径，未发现阻塞性回归；本轮按 `accepted` 收口，`round.json` 更新为 `status=accepted`、`headCommit=ae7407e`、10 条 findings 均为 `fixed`（disposition「已修，验收通过」），台账对应条目 `acceptanceText=通过`、`acceptanceEvidence=2026-12-23-02/01-acceptance-1.md`、`closed=true`。
- 后续观察（非缺陷、不改变验收结论）：`installSerialized` 为包级互斥，会让同一进程内所有 Router 实例的 install/uninstall 串行化，当前单宿主模型下无影响；`twc/round/recovery.go` 的孤儿清理循环不处理本次新建的 replacement journal（其已是合法终态并保留在盘，符合预期）。
