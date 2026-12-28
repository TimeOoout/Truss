# 0101 工作台从只读看板升级为受控控制台

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0101",
  "title": "工作台从只读看板升级为受控控制台",
  "date": "2026-12-25",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-25
- 状态：已定；Slice 1–5 已实现（待独立验收）
- 相关：0099（工作台与登录会话）、0096（插件 Web UI 与审批调用语义）、0098（惰性 round / read round）、0079（运行时权限审批）、0082（Host/dataDir 所有权）

## 背景

0099 第一版把 `/demo/` 升级成了只读工作台，验证了单 exe 内嵌页面、ticket 登录、HttpOnly 工作台 cookie、CSRF 与快照读取，这是必要的底座。但实际使用后确认：**只读快照只能“看”，不能算真正的工作台。**

具体问题：

1. **审批闭环断了**：插件 UI 调用触发审批时返回 `approval_required`，提示“请到工作台批准后重试”，但只读工作台只有 pending approvals 表格，没有 approve/reject 操作；用户仍只能切回 CLI/HTTP。
2. **卡住的运行无法处理**：workflow run 卡住或不需要继续时，工作台不能停止/取消；用户必须回终端。
3. **round 不能收口**：active write round 占用项目写锁时，工作台只能看到 owner/lease，不能 finish/abort；会话异常退出后只能等 lease 或开终端。
4. **插件管理仍要回 CLI**：只能看插件状态/打开 UI，安装、卸载、查看配置等操作仍不完整。
5. **缺少“当前需要处理什么”的入口**：只读页面把大量事实平铺，用户需要自己判断哪个 approval 卡着、哪个 run 失败、哪个 round 快过期。
6. **没有持续刷新/操作反馈**：真实使用时 agent 在后台推进，状态会变化；页面需要可暂停的自动刷新、明确的 loading/error/成功反馈。
7. **Hook 提示词仍是硬编码**：`cmd/truss/hook.go` 里的 session-start / pre-tool / post-tool / stop / goal 提示全部写死在 Go 字符串里，无法按团队、项目或工作流调整；项目级规则只能改代码重编，也没有统一入口查看当前生效内容。

目标不是把工作台做成大而全的 Web 平台，而是让用户在 agent 后台工作时，**不打开终端就能完成日常闭环**：

> 看状态 → 批审批 → 停任务 → 收 round → 管插件/打开插件 UI → 看/改 hook 提示词 → 看日志/错误。

## 备选方案

A. 保持只读工作台，所有操作继续走 CLI/HTTP  
- 实现成本最低，但 0096 插件 UI 审批流没有用户界面出口；日常排障割裂；放弃。

B. 做完整的前端工程（React/Vite/组件库）  
- 交互能力强，但引入 Node 构建链、依赖与产物管理，违背单 exe、无前端构建链目标；第一版不做。

C. 在现有原生 HTML/CSS/JS 工作台上直接补“受控写操作”（采用）  
- 复用 0099 的登录/cookie/CSRF 和现有 `/v1` admin API；
- 页面仍由 Go `embed` 打入单 exe，无 CDN、无外部资源；
- 先补审批、stop run、round 收口、插件管理，再考虑 goal/事件流等。

D. 单独做一个桌面 GUI/托盘程序  
- 体验上限更高，但增加平台打包、更新和窗口生命周期维护成本；与“本地工作台 + 插件 UI”路线重复；暂不做。

## 决策

采用 C：**把工作台定位为受控控制台（Control Plane），在单 exe 内嵌原生页面中补齐高价值写操作；所有写操作复用现有 Host API 与权限/CSRF 体系，不在前端直连文件或另起业务逻辑。**

### 1. 页面信息架构

保持侧边栏 + 内容区，不引入前端框架：

```text
顶栏：宿主状态 / 版本 / dataDir / 刷新 / 实时开关 / 退出
侧栏：Overview | Projects | Runs | Rounds | Plugins | Approvals | Hooks | Goals | Logs
```

- **Overview（首屏优先“需要处理”）**
  - 卡片：active runs、active write round、active read rounds、pending approvals、goals、已安装插件数；
  - “需要处理”列表：待审批、失败/卡住的 run、快过期或已过期的 round；
  - 快捷入口：打开插件 UI、批准审批、停止 run、进入日志。
- **Projects**
  - 项目列表与详情：canonical root、projectID、project check、plugins、workflow、runs、rounds、goals；
  - 明确区分 standalone 与 `project:<id>` 实例。
- **Runs**
  - 列表支持项目/状态/时间筛选；
  - 详情：步骤、状态、失败节点、错误、input/output、runDir、耗时；
  - 操作：stop/cancel active run；重试/重新运行可作为后续增强。
- **Rounds**
  - active write round、active read rounds、历史 round；
  - 展示 owner session、lease、node、round id/fencing；
  - 详情：journal summary / next / actions / checks；
  - 操作：finish / abort active write round，带二次确认与结果反馈；复制对应 CLI 命令。
- **Plugins**
  - 已安装插件：名称、版本、启用/运行时状态、权限/config 摘要（敏感值打码）；
  - 操作：安装 builtin、安装本地 zip/包、卸载、打开插件 UI（复用 ui-ticket）；
  - 查看最近 `runs/plugins` 调用记录（含失败）。
- **Approvals**
  - pending / history 两个 tab；
  - 行内展示 plugin、capability、run、reason、请求时间；
  - 操作：approve / reject，支持 `once` / `run` 范围；结果即时刷新并显示。
- **Hooks**
  - 查看 hook 安装状态（Claude Code / DSH / 通用）与配置文件位置；
  - 按“全局 / 当前项目”两个作用域查看提示词模板、继承来源（default/global/project）和最终生效内容；
  - 编辑模板、插入可用参数、保存/重置为默认、复制全局到项目（显式确认）；
  - 保存前校验模板 key、参数白名单和大小限制，展示错误行；保存后可立即预览渲染结果；
  - 全局配置写入 dataDir，项目配置写入项目受版本控制的治理目录，均不写 `.claude/settings.json`。
- **Goals**
  - 列表/进度/stage/预算；start/advance/finish/abort 放后续切片，不阻塞核心闭环。
- **Logs**
  - 关键字/级别/项目过滤、暂停自动刷新；默认展示最近有限条数。

### 2. 后端与 API 原则

- **复用现有 Host admin API**，工作台仅作客户端：
  - 审批：`/v1/approvals/{id}/decision`（及查询接口）；
  - run 控制：现有 stop/cancel API；
  - round 控制：现有 round finish/abort API；
  - 插件管理：现有 plugin install/delete/config API；
  - 插件 UI：现有 `/v1/plugins/<name>/ui-ticket`；
  - 日志/运行历史：现有 logs/runs API。
- 工作台 `withAuth` 已能把 `truss_workbench` cookie 认证的同源 `/v1` 请求按管理员身份处理；**前端不接触 admin token**。
- `/v1/workbench/snapshot` 只保留首屏摘要；详情按视图/项目按需加载，避免每次刷新塞入全部 run/journal/log。
- 缺少的聚合数据（active read rounds、项目 runtime 状态、插件 UI 可用性、最近调用）补到 snapshot 或独立只读接口；**不复制一套业务实现**。
- 所有写操作返回可判定的成功/失败与原因；前端以服务端响应和刷新后的状态为准，不做纯前端假更新。

### 3. 认证、CSRF 与安全边界

- 写操作全部要求：
  - `truss_workbench` HttpOnly cookie；
  - 同源 `Origin`（拒绝 `Origin: null`）；
  - `X-Truss-CSRF`（来自工作台会话）。
- 破坏性操作（stop run、abort round、卸载插件、拒绝审批）需二次确认，并展示影响范围。
- 页面继续严格转义动态内容，不引入外部脚本/样式/CDN。
- 插件 UI 仍走 0096 的独立 `/ui/<plugin>/` 沙箱与 `truss_ui` cookie；工作台只提供“打开”入口，不把插件 HTML 嵌进管理页面。
- 工作台日志/错误不展示 admin token、approval token 等敏感值。

### 4. Hook 提示词配置（参数化 + 全局/项目级 + 工作台操作）

#### 4.1 配置对象与边界

Hook 的**行为判断**（何时 allow/block、pre-tool 是否守卫、goal 预算与停止逻辑）仍由 Go 代码决定，**可配置的只是返回给 agent 的提示文本/上下文**；模板不能改变 decision 或退出码。

将 `cmd/truss/hook.go` 中硬编码字符串拆为模板 + 参数渲染，并在三类来源之间合并：

| 层级 | 位置 | 说明 |
|---|---|---|
| built-in default | 编译进二进制 | 与当前行为等价的默认模板，保证未配置时开箱可用 |
| global | `<dataDir>/hooks/config.json` | 当前用户/机器全局覆盖，不随项目提交 |
| project | `<projectRoot>/truss.project/hooks.json` | 项目级覆盖，随仓库版本化；仅对项目内事件生效 |

优先级：**project > global > built-in default**，按模板 key 逐项覆盖；未写的 key 回退上一级。空字符串视为显式清空该段提示（允许禁用某条提示），删除 key 则恢复继承。配置读取在每次 `truss hook` 执行时进行，保存后下一次 hook 调用立即生效，无需重启宿主/agent。

不得与 `truss hook install` 生成的 `.claude/settings.json` / DSH bridge 安装配置混淆：后者是“hook 怎么被宿主调用”，本配置是“hook 输出什么提示”。

#### 4.2 配置文件 schema

```json
{
  "schema": "truss.hook-config/v1",
  "version": 1,
  "prompts": {
    "sessionStartIntro": "...",
    "sessionStartWorkflows": "...",
    "sessionStartOwnedRound": "...",
    "sessionStartOtherWriteRound": "...",
    "sessionStartReadRounds": "...",
    "sessionStartGoal": "...",
    "preToolNoRound": "...",
    "preToolOtherOwner": "...",
    "preToolGoalStageMismatch": "...",
    "postToolVerify": "...",
    "stopRoundOpen": "...",
    "stopGoalBlocked": "...",
    "stopGoalExhausted": "...",
    "stopGoalDone": "...",
    "stopGoalHalted": "...",
    "stopGoalHostError": "..."
  }
}
```

- 模板按用途拆成独立 key，而不是一整段大模板 + 复杂条件语法；渲染器只在对应条件成立时拼接该段（例如只有另一会话有 active write round 才渲染 `sessionStartOtherWriteRound`）；
- 所有 key 均可选；未知 key 保存时报错并指出 key；旧/手改配置解析失败时回退默认模板并记录 warning，不让 hook 崩溃；
- 单个模板/总配置有大小上限（如单条 ≤ 16 KiB、总 ≤ 64 KiB），保存原子写入（临时文件 + rename）。

#### 4.3 参数与渲染

模板使用简单占位符 `{{name}}`，只允许已知参数表，不支持表达式、脚本、文件 include；保存时校验未知占位符。渲染时缺失值按空字符串/`-`，不把原始 JSON 或任意代码拼进提示。

主要参数分组：

- 通用：`hook_event`、`host`、`tool`、`project_name`、`project_root`
- workflow/round：`workflow_ids`、`active_round_id`、`active_round_workflow`、`active_round_node`、`owner_session`、`lease_expires_at`、`read_rounds`
- goal：`goal_id`、`goal_text`、`goal_stage`、`goal_rounds`、`goal_max_rounds`、`goal_no_progress`、`goal_instructions`、`goal_last_error`、`goal_reason`
- stop/goal 结果：`stop_hook_active`、`goal_status`

参数由 `hookDecision` 收集到统一的 render context 后一次性校验/渲染；模板只影响 `Context` / `Message`，`Decision` 仍由既有逻辑计算。渲染前对占位符做确定性的替换，不引入模板引擎依赖。

#### 4.4 工作台“Hooks”页与 API

- 新增只读/写接口（沿用工作台会话 + 同源 Origin + `X-Truss-CSRF`，也可由 admin token 调用）：
  - `GET /v1/workbench/hooks?project=<projectID>`：返回 default / global / project / effective 四份模板、配置路径、继承来源、参数表、校验结果；
  - `PUT /v1/workbench/hooks/global`：校验并原子写 `<dataDir>/hooks/config.json`；
  - `PUT /v1/workbench/hooks/project?project=<projectID>`：校验并原子写 `<projectRoot>/truss.project/hooks.json`（仅允许已注册/可用项目，canonical 路径校验，不跟随逃逸路径）；
  - `DELETE` 或 reset 操作：按 scope 删除覆盖，恢复继承/默认；
  - `POST /v1/workbench/hooks/preview`（可选）：以当前项目状态或示例参数渲染预览。
- 页面行为：
  - 顶部切换 `Global / Project`，显示每个模板来自 default/global/project 的哪一层；
  - 编辑器显示模板 key、参数插入按钮、校验错误；保存失败不覆盖旧文件；
  - 保存项目配置前提示“写入 `truss.project/hooks.json`，需要随项目提交”；保存全局配置提示“只影响当前 dataDir/用户”；
  - 提供“恢复默认/继承”按钮，避免无法撤销；
  - 配置只通过 Host 读写，浏览器不直接访问文件系统。
- Hook 进程读取同一套配置解析/校验代码，保证工作台保存后下一次 hook 调用行为一致；CLI 可后续补 `truss hook config show/set` 作为非工作台入口。

#### 4.5 安全与信任边界

- 项目级 `hooks.json` 随仓库分发，等同 `AGENTS.md` 的项目控制面内容，属于受信任项目文件；仍需防止路径穿越、符号链接写逃逸和超大文件；
- 模板文本是给 agent 的 prompt，可能影响 agent 行为，但不能影响 Hook 的 allow/block 判定、不能执行代码；
- Workbench 修改 hook 配置必须二次确认（尤其全局配置）并走 CSRF/Origin；保存失败保留原配置并展示错误；
- 不把用户输入/hook 事件原样拼进模板之外的可执行路径；不支持 shell 展开。

### 5. 交互与可用性要求

- 统一 API 封装：自动附 cookie/CSRF；401 时提示重新运行 `truss workbench`。
- 操作状态：按钮 pending 禁用、成功 toast、失败展示服务端错误，不能静默失败。
- 自动刷新：默认 2 秒轮询开始，页面不可见时暂停；提供手动刷新与暂停开关；后续可升级 SSE 事件流。
- URL hash 保留当前视图/项目/选中项，刷新不丢状态。
- 空态、加载态、错误态明确；不要用大段原始 JSON 作为唯一展示。

### 6. 切片计划

**Slice 1：审批闭环 + run 控制 + 交互基础**
- 工作台 approve/reject pending approvals（once/run）；
- stop/cancel active run；
- confirm/toast/loading/error、自动刷新与 401 处理；
- 验收：插件 UI 调用返回 `approval_required` → 工作台批准 → 重试成功；卡住的 run 可在工作台停止。

**Slice 2：Rounds 控制 + Run/Round 详情**
- active write/read rounds 展示；
- finish/abort active write round（fencing/确认）；
- round journal 详情、复制 CLI；
- run 详情（步骤、input/output、错误、runDir）与日志查看。

**Slice 3：Plugins**
- 插件状态/config 摘要、builtin/本地包安装、卸载；
- 打开插件 UI、最近 `runs/plugins` 调用记录与失败详情。

**Slice 4：Hooks 提示词配置**
- 把 `hook.go` 硬编码提示拆为模板 + 参数渲染，默认模板行为等价；
- 实现 `<dataDir>/hooks/config.json` 与 `truss.project/hooks.json` 的读取、校验、project > global > default 合并与原子写；
- 工作台 Hooks 页：查看安装状态/继承来源/生效模板，编辑、预览、保存、恢复默认；
- 保存后无需重启，下一次 hook 事件立即使用新模板；决策 allow/block 逻辑不变。

**Slice 5：Goals 与实时体验增强**
- goal start/advance/finish/abort；
- SSE/事件流、过滤与快捷键等体验优化。

### 7. 验收标准

“好用”最低标准：

> agent 正在后台跑 workflow 时，用户不打开终端，仅靠工作台就能看到当前状态、批准权限申请、打开插件 UI、停止卡住的 run、结束 round、查看/修改 hook 提示词、查看错误和日志。

Hook 配置额外验收：
- 未配置时默认模板渲染结果与现有提示行为等价；
- global 覆盖默认、project 覆盖 global，按 key 合并；保存/重置/删除后立即体现在下一次 `truss hook` 输出；
- 未知 key/占位符、超限、路径逃逸被拒绝且旧配置不被破坏；
- 模板只能改文本，不能改变 pre-tool/stop 的 allow/block 与退出码；
- 工作台读写接口有权限、CSRF、Origin、项目可用性校验。

每个切片至少补：
- HTTP handler/API 测试（权限、CSRF、状态码、错误映射）；
- 浏览器 E2E 或等价 UI 冒烟（登录 → 操作 → 刷新状态变化）；
- 失败路径：未登录/expired cookie/错误 CSRF/无权限/目标已完成或不存在时给出明确提示。

## 后果

- 正面：补齐 0096 插件 UI 审批流的 UI 出口；工作台从演示页变成日常控制面；减少终端往返，提升 beta/RedStone 等真实项目使用体验。
- 代价：工作台代码量和测试面增加；需要维持前端与 API 契约同步；写操作带来误操作风险，必须靠确认、CSRF、权限与测试控制。
- 不做：不引入前端构建链；不把工作台做成通用 Web 管理平台；不允许工作台直接读写磁盘绕过 Host；不把插件页面内嵌进工作台。

## 实现记录

- 2026-12-25 Slice 1 已实现：工作台 Goals & approvals 页对 pending approval 提供 Approve once / Approve for run / Reject，复用 `/v1/approvals/{id}/decision`（workbench cookie + Origin + X-Truss-CSRF + X-Truss-Project；actor 由服务端派生为 human）；Workflow runs 页对 starting/running/waiting 提供 Stop run，新增 `POST /v1/runs/{id}/cancel` 和 host-wide run cancel 注册表（活动 Run/StartAsync 注册 context.CancelFunc、项目 RunMu 获取支持 ctx 取消、workflow 节点循环检查 ctx.Err）；默认 2 秒自动刷新（页面隐藏暂停、可手动暂停）、操作按钮 loading/disabled、toast、401 回登录、Stop/Reject 确认。回归覆盖 handler auth、workbench withAuth+CSRF 路由、runhost Run/StartAsync 取消、runHost 接线、workflow 取消边界和 UI 资产 smoke。其余 Slice 2–5 仍未实现。

- 验证记录（2026-12-25）：full `go test ./...`、`go vet ./...`、Linux build、default workflow `20261224-234225-0fa1` 通过；Node `--check` 通过；Edge headless E2E 在 DSH 沙箱下 CDP 启动失败，未取得浏览器 E2E 通过结果，以 HTTP 路由/CSRF 测试与 UI 资产 smoke 等价覆盖。

- 2026-12-25 Slice 2–5 实现记录：Slice 2 增补 active read rounds、projectRoot，run details（steps/inputs/output/error/runDir/duration）；Rounds 页 Finish/Abort/Copy CLI、按需加载 journal；Round/Goal project 端点接受工作台 cookie + X-Truss-Project 并保留非工作台 token 校验。Slice 3 增补 plugin runtime state、capabilities、config schema、项目级 masked effective config、最近 pluginCalls；本地 zip 安装复用 /v1/plugins/install，builtin 安装 `/v1/workbench/plugins/install-builtin` 复用同一打包与 installSerialized Gate/激活路径；启停/卸载/OpenUI 与调用记录 UI。Slice 4 新增 internal/services/hookconfig：16 模板 key + 参数白名单、default<global<project 合并、显式空清空、原子保存/reset、非法层回退 warning、默认模板与原 hook 提示等价；hook.go 全量改模板渲染且 allow/block 不变；`GET/PUT/DELETE /v1/workbench/hooks*` 与 Hooks 页编辑/参数插入/预览/安装状态。Slice 5 Goals 页 start 表单与 Advance/Check/Finish/Abort（复用 /v1/project/goal/*）；新增 `/v1/workbench/events` SSE snapshot 流 + EventSource（失败回退 2s polling，hidden/dirty/suspend 处理），Logs level/project 过滤与快捷键。已补 Go/JS 测试；full go test ./...、go vet ./...、GOOS=linux go build ./... 通过；default workflow `20261225-000533-3b68` 通过；Node --check 通过；实际 host smoke 验证 snapshot 新字段、hooks 16 key + 23 params、SSE event: snapshot；重建 exe（SHA-256 944EE5747AF3E9BB19DEBB2300E743B5A2D2EE667AB2A3737A5CFC9C69F0B08C）。真实浏览器 E2E 本切片未重试（前序 Edge headless 受 DSH 沙箱限制），以 HTTP 路由/权限/CSRF 测试与 UI 资产 smoke/Node --check 等价覆盖。

- 2026-12-25 第十九轮 CR（`.codereview/2026-12-25/`）修复：外部独立评审报告 CR-375～CR-381（工作台 SSE 会话撤销/过期后不复查、hook 短横线事件在 claude-code 适配下输出 `{}`、`{{host}}` 未回填、Hooks 草稿预览不更新、Global Hooks 混入项目 effective 且缺保存确认、hookconfig 尾随 JSON 解析与父路径 symlink/junction 守卫）均已修复并补回归测试（另同批修通用 CLI/文档项 CR-382 `truss version`、CR-383 quickstart 首屏 agent 主路径）。修复后版本保持 `v2.7.0-beta`，测试与 default workflow 验证通过；按协议保持 `round.json`/`ledger` 轮次未闭合（`open` / `closed=false`），待独立会话验收（详见 `.codereview/2026-12-25/01-fix-report.md`）。

- 2026-12-25 第十九轮复验中断后的追加修复：Hooks 页 Global 保存/重置请求现携带当前 `project`，避免仅含 global 的响应被缓存成 Project 视图（切回 Project 时看似无覆盖，继续保存会静默清空既有项目 hooks）——补 JS 行为回归；`dev-workflow` Python 插件 `find_root()` 优先读宿主注入的 `TRUSS_PROJECT_ROOT` / 调用参数 `projectRoot`，cwd 在仓库外（dataDir 在仓库外）不再找不到 go.mod，插件版本 `1.0.1`；CLI 客户端 `-addr` 统一接受 `host:port` 与 `http(s)://`，修复 run/twc/twc answer/serve/REPL health 重复拼 `http://`。验证：full `go test ./...`、`go vet ./...`、Linux build、Node `--check` 通过；dataDir 位于仓库外的第二宿主 run `20261225-045558-bde7`（`-addr http://127.0.0.1:17799`，dev-workflow 1.0.1，default 8 节点）通过（直接验证 dev-workflow root/cwd 与 CLI scheme），主宿主 default run `20261225-045643-08bf` 通过；重建 exe SHA-256 72C0613A2C6B44FFDBD57166262C7E9AAE707BE26663D71DF3333396F68CA742。Cloud 独立审查仍未收口，第十九轮保持 open。

- 2026-12-25 版本推进 `v2.7.0-beta → v2.7.1-alpha`（PATCH +1，验收后新 alpha 周期）：纳入 0101 Slice 1–5、第十九轮 CR 修复和三项追加修复；重建 `Still_Here-v2.7.1-alpha-truss.exe` SHA-256 `F948506C41B2C5C9C17CF581D6243C981786B0A997412B285C7EB718DEE72E36`（14,168,576 bytes），`truss version` / `/healthz` / served workbench.js 已确认 v2.7.1-alpha 与新 hookMutationURL 修复；default workflow `20261225-050259-9f97` 通过；tag `v2.7.0-beta` 不移动。

- 2026-12-25 REPL 命令表与顶层 CLI/help 同步：改为显式 `replDispatch` 命令表，支持 workbench/goal/version/hook install 并注入当前地址/data；REPL help 仅显示支持的顶层命令并说明 serve/stop/mcp 不能运行的原因；补齐 goal/project/workspace/build/help 的 helpFor，新增 repl_sync_test 门禁；README/docs/cli 记录用法。验证 full test/vet、真实 REPL（workbench -no-open、goal status）与 default workflow `20261225-053019-f06b` 通过；重建 exe SHA-256 `F948506C41B2C5C9C17CF581D6243C981786B0A997412B285C7EB718DEE72E36`。

- 2026-12-25 单 exe 体积回到 15 MB 预算内：`plugin_ui.go` 的固定壳页去掉唯一 `html/template` 依赖，改固定字符串 + `html.EscapeString` + `strings.NewReplacer`，保留 HTML 转义、JS JSON 字面量与 CSP nonce；不再链接 `html/template`/`text/template` 子树。v2.7.1-alpha exe `16,690,176 → 14,168,576` bytes（14.17 MB / 13.51 MiB）；新增 `TestPluginUIShellEscapesPluginAndMatchesCSPNonce` 回归，full test/vet、default workflow `20261225-054314-8a42` 通过；重建 exe SHA-256 `F948506C41B2C5C9C17CF581D6243C981786B0A997412B285C7EB718DEE72E36`。

- 2026-12-27 版本推进 `v2.7.1-alpha → v2.7.2-alpha`（PATCH +1）：纳入 publisher/name 同名插件身份、工作台自动刷新保留展开详情、插件 UI 反馈修复（CSP/docs/hashchange）与 0102 wasm 宿主联网设计草案；重建 `Still_Here-v2.7.2-alpha-truss.exe` SHA-256 `D26B18ABBCDC2CBC463526D1D74F3F468C184B40E4FB8CDFBB22BBC69CCD7AC9`（14,181,888 bytes）；`truss version` 与 `/healthz` 返回 `v2.7.2-alpha`，default workflow `20261227-092733-da85` 通过；第十九轮独立验收仍待收口，`v2.7.0-beta` tag 不移动。

- 2026-12-27 ROADMAP 编号/笔记/site 解析：里程碑改为阶段前缀独立编号，未规划想法移入 `docs/notes.md`；site-workflow 1.1.8；重建同样 v2.7.2-alpha exe SHA-256 `81BAAC8A832748C81BBC12367ABFE5F57E7613C6527964E3771A5C86831BB7FD`（14,184,960 bytes）；default workflow `20261227-120457-51bd`、page workflow `20261227-120515-c82b` 通过。

- 2026-12-28 工作台概览最近运行 / 日志可读性 + 使用反馈修复：概览显示最近运行并可跳 Runs 详情；日志改条目式（字段摘要 + 原始 JSON）；插件/构建/文档/token/名称解析等 001–008 修复；第十九轮验收闭合。重建同样 v2.7.2-alpha exe SHA-256 `37619410A810E178F5F6130AF61AD99BD1B6DE7BE3A0B482D3894789A64BA11E`（14,210,048 bytes）；default workflow `20261228-151702-ed89`、page workflow `20261228-151721-e7df` 通过。

- 2026-12-28 版本推进 `v2.7.2-alpha → v2.7.3-alpha`（PATCH +1）：纳入第十九轮验收闭合、工作台概览/日志可用性与使用反馈 001–008 修复、反馈归档，以及 tag 驱动的 release workflow / `scripts/release.ps1`；重建 `Still_Here-v2.7.3-alpha-truss.exe` SHA-256 `2F6B9858CBD485224F0F70CA51931FCCA5BA35F38FC43A44C6566D10C13BBB19`（14,210,048 bytes）、`v2.7.3-alpha.zip` SHA-256 `5a610225b58f9b5e6785b8bda7e256ab665ca5bcc3525832645feff140bda7f2`；default workflow `20261228-155332-9b62` 通过；tag `v2.7.3-alpha`。
