# 插件 Web UI（0096）

插件可在 `plugin.json` 声明随 zip 分发的一份静态页面：

```json
{"ui":{"entry":"ui/index.html","instances":true,"tools":["lookup"]}}
```

`ui.entry` 必须是包内子目录中的干净相对路径；构建只收其所在目录的普通文件，安装与重装一起校验哈希。样式/脚本不能外链，页面只做静态 UI，不自启 HTTP 服务。

## 打开流程

1. 管理端用 admin 令牌 `POST /v1/plugins/<name>/ui-ticket`，得到一次性 ticket（30 分钟、仅内存、绑定插件版本与工具白名单）。
2. 在新 tab 打开返回的 `url`：`/ui/<name>/#ticket=...`；fragment 不发给服务器。
3. 薄壳页 POST `/ui/<name>/api/session` 交换 `truss_ui` cookie（HttpOnly、SameSite=Strict、Path=/ui/<name>/、30 分钟），并清掉地址栏 ticket。
4. 壳页在 `sandbox="allow-scripts"` 的 iframe 中加载 `/ui/<name>/assets/` + `ui.entry` 相对 UI 目录的文件；不带 `allow-same-origin`。插件页顶层访问同样带 `Content-Security-Policy: sandbox allow-scripts`。

壳页与 iframe 只通过 `postMessage` 通信：iframe 页读取 `location.search` 的 `nonce`，向父页发送
`{type:"truss.call",nonce,id,instance,tool,input}`（或 `type:"truss.calls"`），父页校验 `event.source` 与 nonce 后回 `{type:"truss.result",id,ok,data|error}`。加载时父页发 `{type:"truss.init",nonce,instances}`，`instances` 来自 `GET /ui/<name>/api/instances`。

UI API（必须 `truss_ui` cookie）：

- `GET /ui/<name>/api/instances`：`standalone` + dataDir 已注册项目；不启动 runtime。
- `POST /ui/<name>/api/call`：`{instance:"standalone"|"project:<id>",tool,input}`；校验 ticket 工具白名单与 JSON 对象，项目实例走该项目 runtime。
- `GET /ui/<name>/api/calls?instance=...`：当前插件/实例的直接调用摘要。

## 数据与调用记录

插件数据按 runtime 隔离：`<data>/.data/<publisher>/<name>/instances/standalone` 或 `.../instances/projects/<projectID>`；进程环境 `TRUSS_PLUGIN_DATA` / `TRUSS_INSTANCE_ID` 对应注入，项目 workflow 与项目 UI 共用项目目录。

直接插件调用（CLI/HTTP/MCP/UI，含失败）写 `<data>/runs/plugins/<callId>/call.json` 或 `<data>/projects/<projectID>/runs/plugins/<callId>/call.json`，schema 为 `truss.plugin-call/v1`。默认只写元数据，不落 input/output；最多保留每目录最近 500 条。workflow run 仍是 workflow 节点的唯一记录源。
