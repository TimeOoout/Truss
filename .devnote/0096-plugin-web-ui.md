# 0096 插件 Web UI：包内静态页、真实实例路由、单端口沙箱与调用记录

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0096",
  "title": "插件 Web UI：包内静态页、真实实例路由、单端口沙箱与调用记录",
  "date": "2026-12-24",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-24
- 状态：核心已实现；已按 2026-12-24 统一 ticket→cookie 模型修订（本稿修订同日初版 0096，无独立初版文件；初版原文保存在 git 888f02e）
- 相关：0089（Standalone 插件直调）、0081（多项目共享宿主）、0095（DSH 多会话 hook）

## 背景

插件需要随包分发一个可选 Web 页面，且只由 Truss 托管，不另起插件服务器、不把页面拆成第二个包。初版 0096 把“实例”简化成逻辑数据命名空间：页面选项目只改 `instance` 字段，调用仍落到主 stack 的 `callStandalonePlugin`。这不符合实际预期：

- 选了项目实例，就应当使用该项目的插件配置、权限、项目根和项目 runtime；否则“选项目”只是换数据目录，项目级 config/permissions 不生效；
- 插件的 standalone/UI 调用目前没有持久调用记录：workflow 节点调用记录在 `runs/workflows/<runId>/run.json`，而 `callStandalonePlugin` 只写宿主日志 `plugin.standalone_call`，没有可查询的输入/输出/错误历史；
- 初版把“插件 UI 与 `/demo/` 同源隔离”推迟到最后一个切片，但 `/demo/` 把 admin token 存在 `sessionStorage`，同源顶层插件 JS 可以直接读走；不能先开放再补隔离。

本稿把这三件事一次定清：**真实实例路由、`runs/plugins` 调用记录、单端口下从第一天就使用宿主壳 + 沙箱 iframe 隔离。**

## 备选方案

### 实例语义

A. 逻辑命名空间（初版）：只切换 `instance` id 和插件 dataDir，所有调用走主 stack。实现小，但选项目不生效项目 config/permissions，容易误导。排除。

B. 真实 runtime 路由（采用）：`standalone` 走主 stack；`project:<id>` 走对应项目 runtime 的 stack/scheduler，项目配置、权限、审批和 project 根全部生效。

C. 每个实例独立插件进程/独立桥接服务。隔离最强，但与现有“每项目一个 Project Runtime”重复，生命周期和 token 管理成本高。排除。

### UI 隔离

A. 插件页面作为同源顶层文档直接打开，最后再加隔离。实现最省事，但 admin token 在 sessionStorage 中可被插件 JS 读取，不能接受。排除。

B. 从第一天使用独立 loopback 监听器和端口：隔离最强、实现直观，但多一个监听器，后续只暴露一个端口/隧道时也麻烦。未采用。

C. 单端口 + 宿主薄壳页 + `sandbox` iframe（采用）：插件 HTML 永远放在不带 `allow-same-origin` 的沙箱 iframe 中运行，页面 JS 无法读父页面/`sessionStorage`/cookie；页面只通过 `postMessage` 让壳页代为调用 Truss API。只需现有单端口。

### 调用记录

A. 只依赖宿主 log。实现零成本，但无法按插件/实例/状态查询，也会随日志轮转丢失。排除。

B. 复用 `runs/workflows`。会强迫 standalone 调用走 workflow/run/round/journal，违反 0089 的轻量直调语义。排除。

C. 新增 `runs/plugins`（采用）：作为 workflow runs 的兄弟目录，只记录直接插件调用；workflow 节点仍保留在 workflow run 中。

## 决策

### 1. 包内静态页面与 manifest

`plugin.json` 可选：

```json
{
  "ui": {
    "entry": "ui/index.html",
    "instances": true,
    "tools": ["lookup", "translate"]
  }
}
```

- `ui.entry` 为插件 zip 内相对路径；只允许暴露 `ui.entry` 所在目录及其子目录的静态文件，禁止读取 `plugin.py`、源码目录、`.venv`、清单外文件。
- 校验拒绝绝对路径、`..`、指向包外的符号链接；构建时把 `ui/` 打进同一个 zip；安装时随插件包校验文件哈希，升级/卸载与插件一致。
- `instances` 为 true 时页面显示实例下拉框；`tools` 省略表示该插件声明的工具，但始终排除 `__truss_event` 等保留工具。
- 页面只做静态 UI；不执行服务端代码、不自启 HTTP 服务。

### 2. 单端口宿主壳、沙箱 iframe 与认证

仍只用现有主端口（默认 7777），不新增监听器：

```text
GET  /ui/<plugin>/                 宿主薄壳页（可信代码，只有壳）
GET  /ui/<plugin>/assets/...       插件包内静态页面/JS/CSS/图片
GET  /ui/<plugin>/api/instances    实例列表
POST /ui/<plugin>/api/call         调用工具
POST /ui/<plugin>/session          提交一次性 ticket，换 truss_ui cookie
```

**认证统一模型：首次进入任何受保护 UI 都用一次性 ticket 换 cookie。**

- 受保护 UI 分两种**互不复用**的作用域：
  - 工作台：`truss_workbench` cookie；
  - 插件 UI：`truss_ui` cookie，`Path=/ui/<plugin>/`。
- 规则统一：
  - **有本作用域有效 cookie → 直接进入**；
  - **首次进入 / 无有效 cookie → 一次性 ticket 换 cookie**；
  - 直接打开网址但既无 cookie 也无 ticket → 只显示引导页（提示运行 `truss workbench` / `truss plugin ui <plugin>`，或从已登录工作台进入），**不能自动签发 ticket**。
- ticket 来源：
  1. CLI：`truss plugin ui <plugin>`（或 `truss workbench` 打开工作台）读本地 `<data>/admin.token` 后申请 ticket；
  2. 已登录工作台：带 `truss_workbench` cookie + CSRF 调用申请插件 ticket，再打开 `/ui/<plugin>/#ticket=...`；
  3. 手动 token 兜底（登录页）：只在换票/换会话的提交接口接收，提交后清空输入框；不写 `localStorage`/`sessionStorage`，不进入 URL query、历史记录或日志。
- ticket 绑定：`plugin@version` + `ui.tools` 白名单（可选实例范围）；一次性、**TTL 60 秒**、仅存内存；卸载/升级插件、重启 Host 后失效。原子消费（同一 ticket 并发提交只能成功一次）。
- 流程：CLI/工作台取 ticket → 打开 `/ui/<plugin>/#ticket=...`（fragment 不发给服务器）→ 壳页 `POST /ui/<plugin>/session` 提交 `{ticket}` → 成功 `Set-Cookie: truss_ui=...; HttpOnly; SameSite=Strict; Path=/ui/<plugin>/` → 清掉 fragment。无有效 cookie 的壳页只显示上述引导，不自动调用签发接口。
- cookie 过期策略：默认 30 分钟滑动过期（可按部署配置），并设 2 小时绝对上限；loopback HTTP 不设 `Secure`（未来 HTTPS/远程再启用）。`truss_workbench` 与 `truss_ui` 的 cookie 名、Path、TTL、权限互不复用；浏览器 cookie 不按端口隔离，所以插件 UI 路由/页面不得读取或使用 workbench cookie。
- 管理 API / 工作台 API 的所有写请求校验 `Origin`/CSRF，拒绝 `Origin: null`（sandbox iframe）或无 CSRF 的跨源写请求；插件 UI API 只认本插件作用域的 `truss_ui`，不能借同源 cookie 调 `/v1/*`。

- **插件页面永远在沙箱 iframe 中运行，不作为同源顶层页面打开**：
  ```html
  <iframe sandbox="allow-scripts" src="/ui/<plugin>/assets/index.html"></iframe>
  ```
  不给 `allow-same-origin`（页面变成独立不透明来源）、不给 `allow-top-navigation`/`allow-popups`/`allow-forms`。这样插件 JS 读不到父页面 DOM、`sessionStorage`、`localStorage`、宿主 cookie 或 `/demo/` 里的 admin token。
- 静态资源路由：`/ui/<plugin>/assets/<rel>` 映射到包内 `<ui.entry 所在目录>/<rel>`（忽略 `ui.entry` 本身的文件名）；仅允许该目录及子目录中的普通文件，拒绝 `..`、绝对路径、符号链接、目录列表与清单外文件，响应严格 MIME、`X-Content-Type-Options: nosniff`、`Cache-Control: no-store`。直接访问 assets HTML 也强制 `Content-Security-Policy: sandbox allow-scripts`，即使顶层打开也不能读取同源存储；推荐只对外暴露 `/ui/<plugin>/` 壳页入口。
- **插件页面不能直接 fetch `/v1/*` 或 `/api/*`**，只能通过 `postMessage` 调壳页：
  - 插件页面发送 `{type:"truss.call", tool, input}`；
  - 壳页只接受 `event.source === iframe.contentWindow` 且带每次加载随机 nonce 的消息；
  - 壳页校验 tool 归属/白名单后，用 `truss_ui` cookie 转发到 `POST /ui/<plugin>/api/call`；
  - 壳页把结果回传 iframe；不通过则返回错误。
- ticket 单次使用、**60 秒**过期（不是 cookie 的 30 分钟会话）；卸载/升级插件、重启 Host 后旧 ticket/cookie 失效；响应带 `Cache-Control: no-store`、`Referrer-Policy: no-referrer`。UI API 只认 `truss_ui` cookie，只允许当前插件自己的工具；不向页面暴露 admin/project/plugin runtime token。
- 页面响应严格 CSP（默认 `default-src 'self'`，禁止外链；插件沙箱页面额外带 `sandbox allow-scripts`）。管理页打开壳页使用新 tab + `noopener`，避免同 tab 的 `sessionStorage` 共享。
- `/demo/` 的旧说明与 0099 对齐：工作台不再把 admin token 放 `sessionStorage`；但同源页面/脚本仍不能获得管理员会话，所以沙箱 iframe 仍必须保留。
- **必须测试**：iframe 内 JS 读不到父页面 `sessionStorage`/DOM/cookie，不能调 `/v1` 管理 API；跨插件调用被拒；无 ticket/cookie 首次进入只显示引导或 401；ticket 重放、60 秒 TTL 过期、跨插件使用失败；插件升级/卸载/重启后旧 ticket 与旧 `truss_ui` 失效；有效 `truss_ui` 直接进入不再要 ticket；插件 `truss_ui` 不能换工作台 cookie/其他插件 ticket，而 workbench cookie + CSRF 可以申请插件 ticket；`Origin: null`/CSRF 缺失的管理写请求被拒；直接顶层访问 assets HTML 仍强制 `CSP: sandbox allow-scripts`。

### 3. 实例列表与调用路由

页面加载时先向 Truss 请求实例列表，不自行拼接项目：

```http
GET /ui/<plugin>/api/instances
```

返回：

```json
[
  {"id": "standalone", "kind": "standalone", "label": "Standalone"},
  {"id": "project:841c527d07975dc7", "kind": "project", "label": "my-app", "available": true}
]
```

- 列表由 Host 从已注册项目生成；`projectId` 使用 canonical `truss.project` 路径哈希；`label` 用项目名；只返回逻辑元信息，不把可执行的任意路径交给页面。
- 列出项目**不启动**其 runtime；如果项目 runtime 未构建，`/api/instances` 仍可返回，调用时再按需启动并在响应中暴露 starting/error 状态。

调用：

```http
POST /ui/<plugin>/api/call
{"instance": "project:841c527d07975dc7", "tool": "lookup", "input": {"word": "moon"}}
```

- `standalone`：走主 stack，复用 0089 的 standalone 调度语义；使用全局插件 defaults（无项目 spec）；不创建 run/round/journal。
- `project:<id>`：Host 校验项目已注册，解析/获取该项目的 Project Runtime（`RuntimeManager`/ProjectContext），在该 runtime 的 stack/scheduler 调用插件；使用该项目的 `ProjectSpec` 配置、permissions/approvals、`TRUSS_PROJECT_ROOT`、项目 runtime 自己的插件实例与 scheduler。
- 每次调用都重新校验：实例存在、`plugin` 与 `tool` 归属该插件、`tool` 在声明及 `ui.tools` 白名单内、`input` 为 JSON 对象、请求体大小/超时限制；不允许页面传入项目路径。
- 项目 runtime 的插件配置通过现有 `pluginconfig.Resolve`（项目配置 > 插件默认）注入；权限由该 runtime 的 CapabilityHost 按项目 permissions 判定，审批继续走现有 approvals 流程。
- 项目实例调用不创建 workflow run、round 或 journal；它与 workflow 内插件节点共享同一项目 runtime 与同一实例数据目录，但记录位置不同（见下）。

调用语义与边界：

- **审批**：UI 调用不长时间挂住 HTTP；需要人工审批时立即返回 `approval_required`（含 `approvalId`、状态与提示），页面提示去工作台审批，审批后可重试或查询对应 approval；批准后的重试沿用原 instance/tool 约束。
- **项目 runtime 启动 / 并发**：runtime 未启动时可返回 `starting`（或 HTTP 503 + `Retry-After`），不把首次冷启动伪装成普通失败；明确调用超时/取消；同一项目 runtime 与 active run 共享 scheduler 时按现有单写者/队列语义排队，超出并发或队列上限明确拒绝（错误码/提示），不得同时启动第二个 runtime。UI 调用失败（含超时）也落 `runs/plugins` 记录。
- **`/api/calls` 权限**：校验 cookie 对应插件版本，且 query 的 `instance` 必须在 ticket 允许范围内；只能看当前插件/允许实例的调用摘要，不能借 query 枚举其他插件或项目。
- **插件间调用记录**：`runs/plugins` 只记录外部直接调用（CLI/HTTP/MCP/UI）；`plugin.call` / bus 调用不重复写 `runs/plugins`，仍归 workflow run 与 Host log，避免重复、递归和循环放大。
- **`ui.tools` 省略**：默认允许该插件声明的所有普通工具，但始终排除 `__truss_event` 等保留前缀/保留工具；白名单里的工具必须已声明。路径只暴露 `ui.entry` 所在目录及其子目录。

### 4. 按 runtime 隔离的插件数据目录

```text
<data>/.data/<publisher>/<name>/
  instances/
    standalone/
    projects/
      <projectID>/
```

- 插件 `TRUSS_PLUGIN_DATA` 与 capability dataRoot 都指向当前 runtime 对应的实例目录：主 stack/standalone → `instances/standalone`；项目 runtime → `instances/projects/<projectID>`。
- Host 在构造插件 runtime factory 时按当前 stack 注入对应目录；项目 workflow 内插件节点与项目 UI 调用自然共用同一项目实例目录；standalone 与项目互不共享。
- Host 向插件注入 `TRUSS_INSTANCE_ID`（`standalone` 或 `projectID`）作为稳定标识；插件写数据仍相对 `TRUSS_PLUGIN_DATA`，不需要自己拼绝对路径。**不允许写 `.plugin/` 产物目录**（哈希校验且升级换目录）。
- 无状态插件可以忽略实例目录；有状态插件按当前 `TRUSS_PLUGIN_DATA` 写入即可；同一实例并发写由插件原子写/锁/SQLite 保证，Host 不做跨进程数据合并。
- 现有 `.data/<publisher>/<name>/` 直接平铺数据的布局未正式发布，迁移为 `instances/standalone/` 作为旧全局数据；不保留旧根目录兼容层。

### 5. 插件调用记录：新增 `runs/plugins`

现状确认：workflow 的插件节点记录在 workflow run（`runs/workflows/<runId>/run.json` + input/output），standalone 调用只写宿主日志 `plugin.standalone_call`，没有持久记录。新增 `runs/plugins` 记录**直接插件调用**（CLI/HTTP/MCP/UI 调 `/v1/plugins/call`、`/ui/.../api/call`、以及项目实例的直调）；workflow 节点的执行仍以 workflow run 为唯一事实源，不重复落盘。

布局与 workflow runs 平行：

```text
<dataDir>/runs/plugins/<callId>/call.json
  # standalone / global 调用
<dataDir>/projects/<projectID>/runs/plugins/<callId>/call.json
  # project runtime 的直调（含 UI 选项目实例）
```

`call.json`（schema `truss.plugin-call/v1`）最小字段：

```json
{
  "schema": "truss.plugin-call/v1",
  "callId": "20261224-...",
  "plugin": "youdao-interface",
  "version": "0.1.0",
  "tool": "lookup",
  "instance": "project:841c...",
  "caller": "ui",
  "status": "ok",
  "startedAt": "...",
  "finishedAt": "...",
  "durationMs": 123,
  "error": ""
}
```

- 可选同目录写 `input.json` / `output.json`（与 workflow run 一致，按大小上限截断/标注），默认只写元数据，避免默认落敏感输入/大输出；保留配置开关。
- 记录写入由 Host 的 runstore 负责，不写入插件数据目录，不依赖插件自觉上报；成功、失败、超时、权限拒绝都要落记录（失败调用也要可查）。
- 写入原子化（临时文件 + rename）；`callId` 校验 slug；不把 `plugins` 误当作 workflow runId：`runstore` 的 workflow 列表/恢复/缓存只扫 `runs/workflows`，新增独立的 plugin-call 存储与清理策略（条数/字节/TTL，避免 UI 调用无限增长）。
- 查询入口：UI 的 `GET /ui/<plugin>/api/calls?instance=...` 返回当前实例的调用摘要；管理/CLI 可后续加 `truss plugin calls`。宿主日志仍保留作审计，但不作为历史查询源。

### 6. 实施切片

1. **Manifest/构建**：`ui.entry/instances/tools` 严格校验；`truss build` 打进同一个 zip；安装/哈希校验；只暴露 `ui.entry` 目录静态文件。
2. **单端口宿主壳、沙箱 iframe 与认证（先做安全基线）**：`/ui/<plugin>/` 壳页、`/ui/<plugin>/assets/` 静态托管；ticket 签发/一次性交换/`truss_ui` HttpOnly cookie/CSP/no-store；iframe `sandbox="allow-scripts"` + postMessage bridge；顶层 plugins HTML 也加沙箱 CSP；测试 iframe 无法读取父页面 `sessionStorage`/DOM。
3. **实例路由**：`GET /api/instances`（Host 返回 standalone + 已注册项目，不启动 runtime）；`POST /api/call` 对 standalone 走主 stack、对 project 走项目 runtime（项目 config/permissions/root）；补 token/工具/实例/跨插件越权测试。
4. **实例数据隔离**：插件 runtime factory/capability dataRoot 改为按 runtime 注入 `instances/standalone` 或 `instances/projects/<projectID>`，注入 `TRUSS_INSTANCE_ID`；补“standalone、项目A、项目B 各自写入互不可见；项目 workflow 与项目 UI 共享同一项目目录”的测试。
5. **调用记录**：`runs/plugins` 存储与原子写；所有直调路径（standalone、项目 runtime 调用、UI 调用）记录；保留/清理；`/api/calls` 查询；确认 workflow run 列表/恢复不受兄弟目录影响。
6. **示例与文档**：用演示插件放最小 `ui/index.html`，演示页面请求实例列表 → 选 Standalone/项目 → 调 tool → 看到结果与调用历史；文档说明单端口宿主壳、sandbox iframe、ticket/`truss_ui` cookie、数据目录与并发写约定；Gloss 作为 demo 按此迁移。

### 7. 不做的事

- 不做 DSH 原生 Client 插件、不让插件自启服务器、不把 GUI 拆成第二个安装包；
- 不把项目实例调用变成 workflow run/round/journal，也不复用 workflow runs 目录存插件调用；
- 不做远程公网暴露/隧道（本方案只解决同机 loopback 上的多 Origin 与实例选择，远程访问另行处理）；
- 不解决同项目多 active round/并发权限（仍由 0083 处理）。

## 后果

- “选项目”会真正进入项目 runtime：项目 config、permissions、approvals、项目根生效；代价是项目 runtime 可能按需启动，UI 调用延迟/错误需显式呈现。
- 插件 UI 从第一天就运行在单端口下的沙箱 iframe 中（opaque origin），插件 JS 拿不到 admin token 所在存储；未来远程开放仍需额外访问控制，不能只靠 loopback。
- 单端口方案不增加 listener，后续只暴露一个端口/隧道更容易；代价是壳页、postMessage bridge、nonce/CSP、顶层访问防护需要实现并测试。
- 插件数据按 standalone/项目分区，项目 workflow 与项目 UI 共用同一项目实例；迁移旧 `.data/<publisher>/<name>` 平铺数据到 `instances/standalone`，无旧数据兼容层。
- 新增 `runs/plugins` 后 standalone 调用有可查询历史，不再只依赖宿主 log；代价是磁盘增长、清理策略与输入/输出隐私开关需要维护。
- 同端口下管理页与 UI 壳页同源，必须遵守“插件 HTML 只能进 sandbox iframe、不能作为同源顶层文档”的约束；若未来要支持复杂插件页面（弹窗/下载/表单），需要逐个评估沙箱放开项。


## 实施记录（2026-12-24）

- 主体已实现：`ui.entry/instances/tools` manifest 校验与 build zip/registry 哈希；`/ui/<plugin>/` 壳页、ticket/HttpOnly cookie、sandbox iframe/postMessage；实例列表/调用（standalone 与 project runtime）；`instances/standalone` / `instances/projects/<id>` + `TRUSS_INSTANCE_ID`；`runs/plugins/<callId>/call.json` 与 `/api/calls`；docs/plugin-ui.md。全量 go test/vet/linux build 与 default workflow 通过。
- 未完成/后续：真实浏览器 iframe 跨源 DOM/sessionStorage E2E、演示插件示例页面（用新的 bridge 协议）、清理策略更细的字节/TTL 配置与独立安全验收。
- 2026-12-24 认证模型同步：设计改为两种互不复用的作用域 cookie、首次进入 ticket→cookie、ticket 60 秒/cookie 30 分钟滑动+2 小时绝对上限、`POST /ui/<plugin>/session`；补齐审批/冷启动/CSRF/调用记录边界。代码先从旧 `/api/session` 切到新 `/session`、ticket TTL 60 秒、会话 30 分钟；CLI `truss plugin ui`、工作台 cookie/CSRF 与审批/starting 响应仍随 0099/后续切片落地，不能视为已完成。

- 2026-12-24 后续：0099 首版已落地 `truss workbench` / `truss plugin ui`、workbench cookie+CSRF（工作台内申请插件 ticket）、`/v1/workbench/*`；插件 UI ticket 仍 60 秒，`truss_ui` cookie 30 分钟滑动/2 小时绝对。剩余见 0099 实施记录。

- 2026-12-24 UI 调用语义补齐：项目实例 runtime 未建时返回 HTTP 503 `status:"starting"` + Retry-After 并在后台启动唯一 runtime；活动 workflow 占用项目 RunMu 时 409 `runtime_busy` + Retry-After；每次调用进程内上限 4，超出 429 `too_many_requests`；调用 30 秒超时 504 `timeout`；调用后若产生新的 pending approval，返回 409 `approval_required` + `approvalId`，不长时间挂住 HTTP。`/api/calls` 只按 cookie 的作用域插件与实例参数查询。`runs/plugins` 记录成功/失败（审批/超时也记）。
- 补充：真实 InPrivate Edge 人工 E2E 已通过（管理员 token 登录成功切到工作台、English/中文切换、Build plugins 只读页渲染）；无头 Edge 脚本在当前 DSH 沙箱未稳定启动，不作唯一验证依据。

- 2026-12-24 六个问题修复：① `truss_ui` 会话改为真正 30 分钟滑动（每次授权请求重发 Set-Cookie）并保留 2 小时绝对上限，cleanup 同时检查两者；② RuntimeManager.Get 在 Stop/Build 前清空 pc.Runtime，build 失败后下一次 Get 必须重建，不会返回停止的旧 runtime；③ 插件 UI 新增每会话 CSRF（POST session/GET session 返回，shell 自动带 X-Truss-CSRF），`/api/call` 必须同源 Origin+CSRF，`/api/calls` 必须 CSRF；④ `/api/calls` 只允许 standalone 或已注册且 Available 的项目实例；⑤ caller 通过 `X-Truss-Caller` 区分 CLI/MCP/HTTP/UI；⑥ 审批判断仅在调用出错时才回 409 approval_required，调用成功有数据时保留结果。

- 说明：`input`/`output` 的可选落盘开关仍未实现；当前文档已明确只写元数据，后续要保留敏感输入/大输出策略再补。

- 2026-12-24 并发/限频补丁：RuntimeManager.Get 对每个 ProjectContext 增加 runtimeBuildMu 单飞锁（快速路径只读锁，build 期间同项目其它 Get 等待后重新检查 Valid），因此 UI 启动 helper 与 workflow 同时 Get 不会并发 Stop/Build（新增并发回归测试）；truss_ui 请求每次在内存滑动 expires，但 Set-Cookie 限频为 uiRenewEvery=5m（renewedAt）；插件版本变化拒绝旧 cookie 时删除旧 session；调用成功但新产生 pending approval 时在成功 data 中附 approvalRequired/approvalId，不吞结果。
