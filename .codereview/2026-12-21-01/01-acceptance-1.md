# 第十三轮 CR 修复验收（第一次）

> 对应：[RESULT.md](RESULT.md)（CR-230～CR-262）· [README.md](README.md)
> 修复提交：`385eae9`、`b368f84`、`e6edbd8`（评审基线 `0a626c7`）
> 评审版本：`v2.5.6-beta.1` → 被验收版本：**`v2.5.6-beta.1`**
> 验收基线：`e6edbd8`（开始时工作区干净）
> 方法：逐项核对修复 diff + `gofmt` / `go vet` / `go test ./...` / project & workspace check + `truss run -workflow default .`（runId `20261221-055601-2800`，全部节点 ok）+ 临时 overlay/CLI 探针（已清理）
> TWC round：`20261221T055258-272b0ab9`（workflow `default`，node `check`）

## 结论

**不通过（暂缓闭合）。** 25 条被标成 `fixed`，但独立复验后：

- 原始 33 条中 **19 条通过、6 条部分/不通过、8 条仍未修**；
- 仍有 **7 条原 P2 未修**：CR-240、242、243、244、246、247、250（另有 P3 CR-257）——按政策，P0–P2 未修不能验收；
- 修复批次引入 **1 个新的 P1 死锁（CR-263）**，并在 CR-232/248/260 的改动中引入或留下多条 P2 回归（CR-264～269、276）；
- **CR-234 的 human-only 门禁仍可被 agent 通过提供的 CLI 满足**：审批凭据是同一用户可读的文件，CLI 又按请求方自报的 `-by human`（默认）自动发送它；
- 25 条“已修”只有 1 个既有测试（`internal/app/projects_test.go`）被调整，**没有新增任何回归测试**；并发/权限路径没有测试保护。

本文件不修改上一份 [RESULT.md](RESULT.md) 的结论；复验状态、残留与新增 CR 见下。

## 逐项验收（原 CR-230～CR-262）

| ID | 验收结果 | 依据 / 说明 |
|---|---|---|
| CR-230 | 通过 | `handleCapability` 每请求本地拷贝 `d := deps`，只在 `d.Host` 上写；不再写闭包共享字段。 |
| CR-231 | 通过 | `refreshProjectRuntimes` 只标 `RuntimeStale`，不再持 projectsMu 等 runMu；pc.RunMu 串行重建。（新 registry 锁环另记 CR-263） |
| CR-232 | 部分（新增回归） | stop/stopAll/reapIdle/close/stopPlugin 已遍历项目 runtime；但引入 CR-263 死锁，并有 CR-266、CR-270。 |
| CR-233 | 通过 | root `activeRunIDs` 汇总 main/runtime/fork；两条 run 路径启动时都 `maintainRunsCache` 且 preserve 全局集合。 |
| CR-234 | **不通过（部分）** | 请求体 `by` 不再受信、actor 由服务端 token 派生；但 CLI 默认 `-by human` 自动读取 `approval.token` 并附头，agent 仍可自行满足 human-only；token 文件与 admin.token 同权限可由同用户读取。 |
| CR-235 | 通过（下一 run 路径） | `refreshProjectSpecIfChanged` 在 pc.RunMu 内更新 Spec/Approvals 并标 stale；后续 run 重建。审批 HTTP 路径残留见 CR-265。 |
| CR-236 | 通过（原竞态） | Host 在解码 body 前解析，token 取不到 host 时显式 403，不再回退主 Host；运行时刷新后的旧 token 仍可用另记 CR-264。 |
| CR-237 | 通过 | `findRunRoot` 按实际 run root 写入 decision 目录；跨 workspace answer 不再写主 workspace。 |
| CR-238 | 通过 | `projectContext.RunMu` 同时包住 builtin-only 与插件路径；同项目并发不再重叠。 |
| CR-239 | 通过 | MCP 增加可选 `project`，`hostDo` 发 `X-Truss-Project`；探针确认 approval list/decision 均带头。 |
| CR-240 | **未修（阻塞）** | `requireAdminV1GET` 仍对所有 GET 只认 admin；项目 token 读 approvals/runs/logs 不可达，`hostHTTP` 403 仍回退 admin，`truss run` 仍只读 admin.token。 |
| CR-241 | 通过 | 先 registerRun/saveRun 再 `sched.Open`；Startup hook 的 `currentRunID()` 为本次真实 runId，defer RevokeRun。 |
| CR-242 | **未修（阻塞）** | `writeNewFiles`/`workflow add` 仍跟随目标已有 symlink/junction；先前 junction 探针代码路径未变。 |
| CR-243 | **未修（阻塞）** | 导出仍 `bytes.ReplaceAll(spec.Name → {{name}})`；`quickstart truss` 导出→导入 demo 仍 exit 1（`demo.project/...` 链接丢失）。 |
| CR-244 | **未修（阻塞）** | standalone 项目 `new project --force` / `template import --force` 仍报 `workspace 中已存在项目 id`。 |
| CR-245 | 部分 | approval 的 flag-after-id 与 REPL `approval` 注入已修（实跑通过）；`run get` / `plugin …` 的文档化 flag-after-id 仍失败（CR-276）。 |
| CR-246 | **未修（阻塞）** | `stopHost` 仍直接 `os.FindProcess(pid).Kill()` 未校验 PID；陈旧 PID 探针路径未变。 |
| CR-247 | **未修（阻塞）** | `listenWithFallback` 实际地址仍不回传 REPL/daemon；fallback 时 REPL 用原地址、daemon 在原地址 health-check 8s 假失败。 |
| CR-248 | 部分（新增回归） | `os.Chdir` 已删、`project use` 对 `run`/`approval` 生效；但注入 `-project` 使 `run list/get` 报未知 flag（CR-267）、显式 `run <dir>` 被会话项目覆盖（CR-269），`workflow list/add` 等仍不跟随会话项目。 |
| CR-249 | 通过 | stale runtime 只在下一次 pc.RunMu 内重建；不再拿旧 runtime 锁已停 sched。 |
| CR-250 | **未修（阻塞）** | 已有目标时 workspace 校验失败仍只回滚 workspace.json；复测目标内新模板文件仍在而命令报“已回滚”。 |
| CR-251 | 通过 | publisher 小写归一、空 publisher 短名均支持；临时 `proj[1]` + `Publisher.Example` export exit 0。 |
| CR-252 | 通过（残留 CR-273） | `O_EXCL` claim + 临时文件 rename，双 200 与截断读根因已修；claim 后写失败不清理的边界见 CR-273。 |
| CR-253 | 通过 | builtin-only 启动段也调用 `maintainRunsCache`，共享 root preserve。 |
| CR-254 | 通过 | `getRun` 只对 running/waiting 过滤 `PendingApprovals` 按 RunID；项目 root 用 canonical 比较。 |
| CR-255 | 通过 | `emit` 补 reason/scope/approver/decidedBy/decisionReason/usedAt；revoke 带 previousStatus。 |
| CR-256 | 部分 | 16KiB reason 限制已对全部入口生效；512 条历史修剪只删 denied/expired/consumed，不含 approved（CR-272）。 |
| CR-257 | **未修（P3）** | 目录模板分支仍无 per-file/total/manifest 上限。 |
| CR-258 | 通过 | `workflow add -force` 保存旧文件内容，项目校验/ROADMAP 失败时恢复；新文件失败删除。 |
| CR-259 | 通过 | template export/pluginZipArgs 改 `os.ReadDir`；`proj[1]`、`zips[1]` 探针通过。 |
| CR-260 | 部分（新增回归） | 引号/带空格答案解析可用；反斜杠转义使普通 Windows 路径分隔符丢失（CR-268）。 |
| CR-261 | 通过 | runtimes 按 projectRoot 排序，running 优先合并，状态确定。 |
| CR-262 | 通过 | runRoots 从 `projects/*/root.txt` 恢复；探针重启新宿主后 run list/get 仍能看到独立 workspace 的运行记录。 |

**合计：通过 19；部分/不通过 6；未修 8。**

## 新增 / 验收发现的 CR

### CR-263 [P1] `registry.mu` ↔ `projectsMu` 锁环死锁（升级与项目 runtime 重建并发）

- **Where**：[internal/registry/registry.go:319-320](../../internal/registry/registry.go#L319-L320)、[internal/registry/registry.go:448-453](../../internal/registry/registry.go#L448-L453)、[internal/app/stack.go:554-566](../../internal/app/stack.go#L554-L566)、[internal/app/project_runtime.go:17-28](../../internal/app/project_runtime.go#L17-L28)、[internal/app/project_runtime.go:97-108](../../internal/app/project_runtime.go#L97-L108)
- **Trigger / impact**：`Registry.Install` 持 `registry.mu` 调 `beforeRemove → st.stopAll`；修复后的 `stopAll` 调 `runtimeStacks()`，要拿 `projectsMu`。同一时刻 `projectRuntime` 持 `projectsMu` → `buildProjectRuntime` → `rt.load` → `loadInstalled` → `reg.List()` 要拿 `registry.mu`。形成 `registry.mu → projectsMu → registry.mu` 环，升级与项目 run 互相永久等待；全局 `projectsMu` 同时阻塞 capability/token 路由。**这是 CR-232 生命周期修复引入的新 P1。**
- **Evidence**：锁顺序逐行对应；`stopAll`/`runtimeStacks` 无锁外快照，`projectRuntime` 全程持 projectsMu 调 `rt.load`。
- **Fix direction**：不要在 registry 锁内做回调/停止（先收集记录并释放锁）；或在拿 registry 之前快照 runtime 列表；避免持 `projectsMu` 调 `loadInstalled/reg.List`。加升级 × 项目首次/过期 runtime 重建的并发测试。

### CR-264 [P2] reload/卸载后 `RuntimeStale` 运行时的旧 token 仍被接受

- **Where**：[internal/app/project_runtime.go:58-66](../../internal/app/project_runtime.go#L58-L66)、[internal/app/project_runtime.go:70-93](../../internal/app/project_runtime.go#L70-L93)、[internal/app/stack.go:135-159](../../internal/app/stack.go#L135-L159)
- **Trigger / impact**：`refreshProjectRuntimes` 只置 `pc.RuntimeStale=true`，`pluginsNow()` 与 `stackForPluginToken()` 仍遍历/匹配 `pc.Runtime` 而不看 stale；旧 plugin token 在 reload 后继续通过 `/v1/capability`、`/v1/permissions/request` 路由到旧 Host（旧 allowlist/manifest），直到下一次该项目 run 重建；若一直不 run，撤销永不生效，卸载后旧 token 也仍可用。
- **Fix direction**：token 查找/插件表排除 stale runtime（或立刻清空旧 ctl/tokens），下一次 run 才懒重建；显式 generation/epoch；加 uninstall/reload 后旧 token 403 测试。

### CR-265 [P2] 审批 HTTP 路径不刷新项目 spec，且 `ctx.Approvals` 有无锁读竞争

- **Where**：[internal/app/projects.go:128-156](../../internal/app/projects.go#L128-L156)、[internal/app/projects.go:174-200](../../internal/app/projects.go#L174-L200)、[internal/app/workflow.go:93](../../internal/app/workflow.go#L93)
- **Trigger / impact**：已有项目 context 时修改 `project.json` 的 approvals/permissions，然后在任何 workflow run 之前调用 `GET /v1/approvals*` 或 decision（含 MCP）：`ensureProjectApprovals` 重新解析了 spec，却因 `ensureProjectContext` 直接返回 old context 而继续使用旧 `Approvals`（旧 enabled/approver、可继续决策旧 pending）。同时 `refreshProjectSpecIfChanged` 会写 `pc.Approvals`，`ensureProjectApprovals` 在锁外 `return ctx.Approvals` 读取该字段，形成数据竞争。主 stack 的 `st.proj`/`st.approvals`（手工 open 的 main 实例）也从不刷新。
- **Fix direction**：审批入口也在 `pc.RunMu`/projectsMu 下复用 spec refresh 并按值返回 manager；所有读指针持锁；覆盖“编辑 policy → 未 run 直接审批”的测试。

### CR-266 [P2] `stopAll`/`stopPlugin` 停掉缓存项目 scheduler 却不标 stale；升级失败后永久 `ErrStopped`

- **Where**：[internal/app/stack.go:554-568](../../internal/app/stack.go#L554-L568)、[internal/app/app.go:453-470](../../internal/app/app.go#L453-L470)、[internal/app/app.go:497-507](../../internal/app/app.go#L497-L507)、[internal/app/project_runtime.go:20-21](../../internal/app/project_runtime.go#L20-L21)
- **Trigger / impact**：升级的 `beforeRemove → st.stopAll` 会把所有项目 scheduler `Stop`（stopped=true），但不设置 `RuntimeStale`；若随后 `RemoveAll`/落盘/后续步骤失败，`InstallZip` 返回错误、不会调用 `reload`，缓存 runtime 仍自称 fresh。此项目下一次 run 的 `sched.Open` 得到 `scheduler: 已经停止`，直到重启或另一轮成功 reload。stopAll 到 reload 之间启动的 run 同样会失败。
- **Fix direction**：停止前把对应 runtime 标记 stale/从缓存摘除，失败也可恢复；或不要在安装事务内直接停复用 executor，先排空/替换后再让下一次 run 重建。

### CR-267 [P2] REPL `project use` 后 `run list` / `run get` 因未定义的 `-project` 直接失败

- **Where**：[cmd/truss/repl.go:59-69](../../cmd/truss/repl.go#L59-L59)、[cmd/truss/run_history.go:21-28](../../cmd/truss/run_history.go#L21-L28)
- **Trigger / impact**：`replCurrentProject` 非空时 `hostFlagsForREPL("run", ...)` 对所有 run 子命令都追加 `-project <root>`，包括 `run list`/`run get`；但 `runWorkflowHistory` 的 FlagSet 只有 `-addr/-data/-json`。REPL `project use` 后运行历史全部报 `flag provided but not defined: -project`、`(exit 2)`（修复前可用）。临时 Go 探针与真实 REPL 均已复现。
- **Fix direction**：不向 `run list/get` 注入 `-project`（或让它们接受并忽略），分别测试 REPL 的 run list/get。

### CR-268 [P2] REPL 新分词器把普通 Windows 路径的反斜杠当转义符，路径被破坏

- **Where**：[cmd/truss/repl.go:173-225](../../cmd/truss/repl.go#L173-L225)（`if r == '\\' && quote != '\''`）
- **Trigger / impact**：`project use C:\work\proj-b`、`run C:\work\proj-b`（或双引号内）会把 `\` 当转义符删掉，参数变为 `C:workproj-b`；真实 REPL 报找不到 `truss.project`。基线 `strings.Fields` 会保留反斜杠，这是 CR-260 修复引入的 Windows 主平台回归；只有单引号/双写 `\\`/正斜杠可用但无文档。
- **Fix direction**：仅把 `\` 当作空格、引号、反斜杠前的转义（或平台感知地保留 Windows 路径分隔符），补 Windows 路径、引号、空格、转义测试。

### CR-269 [P2] REPL `project use A` 后 `run <dir B>` 被注入的 `-project A` 覆盖，静默运行错误项目

- **Where**：[cmd/truss/repl.go:59-70](../../cmd/truss/repl.go#L59-L70)、[cmd/truss/run.go:33](../../cmd/truss/run.go#L33)、[cmd/truss/run.go:45-47](../../cmd/truss/run.go#L45-L47)
- **Trigger / impact**：`hostFlagsForREPL` 在 `project use A` 后无条件给 `run` 加 `-project A`；`runWorkflowCLI` 规定 `-project` 优先于位置参数，于是 `run -workflow default <dir B>` 实际运行 A（真实 REPL 返回的 runDir 在 A 下）。显式目录被静默丢弃，可在错误项目执行修改/修复类 workflow。
- **Fix direction**：REPL 仅在用户未给显式目录时注入会话项目，或调整优先级让显式位置参数覆盖会话值；加 `project use A; run B` 回归测试。

### CR-270 [P3] `close` 在某个 scheduler 失败、另一个成功时吞掉错误返回 200

- **Where**：[internal/app/stack.go:455-502](../../internal/app/stack.go#L455-L502)
- **Trigger / impact**：`closed` 只要任一 `Close` 成功就为 true；最终仅在 `!closed && firstErr != nil` 才返回错误。主/某项目 scheduler 停止失败但另一项目没有运行实例时，`Close` 返回 nil 的“成功”，API/CLI 报成功而插件可能仍在跑。应先收集全部错误并 `errors.Join`（无实例的 “未找到”可区别处理），不要用任一成功掩盖失败。

### CR-271 [P3] CR-234 修复后 API/MCP 文档未同步，继续教调用方传已被拒绝的 `by`

- **Where**：[docs/mcp.md:28](../../docs/mcp.md#L28)、[docs/cli.md:21](../../docs/cli.md#L21)、[.devnote/0079-runtime-permission-approval.md:63](../../.devnote/0079-runtime-permission-approval.md#L63)、[internal/mcp/write_tools.go:220-236](../../internal/mcp/write_tools.go#L220-L236)、[internal/httpapi/approvals.go:166-171](../../internal/httpapi/approvals.go#L166-L171)、[internal/app/app.go:159-170](../../internal/app/app.go#L159-L170)
- **Trigger / impact**：`docs/mcp.md` 的 `approval_answer` 仍列 `{..., by:"human"|"agent", ...}`，但 `writeTool` 的 struct 已删 `By` 且 `decodeStrict` 拒绝未知字段，按文档传 `by` 的 MCP 调用会报“unknown field by”；0079/CLI 文档也未提 `approval.token` 与 `X-Truss-Approval-Token` 的新身份约定。文档对 API 契约失真。
- **Fix direction**：同步 0079、docs/mcp.md、docs/cli.md（含 header/文件权限/角色语义），或对 deprecated `by` 保持兼容解析并提示。

### CR-272 [P3] approval 历史 512 上限不覆盖 approved 记录，仍可短时间无界增长

- **Where**：[internal/capability/approvals.go:132-149](../../internal/capability/approvals.go#L132-L149)、[internal/capability/approvals.go:166-204](../../internal/capability/approvals.go#L166-L204)
- **Trigger / impact**：`pruneLocked` 只删 `denied/expired/consumed`。`approver=agent` 时可反复 request+approve（`Allow` 对 run scope 后仍 approved），在有 10 分钟 TTL 的期限内 `approved` 记录不受 512 上限约束，每条可带 16KiB reason；总内存仍可无界。需把 approved 也纳入上限/淘汰或对总条数设硬顶。

### CR-273 [P3] decision answer 在创建 claim 后写失败会遗留 `.claim`，重试永久 409

- **Where**：[internal/app/workflow_decisions.go:120-143](../../internal/app/workflow_decisions.go#L120-L143)
- **Trigger / impact**：`O_EXCL` 创建 `.claim` 后，`CreateTemp`/`Write`/`Close`/`Rename` 任一步失败直接 return，未 `os.Remove(answerPath+".claim")`。`Ask` 等待期间不会再清理 claim，之后所有重试都报“已有人回答或正在提交”，run 直到超时才失败，实际没有发布答案。应在错误路径清理 claim（成功发布后可保留或删除）。

### CR-274 [P3] `RESULT.md` 与 round 状态仍是“全部 open / 修复进行中”，与实际 25 fixed 矛盾

- **Where**：[.codereview/2026-12-21-01/RESULT.md:3,19](../../.codereview/2026-12-21-01/RESULT.md#L3)、[.codereview/ledger.json](../../.codereview/ledger.json)（round `2026-12-21-01` 的 `status` 仍为“待修复…均 open”）、[.codereview/STATUS.md:7-10](../../.codereview/STATUS.md#L7-L10)
- **Trigger / impact**：修复合集更新了 25 条 `status=fixed` 并追加 RESULT 段，但没有更新 `ledger.json.rounds[].status` 和 RESULT 开头/汇总；`cr_ledger.py render` 生成的 STATUS 同一页同时出现“均 open”与 fixed 192/open 12。读者/后续 agent 按热层会得到错误基线。CLI/脚本结构校验不会发现语义陈旧。
- **备注**：本轮验收会更新 round.status 为“验收未通过”，但 RESULT 的“修复进行中/均 open”旧句需修复轮改为准确状态；建议给 `cr-check` 增加 round 状态与 findings 计数一致性检查。

### CR-275 [P3] CR workflow 没有 RESULT 存在性门禁；缺 RESULT 的评审能全绿并 round finish

- **Where**：[truss.project/workflows/cr.json:1-34](../../truss.project/workflows/cr.json#L1-L34)、[truss-plugins/timeooout-cr-ledger/cr_ledger.py:275-368](../../truss-plugins/timeooout-cr-ledger/cr_ledger.py#L275-L368)、[twc/round/round.go:310](../../twc/round/round.go#L310)、[internal/app/workflow.go:406-435](../../internal/app/workflow.go#L406-L435)
- **Trigger / impact**：评审会话按 AGENTS 用 `cr` workflow（project-check → cr-render → cr-check → doc-sync）；`cr-check` 只校验证 ledger/引用/生成块，不检查 RESULT；round finish 只跑 `project.CheckProjectDir`，也不要求 RESULT。`cr`/`cr-fix` 记录门禁只在 `default` workflow 里；其中 `cr-fix` 也只检查 RESULT 非空。上一轮评审因此缺 RESULT 仍全绿（修复合集为满足 default 的 cr-fix 才补上）；文件存在也不校验逐条状态。
- **Fix direction**：明确 RESULT 的规范位置/必填栏目并在 CR 流的 `cr-check`（或一个节点）校验；如 RESULT 只在修复轮出现，则评审轮需记录“未修”的 RESULT，不能把两阶段混成“存在即可”。

### CR-276 [P2] 文档化的 flag-after-positional 对 `run get` 与 plugin 生命周期仍失败/打错宿主

- **Where**：[cmd/truss/help.go:62-65](../../cmd/truss/help.go#L62-L65)、[cmd/truss/run_history.go:21-28](../../cmd/truss/run_history.go#L21-L28)、[cmd/truss/plugin.go:106-108](../../cmd/truss/plugin.go#L106-L108)、[cmd/truss/plugin.go:270-306](../../cmd/truss/plugin.go#L270-L306)
- **Trigger / impact**：`truss run get r1 -addr 127.0.0.1:1 -data T -json` → exit 2（flag 停在位置 id）；`truss plugin uninstall <id> -addr <testhost> -data <tmp>` 会把 `-addr` 等当 plugin id，并对**默认 7777/data** 的宿主卸载真实 `<id>`（可能卸载错宿主/错数据）。CR-245 只在 approval.go 加了 reorder，help/run_history/plugin 未处理。
- **Fix direction**：对相关子命令统一支持 flag-after-positional，或修正所有 usage 并让错误信息明确；plugin 路径尤其要防止 destructive action 落默认宿主。

### CR-277 [P3] 25 条修复没有新增回归测试，只有 1 个既有测试断言被调整

- **Where**：`git diff 0a626c7..e6edbd8 -- '*_test.go'` 仅 [internal/app/projects_test.go:155-168](../../internal/app/projects_test.go#L155-L168)（+9/-2，覆盖 reload→stale→下一次 run 重建）
- **Trigger / impact**：HTTP host 路由、tool lock inversion、项目生命周期/停止、全局 runs preserve、approval actor/CLI/MCP、spec refresh、跨 workspace decision、并发 answer、模板边界、REPL 解析等都没有新增用例。上面的 CR-263/267/268/269 等回归是全量测试通过后仍由探针发现的；无测试保护会继续复发。至少为每个 P0–P2 修复补 1 条可复现失败→成功的测试，并在可运行环境补 `-race`。

## 验证基线（e6edbd8）

```text
go test ./...                                     全部包 ok，0 fail
go vet ./...                                      clean
gofmt -l cmd internal twc sdk truss-plugins       无输出
truss project check .                             OK（4 个文件）
truss workspace check .                           OK（5 个文件）
truss run -workflow default .                     全部 ok（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate；runId 20261221-055601-2800）
cr_ledger.py check                                OK（审计前；只证明结构/生成块一致）
```

- 本机 CGO 关闭，`go test -race` 无法运行；并发/锁类结论来自锁序与调用链（未做 race 实测）。
- 临时探针：Go overlay 验证 REPL `run list` 注入 `-project` 报未知 flag、`run C:\work\project-b` 被拆成 `C:workproject-b`；真实 REPL 验证 `project use` 后 approvals 可用、`run <显式 B>` 实际执行 A、Windows 路径失败；模板 `proj[1]` 导出/路径通过；重启宿主后 `run list` 可见其它 workspace 记录；`quickstart truss` 导出再导入仍失败、force standalone 仍失败。均用系统临时目录，结束后已清理，仓库无残留探针。

## 阻塞项与验收后动作

**B1（政策阻塞 / 7 个 P2 未修）**：CR-240、242、243、244、246、247、250 仍未修（CR-257 P3 也 open）。按 CR 验收政策，P0–P2 必先修复，当前不满足验收前提。

**B2（新 P1）**：CR-263 升级 × project runtime 重建的 `registry.mu ↔ projectsMu` 死锁必须先修（这是 CR-232 修复引入的新回归）。

**B3（CR-234 不通过）**：human-only 仍可被 agent 通过 CLI 默认/自动发送 `approval.token` 满足；需要真正的独立人类凭据/确认通道，或明确降级边界并由用户接受（不能仍称 human-only）。

**B4（新增 P2 回归/残留）**：CR-264、265、266、267、268、269、276；P3：CR-270～275、277。

**验收后动作**：本轮 **暂不闭合**，版本保持 `v2.5.6-beta.1`（不去 `.1`），不更新“验收通过”状态；修复 B1–B4 后发起第二次验收。本轮结束前将在 ledger 记录验收结果、新增 CR 与 round handoff；不改写之前 RESULT 结论。
