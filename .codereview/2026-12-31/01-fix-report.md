# 第二十轮修复报告（CR-384～CR-396）

- 轮次：`2026-12-31`
- 评审版本 / 基线：`v2.7.10-alpha` / `12ea99e`（上一验收基线 `083e8f5`）
- 更新前 → 更新后版本：`v2.7.10-alpha → v2.7.10-alpha`（本轮为 alpha 阶段内 CR 修复批次，未变更发布版本号；实质编辑的 Go 源文件文件头更新为 `v2.7.10-alpha`）
- 状态：**已修，独立验收通过**（见 [01-acceptance-1.md](01-acceptance-1.md)）。原始评审记录保留在 [README.md](README.md) 与 [RESULT.md](RESULT.md)（append-only）；本文件只记录修复。`round.json` 为 `status = "accepted"`、`acceptance.outcome = "accepted"`，`ledger.json` 本轮 `closed = true`、findings 记 `fixed` 并附验收证据。
- 执行方式：TWC write round `20270101T061217-d0da21bd`（fencing `145`，workflow `default`）；修复后 `truss run -workflow default .` 通过（[验证记录](#验证记录)）。
- 范围边界：只修 CR-384～CR-396；同时同步因修复而失效的文档、补回归测试，并按要求更新 CR-142 台账与 TWC 规则表。未升版本、未打 tag，未改历史归档正文。

## CR-384 [P1] `truss hook install --host dsh -dir <workspace>` 向上命中外层 `truss.project`，写坏外层项目的 `hook.json`

- 根因：`internal/services/hookinstall/dsh_project_config.go` 的 `resolveDSHProjectInstallScope` 无条件对 `-dir` 做 `project.FindProjectRoot` 向上查找；`-dir` 位于外层项目内但自身不是项目根时，`rootOfDirAbs` 变成外层项目，随后直接把外层项目当写入目标。
- 修复（`internal/services/hookinstall/dsh_project_config.go`）：显式 `-dir` 的作用域只限 `dirAbs` 自身及其下子项目；向上找到的外层项目只用于识别“位于外层项目内”并给出可操作报错，不再作为写入目标。
  - 无 `-project`：`-dir` 自身有 `truss.project` → 写项目配置；否则只枚举 `-dir` 的**直接子目录**（`directChildProjects`，只看一层）：恰 1 个 → 写 `<dir>/.truss/hook.json`（`projectDir` 指向子项目）；0 个 → 报错（位于外层项目内时明确说明不会向上改写外层 `hook.json`）；>1 个 → 原有歧义报错。
  - 有 `-project`：解析目标必须是 `-dir` 自身项目或 `-dir` 内子项目；`-dir` 是项目根却指向别的项目、或 `-project` 指回外层/指到 `-dir` 之外 → 报错，不写任何外层配置。`-project` 路径会先校验存在且为目录。
- 测试与加固：
  - `cmd/truss/hook_install_test.go` 新增 `TestRunHookInstallDSHExplicitDirNeverEscapesToEnclosingProject`（4 个子测试：外层项目内无子项目报错且不写外层、`-project` 指回外层报错、有子项目时写工作区配置且不碰外层、多子项目要求 `-project`），保留并跑通原项目/工作区测试。
  - 新增 `requireDSHWorkspaceOutsideProject` 并在两个工作区测试入口调用：若 `t.TempDir()` 落在任意 Truss 项目内直接失败并提示修正 `GOTMPDIR/TEMP`。
  - `env.ps1` 的 `GOTMPDIR` 从仓库内 `.cache\tmp` 改到 `$env:TEMP\truss-go-tmp` 并自动创建，避免 `go test` 临时目录落在仓库项目树内。
- 文档：`docs/agent-hooks.md` 明确显式 `-dir` 只作用于自身及子项目、不向上逃逸，`-project` 的合法范围。

## CR-385 [P2] G-006 把 `provides` 当可用宿主能力，运行期只认 `requires`

- 根因：`internal/contract/gate/gate.go` 的 G-006 `allowed` 集合同时收 `Requires` 与 `Provides`，而运行时 `internal/platform/capability.NewPolicy` 只读取 `Requires`；`internal/contract/repair/repair.go` 的 `declaredCapabilities` 同样把 `Provides` 算入，导致只写在 `provides` 的能力不会触发 `OpAddCapability`。
- 修复：
  - `gate.go`：G-006 只允许 `Requires`；`Provides` 仅用于诊断提示。违规消息为 `代码使用了未在 requires 中声明的能力 %q`；若能力只在 `provides`，追加说明“provides 仅对外提供，不是运行时授权，请补进 requires”。仍为 error 级、路径 `declared.capabilities`。
  - `repair.go`：`declaredCapabilities` 只收 `Requires`；`OpAddCapability` 仍追加到 `Requires`（补注释说明）。
  - `docs/manifest.md`：G-006 公式改为 `observed.capabilitiesUsed ⊆ requires`；能力鉴权模型明确 `requires` 是唯一授予运行时调用权限的字段，`provides` 仅对外声明、不能用于满足 G-006。
- 测试：`TestCheckCapabilityProvidesIsNotRuntimeAuth`、`TestCheckCapabilityRequiresDeclaredPasses`、`TestRepairCapabilityProvidesOnly`（修复后 `Requires` 含能力、`Provides` 保留、Gate 无阻塞）。

## CR-386 [P2] `assemble` 自检把 warning 当失败，带 C-002/C-003 的插件无法构建

- 根因：`internal/platform/build/assemble.go` 在 `manifest.Parse` 后以 `len(vs) > 0` 即失败，把 C-002（ttl 过长）/C-003（maxEntryBytes 过大）的 warning 当成阻断错误；安装期 `gate.CheckInstall` 只按 error 判定。
- 修复：只对 `SeverityError` 的违规失败；warning 不阻塞，声明值原样写入生成清单，`truss build` 后续安装/Gate 再解析仍可得到 warning。保持 `Assemble` 纯函数与签名不变。
- 测试：`internal/platform/build/assemble_test.go` 新增 `TestAssembleAllowsManifestWarnings`（`ttl:"48h"`、`maxEntryBytes:16777216` 构建成功且仍为 C-002/C-003 warning）与 `TestAssembleRejectsManifestErrors`（`ttl:"forever"`、`maxEntryBytes:-1` 构建失败）。

## CR-387 [P2] `onFailure: skip` 的失败节点记为 skipped，run 仍 `succeeded`

- 根因：`twc/workflow/workflow.go` skip 分支把失败节点覆盖为 `skipped`；`runhost/run.go` 只要 `err == nil` 即写 `succeeded`；`runhost/journal.go` 跳过 `skipped` 步骤，不产生 failed check。
- 修复：
  - `workflow.go`：失败节点保留 `status:"failed"` + `Error`；依赖它的节点仍 `skipped`；新增 `Result.HasFailedStep()`。
  - `runstore`：新增终态 partial 状态常量 `StatusSucceededWithSkips = "succeeded_with_skips"`；`runhost.Run` 在无中断错误但 `HasFailedStep()` 时写该状态。
  - `runhost/journal.go`：跳过依赖节点的 `skipped`，失败根源节点保留 `failed` 并生成 failed check。
  - `app/workflow_runs.go`：partial run 在 journal run action 中记为 `failed`；`twc/round/journal.go` 的 `runActionOutcome` 将 `succeeded_with_skips` 映射为 failed（reconcile 一致）。
  - `recordsbuiltins`：partial run 视为终态，要求 failed run action 且拒绝 ok action（`terminalRunStatus` / `expectedRunActionResult`）。
  - `goalservice`：`GoalAcceptanceError` 以节点状态判定（失败节点不通过）；`Check` 仅当 `rec.Status == "succeeded"` 且验收节点全 ok 才算成功；partial run 即使验收节点偶然 ok 也给出“部分成功不能作为 Goal 验收依据”的错误，不推进阶段。
  - 工作台 `workbench.js`：`suite` 状态 `succeeded_with_skips` 显示 warn 徽标、不算 active、不显示取消按钮；原始 JSON/详情仍可见。
- 测试：`TestRunHasFailedStepFalseForCleanRun`（workflow）、`TestServiceRunSkipFailureRecordsPartialStatusAndFailedCheck`（runhost）、`TestRunProjectSkipFailureRecordsPartialStatus`（app）、`TestRecordsValidatePartialRunStatusAndRunAction`（recordsbuiltins），以及 workbench JS 断言（partial 徽标 warn、无 cancel-run）。

## CR-388 [P2] `${node.output}` 只校验节点存在，不要求是 `after` 可达上游

- 根因：`twc/project/project.go` 的 `validateWorkflowDAG` 只检查 `ids[target]`。
- 修复：构建 `afterDeps` 并计算每个节点的 `after` 传递闭包（`afterUpstream`）；`${<node>.output}` 目标存在但不在引用节点的可达上游闭包内时报 `P-033`（`引用的节点 %q 不是 after 可达上游（需在节点 %q 的 after 传递闭包内）`）。环仍报 `P-014`。
- 测试：`TestWorkflowDAGValidAndRules` 新增非上游/下游/自引用/不存在/未声明 input/引用不完整等 P-033 用例；`TestWorkflowInputReferenceTransitiveUpstream`、`TestWorkflowInputReferenceNonUpstreamMessage`。
- 文档：`docs/twc-schemas.md` 的 `nodes[].inputs` 行与 P-033 规则行补充“目标必须在 `after` 传递闭包内”。

## CR-389 [P2] 空字符串 decision answer 被接受，随后 journal 校验失败让 run 变成 failed

- 根因：`internal/services/runhost/decision.go` 的 `AnswerRun` 不校验空答案；`Interactor.Ask` 读到空串仍 `AppendDecision`，无 active round 时又成功，行为依上下文变化。
- 修复：`AnswerRun` 在写 claim/answer 之前拒绝空/纯空白答案（错误 `decision answer 不能为空或纯空白`），不产生 `.claim`，用户可重答；HTTP `POST /v1/runs/{id}/answer` 对空 `answer`/`node` 返回 400；CLI `truss twc answer` 本地拒绝（exit 2）。`Ask` 增加防御性兜底：若 answer 文件是空/纯空白或非字符串，删除 answer 与 claim 后继续等待，不写 journal。
- 测试：`TestAnswerRunRejectsEmptyAnswersBeforeWritingClaim`、`TestDecisionEmptyAnswerRejectedWithActiveRoundThenValidAnswered`、`TestDecisionAskIgnoresWhitespaceAnswerFileUntilValidAnswer`。
- 文档：`docs/agent-hooks.md`、`docs/cli.md`、`docs/mcp.md` 说明空答案 400/不消费作答机会。

## CR-390 [P2] run 准入只比 roundId+fencing，不校验 active round 的 workflow

- 根因：`internal/services/roundhost/admission.go` 仅比较 `creds.RoundID` 与 `Fencing`；跨 workflow 复用凭据会把 run 记到不属于它的 round。
- 修复：`RunCredentials` / `httpapi.RoundCredentials` 增加 `Workflow`；`CheckRunAdmission` 在 roundId+fencing 匹配后再严格比较 `creds.Workflow` 与 active round 的 `Workflow`，不一致返回明确错误（列出两个 workflow）。app 的 `checkRoundRunAdmission` 接收本次实际解析出的 `wf.ID` 并传入（HTTP 同步/异步、CLI、Goal 阶段 run 均覆盖）；CLI `truss run` 自动附带凭据前按显式 `-workflow` 预检查，服务端仍权威校验。`internal/app/goal.go` 的 RunStage 凭据带 `Workflow`。
- 测试：`TestCheckRunAdmissionMatchesRoundWorkflow`、`TestCheckRunAdmissionNoActiveRoundAllowsAnyWorkflow`、`TestRoundRunAdmissionRejectsWorkflowMismatch`、`TestRunParsesRoundCredentials`、`TestAsyncRunParsesRoundCredentials`；原 `TestCheckRunAdmissionRequiresMatchingCredentials` 更新为带 `Workflow`。
- 文档：`docs/architecture.md`（run 准入 roundId+fencing+workflow）、`docs/cli.md`、`docs/mcp.md`。

## CR-391 [P2] Goal 没有启动恢复/崩溃收口；`waiting_human` 只读不写

- 根因：`internal/app/app.go` 启动只调用 `runstore.RecoverInterruptedRuns`；running goal 的 stage 仍绑着崩溃前的 round/run/attempts；`waiting_human` 无任何写入方。
- 修复：
  - 新增 `goalservice.RecoverActive(dataDir, now) RecoverReport`（`internal/services/goalservice/recovery.go`）：扫描 `dataDir/projects/*/goals` 的 running goal；按绑定 round journal runIds 与 `run.json`（RoundID 等于 stage.RoundID）找回未记账的中断/缺失 run，追加 RunIDs、累计 `Attempts`/`TotalRounds`（仅重试时）/`NoProgress`（项目 digest 未变时）并写 `LastError`；期限耗尽、摘要/项目根失败、`Attempts > MaxRetriesPerRound+1`、`NoProgress >= 2`、或轮次预算耗尽时置 `blocked`，并在需要时收口绑定 active round（先补齐 terminal run action）；仍可重试时保留 round 打开，`goal check` 可在同一 round 重试；绑定 round 已结束/丢失时按一次中断尝试对账并清掉陈旧绑定，`Check` 在 `stage.RoundID == ""` 时重新开始 stage round（保存失败回滚新 round）。
  - `app.go` 在 `runstore.RecoverInterruptedRuns` 之后调用 `RecoverActive`，记录 `goals.recovered` 与 `goals.recovery.issue` 日志。
  - `GoalState` 增加 `projectRoot`（`omitempty`，用于恢复时定位 round；旧 goal 回退 `activity.json`/`root.txt`）。
  - `Store.Running()` 单独提供全部 running goal；`Store.Active()` 仅取 running（移除 `waiting_human`），并删除相关注释残留。
- 测试：`TestRecoverActiveReconcilesInterruptedRunAndCheckRetries`、`TestRecoverActiveBlocksExhaustedAttemptsAndClosesRound`、`TestRecoverActiveBlocksExhaustedRoundBudget`、`TestRecoverActiveBlocksExpiredDeadline`、`TestRecoverActiveClearsStaleClosedRoundForFreshRetry`、`TestRecoverActiveAccountsMissingRunRecord`、`TestRecoverActiveNoRunningGoalIsIdempotent`、`TestRecoverActiveScansMultipleProjectsIndependently`；app 侧 `TestGoalCrashRecoveryReconcilesInterruptedRunAndCheckRetries`、`TestGoalCrashRecoveryBlocksExhaustedGoalAndClosesRound`。
- 文档：`docs/architecture.md`（goalservice 行与依赖）、`docs/quickstart.md`（宿主启动恢复与 `waiting_human` 移除）。

## CR-392 [P3] read round 无显式 finish，只能等 30 分钟 TTL

- 修复：`twc/round/read_rounds.go` 新增 `Store.FinishReadRound(roundID)`：把 live read round 标为 `status:"finished"` + `finishedAt`，保留在 `read_rounds.json` 作为终态审计，不再进入 live/`state.readRounds`；已 finished 再次 finish 幂等；非 read round id 返回 `matched=false` 交回 write finish。`retainedReadRounds` 保留 finished 记录并 prune 过期 started。`roundhost.Service.Action("finish")` 优先尝试 read round finish（无需 fencing、不受活动 run 阻塞、不触发 write reconcile）；write round finish 路径不变。
- CLI：`truss twc round finish -round <read-id>` 可省略 `-fencing`；`cmd/truss/twc_round.go` 与 `cmd/truss/help.go` 的 usage 更新，并补上 write round 必填的 `-fencing <token>`。
- 测试：`TestReadRoundExplicitFinishPersistsTerminalAndIsIdempotent`、`TestReadRoundsTTLPruneKeepsFinishedAudit`、`TestServiceActionFinishReadRoundWithoutFencing`（同时验证 write finish 缺 fencing 仍失败）。
- 文档：`docs/agent-hooks.md`、`docs/cli.md`（显式 finish/release、终态审计、30 分钟 TTL 兜底）。

## CR-393 [P3] read round 空 owner 重复 start 不幂等；`round finish` CLI usage 漏 `-fencing`

- 修复：`startReadRound` 的幂等条件改为 `strings.TrimSpace(r.OwnerSessionID) == owner && r.Workflow == workflow && r.Node == node`（owner 为空时同 `(workflow,node)` 也复用现有 round，不再累积）；owned read round 仍互相独立。`cmd/truss/twc_round.go` usage 与 `help.go` 的 `twc` 用法为 `round finish` 补上 `-fencing <token>`，并说明 write 必填、read 可省略。
- 测试：`TestReadRoundEmptyOwnerStartIsIdempotent`。文档同步见 CR-392。

## CR-394 [P3] 项目插件 config 覆盖只校验对象/密钥，不校验声明 type、不消费 required

- 修复：`internal/services/pluginconfig/pluginconfig.go` 的 `Resolve` 在合并默认值与项目覆盖后调用 `validateMerged`：按 `manifest.declared.config` 排序校验声明项——缺键且 `required:true`（无 default、项目未提供）报错；值按声明类型校验（string/number/boolean/object/array；`number` 只接受 JSON 数字，`"8080"` 拒绝）；错误信息带插件 id、配置名、声明类型与实际类型。未声明的额外 key 保持透传不校验。`project check` 仍只校验 config 是对象且不含疑似密钥字段。
- 测试：`TestResolveValidatesDeclaredTypes`、`TestResolveEnforcesRequired`。
- 文档：`docs/twc-schemas.md` 的 `plugins` 行与 §6；`docs/manifest.md`（M-023 之前）说明运行时类型/required 校验。

## CR-395 [P3] CR-142 仍记 deferred P3 backlog，但 `buildPython` 已自动注入 `truss_sdk.py`

- 核对：`internal/platform/build/build.go` 的 `buildPython` 在作者目录无 `truss_sdk.py` 时写入 `pysdk.SDK`（0094 平台层迁移后持续存在）；`cmd/truss` 的 `TestBuiltinBundlesBuildZip` 断言内置 Python bundle zip 含 `truss_sdk.py` 并通过。
- 修复：`.codereview/ledger.json` 将 CR-142 从 `deferred` 改为 `status:"fixed"`、`fixed:true`，补 `statusText`、`verification` 与证据 `2026-12-31/01-fix-report.md`；本轮 CR-395 同步记 fixed。重新运行 `cr_ledger.py render/check`，P3 backlog 计数随之修正。

## CR-396 [P3] 死代码与 TWC 规则文档卫生

- 核对现状：`docs/twc-schemas.md` 已包含 `P-030`～`P-033`，builtin 位置已指向 `internal/services/devbuiltins` / `internal/services/recordsbuiltins`（不再指向 `internal/app/workflow.go`）；这两点已在评审批次后的文档提交中修正，本轮只做确认，不重复改动。
- 修复：
  - 删除不可达的 `internal/adapters/httpapi/web.go`（`handleDemo`/`pageInfo`/占位符）与仅测它的 `web_test.go`；`/demo/`、`/` 仍由 router 重定向 `/workbench/`。在 `demo_workflow_test.go` 保留/新增模板级安全回归 `TestDemoPageHasNoInjectedToken`，并保留 workflow 选择回归。
  - 删除无引用的 `graph.nodeID` / `graph.mustVersion`（`internal/contract/graph/graph.go`）。
  - 拆分复用的 P-020：`P-020` 保留给 ProjectSpec `twc.planner`；GapPluginSpec `id`/`description` 改用 `P-034`，`capabilityWhitelist` 空元素改用 `P-035`；`twc/project/project.go`、测试与 `docs/twc-schemas.md` 规则表同步。`truss explain P-020/P-033/P-034/P-035` 各自只命中对应规则。
  - 同步过时注释/文档：`templates/templates.go`、`templates/demo-web/README.md` 说明模板仅作嵌入历史/测试保留、无 HTTP 入口；`docs/demo.md`、`docs/rc-checklist.md` 的 G-006 示例消息更新为“未在 requires 中声明”。
- 测试：`TestDemoPageHasNoInjectedToken`；`TestGapAndTemplateSchemas` 更新 P-034/P-035 断言；`twc/project` 其他规则表测试更新。

## 验证记录

- **`truss run -workflow default .`**：run `20270101-064644-08f2`（首轮修复验证）与 run `20270101-064836-a16a`（记录收尾后复验）均 `status=succeeded`，8 个节点全部 `ok`：`check`（project-check）、`test`（go test ./...）、`vet`、`cross-build`（GOOS=linux）、`doc-sync`（repocheck）、`cr`、`cr-fix`、`consolidate`。
- **`cr_ledger.py render` / `check`**：本轮 ledger（13 条 fixed 待复验 + CR-142 fixed）与生成视图一致，check 通过。
- 修复期间对受影响包做了定向测试（如 `go test ./twc/... ./internal/... ./cmd/truss` 相关包与新增用例），全部通过；统一以 default workflow 的 `test`/`vet`/`cross-build`/`doc-sync` 结果为准（未把定向测试当作编排检查的替代）。
- 环境说明：本机宿主需要 Go（`truss-plugins/timeooout-dev-workflow` 的 Python 运行时会调用 `go`）以及 Python/Node 在 PATH 中；`env.ps1` 已把 `GOTMPDIR` 移出仓库项目树（CR-384），避免 `t.TempDir()` 落进仓库。
- 新增/更新的 Go 测试函数：见各条；JS 断言覆盖 partial run 徽标与既有详情展开/滚动保持；模板安全断言覆盖 demo 模板。

## 后续验收建议

- 本修复报告不替代独立验收；建议独立验收会话逐条核对 CR-384～CR-396 的修复代码与上述回归用例。
- 验收通过后再新建 `01-acceptance-1.md`（按 append-only 编号），把 `round.json` 置为 `status:"accepted"`、findings 置 `fixed` 并补 `acceptance` 块，`ledger.json` 对应条目补 `acceptanceText`/`acceptanceEvidence`、round `closed:true` 后运行 `cr_ledger.py render` + `check` 与 `index-build`。
- 仍建议在具备 `gcc` 的 CI/验收环境补跑 `go test -race ./...`；本机未执行 race（与上一轮相同，CGO 工具链缺失）。

## 验收后补充（2027-01-01）

- 验收后 CI 的 `coverage baseline` 发现 `internal/services/pluginconfig` 覆盖率为 85.9%，低于基线 86.9%——原因是 CR-394 新增的类型/required 校验分支未被测试覆盖。**没有下调基线**，改为补充边界测试：`TestResolveNilManifest`、`TestResolveEmptyProjectConfigOverride`、`TestDecodeConfigValueAndTypeNames`、`TestResolveInvalidManifestDefault`（覆盖 nil 清单、空白项目覆盖、非法/尾随 JSON、null/未知类型默认值、非法默认值）。
- 补充后 `go test -cover ./internal/services/pluginconfig` 为 **98.6%**（70/71）；`truss run -workflow default .` run `20270101-065918-1acf` 通过。其余包覆盖与阶段目标告警未变（基线违规仅此一项）。
