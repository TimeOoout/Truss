# 2026-12-31 验收记录 · 第二十轮（CR-384～CR-396）

- 被评审基线：`083e8f5` → `12ea99e`（`v2.7.10-alpha`）
- 修复提交：`43afcb4`（`fix(cr): resolve round 20 findings CR-384..CR-396`）
- 验收日期：2027-01-01
- 验收结论：**通过（CR-384～CR-396 全部 13 条）**；P1 ×1、P2 ×7、P3 ×5 均已复核闭合；无遗留阻塞项。

## 验证方式与证据

- 独立验收：工作区处于 `43afcb4`、无 tracked 改动；从头逐条核对「原始触发路径是否闭合」与「修复是否引入新回归」，并审阅全部生产代码、回归测试、文档与台账变更（`git show 43afcb4`，约 78 个文件）。
- 编排验证（不手工重放检查）：本验收会话开启 `default` write round `20270101T065415-da88bdc6`（fencing `146`）后运行
  `truss run -workflow default .` → run **`20270101-065421-5775`**，**8 个节点全部 `ok`**：
  `check`（project-check）→ `test`（go test ./...）→ `vet` → `cross-build`（GOOS=linux）→ `doc-sync`（repocheck）→ `cr` → `cr-fix` → `consolidate`。
- 定向回归：以 `go test -count=1` 运行修复方新增的关键用例（11 个包，含 hookinstall 的 `TestRunHookInstallDSHExplicitDirNeverEscapesToEnclosingProject`、gate 的 `TestCheckCapabilityProvidesIsNotRuntimeAuth`、assemble 的 `TestAssembleAllowsManifestWarnings`、workflow 的 `TestRunHasFailedStepFalseForCleanRun`、runhost 的 `TestAnswerRunRejectsEmptyAnswersBeforeWritingClaim`、roundhost 的 `TestCheckRunAdmissionMatchesRoundWorkflow`、goalservice 的 `TestRecoverActiveReconcilesInterruptedRunAndCheckRetries`、round 的 `TestReadRoundExplicitFinishPersistsTerminalAndIsIdempotent`、pluginconfig 的 `TestResolveValidatesDeclaredTypes`、httpapi 的 `TestDemoPageHasNoInjectedToken` 等）→ 全部通过。
- 独立探针（临时 `zz_accept_test.go`，验收后已删除；7 个全部通过）：
  - CR-384：外层项目内的空工作区目录 → `resolveDSHProjectInstallScope` 返回错误，外层 `truss.project/hook.json` 不存在；有子项目时写 `<dir>/.truss/hook.json`、不碰外层。
  - CR-385：`provides:["fs.write"]` + `capabilitiesUsed:["fs.write"]` → G-006 命中；声明在 `requires` → 不报。
  - CR-387：`onFailure:skip` 的失败节点 status 仍为 `failed`，依赖节点 `skipped`，`HasFailedStep()==true`。
  - CR-388：`${b.output}` 指向非上游节点 → P-033；改到 `after` 上游后通过。
  - CR-389：空/纯空白 answer 在触碰 store 之前即返回“不能为空”错误（不产生 claim）。
  - CR-390：凭据 `roundId+fencing` 匹配但 workflow 为 `page`（active round 属 `default`）→ 准入拒绝；匹配 workflow → 通过。
  - CR-394：字符串覆盖 `number` 声明 → 拒绝；缺 `required` → 拒绝；合法配置 → 通过。
- ledger：`cr_ledger.py check` 在验收更新前通过（`rounds=21, findings=388, fixed=335, p3_backlog=21, policy_blockers=0`）；验收更新后 `render` + `check` 再次通过。

## 逐条验收

- **CR-384（P1）通过**：`resolveDSHProjectInstallScope` 不再把向上找到的外层项目当作写目标：显式 `-dir` 只作用于自身与直接子项目；位于外层项目内且无子项目、或 `-project` 指回外层 → 明确报错且不写任何文件。`TestRunHookInstallDSHExplicitDirNeverEscapesToEnclosingProject` 的 4 个子用例覆盖这些路径；独立探针复现通过。`env.ps1` 的 `GOTMPDIR` 改到系统临时目录，两个工作区测试入口加 `requireDSHWorkspaceOutsideProject`，修复了原来 `go test ./cmd/truss` 会写坏仓库 `truss.project/hook.json` 并级联 `dshroute` 失败的隔离缺陷。
- **CR-385（P2）通过**：G-006 的 `allowed` 只收 `Requires`；`provides` 仅用于诊断提示；`repair.declaredCapabilities` 也只认 `requires`，`OpAddCapability` 补进 `requires`。文档 `docs/manifest.md` 的公式同步。独立探针与 `TestCheckCapabilityProvidesIsNotRuntimeAuth`/`TestRepairCapabilityProvidesOnly` 通过。
- **CR-386（P2）通过**：`assemble` 仅在 `SeverityError` 时失败，C-002/C-003 warning 不再阻塞构建并保留原值；`TestAssembleAllowsManifestWarnings` 与 `TestAssembleRejectsManifestErrors` 通过。
- **CR-387（P2）通过**：`onFailure:skip` 失败节点保留 `failed`+Error，新增 `Result.HasFailedStep()`；`runhost.Run` 写 `succeeded_with_skips`，journal 记录 failed check；`recordsbuiltins` 将 partial 视为终态并要求 failed run action；`goalservice` 不再把 partial 作为验收依据；工作台显示 warn。独立探针与 runhost/recordsbuiltins/app 回归测试通过。
- **CR-388（P2）通过**：`validateWorkflowDAG` 计算每个节点 `after` 传递闭包，非可达上游的 `${<node>.output}` 报 P-033；合法上游仍通过。独立探针与 `twc/project` 新用例通过。
- **CR-389（P2）通过**：`AnswerRun` 在创建 `.claim`/写答案前拒绝空或纯空白（错误“decision answer 不能为空或纯空白”）；`Interactor.Ask` 读到空白/非字符串答案时删除答案文件与 claim 并继续等待；HTTP/CLI 同步拒绝。独立探针与 3 个新测试通过。
- **CR-390（P2）通过**：`RunCredentials`/`httpapi.RoundCredentials` 增加 `Workflow`，`CheckRunAdmission` 在 roundId+fencing 匹配后严格比较 `creds.Workflow` 与 active round workflow；app 用实际解析出的 workflow 传入（HTTP 同步/异步、CLI、Goal 均覆盖）。独立探针与 4 个新用例通过。
- **CR-391（P2）通过**：新增 `goalservice.RecoverActive` 并在 `app.Run` 的 `RecoverInterruptedRuns` 之后调用，对账 running goal 的中断 run、累计 Attempts/TotalRounds/NoProgress、必要时 blocked 并收口绑定 round；`AgentCheck`/Goal 路径按 `succeeded` 才推进。`waiting_human` 已移除（全仓无引用）。`TestRecoverActive*` 8 个用例 + app 侧 2 个回归通过。
- **CR-392（P3）通过**：新增 `Store.FinishReadRound` 显式把 read round 置 `finished`+`finishedAt` 保留终态审计；`roundhost` 的 finish 先尝试 read round；TTL prune 保留 finished 记录；`TestReadRoundExplicitFinishPersistsTerminalAndIsIdempotent`、`TestReadRoundsTTLPruneKeepsFinishedAudit`、`TestServiceActionFinishReadRoundWithoutFencing` 通过。
- **CR-393（P3）通过**：read round 空 owner 也按 `(workflow,node)` 幂等（`TestReadRoundEmptyOwnerStartIsIdempotent` 通过）；CLI usage / `help twc` 已补 write round 必填 `-fencing <token>`。
- **CR-394（P3）通过**：`pluginconfig.Resolve` 合并后按 `declared.config` 校验类型（number 只接受 JSON 数字）与 `required`；独立探针与 `TestResolveValidatesDeclaredTypes`/`TestResolveEnforcesRequired` 通过。
- **CR-395（P3）通过**：ledger 中 CR-142 已由 `deferred` 改为 `fixed`，补 `statusText`/`verification`/证据；`cr_ledger.py check` 通过且 P3 backlog 由 22 降为 21。
- **CR-396（P3）通过**：`internal/adapters/httpapi/web.go` 与 `web_test.go` 已删除（路由仍重定向 `/workbench/`），`demo_workflow_test.go` 保留 `TestDemoPageHasNoInjectedToken`；`graph.nodeID`/`mustVersion` 已删除；GapPluginSpec 规则拆为 P-034/P-035 并同步文档；`docs/twc-schemas.md` 已含 P-030～P-033、builtin 位置已更新。

## 未发现的新阻塞项 / 边界

- 未发现修复引入的新回归；`default` workflow 全节点通过，定向回归与独立探针均通过。
- 观察（非阻塞）：`go test ./...` 在 `default` workflow 中命中 Go test cache（`(cached)`），修复方与本验收的定向回归测试用 `-count=1` 实际执行过；不影响结论。本机未跑 `-race`（Windows + 无 CGO 工具链，与历轮同）。
- CR-391 的恢复路径较多但均有单测/探针覆盖；后续如出现新的崩溃场景可在下一轮 CR 复核。

## 验收收口

- `round.json`：`status=accepted`、`headCommit=43afcb4`、13 条 finding 均为 `fixed`（disposition「已修，验收通过」、evidence 指向本文件），新增 `acceptance`（`acceptedByRole=verifier`、`outcome=accepted`、`evidence=2026-12-31/01-acceptance-1.md`、`date=2027-01-01`）。
- `.codereview/ledger.json`：该轮 `closed=true`、状态更新为验收通过；13 条 finding `statusText=已修，验收通过`、`acceptanceText=通过`、`acceptanceEvidence=2026-12-31/01-acceptance-1.md`；随后运行 `cr_ledger.py render` / `check`。
- 收口后由验收 round `20270101T065415-da88bdc6` 的 `truss twc round finish` 结束，handoff 记录本轮验收。
