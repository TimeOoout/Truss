# Truss Workbench（0099 / 0101 / 0117）

> 对应版本：v2.7.11-alpha（最后核对 2027-01-02）

`/workbench/` 是内嵌在单 exe 里的本地管理控制台，替换 `/demo/`（旧地址 301 到 `/workbench/`）。0099 首版为只读看板，0101 Slice 1 起补齐审批与 run 控制的受控操作；0117 起默认本机免登录，Workflow 页显示用途说明，Logs 改为左右分栏，Hooks 改为分组导航 + 宽编辑区。原型来自 `docs/workbench/prototypes/` 的 20 张 light/dark 静态导出（含 sign-in light/dark 两张，按用户要求恢复；本机免登录模式不显示登录页，严格模式仍使用）。

这些原型在仓库中保留原始导出；文档站构建时会给站点副本注入统一的 SEO/分享元数据，并移除 Google Fonts 外链后回退到系统字体，原始文件不改。

## 访问与登录

### 本机免登录（默认）

本机回环访问默认免登录：直接打开 `http://127.0.0.1:<port>/workbench/` 即可进入工作台，不显示登录页，不需要一次性 ticket，也不必先运行 `truss workbench`。

- **本机判定**：请求的远端地址是回环地址（`127.0.0.0/8` 或 `::1`），Host 通过既有 `LocalHostOnly` 白名单（`127.0.0.1` / `localhost` / `[::1]`），不带代理转发头（`Forwarded`、`X-Forwarded-For/Host/Proto/Port/Server/Prefix/Ssl/Scheme`、`X-Real-IP`、`X-Client-IP`、`CF-Connecting-IP`、`True-Client-IP`、`X-Original-Forwarded-For`、`X-Original-URL`、`X-Original-Host`、`X-Rewrite-URL`、`Via`；出现即按代理处理，空值也算），并通过浏览器同源信号校验：`Sec-Fetch-Site` 缺失（curl/旧浏览器/测试）或 `same-origin`/`none` 允许，`cross-site`/`same-site` 及未知值拒绝；若带 `Origin`，必须与当前请求同源（scheme + Host，Host 大小写归一），`Origin: null` 拒绝。任一条件不满足即按非本机处理，不自动建立会话，沿用登录流程。
- **自动建立受保护会话**：`GET /v1/workbench/me` 没有有效 `truss_workbench` 会话且符合本机免登录条件时，由服务端用既有会话创建逻辑自动建立会话，下发 HttpOnly + SameSite=Strict 的 `truss_workbench` cookie（Path=/，30 天滑动/90 天绝对上限，loopback HTTP 不设 Secure），响应返回 `localNoAuth: true`，并带 `Cache-Control: no-store`、`Referrer-Policy: no-referrer`、`X-Content-Type-Options: nosniff`；`/v1/workbench/session` 与 `/v1/workbench/session/token` 响应也带 `localNoAuth` 字段，前端把它记入 `state.me`。`localNoAuth` 表示当前请求处于本机免登录生效模式：严格模式、非本机、带转发头或浏览器同源信号不满足时为 `false`。已有有效会话正常复用。
- **界面**：本机免登录生效时，工作台不显示登录页（初始显示加载占位而不是登录页），隐藏/禁用 Sign out（否则登出后下一次请求会再次自动登录，产生误导），并显示“本机免登录 / Local no-login”标识。`#ticket=` URL 仍兼容：有效 ticket 直接换会话进入；严格模式/非本机下失效 ticket 显示 ticket 错误；本机免登录模式下失效 ticket 回退 `/me` 自动进入。
- **严格模式**：`truss serve -require-local-auth`（默认 `false`；顶层前台入口 `truss -require-local-auth` 同样生效）要求即使本机访问也必须登录；`truss serve` 的该值随 `-daemon` 透传，前台与后台行为一致。严格模式（`-require-local-auth` 或非本机/带转发头）保留原登录页、手动 token 兜底和 Sign out。
- **安全取舍**：本机免登录只影响会话自动建立和页面入口，不绕过写保护：工作台写请求仍要求同源 `Origin` + `X-Truss-CSRF`（拒绝 `Origin: null`），cookie 仍是 HttpOnly + SameSite=Strict，插件 iframe 仍是 sandbox，任何响应不向页面 JS 暴露 admin token；不存在“仅 loopback 就把 `/v1` API 当管理员”的旁路。本机上的任意程序或扩展本来就可读取本机文件、访问本机端口，这是用户明确选择的便利性取舍；共享机器或排障时可开启 `-require-local-auth`。**经本机反向代理、SSH 隧道或端口转发访问时必须显式开启 `-require-local-auth`**：代理若改写 Host 且不附加转发头，服务端看到的仍是回环直连，无法与普通本机访问区分。

### 严格模式 / 非本机：ticket 与手动 token

未启用本机免登录（严格模式、非本机 Host/RemoteAddr 或带转发头）时，沿用下面的 ticket/cookie 流程。`truss workbench` 仍作为快捷方式：读 admin token 申请一次性 ticket 并打开 `/workbench/#ticket=...`（自动登录，兼容严格模式与旧脚本）；本机直接打开 `/workbench/` 不需要它：

```bash
truss workbench                 # 读 <data>/admin.token，申请一次性 ticket，打开 /workbench/#ticket=...
truss workbench -no-open        # 只打印 URL
```

1. CLI POST `/v1/workbench/tickets`（admin token），ticket 随机、一次性、TTL 60 秒、仅内存；Host 重启后失效。
2. 浏览器打开 `/workbench/#ticket=...`；页面 POST `/v1/workbench/session` 原子消费 ticket，换 `truss_workbench` cookie（HttpOnly、SameSite=Strict、Path=/，30 天滑动/90 天绝对上限，loopback HTTP 不设 Secure），清空 fragment。
3. 已有有效 cookie 直接进入；无 cookie/ticket 显示引导页，不自动签发 ticket。手动 token 兜底走 `/v1/workbench/session/token`，提交后清空输入框，不写 storage。
4. 会话按 dataDir 持久化在 `workbench_sessions.json`（只存 sessionID 哈希 + CSRF/过期时间；admin token 轮换后失效）。宿主启动时已有非空 `admin.token` 会复用，只有停宿主后删除/替换它再启动才会轮换并使旧 session 失效。POST `/v1/workbench/logout` 退出。例行已认证请求的 `lastSeen`/滑动期限最多每分钟落盘一次；登录、logout 与过期清理立即落盘。

`truss_workbench`（Path=/）与 `truss_ui`（Path=/ui/<plugin>/）身份、cookie、TTL 与权限互不复用；插件 UI 路由不读取 `truss_workbench` cookie。本机直接打开 `/ui/<name>/` 时，插件 UI 会按同一本机免登录条件独立建立 `truss_ui` 会话，不要求工作台在线或已登录；工作台内点“Open UI”仍用 cookie + `X-Truss-CSRF` 申请一次性插件 ticket 并新 tab 打开，不把 admin token 交给页面。管理 API 的 cookie 写请求必须同源 Origin + CSRF，拒绝 `Origin: null`。

## 当前页面

- Overview：项目/插件/run/round 计数、活动 run、最近 round、dataDir
- Projects：已注册项目 id/name/root/source/developmentMode（读取 `project.json#developmentMode`；缺失/旧项目按 `governance`）
- Workflow runs：默认显示最近 50 条轻量 run 摘要（runId、状态、项目、开始/结束时间、错误、待决策提示等），超出部分可 Load more（每次 +50）；展开某条 run 时才按需请求 `GET /v1/runs/{id}`，在浏览器端渲染步骤、每步输出、错误、耗时、inputs、runDir 与原始 JSON；从 Overview 跳转的 `state.openRun` 即使超出前 50 条也会显示并打开；`starting` / `running` / `waiting` 的 run 可点 Stop run 取消
- Logs：左右分栏（左约 60%、右约 40%；≤1180px 上下堆叠）——左侧紧凑日志列表（搜索、level、project 过滤、“隐藏 HTTP 请求”开关默认隐藏 `http.request`，最新在上、当前/总数提示），右侧选中日志详情（中英文人话解释、级别/时间、全部字段与折叠原始 JSON）；默认选中最新可见条目，自动刷新/SSE 更新保持选中。原始事件名、字段与 JSON 保留，解释只是前端展示；CLI `truss logs`、日志文件与 `/v1/logs` 格式不变。详见下文“Logs（0117）”
- Rounds & journal：各项目 rounds.json 当前/最近 round 摘要；活动 read rounds；加载 journal 摘要/next/actions/checks/decisions/原始 JSON；活动 write round 可 Finish round / Abort round / 复制 CLI 命令
- Plugin manager：已安装插件、runtime 状态/错误、提供/依赖能力、config schema、项目级 effective config 摘要（敏感键打码）；安装内嵌包或本地 zip、启动/关闭、卸载、打开插件 UI；最近 runs/plugins 直接调用记录（含失败）
- Goals & approvals：从各项目 goals/*.json 读取目标；Start a goal 表单（dev/test/cr 模板、workflow 覆盖、预算、可选 owner session）；每个 goal 可 Advance / Check、Finish、Abort；pending approval 可 Approve once / Approve for run / Reject
- Hooks：按全局/项目作用域查看默认模板、覆盖内容和最终生效内容、参数表、配置路径、安装状态；左侧按使用时机分组的模板导航，右侧说明、覆盖开关、占满宽度且可自动增高的 textarea、UTF-8 字节计数（/ 16384）、参数插入、实时预览与固定保存/重置；预览随未保存草稿实时更新（示例参数值明确标注），来源徽标只显示当前作用域「覆盖 / 继承」。详见下文“Hooks 模板配置（Slice 4 / 0117）”
- Workflow choreographer：只读读取已注册项目的 `truss.project/workflows/*.json`，展示每条 workflow 的用途说明（文件 `description` 优先，缺失回退内置说明，仍为空显示“未填写用途说明”）、节点列表与默认折叠的原始 JSON；`truss workflow list` 仍只输出 id。详见下文“Workflow 用途说明（0117）”
- Build plugins：只读显示 `<dataDir>/src` 源码目录、CLI 构建步骤与相关 build 日志；实际构建仍走 `truss build`

页面只用嵌入的 `/workbench/workbench.css`、`/workbench/workbench.js`，无 CDN/外链；CSP `default-src 'self'`，no-store/no-referrer/nosniff。支持 light/dark 与 English/中文切换（默认跟随浏览器语言，选择保存在 `localStorage`，不保存任何 token）；页面内所有导航、表格、空状态、提示和 sign-in 文本均随语言切换（本机免登录模式隐藏登录页与 Sign out，严格模式保留）。

## 受控操作（0101 Slice 1）

- Approve once / Approve for run / Reject 调用既有 `POST /v1/approvals/{id}/decision`；工作台 cookie 请求带 `X-Truss-Project: <projectRoot>` 指向 snapshot 中该审批所属项目，服务端从工作台认证派生 `decidedBy=human`（请求体里的 by 自报不生效）。工作台仍不接触 admin token。
- Stop run 调用 `POST /v1/runs/{id}/cancel`（admin token、拥有该 run 的项目 token 或工作台 cookie 均可）。活动 run 使用可取消 context；运行中的节点会收到取消，排队等待项目 RunMu 的 starting run 也会被 context 唤醒，终态记录以 failed + context canceled 记录；已完成/不存在 run 返回 409，不再伪装成功。后台取消在下一轮刷新显示。
- 页面默认每 2 秒自动刷新，页面不可见时暂停；顶栏 Auto-refresh 按钮可手动暂停/恢复，Refresh 可立即刷新。自动重绘保留已展开的 `<details>` 详情与页面滚动位置；焦点在输入框/下拉框或正在选中页面文本时暂缓 DOM 更新（快照仍更新，交互结束后下一个周期应用），手动 Refresh 立即重绘。Workflow runs 页在 run 摘要签名（runId、状态、开始/结束时间、错误、待决策等）未变化且没有待刷新的已打开详情时跳过整页重绘，只更新顶栏活动数/连接状态与快照时间；摘要变化或打开详情时才重绘。操作按钮请求中禁用，成功/失败以 toast 提示；401 会话失效时先尝试 `/me` 补会话（本机免登录可自动恢复），失败才回登录页；写操作 401 补会话后提示重试。Stop run 与 Reject approval 需确认。
- Slice 1 覆盖审批与 run 控制；Slice 2–5 在其上补齐 round 控制、run/journal 详情、插件管理、Hooks 配置、Goals 控制和 SSE 实时流。

## 已交付切片（0101 Slice 2–5 / 0117）

### Rounds / Runs（Slice 2）

- `/v1/project/round/{state|journal|finish}` 对工作台 cookie 请求生效：带 `X-Truss-Project: <projectRoot>`；非工作台调用仍只接受对应 project token。Finish 使用 `outcome=ok`，Abort 用 `outcome=failed` 并写入用户填写的 summary/reason；两者都需要确认并释放当前 write round。
- `round state` snapshot 增加 `projectRoot` 与 active `readRounds`（从 read_rounds.json 过滤 started 且 lease 未过期）；Rounds 页展示它们。
- Run 记录来自既有 runstore；为控制数据量与首屏渲染量，工作台 snapshot 的 `runs[]` 只返回轻量摘要（`runId`、`roundId`、`projectRoot`、`status`、`startedAt`、`finishedAt`、`error`、`pendingDecision`），不再内嵌 `result`、`inputs`、`pendingApprovals` 或步骤输出；完整记录仍由既有 `GET /v1/runs/{id}` 按需返回（`{run: ...}`）。列表每行只渲染摘要，展开后才加载并缓存详情；Details 在浏览器端渲染 `result.steps[].status/output/error/durationMs`、result.runDir、inputs、pendingDecision 和错误，原始 JSON 仅在详情加载成功后显示。`onFailure: skip` 节点失败时该节点步骤保持 `failed`（依赖节点为 `skipped`），run 顶层状态为 `succeeded_with_skips`（工作台显示 warn 徽标、不提供取消按钮、不算 active）；journal 将这种 partial run 记为 failed run action / failed check，Goal 也不会把它当作验收通过。
- Logs 支持 level 与 project 过滤；搜索、隐藏 HTTP 请求开关、双栏详情与事件解释见下文“Logs（0117）”。

### Logs（0117）

- **布局**：Logs 页改为左右分栏——左侧约 60% 为紧凑日志列表，右侧约 40% 为选中日志详情；≤1180px 自动上下堆叠。列表不再把每条日志做成整行卡片，按时间倒序（最新在上）；顶部保留搜索、级别、项目筛选，并新增“隐藏 HTTP 请求 / Hide HTTP requests”开关（默认隐藏 `http.request`）与当前/总数提示。
- **人话解释**：工作台前端内置中英文事件解释词典，覆盖宿主事件流中的常见事件，并按字段补充关键对象（项目、插件、run、错误等）：如 `app.started`（宿主已启动，含 addr/version）、`http.panic`、`http.request`（访问日志，字段为 `method` / `path` / `ms`；默认隐藏，打开后显示类似 `GET /v1/workbench/snapshot · 2 ms`）、`plugin.installed` / `plugin.install.failed` / `plugin.activate.failed` / `plugin.uninstalled` / `plugin.uninstall.failed`（插件安装/卸载结果）、`plugin.call.denied` / `plugin.call_record.failed`、`host.ready.failed`（宿主就绪失败）、`runs.cache.cleanup.failed`、`round.journal.append_failed`、`round.journal.error_record_failed` 等。未知事件显示原始事件名与字段摘要，不回退空白。
- **日志范围**：工作台 Logs 展示宿主事件流（前端只做展示与解释，不改变后台日志格式）。日志内存保留最近 2000 条事件（有界环形窗口）；工作台 snapshot/SSE 使用专用日志源，每次从该窗口精选最近最多 200 条非 `http.request` 事件 + 最近最多 100 条 `http.request`，按原始时间顺序（旧→新）返回，前端再按最新在上展示，因此轮询/SSE 产生的 `http.request` 洪水不会挤掉 `app.started`、`plugin.installed` 等真实事件；默认隐藏 `http.request`，打开开关后看到的最近 HTTP 请求即来自这 100 条采样。`/v1/logs`、`truss logs -lines N` 与日志文件保持原有输出与格式（不受该采样影响）；recent 窗口扩到 2000 后，`-lines N` 在 201..500 范围内现在可能返回超过 200 条（此前内存窗口上限为 200），N≤200 时行为不变（HTTP `/v1/logs?lines=` 仍按上限 500 截断）；早于最近 2000 条内存窗口的事件不会出现在工作台 Logs，也无法从内存恢复，需要查看原始日志文件（`<data>/.log/<启动时间>/events.jsonl` / `framework.log`）。启动恢复、权限修复、注册表打开/恢复等经 `slog` 输出的行（如 `runs.recovered`、`goals.recovered`、`registry.recovered`、`registry opened`、`datadir.permissions.repaired`、`goals.recovery.issue`）写到 stderr 与 `<data>/truss.log`，不进入事件流；工作台前端词典虽为其中部分事件名准备了说明，排查启动恢复仍应以 `<data>/truss.log` 为准。
- **详情与选中**：点击/选中一行后，右侧显示完整解释、级别/时间、全部字段（长值可滚动/折叠）和原始 JSON；默认选中当前列表第一条可见日志；刷新或 SSE 更新时保持当前选中的事件 key（若仍存在）。`admin.token` 等事件只显示路径等既有字段，不泄露 token；`http.request` 的 `path` 中 `/ui/<name>/assets/<token>/` 的 asset token 在展示层（列表字段、详情字段、解释与原始 JSON）脱敏为 `<redacted>`，搜索仍按原始值匹配，后台日志/CLI 不受影响。
- **原始格式不变**：解释仅存在于工作台前端；CLI `truss logs`、日志文件 `events.jsonl` / `framework.log`、`/v1/logs` 保持原格式。Build 页仍复用既有日志过滤逻辑；日志页快捷 `/` 聚焦搜索、`R` 刷新、`P` 暂停/恢复实时、`?` 显示快捷键提示保留。

### Plugins（Slice 3）

- Snapshot plugins 增加 runtimeState/runtimeError、provides/requires、configSchema（声明摘要）和 configId；另增 pluginConfigs（项目级 effective config，敏感 key/value 已打码）与 pluginCalls（standalone + 各项目 runs/plugins 最近 100 条）。
- 本地 zip 安装沿用 `POST /v1/plugins/install` 原始 zip 字节（工作台 cookie + Origin + X-Truss-CSRF）；启动/关闭/卸载沿用 `/v1/plugins/{id}/open|close` 与 `DELETE /v1/plugins/{id}`。
- 内嵌包安装：`GET /v1/workbench/snapshot` 的 `builtinBundles` 列出单 exe 注入的 ID；`POST /v1/workbench/plugins/install-builtin` 使用与 CLI `truss plugin install --builtin <id>` 同一 source bundle 打包并复用 installSerialized 的 Gate/激活结果。
- Plugin manager 页提供本地 zip 文件选择、内嵌包安装按钮、启动/关闭/卸载确认、Open UI，以及配置摘要、遗漏和最近调用记录查看。

### Hooks 模板配置（Slice 4 / 0117）

- 配置 schema：`truss.hook-config/v1`，`{"schema":"truss.hook-config/v1","version":1,"prompts":{"<key>":"..."}}`；全局文件 `<dataDir>/hooks/config.json`，项目文件 `<projectRoot>/truss.project/hooks.json`。
- 17 个 key：`sessionStartIntro`、`sessionStartWorkflows`、`sessionStartOwnedRound`、`sessionStartOtherWriteRound`、`sessionStartInheritedRound`、`sessionStartReadRounds`、`sessionStartGoal`、`preToolNoRound`、`preToolOtherOwner`、`preToolGoalStageMismatch`、`postToolVerify`、`stopRoundOpen`、`stopGoalBlocked`、`stopGoalExhausted`、`stopGoalDone`、`stopGoalHalted`、`stopGoalHostError`。
- 占位符白名单：`hook_event`、`host`、`tool`、`project_name`、`project_root`、`workflow_ids`、`active_round_id`、`active_round_workflow`、`active_round_node`、`owner_session`、`lease_expires_at`、`read_rounds`、`goal_id`、`goal_text`、`goal_stage`、`goal_rounds`、`goal_max_rounds`、`goal_no_progress`、`goal_instructions`、`goal_last_error`、`goal_reason`、`stop_hook_active`、`goal_status`。未知 key/占位符、单模板 >16 KiB、总 >64 KiB 均拒绝。
- 合并优先级 default < global < project（按 key）；scope 中存在空字符串即显式清空该段，删除 key 则恢复继承。非法手工配置文件（含合法对象后带尾随 JSON 的垃圾内容）不会让 hook 崩溃：该层被忽略并在 API warnings 中记录；保存采用校验后原子 rename，失败不会破坏旧文件，且通过 `os.Root` 限制在 `dataDir` / 项目根内，父目录或目标为 symlink、或父目录 junction 越出允许根目录时拒绝写入/删除。
- 页面布局（0117）：顶部为项目/作用域选择与路径信息；左侧按使用时机分组的模板导航（会话开始 / 编辑前 / 编辑后 / 停止与 Goal），每项显示 key、中文/English 名称与覆盖/继承状态；右侧显示当前模板的说明、覆盖开关、大 textarea（占满编辑区宽度、最小高度约 240px、rows=10、随内容自动增高）、UTF-8 字节计数（`/ 16384`，与后端单模板 16 KiB 字节上限一致）、参数插入、实时预览与固定在编辑区顶部的保存/重置按钮。样式沿用工作台面板、圆角、边框、字体与明暗主题变量，不再使用 2 行小 textarea。
- 编辑器继承与预览口径：Global 作用域未覆盖项继承内置默认模板（`defaults`），Project 作用域未覆盖项继承 `global.prompts`（无则 `defaults`）；不把项目覆盖后的 `effective` 误当 Global 值。输入、勾选/取消覆盖、插入参数时只更新预览节点文本，不重绘 textarea、不丢焦点/光标（CR-378）。保存前二次确认影响范围（Global 提示影响当前 dataDir 下所有项目含未来项目；Project 提示写入 `truss.project/hooks.json` 需随项目提交），请求体只提交当前作用域勾选覆盖的 key（CR-379）。
- 未保存更改（dirty）时切换作用域/项目、重新加载或离开/重载页面会先确认；切换模板保留各自草稿；未保存时刷新被阻止并提示；保存/重置失败提示保持。
- 修改只影响文本与占位符渲染，**不改变** `allow/block` 判定或退出码；每次 hook 事件都会重新读取配置，因此保存后下一次调用立即生效，不需要重启。
- 工作台接口：`GET /v1/workbench/hooks?project=<id>`、`PUT/DELETE /v1/workbench/hooks/global`、`PUT/DELETE /v1/workbench/hooks/project?project=<id>`；cookie 请求走既有 Origin + X-Truss-CSRF，项目作用域必须已注册/可用。响应含 defaults/global/project/effective/sources/paths/keys/params/warnings/install 状态（Claude Code settings 与 DSH 原生 hook bundle / 安装提示检测）。
- Global 保存/重置请求也携带当前 `project=<id>`，服务端返回的完整视图包含最新 project 层；Hooks 页因此不会把仅含 global 的响应误缓存为项目视图，切回 Project 或继续保存时不会丢失既有项目覆盖。

### Workflow 用途说明（0117）

- workflow 定义（`truss.project/workflows/<id>.json`）新增可选 `description` 字段，说明“什么时候用这条流、做什么”，不是 `explain`，也不提供别名；旧文件不带该字段仍然合法。
- 仓库的 `truss.project/workflows/{default,cr,devnote,page}.json` 与内置 workflow 模板已填写用途说明；工作台 snapshot 的 `workflows[].description` 优先取文件中的 `description`，为空时回退内置默认说明（`projecttemplates.WorkflowDescription`，覆盖 default/devnote/cr/page/release），仍为空则返回空字符串。
- Workbench Workflow choreographer 页展示每条 workflow 的用途说明与节点列表，原始 JSON 继续默认折叠；未填写时显示“未填写用途说明”兜底提示，中英文文案随页面语言切换。
- `truss workflow list` 仍保持“一行一个 id”的输出，脚本不受影响。新增自定义 workflow 时在定义顶层写 `"description": "..."` 即可让 agent 与工作台读到同一份说明。字段 schema 详见 [docs/twc-schemas.md](twc-schemas.md)。

### Goals 与实时体验（Slice 5）

- Goals 页提供模板化 start 表单，以及活跃 goal 的 Advance / Check（调用现有 `/v1/project/goal/check`，运行当前 stage workflow 并确定性验收）、Finish（outcome=done + reason）与 Abort（reason）；`X-Truss-Project` 路由对应项目，写请求沿用工作台 cookie/CSRF。
- `GET /v1/workbench/events`：认证后的 SSE 事件流，每 2 秒推 `event: snapshot` + 最新 snapshot JSON（同普通 snapshot shape）；前端优先使用 EventSource，失败自动回退原有 2 秒 fetch 轮询；页面隐藏/手动暂停也暂停事件流。SSE 推送与 fetch 轮询都走同一套详情展开保留 + 交互暂缓渲染规则；Workflow runs 页对未变化的 run 摘要跳过整页重绘。日志页新增快捷 `/` 聚焦搜索，`R` 刷新、`P` 暂停/恢复实时、`?` 显示快捷键提示。
