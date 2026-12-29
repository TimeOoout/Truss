# CLI ↔ HTTP API 对照

宿主的运行期命令通过 `-addr` + `-data` 下 `admin.token` 调用；**未显式传 `-addr` 时，先读取 `<data>/truss.addr`**（宿主启动时写入的实际监听地址），文件不存在或为空才回退 `127.0.0.1:7777`。显式 `-addr` 永远优先；客户端 `-addr` 同时接受 `host:port` 与 `http://` / `https://` 前缀（统一归一化，不会重复拼 scheme）；若连不上，报错会提示检查 `-addr` 与 `<data>/truss.addr`。`serve` / 无子命令的宿主监听地址默认仍是 `127.0.0.1:7777`（可用 `-addr` 改）。离线校验/检查点命令直接读文件，不走 HTTP。

项目相关命令（`twc` / `run` / `approval` 等）优先读 `<data>/projects/<id>/project.token`；若 token 缺失、陈旧或因数据目录/沙箱权限无法读写，CLI 会向宿主重新 ensure。若宿主已签发 token 但本地落盘失败，CLI 会给出权限警告并**使用本次签发的内存 token 继续**（后续调用重新 ensure）——这类 `Access is denied` 是环境权限问题，不是项目不存在。Truss 启动时会预检并尽量自保自有 dataDir；低权限令牌无法自修 ACL 时，请改用普通终端启动宿主或把 `-data`/`TRUSS_DATA` 指向可写目录（宿主与 CLI 用同一个值），Windows 可用 `icacls` 检查。

`truss version`（或 `truss --version` / `truss -version`）离线打印版本号（构建时 `-ldflags "-X main.version=..."` 注入，源码直接 `go build` 默认为 `dev`）并 `exit 0`，不启动宿主、不监听端口、不创建 dataDir、不读取项目；不支持 `-v`（避免与 verbose 冲突）。`truss help version` 查看说明。

`truss workbench [-no-open]` 读本地 admin token 申请一次性 60 秒 ticket 并打开 `/workbench/#ticket=...`；`truss plugin ui <plugin> [-no-open]` 同理申请插件 UI ticket（`truss_ui` cookie）。详见 [docs/workbench.md](workbench.md) 与 [docs/plugin-ui.md](plugin-ui.md)。

不带子命令启动前台宿主时会进入 `truss>` REPL。REPL 与顶层 CLI 共用命令表：直接输入 `status`、`run ...`、`plugin ...`、`workflow ...`、`goal ...`、`workbench ...`、`hook install ...`、`version` 等（不要写 `truss` 前缀）；`help` 只列出 REPL 实际可用的命令，并单独注明 `serve` / `stop` / `mcp` 等必须在 REPL 外运行及原因。`pwd`、`project use <目录>`、`quit` / `exit` 是 REPL 专用命令；运行期 `hook` 事件模式需要独立 stdio。新增顶层命令时要同时同步 REPL 命令表、help 和 `repl_sync_test.go`。

| HTTP | CLI |
|---|---|
| `GET /healthz` + `GET /v1/plugins/status` | `truss status`（`-json`） |
| `GET /v1/plugins` | `truss plugin list` |
| `GET /v1/plugins/{id}/manifest` | `truss plugin manifest <id>` |
| `POST /v1/plugins/install` | `truss plugin install [--replace] <zip\|目录>...`（目录展开 `*.zip`；`--replace` 允许同 publisher/name@version 先卸载再重装，默认 M-016 提示升版本） |
| `DELETE /v1/plugins/{id}` | `truss plugin uninstall <id\|publisher/name\|唯一短名>`（CLI 经 `/v1/plugins` 解析到 UUID；也支持 `name@version`） |
| `POST /v1/plugins/{id}/open` / `close` | `truss plugin open <id\|publisher/name\|唯一短名>` / `truss plugin close ...`（同样支持 `name@version`） |
| `GET /v1/logs` | `truss logs [-lines N] [-json]` |
| `POST /v1/check` | `truss check [manifest.json...]`（省略文件从 stdin 读） |
| `POST /v1/repair` | `truss repair [-budget N] [manifest.json...]` |
| `POST /v1/project/run` | `truss run [-workflow id] [目录]` |
| `POST /v1/project/run/async` | MCP `workflow_run` / `truss api`：返回预分配 runId 与状态；启动超过等待窗口仍成功返回该 `runId` + `status:"starting"`，用 `GET /v1/runs/{id}` 轮询，勿重试新建 run |
| `GET /v1/runs` / `GET /v1/runs/{id}` | `truss run list` / `truss run get <run-id>` |
| `POST /v1/runs/{id}/answer` | `truss twc answer -run <id> -node <id> -answer <文本>` |
| `POST /v1/twc/plan` | `truss twc plan ...` |
| `POST /v1/permissions/request` | 插件 SDK `RequestPermission` / `request_permission`（插件令牌；无 CLI 申请入口） |
| `GET /v1/approvals`、`GET /v1/approvals/{id}`、`POST /v1/approvals/{id}/decision` | `truss approval list|show|approve|deny`（`-scope once|run -by human|agent -project 目录`）；服务端按凭据派生 actor：admin/project token 默认 agent，人类需在终端提供 `TRUSS_APPROVAL_TOKEN`（<data>/approval.token） |
| 无子命令 / `truss serve` | 启动宿主；终端默认进入 `truss> ` REPL（`-repl=false` 关闭）；`truss serve -daemon` 脱离终端（PID `<data>/truss.pid`、日志 `<data>/truss.log`），`truss stop` 停止 |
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

浏览器页面 `GET /` / `GET /demo/` 不是 CLI 目标；浏览器与 CLI 共用上述宿主 API。`truss twc context` / `truss twc round ...` 是本地文件协议，不依赖运行中的宿主 HTTP。
