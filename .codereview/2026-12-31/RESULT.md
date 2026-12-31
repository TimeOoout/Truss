# 第二十轮结果：全仓独立 CR（原始评审记录，CR-384～CR-396）

- 轮次：`2026-12-31`
- 评审版本：`v2.7.10-alpha`
- 评审基线：`083e8f5`（上一验收基线）→ `12ea99e`（当前 HEAD，`chore(release): cut v2.7.10-alpha`）
- 状态：**原始评审记录（append-only）**。本文撰写时尚未修复，未改生产代码。
- 结论：P0 0；P1 ×1；P2 ×7；P3 ×5。
- 证据等级：**运行复现**（CR-384：`go test ./cmd/truss` 写出仓库 `truss.project/hook.json` 并连带 dshroute 失败）；**静态确认**（其余 CR-385～396）。

---

## CR-384（P1）`truss hook install --host dsh -dir <workspace>` 向上命中外层 `truss.project`，写坏外层项目的 `hook.json`

- **位置**：`internal/services/hookinstall/dsh_project_config.go:56-60`（`rootOfDir, rootErr := project.FindProjectRoot(dirAbs)`）、`:93-95`（`if rootOfDirAbs != "" { return rootOfDirAbs, ... }`）、`:176-180`（`writeFileAtomic(configPath, ...)`）
- **现象**：`resolveDSHProjectInstallScope(dir, projectFlag)` 无条件对 `-dir` 做 `FindProjectRoot` 向上查找。若 `-dir` 指向一个**位于某个外层 Truss 项目内部**的目录（工作区或临时目录），并且该目录自身不是项目根，函数会返回外层项目的根（`rootOfDirAbs`）并写 `<外层>/truss.project/hook.json`。测试 `TestRunHookInstallDSHWorkspaceMapping` / `TestRunHookInstallDSHWorkspaceExplicitProjectAndAmbiguity` 的 `workspace := t.TempDir()` 在本机落在仓库 `.cache\tmp\...`（`env.ps1` 设 `GOTMPDIR=$root\.cache\tmp`），于是向上命中仓库的 `truss.project`。
- **运行复现**（未改代码，日志原样）：
  ```text
  === RUN   TestRunHookInstallDSHWorkspaceMapping
  已写入 DSH 项目路由配置：E:\TimeOoout\.Projects\Truss\truss.project\hook.json
    工作区根：E:\TimeOoout\.Projects\Truss
    项目根：E:\TimeOoout\.Projects\Truss
    truss exe：...\.cache\tmp\TestRunHookInstallDSHWorkspaceMapping...\truss.exe
    dataDir：E:\TimeOoout\.Projects\Truss\.truss
      hook_install_test.go:454: workspace hook config not written: open ...\.cache\tmp\...\001\.truss\hook.json: The system cannot find the path specified.
  ```
  写入的仓库 `truss.project/hook.json`（173 字节）内容：
  ```json
  { "schema": "truss.hook-project/v1", "trussExe": ".cache/tmp/TestRunHookInstallDSHWorkspaceExplicitProjectAndAmbiguity.../truss.exe", "dataDir": ".truss" }
  ```
  随后 `go test ./...` 中 `cmd/truss` 有 6 个测试失败，并因外层 hook.json 指向已删除的临时 exe 级联导致 `internal/services/dshroute` 的 `TestDSHRouteSharedFixture`（全部 registry 子用例）与 `TestDispatcherBuildsChildInvocationAndForwardsCode` 失败。清掉该文件、并把 `GOTMPDIR` 指到仓库外后，`cmd/truss` 与 `dshroute` 两个包都 `ok`。
- **影响**：真实用户的工作区若位于另一个 Truss 项目目录内（或 `-dir` 指错到项目内子目录），原本想写“工作区映射 `<workspace>/.truss/hook.json`”，实际静默覆盖外层项目的 `truss.project/hook.json`（`projectDir`/`exe`/`dataDir` 指向错误目标）。这会改变外层项目的 hook 路由与后续所有 `truss hook` 调用；也会污染被 `git` 跟踪的 `truss.project/hook.json` 如已提交，或在 `.gitignore` 缺失时出现在 `git status`。
- **建议**：
  - `-dir` 为显式传入时，优先按“该目录本身/直接子目录”判定工作区，不要无条件向上找外层项目；至少当 `dirAbs` 自身无 `truss.project`、且不是项目的直接子目录时，不应把 `rootOfDirAbs` 当目标；
  - 把“测试临时目录必须不位于任何 Truss 项目内”固化进测试：`t.TempDir()` 若落在仓库内应 `t.Fatal` 或改用系统临时目录；`env.ps1` 不应把 `GOTMPDIR` 设在仓库项目树内（或测试显式 `t.Setenv("GOTMPDIR", os.TempDir())`）；
  - 写 hook.json 前对 `configPath` 做“只能写入用户明确指出的项目/工作区”的约束，并增加回归：`-dir <repo>/.cache/tmp/x` 不得改写仓库 `truss.project/hook.json`。
- **验证**：本机 `go test -count=1 -run 'TestRunHookInstallDSH' ./cmd/truss` 可复现；`git status` 显示 `truss.project/hook.json` 为未跟踪的新文件（测试产物，评审时已清理）。

---

## CR-385（P2）G-006 把 `provides` 当可用宿主能力，运行期只认 `requires`

- **位置**：`internal/contract/gate/gate.go:317-326`（`allowed` 同时收 `Requires` 与 `Provides`）；`internal/platform/capability/capability.go:116-122`（策略只收 `Requires`）
- **现象/触发**：插件 `declared.capabilities.provides:["fs.write"]`、`requires:[]`、`observed.capabilitiesUsed:["fs.write"]`（build 扫描或手工 observed）时，G-006 不报；实际运行时 `Policy.Allow` 返回 `ErrDenied: 未声明`。`docs/manifest.md` 的 G-006 公式也是 `requires ∪ provides`，与运行期口径不一致。Gate 的 `addCapability` 修复又把缺失能力加到 `Requires`，诊断与修复方向矛盾。
- **证据**：静态确认（上述三处代码）；`internal/contract/gate/gate_test.go` 无 `Provides` + `CapabilitiesUsed` 组合用例。
- **建议**：G-006 只允许 `Requires`（同步文档）；为 `Provides` 与工具对外能力分设检查；补测试。
- **相关**：`.issues/ISS-002`（候选核实成立）。

## CR-386（P2）`assemble` 自检把 warning 当失败，带 C-002/C-003 的插件无法构建

- **位置**：`internal/platform/build/assemble.go:162-166`（`manifest.Parse(manifestJSON)` 后 `len(vs) > 0` 即失败）
- **现象**：`manifest.Parse` 同时返回 error/warning；C-002（ttl 过长）/C-003（maxEntryBytes 过大）在 `validate.go:230,240` 是 `SeverityWarning`，运行期按文档收紧。但 `truss build` 直接拒绝，错误文案“生成的清单不合法”，与 `gate.CheckInstall` 只按 `Blocking()`（error）判定不一致。
- **证据**：静态确认；`internal/platform/build/*_test.go` 无 cache/warning 用例。
- **建议**：只对 `SeverityError` 失败，warning 保留在返回/日志；补 ttl/maxEntryBytes 构建测试。
- **相关**：`.issues/ISS-003`。

## CR-387（P2）`onFailure: skip` 的失败节点记为 skipped，run 仍 `succeeded`

- **位置**：`twc/workflow/workflow.go:180-190`（skip 分支返回 nil error）；`internal/services/runhost/run.go:197-213`（`err == nil` → `rec.Status = "succeeded"`）；`internal/services/runhost/journal.go:63-68`（`RecordWorkflowChecks` 跳过 skipped，不产生 failed check）
- **现象**：失败节点配置 `onFailure:"skip"` 时，run 顶层 succeeded，journal 无 failed check，工作台/run 列表看不到失败；依赖它的节点也同样 skipped。Goal 已由 `GoalAcceptanceError` 保护（CR-325），但非 Goal 的 `truss run` 没有。
- **证据**：静态确认；`twc/workflow/workflow_test.go:144-160` `TestRunSkipFailureAndDependent` 只断言 continue 与 step 状态，不检查 run 状态。
- **建议**：run 状态区分 `succeeded_with_skips`/partial；或 `RecordWorkflowChecks` 记录 skipped 的失败 check；或至少在 run 顶层写入失败/跳过列表并显示。
- **相关**：`.issues/ISS-004`（核实成立）；CR-325 的残留。

## CR-388（P2）`${node.output}` 只校验节点存在，不要求 `after` 可达上游

- **位置**：`twc/project/project.go:528-537`（只查 `ids[...]`）；运行期 `twc/workflow/workflow.go:242-250`（`outputs[id]` 缺失才报错）
- **现象/触发**：`{"id":"a","plugin":"p","tool":"t","inputs":{"x":"${b.output}"}}` 且 `b` 在 `a` 之后（非 `after` 上游）时 `project check` 通过；执行 `a` 时 `b.output` 尚未存在而失败，结果取决于节点声明顺序。P-033 只覆盖“未声明 input / 引用形式”。
- **证据**：静态确认；`twc/project/*_test.go` 无“存在但非上游”用例。
- **建议**：`project check` 用 `after` 的传递闭包校验引用节点是上游；或运行时补隐式依赖；文档补充约束；补测试。
- **相关**：`.issues/ISS-005`。

## CR-389（P2）空字符串 decision answer 被接受，随后 journal 校验失败让 run 变成 failed

- **位置**：`internal/services/runhost/decision.go:107-169`（`AnswerRun` 无空校验）；`:76-92`（`Ask` 读到答案后 `AppendDecision`）；`twc/round/journal.go:262-266`（`ValidateJournal` 要求 `Choice != ""`）
- **现象**：HTTP `POST /v1/runs/{id}/answer` 或 `truss twc answer` 传 `""` 时返回成功、写入 `decision/<node>.answer.json` 并消费 claim；等待中的 `Ask` 随后 `AppendDecision` 写 journal 失败，run 变 failed（无 active round 时 `AppendDecision` 不调用，反而成功，行为依上下文变化）。
- **证据**：静态确认；`internal/services/runhost/decision_test.go`/`round_test.go` 无空 answer 用例。
- **建议**：`AnswerRun`/HTTP 层拒绝空或纯空白（400/409）且保留 `.claim` 让用户重答；或允许空 choice 并放宽 journal 校验（统一语义）；补有/无 active round 的一致性测试。
- **相关**：`.issues/ISS-007`。

## CR-390（P2）run 准入只比 roundId+fencing，不校验 active round 的 workflow/node 与本次 run 一致

- **位置**：`internal/services/roundhost/admission.go:22-42`（`creds.RoundID == st.Round.ID && creds.Fencing == st.Round.FencingToken`）；`cmd/truss/run.go:63-79`（自动取当前 active round 的 id/fencing）
- **现象**：会话 A 开 `default/check` write round 后，运行 `page` 或其他 workflow 的 `truss run` 只要带同一凭据就通过准入，run 会记到该 round journal（`runhost.Run` 的 `rec.RoundID = ActiveRoundID(...)`、`registerRun` 写 journal run action），round→run 绑定不再保证 work unit 一致。
- **证据**：静态确认；`internal/app/round_admission_test.go` 无 workflow 不匹配用例；`docs/agent-hooks.md` 未说明。
- **建议**：准入时比较 `st.Round.Workflow` 与本次 workflow（必要时 node），不一致拒绝；CLI 自动附带凭据前比对 workflow；补 workflow 不匹配测试。
- **相关**：`.issues/ISS-009`。

## CR-391（P2）Goal 没有启动恢复/崩溃收口；`waiting_human` 是只读不写的残留状态

- **位置**：`internal/app/app.go:99` 只调用 `runstore.RecoverInterruptedRuns(dataDir)`（不处理 goals）；`internal/services/goalservice/store.go:37,64` 的 `waiting_human` 只有读取判断；全仓无赋值路径
- **现象**：阶段 round 已 start、run 执行中宿主崩溃/重启后，goal 仍是 `running`，stage `RoundID/RoundFencing`、RunIDs、TotalRounds 未对账；之后 `goal check` 会基于过期 round/失败的 run 重跑，预算/NoProgress 可能误算；`goal finish` 也没有恢复/状态校验。`waiting_human` 状态永远不会被设置。
- **证据**：静态确认；`internal/app/goal_test.go` 无“重启后 active goal”用例。
- **建议**：启动对 active goal 做 reconcile（failed run → stage retry/blocked，清/收口对应 round）；明确 `waiting_human` 实现或删除；补重启恢复测试。
- **相关**：`.issues/ISS-006`。

## CR-392（P3）read round 无显式 finish，只能等 30 分钟 TTL

- **位置**：`twc/round/read_rounds.go:15`（`readRoundTTL = 30*time.Minute`）、`:75-93`（读取时 prune 过期项）；`internal/services/roundhost/service.go:121-139`（`finish` 只作用于 `rounds.json` 的写 round）
- **现象**：read round 存在 `read_rounds.json`，只读 lease 过期自动 prune；无法显式释放/结束，也没有历史/终态审计。文档 `docs/agent-hooks.md:90` 说“Stop 不要求 finish、30 分钟 lease 自动过期”，属设计选择，但用户无法提前释放。
- **证据**：静态确认；`twc/round/*_test.go` 无 read round finish/cleanup 用例。
- **建议**：增加 read round `finish`/`release`（归档终态）或文档明确“一次性租约”、提供清理命令。
- **相关**：`.issues/ISS-008`。

## CR-393（P3）read round 空 owner 重复 start 不幂等；`round finish` CLI usage 漏 `-fencing`

- **位置**：`twc/round/read_rounds.go:109-116`（幂等只匹配 `owner != ""`）；`cmd/truss/twc_round.go:47,105,119`（usage 字符串没有 `-fencing`，但 flag 必填 0 会失败）
- **现象**：不传 `--session` 且无 `DSH_SESSION_ID` 时，相同 `(workflow,node)` 的 read round start 每次生成新记录并累积；`truss twc round finish -round <id>` 按 usage 抄写必失败（需 `-fencing`，帮助未列）。
- **证据**：静态确认；CLI usage 行见 `twc_round.go:47`。
- **建议**：owner 为空时按 `(workflow,node)` 幂等或拒绝空 owner；usage 与 `help twc` 补 `-fencing <token>`。
- **相关**：`.issues/ISS-010`。

## CR-394（P3）项目插件 config 覆盖只校验对象/密钥，不校验声明 type、不消费 required

- **位置**：`twc/project/project.go:268-303`（`ValidatePluginConfig` 只做对象/密钥检查）；`internal/services/pluginconfig/pluginconfig.go:33-86`（`Resolve` 浅合并，不查 `ConfigParam.Type/Required`）；`internal/contract/manifest/manifest.go:255-275`（M-023 只查 default 与 type 一致）
- **现象/触发**：插件声明 `config.port: {type:"number", default:8080}`，项目写 `"port":"8080"`：`project check` 通过，运行时 `TRUSS_PLUGIN_CONFIG` 是字符串；`required:true` 无默认且未提供时也无提示。文档未承诺类型校验。
- **证据**：静态确认；`pluginconfig_test.go` 只覆盖合并优先级/掩码。
- **建议**：已知插件时在 `pluginconfig.Resolve` 或 `project check` 校验覆盖值类型与 required，或文档明确“由插件自校验”；`required` 实现或标 deprecated；补测试。
- **相关**：`.issues/ISS-011`。

## CR-395（P3）CR-142 仍记 deferred P3 backlog，但 `buildPython` 已自动注入 `truss_sdk.py`

- **位置**：`.codereview/ledger.json` CR-142（`deferred`，`ownerRound` 空）；`internal/platform/build/build.go:176-203`（`buildPython` 自动附 `pysdk.SDK`）；`.codereview/BACKLOG.md` / `STATUS.md` 由 ledger 生成仍列它
- **现象**：代码已实现（`truss build --target=python` 自动注入 `truss_sdk.py` 且已打包），backlog 仍当未修 P3，导致 P3 计数失真（22 项里至少 1 项过时）。
- **证据**：静态确认；`git log -S truss_sdk.py -- internal/platform/build/build.go` 可查；CR-142 状态见 `cr_ledger.py show CR-142`。
- **建议**：核对后把 CR-142 改 fixed 并补 verification/evidence（或标 `ownerRound` 并说明）；`cr_ledger.py check` 可加提示但不强制。
- **相关**：`.issues/ISS-017`。

## CR-396（P3）死代码与 TWC 规则文档卫生

- **位置**：`internal/adapters/httpapi/web.go:1-43`（`handleDemo` 不可达；`router.go:204-212` 已把 `/demo/` 重定向到 `/workbench/`；仅 `web_test.go:14` 引用）；`internal/contract/graph/graph.go:469-480`（`nodeID`/`mustVersion` 无调用方）；`docs/twc-schemas.md` 规则表只到 P-027（代码有 `P-030`～`P-033`，`twc/project/project.go:526,533,537` 等），且 `P-020` 在 `:243` 与 `:579` 两处含义不同（两行 P-020）
- **现象**：`handleDemo`/`templates/demo-web` 仍被 README/注释描述为现行 `/demo/` 页面；`mustVersion` 无引用；`truss explain P-020` 只能命中一条；规则表缺 P-030～P-033，`docs/twc-schemas.md:170` 仍指向 `internal/app/workflow.go`（builtin 已迁到 `internal/services/devbuiltins` / `recordsbuiltins`）。
- **证据**：静态确认（`grep handleDemo|mustVersion|P-030` 结果）。
- **建议**：删除死代码或标注“已弃用/测试保留”；补 P-030～P-033 文档、拆分 P-020；更新 builtin 位置。
- **相关**：`.issues/ISS-018`；与 CR-137/155/195 的文档漂移系列相邻，不重复。

---

## 复核过但不再重复立项的 `.issues/` 项

- **ISS-012（Python observed unverified）、ISS-013（exec 弱边界）、ISS-016（文档漂移合集）**：与既有 CR（CR-060、CR-137/155/195 等）或已接受债务重叠，本轮不重复编号。
- **ISS-014（ledger 与 round.json 双源）、ISS-015（cr workflow 文档不一致）**：在 083e8f5 之后的后续提交中已修正（`round.json` 现为 accepted 且与 ledger 一致；AGENTS 与 `cr-ledger` README 已改为“cr 流是记录契约流，不调用 cr-ledger，ledger 用 cr_ledger.py render/check”），不再立项。
- 其余 ISS-001/003～011/017/018 与上面 CR-385～396 对应（已按严重级别收敛）。

## 验证说明

- 评审期间**没有修改生产代码**；临时探针（`zz_*_test.go`）已删除。
- 复跑 `go test ./...` 时因 CR-384 的仓库 `hook.json` 污染，`cmd/truss`（6 项）与 `dshroute`（2 项）失败；清理 `truss.project/hook.json` 并把 `GOTMPDIR` 指向仓库外后两个包通过。该现象本身即 CR-384 的运行证据。
- `cr` workflow 的 `project-check` 已通过；本目录写完后，用 `truss twc answer` 恢复 `review` 决策节点，由编排继续执行 `records-validate`；未手工重放编排好的检查。
