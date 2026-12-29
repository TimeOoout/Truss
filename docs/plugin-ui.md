# 插件 Web UI（0096）

插件可在 `plugin.json` 声明随 zip 分发的一份静态页面：

```json
{"ui":{"entry":"ui/index.html","instances":true,"tools":["lookup"]}}
```

`ui.entry` 必须是包内子目录中的干净相对路径；构建只收其所在目录的普通文件，安装与重装一起校验哈希。页面只做静态 UI，不自启 HTTP 服务；外部来源的 JS、CSS、字体、图片和媒体不能直连，CSP 细节见下。

> 下文 URL 里的 `<name>` 是插件身份键：`publisher/name`；没有 publisher 时就是 `name`。`publisher/name` 在 URL 中整段转义（例如 `/ui/acme.test%2Fdup/`）；CLI 可以直接写 `truss plugin ui acme.test/dup`，工作台会按插件身份打开对应 UI。

## 给 agent 的要求：装好 UI 插件后主动告知用户

安装或升级声明了 `ui` 的插件成功后，agent **必须主动告诉用户怎么打开**，不要只报告“插件装好了”：

- 本机有浏览器：让用户运行 `truss plugin ui <插件>`（`<插件>` 可写 `publisher/name`；无 publisher 时写 `name`），或打开 `truss workbench` → 插件页 → **Open UI**；
- 沙箱/无浏览器：运行 `truss plugin ui <插件> -no-open`，它只打印一次性 URL（ticket 60 秒内有效，过期重跑），把 URL 发给用户立即打开；
- 前置条件：宿主正在运行、插件已安装并声明了 `ui`；没有 UI 的插件要直接说明“它没有 Web UI”，只提供工具调用方式（`truss plugin call ...` / workflow 节点）。

## 打开流程（统一 ticket → cookie）

受保护 UI 的规则：**有本作用域有效 cookie 直接进入；首次进入/无有效 cookie 用一次性 ticket 换 cookie**。`truss_workbench`（`Path=/`）与 `truss_ui`（`Path=/ui/<name>/`）身份、cookie、TTL 与权限互不复用；插件 UI 路由不得读取 workbench cookie。直接打开网址但无 cookie/ticket 只显示引导（运行 `truss workbench` / `truss plugin ui <name>`，或从工作台进入），不能自动签发 ticket。

1. ticket 来源：CLI `truss plugin ui <name> [-no-open]`（或 `truss workbench`）读本地 `admin.token`；或已登录工作台带 `truss_workbench` cookie + CSRF 调 `POST /v1/plugins/<name>/ui-ticket` 申请。当前宿主也保留了 admin 令牌调用该接口的入口。手动 token 兜底只用于登录页提交换票，提交后清空，不写 storage。
2. 在新 tab（或同一标签）打开返回的 `url`：`/ui/<name>/#ticket=...`；fragment 不发给服务器。`plugin ui` 会先打印 URL；如果浏览器没有自动打开，直接复制该 URL 即可（CLI 也会给出提示）。
3. 薄壳页 `POST /ui/<name>/session` 提交 `{ticket}`：ticket 原子消费、TTL 60 秒、仅内存，成功后签发 `truss_ui` cookie（HttpOnly、SameSite=Strict、Path=/ui/<name>/、默认 30 分钟滑动、2 小时绝对上限；loopback HTTP 不设 Secure，滑动续期会重新 Set-Cookie（同一会话最多每 5 分钟续发一次，避免每个静态 asset 都 Set-Cookie）），并清掉地址栏 ticket。卸载/升级插件、重启 Host 后旧 ticket/cookie 失效。同一标签再贴入新的 `#ticket=` 时，壳页捕获 `hashchange`、换新 ticket 后整页重载，避免继续运行升级前的旧 JS/内联 bundle。
4. 壳页在 `sandbox="allow-scripts"` 的 iframe 中加载 `/ui/<name>/assets/` + `ui.entry` 相对 UI 目录的文件；不带 `allow-same-origin`。插件页顶层访问同样带 `Content-Security-Policy: sandbox allow-scripts`。assets 响应严格 MIME、`X-Content-Type-Options: nosniff`、`Cache-Control: no-store`，禁止目录列表与目录外文件。

壳页与 iframe 只通过 `postMessage` 通信：iframe 页读取 `location.search` 的 `nonce`，向父页发送
`{type:"truss.call",nonce,id,instance,tool,input}`（或 `type:"truss.calls"`），父页校验 `event.source` 与 nonce 后回 `{type:"truss.result",id,ok,data|error}`。加载时父页发 `{type:"truss.init",nonce,instances}`，`instances` 来自 `GET /ui/<name>/api/instances`。

## CSP 与可用资源

插件 UI 运行在 `sandbox="allow-scripts"`、**不带** `allow-same-origin` 的 iframe 中，文档是 opaque origin：读不到父页面 DOM、cookie、localStorage，也不能使用工作台 cookie；与宿主交互只通过 `postMessage` bridge。

宿主给 `/assets/` 的 CSP 同时包含 `'self'` 与当前请求的显式 origin（`http://<host>:<port>` 或 https），因此包内相对资源可以直接引用，不需要为了 CSP 全部内联：

```html
<link rel="stylesheet" href="./style.css">
<script src="./app.js"></script>
<img src="./cover.png" alt="">
```

内联 `<style>` / `<script>` 也允许（`'unsafe-inline'` 只在这个 sandbox iframe 中生效）。但这是严格的出站限制：

- 外部来源的 CSS、JS、字体等不能加载；
- `connect-src 'none'`：页面自己的 `fetch` / XHR / EventSource / WebSocket 全部被拒绝，**同源相对路径的 fetch 也不行**；
- `img-src` / `media-src` 只允许当前宿主 origin 与 `data:` / `blob:`；`<audio src="https://...">`、`<img src="https://...">` 等外部媒体会被拦截；
- 页面不能提交表单或嵌入外部 iframe（sandbox 没有 `allow-forms` / 顶层导航权限）；
- 需要调用插件工具或访问网络时，一律通过 `truss.call` bridge 让插件在宿主侧执行。外部音频/图片/媒体推荐由 UI-only 插件工具在宿主侧取回字节，返回 `data:image/...;base64,...` 或 `data:audio/...;base64,...`，页面再用 `data:` URL 或 `blob:` URL 显示/播放。

UI API（必须 `truss_ui` cookie）：

- `GET /ui/<name>/session`：验证已有 cookie，返回当前会话的 `csrf` / 过期时间。
- `GET /ui/<name>/api/instances`：`standalone` + dataDir 已注册项目；不启动 runtime。
- `POST /ui/<name>/api/call`：`{instance:"standalone"|"project:<id>",tool,input}`；校验 ticket 工具白名单与 JSON 对象，项目实例走该项目 runtime。必须同时带同源 `Origin` 和当前会话的 `X-Truss-CSRF`（壳页从 `/session` 响应取得后自动带）。
- `GET /ui/<name>/api/calls?instance=...`：当前插件/实例的直接调用摘要；要求 `X-Truss-CSRF`，且 `instance` 只能是 standalone 或已注册/可用项目实例。

管理 API/工作台 API 的写请求必须校验 Origin/CSRF，拒绝 `Origin: null`（sandbox iframe）或缺 CSRF 的跨源写。调用语义：审批不挂长连接，返回 `approval_required` + approval id；调用本身成功但新产生 pending approval 时，成功结果 `data` 会带 `approvalRequired:true` 与 `approvalId`（不吞掉结果）；项目 runtime 未就绪可返回 `starting`/503 + 重试提示；超时/取消/权限拒绝也落 `runs/plugins`。`plugin.call`/bus 不重复写 `runs/plugins`。`ui.tools` 省略时允许插件声明的普通工具，但始终排除 `__truss_event` 等保留工具。

## 数据与调用记录

插件数据按 runtime 隔离：`<data>/.data/<publisher>/<name>/instances/standalone` 或 `.../instances/projects/<projectID>`；进程环境 `TRUSS_PLUGIN_DATA` / `TRUSS_INSTANCE_ID` 对应注入，项目 workflow 与项目 UI 共用项目目录。

直接插件调用（CLI/HTTP/MCP/UI，含失败）写 `<data>/runs/plugins/<callId>/call.json` 或 `<data>/projects/<projectID>/runs/plugins/<callId>/call.json`，schema 为 `truss.plugin-call/v1`。`caller` 由 `X-Truss-Caller` 区分：CLI 发 `cli`、MCP 发 `mcp`、UI 直接为 `ui`，其它 HTTP 直调为 `http`。当前只写元数据，不落 input/output（可选 IO 保存开关留待后续）；最多保留每目录最近 500 条。workflow run 仍是 workflow 节点的唯一记录源。
