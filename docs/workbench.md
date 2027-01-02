# Truss Workbench（0099 / 0101）

> 对应版本：v2.7.11-alpha（最后核对 2027-01-02）

`/workbench/` 是内嵌在单 exe 里的本地管理控制台，替换 `/demo/`（旧地址 301 到 `/workbench/`）。0099 首版为只读看板，0101 Slice 1 起补齐审批与 run 控制的受控操作；原型来自 `docs/workbench/prototypes/` 的 20 张 light/dark 静态导出（含 sign-in light/dark 两张，按用户要求恢复）。

这些原型在仓库中保留原始导出；文档站构建时会给站点副本注入统一的 SEO/分享元数据，并移除 Google Fonts 外链后回退到系统字体，原始文件不改。

## 登录

```bash
truss workbench                 # 读 <data>/admin.token，申请一次性 ticket，打开 /workbench/#ticket=...
truss workbench -no-open        # 只打印 URL
```

1. CLI POST `/v1/workbench/tickets`（admin token），ticket 随机、一次性、TTL 60 秒、仅内存；Host 重启后失效。
2. 浏览器打开 `/workbench/#ticket=...`；页面 POST `/v1/workbench/session` 原子消费 ticket，换 `truss_workbench` cookie（HttpOnly、SameSite=Strict、Path=/，30 天滑动/90 天绝对上限，loopback HTTP 不设 Secure），清空 fragment。
3. 已有有效 cookie 直接进入；无 cookie/ticket 显示引导页，不自动签发 ticket。手动 token 兜底走 `/v1/workbench/session/token`，提交后清空输入框，不写 storage。
4. 会话按 dataDir 持久化在 `workbench_sessions.json`（只存 sessionID 哈希 + CSRF/过期时间；admin token 轮换后失效）。宿主启动时已有非空 `admin.token` 会复用，只有停宿主后删除/替换它再启动才会轮换并使旧 session 失效。POST `/v1/workbench/logout` 退出。例行已认证请求的 `lastSeen`/滑动期限最多每分钟落盘一次；登录、logout 与过期清理立即落盘。

`truss_workbench`（Path=/）与 `truss_ui`（Path=/ui/<plugin>/）互不复用。工作台内点“Open UI”用 cookie + `X-Truss-CSRF` 申请插件 ticket 并新 tab 打开，不把 admin token 交给页面。管理 API 的 cookie 写请求必须同源 Origin + CSRF，拒绝 `Origin: null`；插件 UI 路由不读取 workbench cookie。

## 当前页面

- Overview：项目/插件/run/round 计数、活动 run、最近 round、dataDir
- Projects：已注册项目 id/name/root/source
- Workflow runs：run 列表；Details 展示步骤/每步输出/错误/耗时/inputs/runDir；`starting` / `running` / `waiting` 的 run 可点 Stop run 取消
- Log viewer：最近宿主事件；关键字、level、project 过滤
- Rounds & journal：各项目 rounds.json 当前/最近 round 摘要；活动 read rounds；加载 journal 摘要/next/actions/checks/decisions/原始 JSON；活动 write round 可 Finish round / Abort round / 复制 CLI 命令
- Plugin manager：已安装插件、runtime 状态/错误、提供/依赖能力、config schema、项目级 effective config 摘要（敏感键打码）；安装内嵌包或本地 zip、启动/关闭、卸载、打开插件 UI；最近 runs/plugins 直接调用记录（含失败）
- Goals & approvals：从各项目 goals/*.json 读取目标；Start a goal 表单（dev/test/cr 模板、workflow 覆盖、预算、可选 owner session）；每个 goal 可 Advance / Check、Finish、Abort；pending approval 可 Approve once / Approve for run / Reject
- Hooks：按全局/项目作用域查看默认模板、覆盖内容和最终生效内容、参数表、配置路径、安装状态；编辑文本、插入参数、保存、重置覆盖；预览随未保存草稿实时更新（示例参数值明确标注），来源徽标只显示当前作用域「覆盖 / 继承」
- Workflow choreographer：只读读取已注册项目的 truss.project/workflows/*.json 与节点列表
- Build plugins：只读显示 `<dataDir>/src` 源码目录、CLI 构建步骤与相关 build 日志；实际构建仍走 `truss build`

页面只用嵌入的 `/workbench/workbench.css`、`/workbench/workbench.js`，无 CDN/外链；CSP `default-src 'self'`，no-store/no-referrer/nosniff。支持 light/dark 与 English/中文切换（默认跟随浏览器语言，选择保存在 `localStorage`，不保存任何 token）；页面内所有导航、表格、空状态、提示和 sign-in 文本均随语言切换。

## 受控操作（0101 Slice 1）

- Approve once / Approve for run / Reject 调用既有 `POST /v1/approvals/{id}/decision`；工作台 cookie 请求带 `X-Truss-Project: <projectRoot>` 指向 snapshot 中该审批所属项目，服务端从工作台认证派生 `decidedBy=human`（请求体里的 by 自报不生效）。工作台仍不接触 admin token。
- Stop run 调用 `POST /v1/runs/{id}/cancel`（admin token、拥有该 run 的项目 token 或工作台 cookie 均可）。活动 run 使用可取消 context；运行中的节点会收到取消，排队等待项目 RunMu 的 starting run 也会被 context 唤醒，终态记录以 failed + context canceled 记录；已完成/不存在 run 返回 409，不再伪装成功。后台取消在下一轮刷新显示。
- 页面默认每 2 秒自动刷新，页面不可见时暂停；顶栏 Auto-refresh 按钮可手动暂停/恢复，Refresh 可立即刷新。自动重绘保留已展开的 `<details>` 详情与页面滚动位置；焦点在输入框/下拉框或正在选中页面文本时暂缓 DOM 更新（快照仍更新，交互结束后下一个周期应用），手动 Refresh 立即重绘。操作按钮请求中禁用，成功/失败以 toast 提示；401 回到登录引导。Stop run 与 Reject approval 需确认。
- Slice 1 覆盖审批与 run 控制；Slice 2–5 在其上补齐 round 控制、run/journal 详情、插件管理、Hooks 配置、Goals 控制和 SSE 实时流。

## 已交付切片（0101 Slice 2–5）

### Rounds / Runs（Slice 2）

- `/v1/project/round/{state|journal|finish}` 对工作台 cookie 请求生效：带 `X-Truss-Project: <projectRoot>`；非工作台调用仍只接受对应 project token。Finish 使用 `outcome=ok`，Abort 用 `outcome=failed` 并写入用户填写的 summary/reason；两者都需要确认并释放当前 write round。
- `round state` snapshot 增加 `projectRoot` 与 active `readRounds`（从 read_rounds.json 过滤 started 且 lease 未过期）；Rounds 页展示它们。
- Run 记录来自既有 snapshot runstore 记录；Details 在浏览器端渲染 `result.steps[].status/output/error/durationMs`、result.runDir、inputs、pendingDecision 和错误；原始 JSON 仍可展开。`onFailure: skip` 节点失败时该节点步骤保持 `failed`（依赖节点为 `skipped`），run 顶层状态为 `succeeded_with_skips`（工作台显示 warn 徽标、不提供取消按钮、不算 active）；journal 将这种 partial run 记为 failed run action / failed check，Goal 也不会把它当作验收通过。
- Logs 支持 level 与 project 过滤。

### Plugins（Slice 3）

- Snapshot plugins 增加 runtimeState/runtimeError、provides/requires、configSchema（声明摘要）和 configId；另增 pluginConfigs（项目级 effective config，敏感 key/value 已打码）与 pluginCalls（standalone + 各项目 runs/plugins 最近 100 条）。
- 本地 zip 安装沿用 `POST /v1/plugins/install` 原始 zip 字节（工作台 cookie + Origin + X-Truss-CSRF）；启动/关闭/卸载沿用 `/v1/plugins/{id}/open|close` 与 `DELETE /v1/plugins/{id}`。
- 内嵌包安装：`GET /v1/workbench/snapshot` 的 `builtinBundles` 列出单 exe 注入的 ID；`POST /v1/workbench/plugins/install-builtin` 使用与 CLI `truss plugin install --builtin <id>` 同一 source bundle 打包并复用 installSerialized 的 Gate/激活结果。
- Plugin manager 页提供本地 zip 文件选择、内嵌包安装按钮、启动/关闭/卸载确认、Open UI，以及配置摘要、遗漏和最近调用记录查看。

### Hooks 模板配置（Slice 4）

- 配置 schema：`truss.hook-config/v1`，`{"schema":"truss.hook-config/v1","version":1,"prompts":{"<key>":"..."}}`；全局文件 `<dataDir>/hooks/config.json`，项目文件 `<projectRoot>/truss.project/hooks.json`。
- 17 个 key：`sessionStartIntro`、`sessionStartWorkflows`、`sessionStartOwnedRound`、`sessionStartOtherWriteRound`、`sessionStartInheritedRound`、`sessionStartReadRounds`、`sessionStartGoal`、`preToolNoRound`、`preToolOtherOwner`、`preToolGoalStageMismatch`、`postToolVerify`、`stopRoundOpen`、`stopGoalBlocked`、`stopGoalExhausted`、`stopGoalDone`、`stopGoalHalted`、`stopGoalHostError`。
- 占位符白名单：`hook_event`、`host`、`tool`、`project_name`、`project_root`、`workflow_ids`、`active_round_id`、`active_round_workflow`、`active_round_node`、`owner_session`、`lease_expires_at`、`read_rounds`、`goal_id`、`goal_text`、`goal_stage`、`goal_rounds`、`goal_max_rounds`、`goal_no_progress`、`goal_instructions`、`goal_last_error`、`goal_reason`、`stop_hook_active`、`goal_status`。未知 key/占位符、单模板 >16 KiB、总 >64 KiB 均拒绝。
- 合并优先级 default < global < project（按 key）；scope 中存在空字符串即显式清空该段，删除 key 则恢复继承。非法手工配置文件（含合法对象后带尾随 JSON 的垃圾内容）不会让 hook 崩溃：该层被忽略并在 API warnings 中记录；保存采用校验后原子 rename，失败不会破坏旧文件，且通过 `os.Root` 限制在 `dataDir` / 项目根内，父目录或目标为 symlink、或父目录 junction 越出允许根目录时拒绝写入/删除。
- 编辑器继承与预览口径：Global 作用域未覆盖项继承内置默认模板（`defaults`），Project 作用域未覆盖项继承 `global.prompts`（无则 `defaults`）；不把项目覆盖后的 `effective` 误当 Global 值。输入、勾选/取消覆盖、插入参数时只更新预览节点文本，不丢 textarea 焦点/光标。保存前二次确认影响范围（Global 提示影响当前 dataDir 下所有项目含未来项目；Project 提示写入 `truss.project/hooks.json` 需随项目提交），请求体只提交当前作用域勾选覆盖的 key。
- 修改只影响文本与占位符渲染，**不改变** `allow/block` 判定或退出码；每次 hook 事件都会重新读取配置，因此保存后下一次调用立即生效，不需要重启。
- 工作台接口：`GET /v1/workbench/hooks?project=<id>`、`PUT/DELETE /v1/workbench/hooks/global`、`PUT/DELETE /v1/workbench/hooks/project?project=<id>`；cookie 请求走既有 Origin + X-Truss-CSRF，项目作用域必须已注册/可用。响应含 defaults/global/project/effective/sources/paths/keys/params/warnings/install 状态（Claude Code settings 与 DSH 原生 hook bundle / 安装提示检测）。
- Global 保存/重置请求也携带当前 `project=<id>`，服务端返回的完整视图包含最新 project 层；Hooks 页因此不会把仅含 global 的响应误缓存为项目视图，切回 Project 或继续保存时不会丢失既有项目覆盖。

### Goals 与实时体验（Slice 5）

- Goals 页提供模板化 start 表单，以及活跃 goal 的 Advance / Check（调用现有 `/v1/project/goal/check`，运行当前 stage workflow 并确定性验收）、Finish（outcome=done + reason）与 Abort（reason）；`X-Truss-Project` 路由对应项目，写请求沿用工作台 cookie/CSRF。
- `GET /v1/workbench/events`：认证后的 SSE 事件流，每 2 秒推 `event: snapshot` + 最新 snapshot JSON（同普通 snapshot shape）；前端优先使用 EventSource，失败自动回退原有 2 秒 fetch 轮询；页面隐藏/手动暂停也暂停事件流。SSE 推送与 fetch 轮询都走同一套详情展开保留 + 交互暂缓渲染规则。日志页新增快捷 `/` 聚焦搜索，`R` 刷新、`P` 暂停/恢复实时、`?` 显示快捷键提示。
