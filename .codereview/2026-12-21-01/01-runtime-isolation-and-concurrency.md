# 01 · 项目 runtime、隔离与并发（M35）

> 对应评审：[README.md](README.md) · 评审版本：`v2.5.6-beta.1` · 代码基线 `0a626c7`

本组重点是 M35 引入的“每项目一个 runtime stack”。跨项目并发的核心路径在进程内可运行，
但 HTTP 层仍共享一份 handler 状态，项目 runtime 又没有被纳入宿主级生命周期管理；刷新时
`projectsMu` 与 run 生命周期还形成了锁环。下列 CR 均对应当前代码，未修复。

<a id="cr-230"></a>
## CR-230 [P1] `handleCapability` 把 routed Host 写进闭包共享的 deps → 跨项目串路由 + 数据竞争

- **Where**：[internal/httpapi/capability.go:91-120](../../internal/httpapi/capability.go#L91-L120)、[internal/httpapi/router.go:259](../../internal/httpapi/router.go#L259)
- **Trigger / impact**：`handleCapability(deps CapabilityDeps)` 的参数被一个长期存活的闭包捕获；每个请求执行 `deps.Host = h`，随后 `deps.exec(req)` 读取同一个字段。两个项目的插件 token 并发请求能力时，A 的请求可以读到 B 写入的 Host，用 B 的 allowlist、`project:`/`workspace:`/`run:` 根和 approvals 执行 A 的身份请求。是无同步的 interface 读/写（Go data race），也是项目隔离破坏。
- **Evidence**：源码路径如上；临时（未提交）in-package overlay 用两个带 tag 的 host、两个 token 各 50,000 次 POST，观察到 7 次 HTTP 200 返回了另一项目的 tag。现有 M35 测试只验证 scheduler 在进程内重叠，未覆盖并发 HTTP capability 路由。
- **Fix direction**：改为每个请求一个 `deps` 拷贝/局部 host（不要写闭包字段）；`HostForToken` 对已识别 token 解析不到 host 时显式拒绝而不是沿用旧值；加两项目并发 token 路由回归测试。

<a id="cr-231"></a>
## CR-231 [P1] 项目 runtime reload 持 `projectsMu` 等 `old.runMu`，与 active run 的 HTTP 路径构成锁反转

- **Where**：[internal/app/project_runtime.go:52-70](../../internal/app/project_runtime.go#L52-L70)、[internal/app/stack.go:130-148](../../internal/app/stack.go#L130-L148)、[internal/app/workflow.go:101-102](../../internal/app/workflow.go#L101-L102)、[internal/app/workflow_runs.go:63-83](../../internal/app/workflow_runs.go#L63-L83)、[internal/app/workflow_decisions.go:97-119](../../internal/app/workflow_decisions.go#L97-L119)
- **Trigger / impact**：`refreshProjectRuntimes` 先拿 `s.projectsMu`，再 `old.runMu.Lock()` 等项目 run 结束；active run 持有 `runMu` 时，插件发起的任何宿主 HTTP 能力调用（capability / plugin.call / bus / permissions）会先走 `st.pluginsNow()`，其中 `s.projectsMu.Lock()`。双方互等：重装/卸载与 workflow 卡住，默认 SDK 超时后 active run 失败。等待 decision 的 run 更糟：`/v1/runs/{id}/answer` → `getRun` → `runRoots()` 也要 `projectsMu`，回答写不进去，而 decision 默认没有超时（`workflow.go` 对 `Decision != nil && TimeoutSeconds == 0` 不建 timeout），会无限持锁。
- **Evidence**：临时 overlay 在锁住 `rt.runMu` 后启动 `refreshProjectRuntimes`，再调 `st.pluginsNow()`：后者 400ms 内不返回，释放 `runMu` 后立刻完成。决定等待路径由上述调用链直接可达。
- **Fix direction**：不要持 `projectsMu` 跨 `runMu`/`Stop`/`build`；先快照并标记 retiring runtime，释放全局锁后 drain；或给 runtime 引用计数/generation；answer/routing 每次使用一致的快照。补“安装与 active plugin workflow / decision answer 并发”测试。

<a id="cr-232"></a>
## CR-232 [P1] 项目级 scheduler 未接入 stop / stopAll / reapIdle / close / stopPlugin

- **Where**：[internal/app/app.go:190](../../internal/app/app.go#L190)、[internal/app/app.go:284](../../internal/app/app.go#L284)、[internal/app/app.go:462-475](../../internal/app/app.go#L462-L475)、[internal/app/stack.go:443-471](../../internal/app/stack.go#L443-L471)、[internal/app/stack.go:498-514](../../internal/app/stack.go#L498-L514)
- **Trigger / impact**：宿主退出只 `st.stop()` 主 scheduler；升级的 `SetBeforeRemove` 回调只 `st.stopAll()` 主 scheduler；`stopPlugin`、`close`、`reapIdle` 也只操作主 `s.schedNow()`。项目 runtime 的 exec/Python 子进程在宿主退出后成为孤儿；`-idle-timeout` 永远不回收项目插件；`POST /v1/plugins/{id}/close` 返回成功但项目副本仍在跑；升级/卸载在 `reload` 之前的 `os.RemoveAll` 就可能因 Windows 可执行文件仍被占用而失败。
- **Evidence**：代码路径一致；临时 overlay 在项目 runtime 运行插件后触发宿主关闭，观测到项目 scheduler 的 Stop 调用次数为 0 且仍为运行态。
- **Fix direction**：把项目 runtime 纳入统一生命周期循环（shutdown、idle reap、close、按插件 stopAll/stopPlugin）；所有删除插件目录前先停所有 runtime 的实例；升级后再重建缓存 runtime。加跨项目 close/reap/upgrade 测试。

<a id="cr-233"></a>
## CR-233 [P1] runs 缓存清理的 preserve 只看当前 stack 的 activeRuns，可能删除同 workspace 的其它活动 run

- **Where**：[internal/app/workflow.go:161-170](../../internal/app/workflow.go#L161-L170)、[internal/app/workflow_runs.go:167-189](../../internal/app/workflow_runs.go#L167-L189)、[internal/app/workflow_concurrent.go:34-46](../../internal/app/workflow_concurrent.go#L34-L46)、[twc/workspace/cache.go:59-73](../../twc/workspace/cache.go#L59-L73)
- **Trigger / impact**：`CleanRunCache` 的 `preserve` 来自当前 stack 的 `activeRuns`；M35 把 `activeRuns` 拆到每项目 runtime / 每次 fork。两个项目在同一 workspace（workspace 根下共享同一个 `runs/workflows`）并发运行，其中一个做清理时看不到另一个 runtime 的活动 run；如果对方 run 已持续超过 5 分钟（长时间 go-test 或等待 decision），其目录会被 `os.RemoveAll`，丢失输出/run.json 并破坏运行记录。
- **Evidence**：代码路径；`cache.go:63` 只保护 `preserve` 与 mtime 五分钟内目录，`workflow.go` 只填本 stack 的 `activeRuns`。
- **Fix direction**：维护宿主级（或 workspace 级）活动 run 注册表，汇总所有 runtime/fork 的 run ID 作为 preserve；在 `CleanRunCache` 边界加“活动目录不可删”断言与并发测试。

<a id="cr-235"></a>
## CR-235 [P2] 项目 context/runtime 缓存不随 `project.json` 变更刷新 → 撤销的 permissions/plugin config/approvals 仍按旧策略生效

- **Where**：[internal/app/projects.go:63-65](../../internal/app/projects.go#L63-L65)、[internal/app/projects.go:81-108](../../internal/app/projects.go#L81-L108)、[internal/app/project_runtime.go:20-22](../../internal/app/project_runtime.go#L20-L22)、[internal/app/workflow.go:95-99](../../internal/app/workflow.go#L95-L99)、[internal/app/stack.go:374-378](../../internal/app/stack.go#L374-L378)
- **Trigger / impact**：已有项目 context 时 `ensureProjectContext` 只做 `ctx.Spec = spec`；`Approvals` 只在首次创建时 `NewApprovalManager`（捕获 enabled/approver）；`projectRuntime` 直接返回缓存的 `pc.Runtime`，而 Host 的 Policy/roots 与 `rt.proj` 均用旧 spec 构建。编辑 `project.json` 删除权限、改插件 config 或切换 `approvals.enabled/approver` 后，下一次 run 能通过新 spec 的 CheckProjectDir，却仍以旧 allowlist/approvals/配置执行，直到宿主重启或无关的全局插件 reload。
- **Evidence**：临时 overlay 把 permissions 从 `["project.write"]` 改为 `[]` 再 run，`pc.Spec.Permissions` 长度已为 0 但旧 runtime 的 `proj.Permissions` 仍为 1，`Host.Allow("itest", project.write)` 仍返回 nil。
- **Fix direction**：按 spec/workspace 指纹失效并重建 runtime 与 ApprovalManager（或明确“修改需重启/重载”并提供显式 reload）；不要把只读字段直接挂在可变 context 上。加编辑 policy 后 run 的回归测试。

<a id="cr-236"></a>
## CR-236 [P2] token 身份检查与 HostForToken 路由非原子；刷新后的旧 token 会回退到主 host

- **Where**：[internal/httpapi/capability.go:91-100](../../internal/httpapi/capability.go#L91-L100)、[internal/httpapi/capability.go:114-120](../../internal/httpapi/capability.go#L114-L120)、[internal/httpapi/approvals.go:38-43](../../internal/httpapi/approvals.go#L38-L43)、[internal/app/project_runtime.go:76-107](../../internal/app/project_runtime.go#L76-L107)
- **Trigger / impact**：handler 先用 `PluginsFn()` 快照校验 token，再解码请求体，之后才 `HostForToken(token)`。如果 install/uninstall 的 reload 在两步之间换掉 runtime（slow body 可拉长窗口），旧 token 已通过校验但 `stackForPluginToken` 返回 nil；`hostForPluginToken` 此时返回 `hostProxy{s}`（主栈），permission handler 则保留进入时就复制的主 Host。结果是被撤销的旧项目凭据改按主/启动项目的 allowlist 与项目根执行。
- **Evidence**：源码控制流；`hostForPluginToken` 无 nil 路径（line 103-106 的兜底 `hostProxy{s}`），`handlePermissionRequest` 的 `host := deps.Host` 仅在 HostForToken 非 nil 时覆盖。
- **Fix direction**：在读取 body 前一次解析并锁定（token → 项目 runtime / Host）快照；解析不到显式 403；不要用主 Host 作 fallback；刷新可加 generation 校验。加并发 reload + 延迟 body 的回归测试。

<a id="cr-237"></a>
## CR-237 [P2] `answerRun` 固定写主 stack 的 runsRoot，项目独立 workspace 里的 decision 永远收不到回答

- **Where**：[internal/app/workflow_decisions.go:97-119](../../internal/app/workflow_decisions.go#L97-L119)、[internal/app/workflow_runs.go:63-83](../../internal/app/workflow_runs.go#L63-L83)、[internal/app/workflow_runs.go:128-146](../../internal/app/workflow_runs.go#L128-L146)
- **Trigger / impact**：`getRun` 已能跨多个 `runRoots` 找到记录，但 `answerRun` 写文件固定用 `s.runsRoot()`（宿主主 stack 的 workspace）。项目有自己的 `truss.workspace`（`quickstart`/`new project` 的默认形态）而宿主从别处启动时，回答写到主 workspace，等待中的 `hostInteractor.Ask` 只轮询项目 `runDir`，HTTP 返回 200 但 run 永不恢复，直到请求取消/超时。
- **Evidence**：临时 overlay 在独立项目 workspace 建立 decision run；`st.answerRun(runID,"ask","yes")` 返回 nil，answer 文件只出现在主 `runsRoot`，2s 后 run 以 `等待 decision 节点 ask 回答超时/取消` 失败。
- **Fix direction**：让 `getRun` 同时返回命中的 root，或按记录的 `ProjectRoot` 解析其 workspace；写入该 run 自己的 `runDir/decision`；加跨 workspace 回答测试。

<a id="cr-238"></a>
## CR-238 [P2] builtin-only workflow 绕过项目 `runMu` → 同项目并发 run，违反“同项目串行”契约

- **Where**：[internal/app/workflow.go:90-99](../../internal/app/workflow.go#L90-L99)、[internal/app/workflow_concurrent.go:34-79](../../internal/app/workflow_concurrent.go#L34-L79)；契约 [docs/quickstart.md:72](../../docs/quickstart.md#L72)、[docs/cli.md:28](../../docs/cli.md#L28)
- **Trigger / impact**：`workflowUsesPlugins` 为 false 时在拿到任何项目锁之前直接返回 `runBuiltinOnlyWorkflow`，每次 `forkForProject` 新建独立 stack，因此同项目两个 builtin-only run 可以同时执行（`fix` 的 gofmt、tests、decision 等会互相干扰）；`ensureProjectContext` 写 `ctx.Spec` 还可能与另一个 fork 的读取构成 data race。M35/文档明确说“同一项目内 run 仍串行”。
- **Evidence**：临时 overlay 对同一项目同时启动两个 decision workflow，两个 run 都进入 `waiting`（`countWaitingRuns=2`），本应第二个阻塞在第一个之后。
- **Fix direction**：在 `projectContext` 上放同项目 run mutex（所有路径包括 builtin-only 都 acquire）；或让 builtin-only 也通过项目 runtime 的 runMu 排队；加同项目并发回归测试。

<a id="cr-241"></a>
## CR-241 [P2] 先 Open 插件后 `registerRun`：Startup hook 的权限申请绑定空 runId，逃过 run 结束撤销

- **Where**：[internal/app/workflow.go:134-153](../../internal/app/workflow.go#L134-L153)、[internal/capability/approvals.go:217-245](../../internal/capability/approvals.go#L217-L245)、[internal/capability/approvals.go:304-318](../../internal/capability/approvals.go#L304-L318)、[sdk/serve.go:47-51](../../sdk/serve.go#L47-L51)
- **Trigger / impact**：run 在 `sched.Open` 打开插件之后才创建 runID / `registerRun`。已停插件被 workflow 重新启动时，Startup hook（SDK 允许使用能力）调用 `RequestPermission`，Host 的 `currentRunID()` 还是空串，approval 记录 `runId:""`。之后该 run 内的业务调用带真实 runID，`Allow` 精确匹配不到；而 `RevokeRun(actualRunID)` 也不会撤销这条空 ID 记录。run 结束 `unregisterRun` 把 host runID 复位为空后，这条残留授权又可匹配非 workflow 调用，直到 TTL 到期。
- **Evidence**：上述顺序与 `Allow`（line 232 要求 `a.RunID == runID`）、`RevokeRun`（line 296 只撤销相同非空 ID）逐行对应。
- **Fix direction**：先分配/注册 run 再打开插件（或把 startup 请求延后/绑定到即将启动的 run），并确保未绑定 run 的非 workflow 申请不能获得 `run` scope；加 Startup hook 申请权限的回归测试。

<a id="cr-249"></a>
## CR-249 [P2] 新 run 在锁 `runMu` 前释放 `projectsMu`，刷新可先停旧 scheduler 再让新 run 拿到旧 runtime

- **Where**：[internal/app/workflow.go:94-102](../../internal/app/workflow.go#L94-L102)、[internal/app/project_runtime.go:17-29](../../internal/app/project_runtime.go#L17-L29)、[internal/app/project_runtime.go:52-70](../../internal/app/project_runtime.go#L52-L70)
- **Trigger / impact**：`projectRuntime()` 在 `projectsMu` 内返回 `pc.Runtime` 后立刻解锁；调用方要到下一行之后才 `rt.runMu.Lock()`。并发的 `refreshProjectRuntimes` 可以在这段窗口先拿到 `old.runMu`、调用 `old.sched.Stop`、替换 `pc.Runtime`；新 run 随后在已停止的旧 scheduler 上 `sched.Open`，报 `打开项目插件失败: scheduler: 已经停止`。注释声称 projectsMu 能防止拿到将被替换的 runtime，实际释放过早。
- **Evidence**：调用顺序（return → lock），以及 `refreshProjectRuntimes` 在锁内 Stop/换指针。
- **Fix direction**：返回 runtime 时就在 `projectsMu` 内获取其 `runMu`（返回 locked handle，由 run 持到结束）；或用引用计数/generation 阻止 retire 到 run 注册完成。加并发刷新/启动回归测试。

<a id="cr-252"></a>
## CR-252 [P2] decision answer 无串行/claim 且非原子写文件；并发回答可双 200、轮询可读到截断 JSON

- **Where**：[internal/app/workflow_decisions.go:72-78](../../internal/app/workflow_decisions.go#L72-L78)、[internal/app/workflow_decisions.go:97-119](../../internal/app/workflow_decisions.go#L97-L119)、[internal/httpapi/runs.go:57-75](../../internal/httpapi/runs.go#L57-L75)
- **Trigger / impact**：`answerRun` 读取当前 record 后无条件 `os.WriteFile` 到固定 `answer.json`，没有 per-run 锁、pending claim 或原子 rename。两个并发回答都能看到 pending 并返回 200，后写覆盖前写；`Ask` 每 200ms 直接读该文件，writer 先 O_TRUNC 再写入（handler 允许到 `maxBody`），读者可能读到空/半截 JSON 后令节点直接失败。并发 run 增加后这个窗口是正常请求即可触发的。
- **Evidence**：代码路径；`WriteFile` 非原子、校验与写入分离、`Ask` 对任意存在但非法 JSON 立即报错。
- **Fix direction**：对 run 的 decision 状态加锁/单次 claim；用临时文件 + rename 原子发布；校验和写在同一临界区（或 CAS），冲突回答返回 409；测试并发回答与读端。

<a id="cr-253"></a>
## CR-253 [P3] builtin-only 分支遗漏 `runsCacheMaxBytes` 清理

- **Where**：[internal/app/workflow.go:90-99](../../internal/app/workflow.go#L90-L99)、[internal/app/workflow.go:161-171](../../internal/app/workflow.go#L161-L171)、[internal/app/workflow_concurrent.go:48-97](../../internal/app/workflow_concurrent.go#L48-L97)
- **Trigger / impact**：runs 缓存清理只保留在插件路径；M35 提前返回 builtin-only fork 后，新项目最常见的 default/project-check 等 workflow 不再执行 `CleanRunCache`。项目配置了 `runsCacheMaxBytes` 但目录仍可无限增长。临时 overlay 已确认 builtin 路径无清理调用。
- **Fix direction**：把清理放到两条 run 路径公共的 run 启动段，并用全局 preserve（见 CR-233）。

<a id="cr-254"></a>
## CR-254 [P3] `getRun` 把项目全部 pending approvals 附到任意 run（含已完成 run）

- **Where**：[internal/app/workflow_runs.go:150-164](../../internal/app/workflow_runs.go#L150-L164)
- **Trigger / impact**：`rec.PendingApprovals = mgr.List("pending")` 未按 `rec.RunID` 或 run 状态过滤；已完成 run 也会带出当前/其他 pending（非 workflow 申请、startup 空 runId 等）。另外 `approvalsForProjectRoot` 仅 `filepath.Clean` 比较非 canonical 的 record root 与 canonical 的 `p.Root`，符号链接/大小写别名会落到主 manager。文档说“run get 能看到待审批”，但展示归属不可信。
- **Fix direction**：`List("pending")` 结果按 `a.RunID == rec.RunID` 筛选（活动 run 才附加），root 比较用 canonical 路径；字段保持动态或明确持久化口径。

<a id="cr-261"></a>
## CR-261 [P3] 多项目 plugin status 按 NodeID 直接覆盖，结果依赖 map 遍历顺序

- **Where**：[internal/app/stack.go:159-195](../../internal/app/stack.go#L159-L195)
- **Trigger / impact**：`statuses()` 汇总主 scheduler 与全部项目 runtime 的 `Status()`，`addStatus` 以 `st.ID` 去重时直接 `out[i] = st`。同一插件在项目 A running、项目 B stopped（或主栈不同）时，`/v1/plugins/status` 显示哪种状态取决于 runtime 的随机 map 迭代顺序；`truss status`/页面会误报。
- **Fix direction**：状态聚合需确定（例如任一实例 running 则 running，或带 projectId 分项）；测试同插件跨项目状态。

