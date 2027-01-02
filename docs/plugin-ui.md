# 插件 Web UI（0096）

> 对应版本：v2.7.11-alpha（最后核对 2027-01-02）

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

## 打开流程（ticket → cookie + 会话 asset token）

受保护 UI 的规则：**有本作用域有效 cookie 直接进入；首次进入/无有效 cookie 用一次性 ticket 换 cookie**。`truss_workbench`（`Path=/`）与 `truss_ui`（`Path=/ui/<name>/`）身份、cookie、TTL 与权限互不复用；插件 UI 路由不得读取 workbench cookie。直接打开网址但无 cookie/ticket 只显示引导（运行 `truss workbench` / `truss plugin ui <name>`，或从工作台进入），不能自动签发 ticket。

1. ticket 来源：CLI `truss plugin ui <name> [-no-open]` 读本地 `admin.token` 调 `POST /v1/plugins/<name>/ui-ticket`；或已登录工作台带 `truss_workbench` cookie + CSRF 调同一接口申请（即工作台插件页的 Open UI）。当前宿主也保留了 admin 令牌调用该接口的入口。手动 token 兜底只用于登录页提交换票，提交后清空，不写 storage。
2. 在新 tab（或同一标签）打开返回的 `url`：`/ui/<name>/#ticket=...`；fragment 不发给服务器。`plugin ui` 会先打印 URL；如果浏览器没有自动打开，直接复制该 URL 即可（CLI 也会给出提示）。
3. 薄壳页 `POST /ui/<name>/session` 提交 `{ticket}`：ticket 原子消费、TTL 60 秒、仅内存，成功后签发 `truss_ui` cookie（HttpOnly、SameSite=Strict、Path=/ui/<name>/、默认 30 分钟滑动、2 小时绝对上限；loopback HTTP 不设 Secure，滑动续期会重新 Set-Cookie（同一会话最多每 5 分钟续发一次，避免每个静态 asset 都 Set-Cookie）），并返回 `{ok:true,csrf,asset}`，同时清掉地址栏 ticket。`asset` 是本次会话的只读静态资源 token，供 sandbox iframe 使用。`GET /ui/<name>/session` 在已有 cookie 时也返回同一组 `csrf` / `asset` 与过期时间。卸载/升级插件、重启 Host 后旧 ticket/cookie/asset 失效。同一标签再贴入新的 `#ticket=` 时，壳页捕获 `hashchange`、换新 ticket 后整页重载，避免继续运行升级前的旧 JS/内联 bundle。
4. 壳页在 `sandbox="allow-scripts"` 的 iframe 中加载 `/ui/<name>/assets/<asset>/<ui.entry>`（例如 `/ui/demo/assets/<48位token>/index.html`）；不带 `allow-same-origin`。**为什么资源路径带 asset token**：不透明源 iframe 发出的相对资源请求会被浏览器当作跨站，通常不携带 `SameSite=Strict` 的 `truss_ui` cookie，旧路径 `/assets/<entry>` 因此会 401。壳页把会话 asset token 放进 iframe 路径前缀后，页面内的相对 CSS/JS/图片（`./style.css`、`app.js`、`img/logo.png`，以及 CSS 内的相对 `url(...)`）都会自动继承该前缀，**不需要 cookie 也能加载**。asset token 仅允许该插件、该会话的 `GET/HEAD /assets/`，不能调用 `/api/*`；随会话 30 分钟滑动 / 2 小时绝对上限失效。旧的 `/ui/<name>/assets/<rel>` cookie 鉴权路径仍兼容直接访问，但 sandbox iframe 内不要依赖它。插件页顶层访问同样带 `Content-Security-Policy: sandbox allow-scripts`。assets 响应严格 MIME、`X-Content-Type-Options: nosniff`、`Cache-Control: no-store`，禁止目录列表与目录外文件。

壳页与 iframe 只通过 `postMessage` 通信：iframe 页读取 `location.search` 的 `nonce`，向父页发送
`{type:"truss.call",nonce,id,instance,tool,input}`（或 `type:"truss.calls"`），父页校验 `event.source` 与 nonce 后回 `{type:"truss.result",nonce,id,ok,data|error}`。加载时父页发 `{type:"truss.init",nonce,plugin,instances}`，`instances` 来自 `GET /ui/<name>/api/instances`。

## CSP 与可用资源

插件 UI 运行在 `sandbox="allow-scripts"`、**不带** `allow-same-origin` 的 iframe 中，文档是 opaque origin：读不到父页面 DOM、cookie、localStorage，也不能使用工作台 cookie；与宿主交互只通过 `postMessage` bridge。

宿主给 `/assets/` 的 CSP 同时包含 `'self'` 与当前请求的显式 origin（`http://<host>:<port>` 或 https），因此包内相对资源可以直接引用，不需要为了 CSP 全部内联；配合上面的会话 asset token 前缀，这些相对资源在 sandbox iframe 中也能正常加载：

```html
<link rel="stylesheet" href="./style.css">
<script src="./app.js"></script>
<img src="./cover.png" alt="">
```

内联 `<style>` / `<script>` 也允许（`'unsafe-inline'` 只在这个 sandbox iframe 中生效）。但这是严格的出站限制：

- 资源必须使用**相对路径**（如 `./style.css`、`app.js`、`img/cover.png`），让 iframe 路径里的 asset token 前缀自动生效；写成绝对根路径 `/ui/<name>/assets/style.css`、`../` 越出 UI 目录或 `https://...` 都不会继承 asset token（外部来源还会被 CSP 拦截），sandbox iframe 内通常拿不到 cookie，会 401/404；
- 外部来源的 CSS、JS、字体等不能加载；
- `connect-src 'none'`：页面自己的 `fetch` / XHR / EventSource / WebSocket 全部被拒绝，**同源相对路径的 fetch 也不行**；
- `img-src` / `media-src` 只允许当前宿主 origin 与 `data:` / `blob:`；`<audio src="https://...">`、`<img src="https://...">` 等外部媒体会被拦截；
- 页面不能提交表单或嵌入外部 iframe（sandbox 没有 `allow-forms` / 顶层导航权限）；
- 需要调用插件工具或访问网络时，一律通过 `truss.call` bridge 让插件在宿主侧执行。外部音频/图片/媒体推荐由 UI-only 插件工具在宿主侧取回字节，返回 `data:image/...;base64,...` 或 `data:audio/...;base64,...`，页面再用 `data:` URL 或 `blob:` URL 显示/播放。

## UI API：instances、call 与返回值层级

UI API（除壳页与静态资源外：`GET /session` 与 `/api/*` 必须携带 `truss_ui` cookie；`POST /session` 用一次性 ticket 换 cookie，不要求已有 cookie/CSRF，但带 `Origin` 时必须同源；`POST /api/call` 还要求同源 `Origin` 与 `X-Truss-CSRF`，`GET /api/calls` 要求 `X-Truss-CSRF`；iframe 不能直接 fetch，必须走 `truss.call` bridge）：

- `GET /ui/<name>/session`：验证已有 cookie，返回 `{ok:true,csrf,asset,expiresAt,absoluteExpiresAt}`。
- `GET /ui/<name>/api/instances`：返回 JSON 数组，每项形状为 `{id, kind, label, available}`：
  - 第一项固定是 `{"id":"standalone","kind":"standalone","label":"Standalone","available":true}`；`standalone` 表示不挂项目的插件实例。
  - 每个已注册/已加载项目一项：`id` 是 `project:<projectID>`，`kind` 是 `"project"`，`label` 优先取 `project.json` 的 `name`，`available` 表示项目规格是否可读/可用（`false` 时不要选）。
  - 该接口**不启动项目 runtime**，只列实例。选择项目时直接使用返回项的 `id` 作为 `instance`（不要自己再拼一次 `project:`），例如按 `label === "lienis-assistant"` 或按已知 `projectID` 选择；没有合适项目时回退 `standalone`。列表顺序不保证。
- `POST /ui/<name>/api/call`：body `{instance:"standalone"|"project:<id>",tool,input}`。`tool` 必须在 UI ticket 的 `ui.tools`/插件普通工具白名单内，`input` 必须是 JSON 对象；项目实例走该项目 runtime。必须同时带同源 `Origin` 和当前会话的 `X-Truss-CSRF`（壳页从 `/session` 响应取得后自动带）。
- `GET /ui/<name>/api/calls?instance=...`：当前插件/实例的直接调用摘要；要求 `X-Truss-CSRF`，且 `instance` 只能是 standalone 或已注册/可用项目实例。

### `/api/call` 返回两层包装

成功时（HTTP 200）响应是**两层**：

```json
{"ok":true,"data":{"plugin":"lienis-site","version":"0.1.3","data":{"todos":[],"stats":{}}}}
```

- 外层是 UI API 的 `{ok, data}`；
- `response.data` 是插件直调结果的 `{plugin, version, data}`；
- 真正工具返回的业务数据在 **`response.data.data`**。

通过 `truss.call` bridge 调用时，父页把整个 `/api/call` JSON 放进 `truss.result` 的 `data`：

```js
// iframe 内：m = ev.data；m.type === "truss.result"
if (m.ok) {
  const pluginResult = m.data && m.data.data;      // {plugin, version, data}
  const payload = pluginResult && pluginResult.data; // 工具业务数据
}
```

因此从 `message` 事件直接解时是 `m.data.data.data`；建议像上面这样分步按 `{ok,data}` → `{plugin,version,data}` 解，避免把 `plugin/version` 层或外层 `ok` 误当业务字段。错误时返回 `{error:string, status?:string, approvalId?:string}`（HTTP 状态见下）。

### 项目 runtime 冷启动的 503 `starting` 要重试

项目 runtime 首次被 UI 调用时是懒启动的：宿主在后台启动 runtime，并立即返回

```http
HTTP/1.1 503 Service Unavailable
Retry-After: 1
{"error":"项目 runtime 正在启动，请稍后重试","status":"starting"}
```

这是**可重试状态，不是失败**：请按 `Retry-After`（通常 1 秒）等待后重发同一个 `{instance, tool, input}`，直到成功或超时（建议总重试窗口至少 2 分钟，设置退避上限避免刷屏）。`standalone` 实例不走这一步。若重试期间返回 `status:"starting_failed"` 且 `Retry-After: 2`，说明 runtime 构建失败，应展示错误并查看宿主日志/`truss plugin status`，不要无限重试。

常见状态：

| HTTP | `status` / 字段 | 含义与处理 |
|---|---|---|
| 400 | `invalid_instance` / 输入错误 | instance 格式非法或 `input` 不是对象；检查 `/api/instances` 与工具参数 |
| 401 | — | 缺少/过期 UI 会话 cookie；重新运行 `truss plugin ui <name>` 或刷新工作台入口 |
| 403 | — | CSRF/Origin 不匹配，或工具不在 UI 白名单 |
| 404 | `unknown_instance` | instance 不存在、项目未注册或项目实例上下文不可用；检查 `/api/instances` |
| 409 | `runtime_busy`（`Retry-After:2`） | 项目 workflow 正在运行；稍后重试 |
| 409 | `approval_required` + `approvalId` | 调用需要人类审批；到工作台批准后重试，或提示审批 id |
| 429 | `too_many_requests`（`Retry-After:1`） | 同一实例并发 UI 调用过多；稍后重试 |
| 503 | `starting`（`Retry-After:1`） | 项目 runtime 冷启动中；见上，重试同一调用 |
| 503 | `starting_failed`（`Retry-After:2`） | runtime 启动失败；查看日志/宿主状态 |
| 504 | `timeout` | 调用超时；稍后重试并检查插件日志 |

调用成功但新产生了 pending approval 时，`/api/call` 仍返回 200，`response.data`（插件结果外层）会额外带 `approvalRequired:true` 与 `approvalId`，不会吞掉工具结果；审批不挂长连接。超时/取消/权限拒绝也落 `runs/plugins`。

管理 API/工作台 API 的写请求必须校验 Origin/CSRF，拒绝 `Origin: null`（sandbox iframe）或缺 CSRF 的跨源写。`ui.tools` 省略时允许插件声明的普通工具，但始终排除 `__truss_event` 等保留工具；`plugin.call`/bus 不重复写 `runs/plugins`。

## 数据与调用记录

插件数据按 runtime 隔离：`<data>/.data/<publisher>/<name>/instances/standalone` 或 `.../instances/projects/<projectID>`；进程环境 `TRUSS_PLUGIN_DATA` / `TRUSS_INSTANCE_ID` 对应注入，项目 workflow 与项目 UI 共用项目目录。

直接插件调用（CLI/HTTP/MCP/UI，含失败）写 `<data>/runs/plugins/<callId>/call.json` 或 `<data>/projects/<projectID>/runs/plugins/<callId>/call.json`，schema 为 `truss.plugin-call/v1`。`caller` 由 `X-Truss-Caller` 区分：CLI 发 `cli`、MCP 发 `mcp`、UI 直接为 `ui`，其它 HTTP 直调为 `http`。当前只写元数据，不落 input/output（可选 IO 保存开关留待后续）；最多保留每目录最近 500 条。workflow run 仍是 workflow 节点的唯一记录源。
