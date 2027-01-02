# CLI ↔ HTTP API 对照

> 对应版本：v2.7.12-alpha（最后核对 2027-01-02）

宿主的运行期命令通过 `-addr` + `-data` 下 `admin.token` 调用；**未显式传 `-addr` 时，先读取 `<data>/truss.addr`**（宿主启动时写入的实际监听地址），文件不存在或为空才回退 `127.0.0.1:7777`。显式 `-addr` 永远优先；客户端 `-addr` 同时接受 `host:port` 与 `http://` / `https://` 前缀（统一归一化，不会重复拼 scheme）；若连不上，报错会提示检查 `-addr` 与 `<data>/truss.addr`。`serve` / 无子命令的宿主监听地址默认仍是 `127.0.0.1:7777`（可用 `-addr` 改）。离线校验/检查点命令直接读文件，不走 HTTP。

项目相关命令（`twc` / `run` / `approval` 等）优先读 `<data>/projects/<id>/project.token`；若 token 缺失、陈旧或因数据目录/沙箱权限无法读写，CLI 会向宿主重新 ensure。若宿主已签发 token 但本地落盘失败，CLI 会给出权限警告并**使用本次签发的内存 token 继续**（后续调用重新 ensure）——这类 `Access is denied` 是环境权限问题，不是项目不存在。Truss 启动时会预检并尽量自保自有 dataDir；低权限令牌无法自修 ACL 时，请改用普通终端启动宿主或把 `-data`/`TRUSS_DATA` 指向可写目录（宿主与 CLI 用同一个值），Windows 可用 `icacls` 检查。

`truss version`（或 `truss --version` / `truss -version`）离线打印版本号（构建时 `-ldflags "-X main.version=..."` 注入，源码直接 `go build` 默认为 `dev`）并 `exit 0`，不启动宿主、不监听端口、不创建 dataDir、不读取项目；不支持 `-v`（避免与 verbose 冲突）。`truss help version` 查看说明。

`truss workbench [-no-open]` 与 `truss plugin ui <plugin> [-no-open]` 仍是 ticket 快捷方式：分别读本地 admin token 申请一次性 60 秒 ticket，打开 `/workbench/#ticket=...` 或插件 UI `/ui/<name>/#ticket=...`（换取 `truss_workbench` / `truss_ui` cookie），自动完成登录、兼容严格模式与旧脚本。本机回环访问默认免登录：直接打开 `/workbench/` 或 `/ui/<name>/` 即可，不必先运行它们，也不需要 ticket。宿主默认本机免登录（回环直连、Host 在白名单、无代理转发头且浏览器同源信号通过时直接进入 `/workbench/` 与 `/ui/<name>/`，无需 ticket）；`truss serve -require-local-auth`（默认 `false`，`-daemon` 透传）或顶层 `truss -require-local-auth` 强制所有访问登录；非本机 Host/RemoteAddr、带 `Forwarded` / `X-Forwarded-*` / `X-Real-IP` / `X-Client-IP` / `CF-Connecting-IP` / `True-Client-IP` / `X-Original-*` / `X-Rewrite-URL` / `Via` 等代理转发头（出现即拒绝，空值也算），或浏览器同源信号不通过（`Sec-Fetch-Site` 为 `cross-site`/`same-site` 等；`Origin` 非同源或为 `null`）的请求不会自动登录。经本机反向代理、SSH 隧道或端口转发访问时必须显式开启 `-require-local-auth`：代理若改写 Host 且不附加转发头，服务端无法与普通本机直连区分。本机模式仍要求写请求同源 `Origin` + `X-Truss-CSRF` 与 HttpOnly + SameSite=Strict cookie，插件 iframe 仍保持 sandbox，admin token 不暴露给页面；本机上的任意程序/扩展可以访问工作台，这是明确的便利性取舍。详见 [docs/workbench.md](workbench.md) 与 [docs/plugin-ui.md](plugin-ui.md)。

workflow 定义可带可选 `description` 用途说明（仓库与内置 workflow 已填，工作台 Workflow 页展示；缺失时显示未填写提示）；`truss workflow list` 仍只输出每行一个 id，不因该字段改变。详见 [docs/workbench.md](workbench.md)。

开发模式（0116）：`developmentMode` 支持 `framework` / `embedded` / `governance`（缺省按 governance）。`truss quickstart --mode <mode>`、`truss new project --mode <mode>`、`truss project init -mode <mode>` 与 `truss project mode <mode> [目录]` 写入模式并维护 AGENTS 托管块；`truss project check` 校验 `MODE-001/002/003` 与 `ARCH-*`；framework default workflow 的 `decision-gate`/`review-gate` 强制决策记录与大改独立 CR。完整说明见 [docs/development-modes.md](development-modes.md)。

不带子命令启动前台宿主时会进入 `truss>` REPL。REPL 与顶层 CLI 共用命令表：直接输入 `status`、`run ...`、`plugin ...`、`workflow ...`、`instance ...`、`goal ...`、`workbench ...`、`hook install ...`、`version` 等（不要写 `truss` 前缀）；`help` 只列出 REPL 实际可用的命令，并单独注明 `serve` / `stop` / `mcp` 等必须在 REPL 外运行及原因。`pwd`、`project use <目录>`、`quit` / `exit` 是 REPL 专用命令；运行期 `hook` 事件模式需要独立 stdio。新增顶层命令时要同时同步 REPL 命令表、help 和 `repl_sync_test.go`。

| HTTP | CLI |
|---|---|
| `GET /healthz` + `GET /v1/plugins/status` | `truss status`（`-json`） |
| `GET /v1/plugins` | `truss plugin list`（已含每项的 `plugin`/`nodeId`/`status` 与 `tools:[{name,description}]` 摘要；`plugin` = `publisher/name` 或 `name`） |
| `GET /v1/plugins/describe?plugin=<selector>` / `GET /v1/plugins/{id}/describe` | `truss plugin describe <id\|publisher/name\|name\|name@version>`（返回身份、运行状态与每个工具的 `description`/`inputSchema`/`outputSchema`/`capabilities`） |
| `GET /v1/plugins/{id}/manifest` | `truss plugin manifest <id>` |
| `POST /v1/plugins/install` | `truss plugin install [--replace] <zip\|目录>...`（目录展开 `*.zip`；`--replace` 允许同 publisher/name@version 先卸载再重装，默认 M-016 提示升版本） |
| `POST /v1/plugins/call` | `truss plugin call <plugin[@version]> <tool> [--input key=value ...] [--inputs-file <json>]`（standalone；与 MCP `plugin_call` 同端点/同选择器，不需要 `root`） |
| `DELETE /v1/plugins/{id}` | `truss plugin uninstall <id\|publisher/name\|唯一短名>`（CLI 经 `/v1/plugins` 解析到 UUID；也支持 `name@version`） |
| `POST /v1/plugins/{id}/open` / `close` | `truss plugin open <id\|publisher/name\|唯一短名>` / `truss plugin close ...`（同样支持 `name@version`） |
| `GET /v1/logs` | `truss logs [-lines N] [-json]` |
| `POST /v1/check` | `truss check [manifest.json...]`（省略文件从 stdin 读） |
| `POST /v1/repair` | `truss repair [-budget N] [manifest.json...]` |
| `POST /v1/project/run` | `truss run [-workflow id] [--input key=value ...] [--inputs-file <json>] [-project 目录] [目录]` |
| `POST /v1/project/run/async` | MCP `workflow_run` / `truss api`：返回预分配 runId 与状态；启动超过等待窗口仍成功返回该 `runId` + `status:"starting"`，用 `GET /v1/runs/{id}` 轮询，勿重试新建 run |
| `GET /v1/runs` / `GET /v1/runs/{id}` | `truss run list` / `truss run get <run-id>` |
| `POST /v1/runs/{id}/answer` | `truss twc answer -run <id> -node <id> -answer <文本>` |
| `POST /v1/twc/plan` | `truss twc plan ...` |
| `GET /v1/admin/projects` | `truss project list [-json] [-addr 地址] [-data 目录]`（在线含 runtime/active；宿主不可达时离线扫描 `<data>/projects`） |
| `DELETE /v1/admin/projects/{id}` | `truss project remove <project-id\|项目根目录\|project:<id>> [-addr 地址] [-data 目录]`（只注销注册，不删源码；有活动 run 时 409） |
| `POST /v1/admin/projects/ensure` | 宿主级签发/重建 project token（CLI 的项目命令按需自动调用，一般无需手工） |
| `POST /v1/permissions/request` | 插件 SDK `RequestPermission` / `request_permission`（插件令牌；无 CLI 申请入口） |
| `GET /v1/approvals`、`GET /v1/approvals/{id}`、`POST /v1/approvals/{id}/decision` | `truss approval list|show|approve|deny`（`-scope once|run -by human|agent -project 目录`）；服务端按凭据派生 actor：admin/project token 默认 agent，人类需在终端提供 `TRUSS_APPROVAL_TOKEN`（<data>/approval.token） |
| 无子命令 / `truss serve` | 启动宿主；终端默认进入 `truss> ` REPL（`-repl=false` 关闭）；默认本机免登录，`truss serve -require-local-auth` 或顶层 `truss -require-local-auth` 强制工作台/插件 UI 登录（`truss serve` 默认 `false`，`-daemon` 透传该开关）；前台与 `truss serve -daemon`（日志 `<data>/truss.log`）就绪后都会写 `<data>/truss.pid` 与 `<data>/truss.addr`，`truss stop` / `truss serve -stop` 停止；前台也可 Ctrl+C |
| `POST /v1/admin/stop` | `truss stop [-data 目录]`（body `{"pid":<pid>}`，`X-Truss-Token: admin.token`）；也可 `truss api POST /v1/admin/stop -body '{"pid":<pid>}'` |
| `POST /v1/build` | `truss build ...`（本地构建；需要宿主内构建时用 `truss api POST /v1/build -body @req.json`） |
| `POST /v1/capability` / `/v1/plugin/call` / `/v1/bus/publish` / `/v1/bus/subscribe` | `truss api` 通用客户端（插件令牌用 `-token` 或 `-header`） |

`truss api` 用法：

**M34 多项目：** 数据目录默认是 exe 同级 `.truss`（`-data` / `TRUSS_DATA` 覆盖）；一个全局宿主按 `truss run [--project <dir>]` 的项目上下文加载 `project.json` 的插件版本、permissions、approvals。CLI 自动使用 `<data>/projects/<id>/project.token`（也接受 admin token）；审批命令支持 `-project`，REPL 用 `project use <dir>` 切换会话当前项目。M35 起每个项目有独立 runtime（scheduler/host/tokens/approvals），不同项目 workflow（含插件）可并发；同一项目内 run 仍串行。

```bash
truss api [-addr 地址] [-data 目录] [-token 插件令牌] [-body '<json>' | @file] [-header 'K: V']... METHOD PATH
# 例：插件/能力端点需要插件令牌（host 的 -insecure 模式可用管理员令牌）
truss api -token <plugin-token> -body '{"topic":"t","data":{}}' POST /v1/bus/publish
truss api POST /v1/build -body @build-request.json
```

## 插件发现与调用（`truss plugin list` / `describe` / `call`，016/0089）

- `truss plugin list [-addr 地址] [-data 目录]` 调 `GET /v1/plugins`：每项含 `id`（安装记录 UUID）、`name`、`publisher`、`plugin`（`publisher/name` 或 `name`）、`version`、`nodeId`（`plugin@version`）、`mode`、`hash`、`installedAt`、`status:{state,layer,error?,note?}` 与 `tools:[{name,description}]`。工具摘要不内嵌 schema，列表保持轻量。
- `truss plugin describe <selector> [-addr 地址] [-data 目录]` 调 `GET /v1/plugins/describe?plugin=<selector>`（也支持按 UUID 的路径形式 `GET /v1/plugins/{id}/describe`）：返回 `{"plugin":{...}}`，其中 `plugin.tools` 额外带完整 `inputSchema`、`outputSchema`、`capabilities`，可直接用于构造 `truss plugin call` 或 MCP `plugin_call` 的 `input`。
- **选择器**：安装记录 `id`、`publisher/name`、`name`（唯一短名）或 `name@version`；短名命中多条记录时返回 `400` 并列出候选。`plugin call` / MCP `plugin_call` 的 `plugin` 参数接受 `publisher/name`、`name` 或带 `@version` 的写法（也可直接用列表里的 `nodeId`），但不接受安装记录 UUID——先 `describe` 或用列表里的 `plugin` 字段。
- `truss plugin new [-force] [-name 名称] [-publisher 发布者] [-version 版本] <目录>`：离线生成最小可运行 Python 插件骨架（`plugin.json` / `plugin.py` / `test_plugin.py` / `README.md`）；默认从目录名清洗名称、版本 `0.1.0`，生成前调用 `build.Assemble` + manifest 规则自检；`test_plugin.py` 用标准库 unittest + stub SDK 覆盖 echo 成功与参数错误路径。目录非空默认拒绝，`-force` 仅覆盖这 4 个文件；目标目录或其祖先、目标文件为符号链接/junction 时拒绝写入。不访问宿主。
- **状态与离线**：`status` 来自宿主调度器（`running`/`pending`/`failed`/`stopped` + `layer`/`error`/`note`）；`pending` 的 `note` 说明“等待首次打开（按需启动）”。MCP 的 `plugin_list`/`plugin_describe` 优先走同一组 HTTP 端点，宿主不可达或缺少 `admin.token` 时回退离线 `registry.ListReadOnly`（`status.state:"unknown"`、`source:"offline"`，工具 schema 仍来自已安装 manifest），不启动插件、不写注册表。CLI 的 `plugin list/describe` 需要宿主可达；旧宿主没有 describe 路由会返回 404，请换用匹配版本的 exe。
- **工具范围**：`__truss_event` 等保留工具不会出现在 `tools` 中；`plugin_call` 仍是 `-allow-write` 的写工具，默认只读的 `plugin_list`/`plugin_describe` 不需要 `-allow-write`。

```bash
truss plugin list
truss plugin describe lienis-memory
truss plugin describe github.com/timeooout/lienis-memory@0.1.0
truss plugin describe 018f4c2a-7b3e-7c9a-9f21-3d5e8a6b0c11
truss plugin call github.com/timeooout/lienis-memory@0.1.0 recall --input 'query=小窝'
```

## 项目注册管理（`truss project list` / `remove`）

- 项目注册 = `<data>/projects/<id>/{root.txt,project.token}`（`id` 为规范化 `truss.project` 路径 sha256 前 16 位 hex）。注册与 rounds/runs/插件数据、项目源码/工作区分开存放。
- `truss project list [-json] [-addr 地址] [-data 目录]`：能读到 `<data>/admin.token` 且 `GET /v1/admin/projects` 成功时优先走 admin API（含运行态）；宿主不可达或旧宿主无该路由（404）时离线扫描 `<data>/projects` 并在 stderr 提示。`-json` 输出 `{"projects":[...]}`，在线/离线字段一致。

  ```bash
  truss project list
  truss project list -json
  ```

  每项稳定字段：`id`、`root`、`pjDir`、`registered`（磁盘有注册文件）、`hasToken`（有非空 `project.token`）、`inMemory`（当前宿主已加载上下文/token）、`runtime`（项目 runtime 已缓存）、`active`（有活动/启动中 run，此时注销会被 409 拒绝）、`activeRuns`（活动/排队 run 数）。列表不返回 token 明文。
- `truss project remove <project-id | 项目根目录 | project:<id>> [-addr 地址] [-data 目录]`：宿主可达时调用 `DELETE /v1/admin/projects/{id}`；仅连接失败（或未配置 `admin.token` 且同一 `<data>` 的宿主未运行）才离线删除注册文件并提示。**只注销注册**：删除 `<data>/projects/<id>/root.txt` 与 `project.token`（目录为空才删目录），保留 rounds/runs/插件数据，**绝不删除项目源码或工作区**。有活动 run（含排队/starting 占位）时宿主返回 `409`，等待结束或取消后再注销；成功后宿主同步使内存注册表与项目 token 失效并停止空闲 runtime。未知/已注销项目返回 `404`。

  ```bash
  truss project remove 0123456789abcdef
  truss project remove D:\work\project-a
  truss project remove project:0123456789abcdef
  # 等价 admin API（自动读取 admin.token）：
  truss api GET /v1/admin/projects
  truss api DELETE /v1/admin/projects/0123456789abcdef
  ```

  `GET /v1/admin/projects` 与 `DELETE /v1/admin/projects/{id}` 仅接受 admin token（`X-Truss-Token: <data>/admin.token`）；无 token 或 project token 返回 `403`。`DELETE` 成功返回 `{"ok":true,"project":{...}}`（`registered/hasToken/inMemory/runtime/active` 为注销后的状态）；错误码：`400`（id 非法）、`404`（未注册/已注销）、`409`（有活动 run）。

## 开发模式与项目脚手架（`truss quickstart` / `project init` / `project mode`）

- `truss quickstart [--mode governance|embedded|framework] [目录]` / `truss new project --mode ...`：新项目写入 `project.json#developmentMode`（默认 governance），生成 `base + 模式 overlay` 的 AGENTS 托管块；framework 额外生成 `truss.project/architecture.json` 预设和含 `arch-check` / `plugin-check` / `records-validate` / `index-check` / `decision-gate` / `review-gate` 的 default workflow；embedded 额外生成 `truss.project/embed.json` 预设和含 `mode-boundary` 的 default workflow；governance 的 default workflow 含 `project-check` + `mode-boundary`（开启 `governance.forbidTrussRuntime` 时 GOV-002 才真正执行）。`--agents <文件>` 仍原样复制自定义 AGENTS（不追加托管块），与 `--mode` 可同时使用。
- `truss project init [-mode <mode>] ...`：不传 `-mode` 保持原行为；传了才写 mode、确保根 AGENTS 托管块，framework 同时补 architecture.json 与 default workflow 门禁节点，embedded 同时补 embed.json 与 mode-boundary 节点，governance 同时补 mode-boundary 节点（保留模板节点/inputs/description）。
- `truss project mode <mode> [目录]`：更新 `project.json#developmentMode` 与 AGENTS 托管块（块外内容保留）；framework 缺 architecture.json、embedded 缺 embed.json 时写预设；不静默重写已有 workflow，打印需补的节点、架构/嵌入配置与 devnote/CR 提示（embedded/governance 缺 `mode-boundary` 时提示）。模式迁移必须留下 accepted devnote 与独立 CR 记录（framework 下由门禁验证）。
- `truss plugin new ...`：离线 Python 插件脚手架（见上一节，含 `test_plugin.py`）；`plugin-check` 校验 tool/字段 schema 与描述（`SCHEMA-001`）、项目 config 覆盖值类型（`SCHEMA-002`）、Go doc（`DOC-001`）与文件大小（`SIZE-001`）。
- 三种模式的规则、`architecture.json` 字段、`DEC-*`/`REV-*` 门禁与大改阈值见 [docs/development-modes.md](development-modes.md) 和 [docs/twc-schemas.md](twc-schemas.md)。

## 实例注册表（`truss instance`）

DSH 的 hook dispatcher 与按会话 MCP router 用实例注册表自动发现每个 Truss 实例对应的 exe 与 dataDir；注册表默认位于 `<用户目录>/.truss/instances`，`TRUSS_INSTANCE_DIR` 或 `truss hook ... -instance-dir` 可覆盖。每个 `truss serve` 宿主就绪后自动写入 `<dataDir-id>.json`（持久保留，退出不删除）；注册项记录 `exe`、`dataDir`、`workspace`、`addr`、`pid`、`version`、`updatedAt`。路由时动态读取各实例 `<dataDir>/projects/*/root.txt`，所以项目新增/注销会立即反映。

```bash
truss instance list [-json]
truss instance register -data <dataDir> [-exe <truss.exe>] [-workspace <工作区>] [-addr <地址>] [-version <版本>]
truss instance unregister -data <dataDir>
# 自定义注册目录时，CLI 与宿主使用同一个环境变量：
$env:TRUSS_INSTANCE_DIR = 'E:\path\to\instances'
truss instance list
```

- `register` 用于给升级前已在运行的旧宿主补登记；`exe` 默认当前进程，`addr`/`pid` 默认读 `<dataDir>/truss.addr`、`truss.pid`，`workspace` 默认取 dataDir 名为 `.truss` 时的父目录。
- `list` 会实时向每个实例 `addr/healthz` 取 `version` 与 `pid`，并在 `-json` 中附带 `liveVersion`、`livePID`、`pidAlive`、`stale`、`staleReason`；记录与当前宿主不一致（`version`/`pid` 不同）、addr 无应答，或旧宿主（healthz 无 `pid`）且记录 pid 已不在时标 `stale`（文本输出带 `STALE(...)`）；healthz 报出的 `pid` 与记录一致时信任健康检查。发现过期记录时重新 `truss instance register` 或重启宿主自动更新。宿主写注册失败会记录到宿主日志 `host.ready.failed`（`events.jsonl` / `framework.log`，`truss logs` 可查），不只打 stderr。
- 匹配规则：cwd 位于已注册项目内时取最深的项目根（同一项目多个实例取最新注册）；否则如 cwd 位于实例 workspace 内且该 workspace 只注册了一个项目，则用该实例；workspace 多项目时需用 `truss.project/hook.json` 或 `<workspace>/.truss/hook.json` 的 `projectDir` 消歧。注册项必须带 `addr` 且 `/healthz` 可核对；无 `addr`、无应答或 `pid`/`version` 不一致（stale）都跳过，不参与路由。离线补登记时请确保 `<dataDir>/truss.addr` 存在或用 `-addr` 指定。
- 注册表、`-instance-dir` 与 hook/router 配置必须一致。受限环境（如 DSH 沙箱）若无法写用户目录，把注册目录放到共享可写路径，并让全局安装、router 配置、宿主启动环境（`TRUSS_INSTANCE_DIR`）与 `instance` 命令都指向它；`truss hook install --host dsh -instance-dir <目录>` 会把该路径写入原生 hook 插件配置与 router bundle。原生 hook 插件使用 `truss hook --host generic --route-by-project --data <兜底 dataDir> --instance-dir <注册目录>`；`--route-by-session` 只保留 session 的 active round 校验（精确 owner，或 `origin=subagent` 且 owner 在祖先链的编辑继承），不再触发隐式按项目路由（0113 / 0115）。详见 [docs/agent-hooks.md](agent-hooks.md)。
- `instance register` 在注册目录可写但创建临时文件被拒（`Access is denied`）时会回退为直接覆盖目标 JSON（无 BOM UTF-8）；仍失败时错误会提示改用 `-instance-dir` / `TRUSS_INSTANCE_DIR` 指向可写目录。不要手工用 PowerShell `Set-Content -Encoding UTF8` 改写注册 JSON（PowerShell 5 会写入 BOM，导致 `instance list` 解析失败）。
- 注册项可以指向项目外的 exe，仅使用自己信任的注册表和项目配置；`hook` / MCP 不会扫描任意目录或执行项目源码。

## 停止宿主（前台与 daemon）

- 前台宿主（`truss` / `truss serve`）与后台宿主（`truss serve -daemon`）就绪后都会写 `<data>/truss.pid` 与 `<data>/truss.addr`；退出时仅当 `<data>/truss.pid` 内容仍是自己的 PID 才删除，不会误删其它宿主的 PID 文件。
- 停止方式：
  1. 前台宿主：终端 `Ctrl+C`（或 REPL 里 `quit` / `exit`）。
  2. 任一方式启动的宿主：`truss stop [-data 目录]`（等价 `truss serve -stop`）。它读 `<data>/truss.pid` 与 `<data>/truss.addr`，调用 `POST /v1/admin/stop`，确认进程退出后清理 PID/addr 文件。
  3. 直接调 admin API（需要 `<data>/admin.token`；`pid` 取自 `<data>/truss.pid`）：

     ```bash
     truss api POST /v1/admin/stop -body '{"pid":<pid>}'
     # 或：
     curl -sS -X POST -H "X-Truss-Token: <admin.token>" -H "Content-Type: application/json" \
       -d '{"pid":<pid>}' http://127.0.0.1:7777/v1/admin/stop
     ```

     仅 admin token 可调用；`pid` 必须等于宿主自身 PID（否则 `409`），JSON 非法或缺少 `pid` 返回 `400`。`truss stop` 只作用于当前 `-data` / `TRUSS_DATA` 指向的宿主，不影响其它 dataDir 的宿主。

## TWC round 检查点（`truss twc round`）

- `truss twc round start -node <节点> [-workflow id] [--access write|read] [-session <id>] [-dir 目录]` 创建检查点；`state` / `journal` 读取当前状态与 RoundJournal；`renew -round <id> -fencing <token>` 续租。
- `truss twc round finish -round <id> -fencing <token> [-outcome ok|failed] [-summary <文本>] [-dir 目录]` 结束 write round：`-round`、`-fencing`、lease 与 stateVersion 一起校验（write round 的 `-fencing` 必填）。
- read round 独立记录在 `<data>/projects/<id>/read_rounds.json`（不写 rounds.json/journal），可并发、不占写锁、不授权编辑、无 fencingToken。read round 可显式 `truss twc round finish -round <id>` 结束/释放（无需 `-fencing`，也不影响 write round 状态）；终态 `status=finished` + `finishedAt` 保留在 `read_rounds.json` 作为审计，但不再出现在 active read rounds / `state.readRounds` 中。未显式结束时按 30 分钟 lease 自动过期（TTL 兜底，访问时 prune）。同一 owner（或均为空 owner）对同一 `(workflow,node)` 重复 read start 幂等返回现有 round。
- run 准入（`POST /v1/project/run`、`/v1/project/run/async`、`truss run` 与 Goal 阶段 run）：项目有 active write round 时，必须携带匹配的 `roundId`+`fencing`，且本次实际解析出的 workflow 必须等于 active round 的 workflow；跨 workflow 复用 round 凭据会被拒绝（409）。`truss run` 自动附带当前 active round 凭据前会先比对显式 `-workflow`，服务端仍会再校验一次。
- decision 回答（`POST /v1/runs/{id}/answer` / `truss twc answer`）必须提供非空、非纯空白 `answer`；空答案返回 400 且不写 claim/answer 文件，可继续作答。

浏览器页面 `GET /` / `GET /demo/` 不是 CLI 目标；浏览器与 CLI 共用上述宿主 API。`truss twc context` / `truss twc round ...` 通过运行中的宿主的 `/v1/project/round/<action>` 端点读写检查点（需要宿主可达）；`truss project check` / `truss workspace check` 等离线校验直接读文件。
