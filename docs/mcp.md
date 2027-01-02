# MCP 治理面与写工具

> 对应版本：v2.7.12-alpha（最后核对 2027-01-02）

`truss mcp` 以 stdio 运行 MCP（JSON-RPC 2.0）。默认只暴露只读治理工具与 round 检查点写；检查点之外的具名写操作需要显式加 `-allow-write`，并且通过运行中的 Truss 宿主 HTTP 执行（读取 `-data` 下 `admin.token`；未显式传 `-addr` 时先读 `<data>/truss.addr`，否则回退 `127.0.0.1:7777`）。除工具外，MCP 还通过 `resources/list` / `resources/read` 按需提供内嵌的 docs/指南/规则，见下方 Resources 一节。

```bash
truss mcp -data .truss -addr 127.0.0.1:7777 -allow-write
```

## 工具

`tools/list` 的真实定义来自 `internal/adapters/mcp/tools.go` 的 `toolDefinitions(false|true)`：默认 15 个，`-allow-write` 再追加 14 个（共 29 个）。下面两张表与代码由 `internal/adapters/mcp/docs_sync_test.go` 同步校验：默认表必须等于 `toolDefinitions(false)`，追加表必须等于 `toolDefinitions(true)` 减去默认表。

### 默认（只读 + 检查点）

| 工具 | 读写 | 作用 |
|---|---|---|
| `project_check` | 只读 | 对 TWC 项目做确定性检查（project check）；`dir` 为空时从当前目录向上找 `truss.project/` |
| `check` | 只读 | 把一批插件清单交给 TrussGate 校验（与 `POST /v1/check` 同一套规则） |
| `repair` | 只读（dry-run） | 计算带预算的修复计划并返回修复后的清单供审阅；不写回任何项目文件 |
| `status` | 只读 | 返回数据目录的离线状态快照（已安装插件记录）；不查询运行中的宿主进程 |
| `twc_context` | 只读 | 返回 workflow 节点的最小 context pack（brief/acceptance/upstream/nodeSpec），不创建 round；`workflow` 省略时仅在唯一 workflow 时自动选择 |
| `round_start` | 写（检查点） | 开始一轮 M30 检查点：write round 占项目写锁且唯一；read round 存独立只读记录、不占写锁、不授权编辑、30 分钟过期 |
| `round_finish` | 写（检查点） | 结束当前 M30 round：校验 round id/fencingToken/stateVersion，跑 `project.CheckProjectDir` 门禁，写 handoff 并递增 stateVersion |
| `round_state` | 只读（经宿主 HTTP） | 读取项目的 round 检查点状态（stateVersion / round / last） |
| `round_journal` | 只读（经宿主 HTTP） | 读取 RoundJournal（`truss.round-journal/v1`，decisions/actions/runIds/artifacts） |
| `round_renew` | 写（检查点） | 续租当前 round 的 lease（round id + fencingToken，延长 1 小时） |
| `goal_status` | 只读（经宿主 HTTP） | 读取项目当前 goal 状态（Host 持有；无 active goal 返回 `active:false`） |
| `goal_context` | 只读（经宿主 HTTP） | 读取当前 goal/stage 的上下文（目标、当前阶段、验收节点、预算用量） |
| `plugin_list` | 只读（宿主优先，离线回退） | 列出已安装插件的 `id`/`plugin`/`version`/`nodeId`、运行状态与工具名+简述；宿主可达时含实时状态，宿主不可达/无 admin.token 时回退离线注册表（`status.state:"unknown"`） |
| `plugin_describe` | 只读（宿主优先，离线回退） | 按 `plugin`（或 `id`）选择器返回单个插件的身份、运行状态与每个工具的 `description`/`inputSchema`/`outputSchema`/`capabilities`，供 `plugin_call` 选择插件和构造参数 |
| `logs` | 只读 | 返回最近一个日志会话的事件（`events.jsonl` 末尾 N 条） |

`round_start` / `round_finish` / `round_renew` 经宿主 HTTP + 项目令牌操作宿主 dataDir 的 `projects/<projectID>/rounds.json` 生命周期索引与 `rounds/<roundId>.json` RoundJournal，lease 也在该状态中；`access=read` 的只读 round 记录在同目录 `read_rounds.json`（不占写锁、不写 rounds.json/journal）。`round_state` / `round_journal` / `goal_status` / `goal_context` 同样经宿主 HTTP 读取。

### `-allow-write` 追加（具名写操作）

| 工具 | 读写 | 作用 |
|---|---|---|
| `workflow_run` | 写 | 非阻塞启动项目 workflow（`POST /v1/project/run/async`），返回 runId/当前状态；active round 内需传 `roundId`/`fencing`，且本次 workflow 必须与 active round 的 workflow 一致 |
| `run_list` | 读 | 查询宿主运行历史（`GET /v1/runs`） |
| `run_get` | 读 | 查询单个 run 状态 / `pendingDecision`（`GET /v1/runs/{id}`） |
| `run_answer` | 写 | 回答等待中的 workflow decision 节点（`POST /v1/runs/{id}/answer`）：`{run（或 id）, node, answer}`；`answer` 必须非空（空/纯空白返回 400，不消费作答机会） |
| `twc_plan` | 读/写 | 调用 TWC planner（`POST /v1/twc/plan`）；`apply=true` 才写回项目 |
| `twc_apply` | 写 | 同 `twc_plan` 并强制 `apply=true`（候选校验通过后写回项目） |
| `plugin_install` | 写 | 安装本地 python/exec/wasm 插件 zip（`POST /v1/plugins/install`）：`{path}` |
| `plugin_uninstall` | 写 | 卸载插件（`DELETE /v1/plugins/{id}`） |
| `plugin_open` | 写 | 按需打开插件及硬依赖闭包 |
| `plugin_call` | 写 | standalone 插件直调（无项目/无 round；管理员 `POST /v1/plugins/call`）：`{plugin, tool, input}`，返回 plugin/version/data。`plugin` 接受 `publisher/name` 或 `name`（可带 `@version`），不接受安装记录 UUID；属于 `-allow-write`，不在默认工具里 |
| `plugin_close` | 写 | 关闭插件（含依赖它的运行中插件） |
| `approval_list` | 读 | 列出运行时权限审批（默认全部；`status=pending` 过滤，`project` 可选项目目录） |
| `approval_answer` | 写 | 审批一个 pending 权限申请（`POST /v1/approvals/{id}/decision`）：`{id, decision:"approve" 或 "deny", scope:"once" 或 "run", reason?, project?}`；MCP 通道 actor 自动是 `agent`，不能批准 human-only 请求（`by` 不再接受） |
| `goal_action` | 写 | Goal Host API（start/status/context/next/check/finish/abort），`payload` 为完整 JSON 参数（`dir` 由 MCP cwd 解析） |

`-allow-write` 列表里的读工具（`run_list` / `run_get` / `approval_list`）也只在显式授权后出现；未加 `-allow-write` 时它们既不在 `tools/list` 中，也不可调用。所有追加工具都是具名操作，不提供任意文件写或 shell。

### 插件发现与调用（016）

`plugin_list` 与 `plugin_describe` 是默认只读工具，不需要 `-allow-write`；它们让模型不用猜工具名、不用翻插件源码就能知道每个插件有哪些工具、参数怎么填：

- **在线优先**：先经宿主 `GET /v1/plugins` 与 `GET /v1/plugins/describe?plugin=<selector>` 读取，返回里 `source:"host"`，并带上调度器实时状态（`running` / `pending` / `failed` / `stopped` 及 `layer`/`error`/`note`）。
- **离线回退**：宿主不可达或读不到 `admin.token` 时，从 `<data>/index.json` 的已安装记录（`registry.ListReadOnly`，不写文件）构造同样的清单/详情，返回 `source:"offline"`、`hostError`、`dataDir` 与 `note`；运行状态此时是 `status.state:"unknown"`，但工具的 `description` / `inputSchema` / `outputSchema` 仍来自已安装 manifest。
- **选择器**：`plugin_describe`（以及 HTTP `/v1/plugins/describe?plugin=...`、CLI `truss plugin describe`）接受安装记录 `id`、`publisher/name`、`name`（唯一短名）或 `name@version`；短名命中多条记录时报歧义并列出候选。`plugin_call` 的 `plugin` 参数使用 `publisher/name` 或 `name`（可带 `@version`），可直接使用 `plugin_list` 条目里的 `plugin` 字段；需要锁定版本时传 `nodeId`（`publisher/name@version`）或 `plugin@version`。
- **列表/详情字段**：`plugin_list` 每个条目含 `id`、`name`、`publisher`、`plugin`、`version`、`nodeId`、`mode`、`hash`、`installedAt`、`status` 与 `tools:[{name,description}]`；`plugin_describe` 的 `plugin.tools` 额外含完整 `inputSchema`、`outputSchema`、`capabilities`。`__truss_event` 等保留工具不会出现在可调用工具列表里。
- **与 CLI/HTTP 对齐**：同一份数据也由 `GET /v1/plugins`、`GET /v1/plugins/describe?plugin=...`、`GET /v1/plugins/{id}/describe` 暴露；CLI 对应 `truss plugin list` 与 `truss plugin describe <selector>`。三端共用 `internal/services/plugincatalog/catalog.go` 的字段与选择语义。

典型流程：先 `plugin_list`（或 `plugin_describe`）拿 `plugin` 与工具 `inputSchema` → 构造 `input` → `plugin_call`（需要 `-allow-write`）→ 从返回的 `plugin/version/data` 读取结果；需要非 standalone 项目上下文时改用 workflow 或插件 UI/项目工具。

## Resources

MCP `initialize` 声明 `resources` 能力；客户端通过 `resources/list` 发现资源，用 `resources/read`（参数 `{uri}`）按需读取，避免把整本手册塞进上下文。所有资源返回 `text/markdown`，内容来自内嵌的 `docs/*.md`；读取不存在的 URI 会返回明确错误。

### 固定的 `truss://` 资源

| URI | 内容 |
|---|---|
| `truss://schema/twc` | TWC L1 schema（`docs/twc-schemas.md`）：project / workspace / workflow 契约与 P-*/W-* 规则 |
| `truss://schema/plugin-manifest` | 插件 manifest schema（`docs/manifest.md`）：plugin.json 字段与 M-* 规则 |
| `truss://guide/plugin` | 写插件指南（manifest + SDK 能力） |
| `truss://guide/plugin-ui` | 插件 Web UI 指南：静态资源、ticket/cookie、postMessage bridge 与 CSP |
| `truss://guide/workbench` | 工作台指南：登录、快照、控制操作、SSE 与自动刷新 |
| `truss://guide/workflow` | workflow 指南：workflow JSON、decision 节点与检查点 |
| `truss://guide/quickstart` | Quickstart：单 exe 开始项目 |
| `truss://guide/agent-hooks` | Agent hooks 指南：hook 与 decision 交互 |
| `truss://guide/dsh-plugin` | DSH 插件 / bundle 编写、安装与排查（含 Truss 的 hook 与 MCP bundle） |
| `truss://guide/cli` | CLI 与 HTTP 端点对照 |
| `truss://guide/mcp` | 本指南：MCP 工具、写工具边界与文档资源入口 |
| `truss://guide/architecture` | 架构、包结构与边界 |
| `truss://guide/templates` | project init 模板接口 |
| `truss://guide/notes` | 随笔：临时、尚未规划的想法池（不承诺路线） |

### 通用文档入口 `truss://doc/<topic>`

`truss://doc/<topic>` 覆盖 `contractdocs.Topics()` 的全部专题，`resources/list` 会把每个 `truss://doc/<id>` 连同 contractdocs 的描述一并列出，客户端无需硬编码即可发现。topic 列表：

- `truss://doc/plugin` — 写插件：manifest、SDK 能力与入口
- `truss://doc/plugin-ui` — 插件 Web UI：静态资源、ticket/cookie、postMessage bridge 与 CSP
- `truss://doc/workbench` — 本地工作台：登录、快照、控制操作、SSE 与自动刷新
- `truss://doc/notes` — 随笔：临时、尚未规划的想法池（不承诺路线）
- `truss://doc/workflow` — workflow / project / workspace schema 与 decision 字段
- `truss://doc/schema` — TWC L1 schema（project / workspace / workflow）
- `truss://doc/quickstart` — 单 exe 开始项目（CLI / agent / template）
- `truss://doc/agent-hooks` — agent hook 与 workflow decision 交互
- `truss://doc/dsh-plugin` — DSH 插件 / bundle 编写、安装与排查（含 Truss 两个 bundle）
- `truss://doc/mcp` — MCP 治理面与写工具（即本文件）
- `truss://doc/cli` — CLI 与 HTTP 对照
- `truss://doc/templates` — project init 模板接口
- `truss://doc/architecture` — 架构、包结构与边界
- `truss://doc/modes` — 开发模式：framework/embedded/governance、architecture.json 与决策/CR 门禁

读取未知 topic 会返回明确错误并列出可用 topic。`truss://doc/<topic>` 与 `truss docs <topic>` 共用 `contractdocs.ReadTopic`，内容一致；`truss docs`（不带 topic）列出全部专题，`truss explain <RULE-ID>` 等价于规则查询。

### 规则查询

`truss://rule/<RULE-ID>`（如 `truss://rule/P-026`、`truss://rule/M-000`）返回 docs 中匹配该规则编号的表格行与来源，等价于 `truss explain <RULE-ID>`。规则编号格式不合法或文档中不存在时返回错误。规则按编号动态解析，不在 `resources/list` 中逐条枚举；`resources/list` 列出上面的固定资源和全部 `truss://doc/<topic>`。

## DSH 按会话挂载

DSH profile 可以安装 `truss-session-router` bundle，让每个 Agent 会话使用对应 Truss 实例的 MCP：router 在 `agent/created`（以及激活时对现有 Agent）按会话 cwd 查找实例注册表或 `hook.json`，再以 `serverName: truss` 挂载 `truss mcp -data <dataDir> [-allow-write]`。不传 `-addr`，所以 MCP server 从 `<dataDir>/truss.addr` 解析宿主地址；每个 Agent 的 `serverName` 在各自 scope 内独立，Truss 与 Bot-Lienis 会话互不冲突。没有匹配路由的会话不会得到 Truss MCP；`mcp.enabled=false` 也会跳过。启用 router 前需停用旧的、固定指向单个实例的全局 `truss-mcp` row。安装、实例注册表与 `hook.json` 见 [docs/agent-hooks.md](agent-hooks.md)。

## 边界

- 未启动宿主 / 没有 `admin.token` 时，写工具返回清晰错误；
- `workflow_run` 走异步端点，返回预分配 runId 与当前状态（`starting` / `running` / `waiting` / `succeeded` / `failed` / `succeeded_with_skips`；后者是 `onFailure: skip` 节点失败的部分成功终态，不算干净成功）。若启动等待窗口超时，仍返回同一个 `runId` 且 `status=starting`：用 `run_get` 轮询它，**不要因超时重试 workflow_run**（重试会新建 run）。遇到 `decision` 节点后用另一个 MCP 客户端、CLI（`truss twc answer`）或直接 `POST /v1/runs/{id}/answer` 回答（answer 不能为空/纯空白）；
- resources 只读取内嵌 `docs/*.md` 与规则表，不按 URI 读取任意文件路径，也不提供 shell；
- `plugin_list` / `plugin_describe` 在宿主不可达时只读 `<data>/index.json` 与内嵌 manifest，不启动插件、不修改注册表；`plugin_call` 仍只属于 `-allow-write`；
- MCP 只做工具层，不托管会话、不自己开子 agent；`truss hook` 负责把 agent 引到 Truss workflow。
