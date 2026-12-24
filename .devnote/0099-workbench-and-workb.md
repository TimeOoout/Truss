# 0099 工作台页面与工作台登录会话（替代 demo 页）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0099",
  "title": "工作台页面与工作台登录会话（替代 demo 页）",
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
- 状态：首版实现（登录/ticket/cookie/CSRF、truss workbench CLI、只读 Overview/Projects/Runs/Logs/Rounds/Plugins/Goals/Choreographer/Build、English/中文切换；见实施记录）
- 相关：0096（插件 Web UI：随插件包分发、沙箱挂载、独立作用域）、0098（round 惰性启动/活跃写提示）、0066（demo 页不再内嵌 admin token）、0082（Host/dataDir 所有权）、0097（rounds.lock 迁入 dataDir）

## 背景

当前宿主只有一个 `/demo/` 演示页：

- 主要用于演示/自检，不是完整的运维界面；
- 页面让用户手动粘贴 admin token，并保存在 `sessionStorage`；
- 缺少对项目、workflow、run、round/journal、插件、goal、审批等状态的统一查看入口；
- 真实使用（尤其 beta 后重构大项目、多插件协作）时，只能看 CLI/JSON/日志，排查不直观。

同时需要把两个角色分清楚：

1. **工作台（workbench）**：管理员使用的可信控制台，看宿主与项目状态，后续做受控操作；
2. **插件 Web UI**（0096）：插件包自带、由宿主挂载、页面不可信，必须沙箱隔离，不能拿到工作台/admin 凭证。

用户希望：**收口前顺便把 `/demo/` 升级成正经工作台**，并补齐安全的登录方式，而不是继续把 admin token 放 `sessionStorage`。

## 备选方案

A. 保留 `/demo/` 演示页，人工查 CLI/JSON：实现最省事，但真实使用排查体验差，也无法承载后续 `runs/plugins`、插件、goal、审批等视图；放弃。

B. 单独建前端工程（React/Vite/等）构建后嵌入：界面能力强，但引入 Node 构建链、产物和依赖管理，不符合单 exe、零前端依赖的维护目标；放弃（至少第一版不做）。

C. 单 exe 内嵌原生 HTML/CSS/JS 工作台 + 工作台登录会话（采用）：
- 由 Go `embed` 提供页面与静态脚本，无 CDN、无外部框架、无运行时网络依赖；
- 替换 `/demo/` 为 `/workbench/`（旧 `/demo/` 保留重定向即可）；
- 使用一次性 ticket + HttpOnly cookie + 滑动过期，页面不长期持有 admin token。

D. 凡是本机 `127.0.0.1` 访问就自动登录 admin：零操作，但任意浏览器网页都可能向 loopback 发起请求，跨站请求/CSRF/本地端口暴露风险高；拒绝。

E. 继续手动粘贴 admin token 到 `sessionStorage`：简单，但页面 JS 可长期读取总钥匙，XSS/扩展风险大，也不适合作为正式工作台；只作为登录兜底。

## 决策

采用 C：**做内嵌单 exe 工作台；工作台登录用一次性 ticket 换 HttpOnly 会话 cookie，支持滑动过期 + 绝对上限 + 手动 token 兜底。**

### 1. 页面定位与路由

- 新入口：`GET /workbench/`，提供工作台单页与静态资源；
- 原 `GET /demo/` 改为 `302 -> /workbench/`（不再维护旧 demo 页面逻辑）；
- 仍由主监听（默认 `127.0.0.1:7777`）提供，与 admin API 同源；
- 不在工作台里加载第三方脚本/样式，所有资源从二进制内嵌提供；
- 页面响应加 `Cache-Control: no-store`、`Referrer-Policy: no-referrer`、严格 `Content-Security-Policy`（只允许 self 脚本/样式/连接，禁止外部资源与内联脚本时优先使用外置打包 JS）。

第一版仅做**只读工作台**：

- 宿主概览：版本、运行状态、dataDir、监听地址、当前 active run/write round；
- 项目列表：项目名、canonical root、projectID、project check 状态；
- workflow 列表；
- run 列表与详情：状态、创建/结束时间、节点步骤、失败节点、`input`/`output` 文件、错误、`runDir`；
- round 列表与 journal：active write round（owner session、node、lease 到期）、历史 round 的 summary/next/actions/checks；
- 已安装插件：名称/版本/状态/权限摘要/配置摘要（敏感值打码）；
- goal 状态、pending approvals；
- 数据读取仅通过现有 Host API；确实需要聚合时再加少量只读接口（如 `GET /v1/workbench/overview`），避免页面拼太多请求。

第二版再做受控写操作（需单独切片和确认）：

- 停止 run、审批 approve/reject、round finish/abort（写操作受 fencing/权限约束）、插件安装/开关；
- 所有破坏性操作二次确认并写入审计/事件；
- 可加 `runs/plugins` 视图、事件流（先轮询，后续 SSE）。

### 2. 登录凭证：一次性 ticket 换 HttpOnly cookie

`<dataDir>/admin.token` 继续作为唯一管理总凭证（0600），不进入页面、不进入 `localStorage`/`sessionStorage`、不放到 URL query。

流程：

1. 用户运行 `truss workbench`（或 `truss workbench login`）；
2. CLI 本地读取 `<dataDir>/admin.token`，以 Bearer admin token 调用宿主申请一次性登录 ticket：
   ```http
   POST /v1/workbench/tickets
   Authorization: Bearer <admin.token>
   ```
   响应 `{ticket, expiresAt}`；ticket 随机、一次性、TTL 60 秒（可配置），只存内存或短期存储；
3. CLI 打开浏览器：
   ```text
   http://127.0.0.1:7777/workbench/#ticket=<ticket>
   ```
   ticket 放在 URL fragment，不随请求发到服务器日志/Referer；
4. 工作台页面读取 fragment，立即 `POST /v1/workbench/session` 提交 `{ticket}`：
   - 宿主校验 ticket 属于 workbench、未过期、未使用（原子消耗）；
   - 成功后签发随机 `sessionID`，返回：
     ```text
     Set-Cookie: truss_workbench=<sessionID>; HttpOnly; SameSite=Strict; Path=/
     ```
   - 清理地址栏 fragment（`history.replaceState`），避免驻留历史记录；
5. 后续工作台请求自动携带该 cookie，宿主只认 session，不认 admin token；
6. 页面 `logout` 调用 `POST /v1/workbench/logout`，宿主删除 session 并 `Set-Cookie` 过期清除。

**统一认证与作用域分离：**

- `truss workbench` 申请的一次性 ticket **只用于换 `truss_workbench` cookie**，不能换 `truss_ui`，也不得自动签发 ticket。
- 工作台登录后，申请插件 UI 时用 `truss_workbench` cookie + CSRF 调插件 ticket 接口（见 0096）；不把 admin token 暴露给页面 JS。
- `truss_ui`（`Path=/ui/<plugin>/`，默认 30 分钟滑动/2 小时绝对上限）与 `truss_workbench`（`Path=/`，30 天滑动/90 天绝对上限）的 cookie 名、Path、TTL、权限完全分开，互不复用；工作台 cookie 不交给 iframe，插件 UI 路由绝不读取或使用 workbench cookie。
- 浏览器 cookie 不按端口隔离（同 host 其他端口也收得到）；本方案是单端口但同源脚本仍不能获得管理员会话，所以插件 HTML 必须继续在 0096 的 sandbox iframe 内运行。

兜底登录（无 CLI 场景）：

- 工作台登录页允许手动粘贴 `admin.token`；
- 仅 loopback 且同源校验通过时，`POST /v1/workbench/session/token` 校验 token 后同样换发 session cookie；
- 输入框提交后清空，页面不保存 token；
- 加失败限速，避免本地暴力尝试。

### 3. 会话存储、过期与滑动续期

会话保存在宿主 dataDir 内，重启后仍可保持登录：

```text
<dataDir>/workbench_sessions.json   # 0600，建议按文件锁或单进程写
```

每条会话只存：

- `idHash`：sessionID 的哈希（不存明文 sessionID）；
- `createdAt`、`lastSeenAt`；
- `idleExpiresAt`；
- `absoluteExpiresAt`；
- `adminTokenFingerprint`（可选：admin.token 轮换后自动失效旧会话）。

过期策略（本机 loopback 默认值）：

- **空闲过期 30 天**：每次成功请求续期至 `now + 30d`；
- **绝对上限 90 天**：无论怎么活跃，达到绝对上限必须重新登录；
- 续期时不需要每个请求都反复 `Set-Cookie`；可限制为距上次刷新超过一定间隔（如 1 小时）再下发新 cookie，减少请求头开销；
- 过期/无效时 API 返回 401，工作台页面停止轮询，展示“登录已过期，请重新运行 `truss workbench`”，并显示手动 token 登录入口；
- 提供显式退出登录，删除当前 session；admin.token 轮换时使全部旧 session 失效；
- 宿主重启后读取持久化 session；若读取失败或文件损坏，全部拒绝并记录日志，不影响宿主启动。

安全属性：

- `HttpOnly`：页面 JS 读不到 sessionID；
- `SameSite=Strict`：跨站请求不携带 cookie；
- `Path=/`：供 `/v1/*` 请求携带；仅宿主管理 API 的 cookie 认证中间件识别，插件 UI 路由（同一端口）绝不读取或复用该 cookie；
- 仅 loopback HTTP 时不能设 `Secure`（不要伪设导致浏览器丢弃）；若未来 HTTPS/远程访问，必须重新设计并启用 `Secure`；
- 管理 API/工作台 API 的写操作要求 `Origin`/`Host` 校验 + 自定义头（如 `X-Truss-CSRF`）或 CSRF token，**拒绝 `Origin: null`**（sandbox iframe 的 opaque origin）或缺失 CSRF 的写请求；拒绝表单式简单跨站 POST；只读 API 的 cookie 认证同样不向 iframe/跨源页面开放；
- 不开放 `Access-Control-Allow-Origin: *`；避免任意网页读取/触发管理操作。

注意：浏览器 cookie 按 host 共享、**不按端口隔离**。因此：

- 同机另一端口（如插件 UI 端口）若同 host，浏览器也可能把 `truss_workbench` cookie 发给该端口；
- 插件 UI 监听器不注册/不读取 admin/workbench 认证；响应不依赖该 cookie；
- 插件页面必须在沙箱 iframe/独立作用域（按 0096），不能同源顶层打开；不允许其读取宿主 DOM/sessionStorage；
- 若未来需要更强隔离，可进一步用不同 loopback hostname 或独立 domain。

### 4. 与 0096 插件 UI 的边界

- 工作台：管理员可信页面，主端口，admin/workbench session cookie；
- 插件 UI：插件包自带页面，0096 沙箱壳/独立作用域，使用**单独的插件 UI ticket/cookie**，只可调用该插件声明并授权的 tool；
- 两者可以复用 ticket/cookie 的内部实现，但 session 类型、cookie 名称、路径/权限、校验入口必须分开；
- 工作台可以列出插件并提供“在新页面打开插件 UI”的入口，但不能把管理 cookie 交给插件页面，也不能直接把它塞进无沙箱 iframe。
- 工作台点击插件 UI 统一走“用 workbench cookie + CSRF 申请一次性 `truss_ui` ticket → 新 tab 打开 `/ui/<plugin>/#ticket=...` → 0096 壳页 `POST /ui/<plugin>/session` 换 cookie”，不要在 0099 另写一套插件 UI ticket/session。

### 5. 页面实现约束

- 原生 HTML/CSS/JS，Go `//go:embed` 嵌入；不引入 Node/npm 构建链；
- 路由：工作台静态页 + 现有 `/v1/*` admin API（同时接受 Bearer admin token 与 workbench session cookie）；
- 页面轮询刷新状态（如 2～5 秒）即可，第一版不需要 WebSocket/SSE；
- 大列表做分页/限制与截断，避免一次读出大量 run/input/output 拖垮浏览器；
- 输出中可能包含插件密钥、审批信息等，展示前按字段脱敏/截断；
- 只读视图不能绕过原有权限：goal/round/run/plugin 的读取仍走现有 store/service，不直接读任意文件路径（防路径穿越）。

### 6. 需要补/复用的接口（示意）

- `GET /workbench/`：嵌入页面与静态资源；
- `POST /v1/workbench/tickets`：admin Bearer 申请一次性 ticket；
- `POST /v1/workbench/session`：ticket 换 session cookie；
- `POST /v1/workbench/session/token`：手动 admin token 兜底换 cookie；
- `POST /v1/workbench/logout`：退出登录；
- `GET /v1/workbench/me`：会话状态/过期时间（页面探测登录）；
- 只读列表/详情尽量复用现有 `/v1/projects`、`/v1/project/...`、`/v1/runs`、插件、goal、审批 API；缺聚合时加少量只读接口；
- 旧 `/demo/`：302 到 `/workbench/`。

### 7. 切片

切片 A（登录基础，先做）：

1. workbench session store（哈希存储、滑动+绝对过期、持久化、admin token 轮换失效）；
2. `truss workbench` CLI 申请 ticket 并打开 URL；
3. Host ticket/session/cookie/CSRF/401 中间件；
4. 手动 token 兜底登录、logout、`me`；
5. 测试：ticket 一次性/TTL/重放、cookie 属性、续期与绝对上限、重启保持、退出/轮换失效、UI 端口不接受 admin cookie。

切片 B（只读工作台 + 替换 demo）：

1. 嵌入 `/workbench/` 页面：登录/过期提示、概览、项目、workflow、run 列表/详情、round/journal、插件、goal、审批；
2. 需要时增加只读聚合接口；
3. `/demo/` -> `/workbench/` 重定向；
4. 页面 CSP/no-store/no-referrer、输出截断/脱敏；
5. 测试：静态资源、登录后读取、401 过期行为、基本 E2E/页面冒烟。

切片 C（可选，beta 后）：

- 受控写操作（确认框 + CSRF + 审计）；
- `runs/plugins` 视图、事件轮询/SSE、插件 UI 新页入口；
- 更细的筛选、搜索与错误诊断展示。

## 后果

- `/demo/` 从演示壳升级为可日常使用的工作台，人类排查/验收不再完全依赖 CLI/JSON；
- admin token 不再长期停留在页面 `sessionStorage`，改为 HttpOnly 会话 cookie，且支持滑动过期/绝对上限/退出/轮换失效；
- 本机使用需要一次 `truss workbench` 登录，之后较长时间免登录；过期或宿主/凭证变化后重新运行即可；
- 增加会话存储、CSRF/Origin 校验、cookie 认证中间件和页面维护成本；需要持续注意 cookie 不按端口隔离的边界，以及插件 UI 不得共享 admin 凭证；
- 工作台若纳入本轮收口，会扩大 beta 的改动面；按切片控制：至少 A+B 只读版可进 beta，C 的写操作不阻塞发布。


## 实施记录（2026-12-24）

- 原型：20 张 light/dark HTML 已归档 `docs/workbench/prototypes/`。
- 已实现：`/workbench/` 嵌入原生 HTML/CSS/JS（light/dark），替换 `/demo/` 重定向；`truss workbench`/`truss plugin ui` 读 admin.token 申请 60 秒 ticket 并打开 URL；`/v1/workbench/tickets|session|session/token|logout|me|snapshot`；`truss_workbench` HttpOnly/SameSite=Strict/Path=/，30 天滑动/90 天绝对，dataDir 持久化哈希 session+CSRF，admin token 指纹轮换失效；cookie 认证管理 API，写请求要求同源 Origin + `X-Truss-CSRF` 并拒绝 `Origin: null`；工作台内 Open UI 用 cookie+CSRF 申请插件 ticket 新 tab 打开。只读页面覆盖 Overview、Log viewer、Projects、Workflow runs、Rounds & journal、Plugin manager。
- 尚未完成：Goals & approvals 聚合、Workflow choreographer、Build plugins 只留原型入口；审批/starting 响应与 0096 的剩余安全验收仍待后续。

- 0099 续（2026-12-24）：workbench snapshot 接真实 goals（项目 goals 文件）与 approvals（runtime 内存），新增只读 workflow 定义读取，页面 Goals & approvals / Workflow choreographer 不再占位；Build plugins 仍后续；sign-in 两张原型按用户要求移除，保留实际登录引导与 ticket→cookie 流程。

- 修正（2026-12-24）：按用户要求恢复 sign-in light/dark 原型；手动 token 登录不跳转原因是 `.signin`/`.shell` 的 display 覆盖 `hidden`，补 `[hidden]{display:none!important}`；手动 token 成功路径已加回归测试。

- 0099 剩余切片落地（2026-12-24）：English/中文切换覆盖工作台（含 sign-in、导航、所有视图/表格/空状态/提示；默认跟随 navigator.language，localStorage 只存语言）；Build plugins 从占位改为只读显示 dataDir/src 源码目录、CLI 构建步骤与 build 日志；补充工作台 JS 语法检查；新增真实 Edge CDP E2E 脚本（tests/e2e/e2e_workbench_browser.mjs），但本轮 DSH 沙箱下 Edge headless 多次启动失败/退出，未取得浏览器 E2E 通过结果，不能标注完成。

- 浏览器 E2E（真实 InPrivate Edge，CUA 人工驱动）：手动 token 登录后 sign-in 隐藏、工作台显示；English/中文切换成功（标题/导航/视图文本同步变化）；Build plugins 只读页显示 Source folders / Build plan / Build history；HTTP 401→登录后 /v1/workbench/snapshot 200。无头 Edge CDP 脚本保留于 tests/e2e/e2e_workbench_browser.mjs（DSH 沙箱内启动不稳定，未作为通过依据）。

- 2026-12-24 CR-371～CR-374 修复：异步入口把主 stack 的 Store 解析到目标项目 runs/workflows（starting 占位/超时读取/失败落盘）；启动复用已有非空 admin.token，显式替换文件才轮换并使 session 指纹失效；withAuth 的 routine 落盘每 60 秒节流（login/logout/过期清理立即），并在 lookup→relock 后重新检查会话仍存在，删除窗口不再注入 admin 身份；成功调用附审批元数据等前项保持。
