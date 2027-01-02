# 0117 工作台体验升级：本机免登录、插件 UI 独立访问、Workflow 用途说明、Logs 双栏与 Hooks 编辑区

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0117",
  "title": "工作台体验升级：本机免登录、插件 UI 独立访问、Workflow 用途说明、Logs 双栏与 Hooks 编辑区",
  "date": "2027-01-02",
  "status": "accepted",
  "milestones": [],
  "roundId": "20270102T081030-3128787a",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

工作台（0099 / 0101）已经把 `/workbench/` 做成单 exe 内的本地控制台，覆盖 Run / Round / 审批 / 插件管理 / Hooks / Goals 等操作，但实际使用中有四处明显摩擦：

1. **本机访问仍要登录，插件 UI 还要额外会话**：工作台使用 30 天滑动 / 90 天绝对上限的 `truss_workbench` 会话；插件 UI 另有一套 30 分钟滑动 / 2 小时绝对上限的 `truss_ui` 会话，且当前实现明确不读取工作台 cookie。直接打开 `/ui/<name>/`、收藏插件 UI 链接或标签页放久后都会回到未登录提示，只能再运行 `truss plugin ui` 或从工作台点 Open UI。很多插件 UI 本身完全可以独立运行，不应强制经过工作台。
2. **Workflow 不知道用来干什么**：当前 `truss.project/workflows/*.json` 只有 `schemaVersion` 和 `nodes`，没有用途说明字段；Workflow 的用途只散落在 ROADMAP 的 Workflows 表、AGENTS 和 `projecttemplates.WorkflowDescription` 的内置硬编码说明里。工作台 Workflow choreographer 页面只显示 id、项目和节点列表，看不到“这条流是干什么的、什么时候用”。
3. **Logs 缺解释、密度低**：工作台 logs 页面直接展示原始事件名、字段摘要和折叠的原始 JSON，没有面向用户的解释。宿主事件流中大量是工作台轮询产生的 `http.request`（实测最近 200 条全部是它，真实事件被挤出内存窗口）；启动恢复类固定消息（`goals.recovered` 等）只写到 stderr/`truss.log`，不进入事件流。每条日志是一张单列卡片，页面右侧大片空白，信息密度低。
4. **Hooks 编辑区局促**：17 个提示词模板纵向排布，每个模板只有一个 `rows="2"` 的小 textarea；文本框窄、短，边框/字号与整页风格不统一，17 个模板与底部的实时预览离得远，修改长提示词很费劲。

2027-01-02 用户明确要求：本机免登录（工作台和插件 UI 都要），插件 UI 可以独立直接访问；Logs 使用左右分栏；Workbench 页面先写详细 devnote，再列详细任务开工。

## 目标与非目标

### 目标

- **本机免登录**：本机回环访问工作台和插件 UI 时，直接进入，不再出现登录页、不需要一次性 ticket、不需要先运行 `truss workbench` / `truss plugin ui`。保留现有 HttpOnly + SameSite=Strict 会话、写请求 Origin + CSRF 校验；默认本机免登录，可通过启动参数恢复强制登录。
- **插件 UI 独立**：`/ui/<name>/` 可以直接打开，不依赖工作台；工作台只是可选入口。`truss plugin ui` 和现有 ticket/壳页流程仍兼容。
- **Workflow 用途可见**：每条 workflow 自带用途说明，agent 和工作台读同一份；Workbench Workflow 页显示用途、节点和原始定义（折叠）；未填写时给出明确的兜底提示。
- **Logs 左右分栏**：左侧高密度日志列表 + 右侧选中日志详情；常见固定事件翻译成人话；保留原始事件名、字段和 JSON 供排障；默认收拢高频低价值请求日志。
- **Hooks 编辑区重做**：分组导航 + 宽编辑区 + 实时预览；文本框占满宽度、最小高度充足、自动增高，样式与工作台统一；保留现有覆盖/继承/保存确认/预览不丢焦点等语义。

### 非目标

- 不做全站视觉重设计，不改工作台侧栏 10 个页面的信息架构（只改上述页面），不做移动端专门适配（保持基本响应式可用即可）。
- 不改 workflow 执行语义、节点 schema（除新增可选用途说明字段）、hook 的 allow/block 判定、模板 key/占位符白名单、操作权限模型。
- 不改后台日志格式和 CLI `truss logs` 输出；不重写历史日志；解释是工作台前端的展示层。
- 不移动 `v2.7.11-alpha` tag、不发 Release；本轮只改 `main`，作为 post-release 改动记录。

## 备选方案

### 1. 本机登录与插件 UI

- **A. 保留现状，只优化文案和引导**：安全边界不变，但用户每次打开工作台/插件 UI 仍要处理登录或 ticket，直接打开 `/ui/<name>/` 仍失败；没有解决核心痛点，不采用。
- **B. loopback 裸放行所有请求**：本机任何请求直接按管理员处理，最省事；但任意本机程序或网页可触发写操作，直接破坏 0099 已拒绝的 CSRF/Origin 安全边界，不采用。
- **C. 本机免登录，但自动建立现有受保护会话（采用）**：本机符合条件时，服务端自动创建原本的 `truss_workbench` / `truss_ui` 会话并下发 HttpOnly cookie；页面不展示登录页/ticket，后续写请求仍然要求同源 Origin + CSRF，插件 iframe 仍然是 sandbox。非本机/转发请求/显式强制登录时沿用现有登录和 ticket 流程。
- **D. 插件 UI 复用工作台 cookie**：可以少登录，但把插件 UI 绑定到工作台、扩大工作台 cookie 的作用域，违背“插件 UI 可以独立运行”的需求，不采用。

### 2. Workflow 用途说明

- **A. 只在工作台前端写死内置 workflow 的说明**：实现快，但自定义 workflow 仍然没有说明，且和工作台/ROADMAP 会继续漂移，不采用。
- **B. 从 ROADMAP 的 Workflows 表解析说明**：已有文字可复用，但新项目或没写 ROADMAP 的自定义 workflow 容易缺失，工作台要解析 Markdown 表格，不采用。
- **C. 在 workflow 定义中新增可选的 `description` 字段（采用）**：与 `ProjectSpec.description`、`WorkflowInput.description` 命名一致；内置模板和仓库 workflow 填好，agent 可直接读文件，工作台从同一份定义读取；缺失时回退内置默认说明或明确的未填写提示。
- **D. 新增 `explain` 字段**：用户记忆中是这个叫法，但仓库现有 schema 没有先例、`description` 已被项目与输入字段使用；避免双字段/双口径，不采用（不在本轮引入 `explain` 别名）。

### 3. Logs

- **A. 只改 CSS 加宽/缩小卡片**：布局略有改善，但没有解释和筛选，密度问题仍在，不采用。
- **B. 后端把日志消息直接替换成自然语言**：会改变 CLI/日志文件/排障语义，且多语言难统一，不采用。
- **C. 前端解释词典 + 左右分栏 + 原始信息保留（采用）**：后台日志格式不变；工作台对常见事件名给出中英文解释，按字段补充关键对象；列表和详情双栏；原始字段/JSON 放右侧详情；高频 `http.request` 默认隐藏，可随时打开；未知事件保留事件名和字段。
- **D. 新建结构化日志/事件解释服务**：改动面大、收益低，本轮不采用。

### 4. Hooks 编辑区

- **A. 只把 textarea 调大**：缓解但不解决 17 个模板堆叠、预览太远、风格不统一的问题，不采用。
- **B. 每个模板一个弹窗编辑**：编辑长文本更宽敞，但切换成本高、预览和上下文割裂，不采用。
- **C. 左侧分组模板导航 + 右侧宽编辑区 + 实时预览（采用）**：保留现有 17 个 key 和配置语义，按使用时机分组；右侧只编辑当前模板，textarea 占满宽度并自动增高；预览和参数插入放在编辑器附近；保存/重置固定。
- **D. 改成整页纯文本编辑器**：对非代码用户不友好，也容易丢失“哪个模板影响什么”的解释，不采用。

### 5. 本机免登录开关

- 默认开启本机免登录；`truss serve -require-local-auth` 强制所有访问登录，`-daemon` 启动时同样透传。
- 不提供无认证的“仅 loopback 就把所有 `/v1` API 当管理员”的旁路；本机免登录只影响会话自动建立和页面入口。

## 决策

### 1. 本机访问定义与会话建立

- **本机访问判定**：请求的远端地址是回环地址（`127.0.0.0/8` 或 `::1`），Host 通过现有 `LocalHostOnly` 白名单（`127.0.0.1` / `localhost` / `[::1]`），不带任何代理转发头（`Forwarded`、`X-Forwarded-For/Host/Proto/Port/Server/Prefix/Ssl/Scheme`、`X-Real-IP`、`X-Client-IP`、`CF-Connecting-IP`、`True-Client-IP`、`X-Original-Forwarded-For`、`X-Original-URL`、`X-Original-Host`、`X-Rewrite-URL`、`Via` 等），且浏览器同源信号允许自动建立会话：`Sec-Fetch-Site` 缺失、`same-origin` 或 `none`；`cross-site`/`same-site`/未知值拒绝；若请求带 `Origin`，必须与当前 Host 同源（scheme+host，Host 大小写归一；`Origin: null` 拒绝）。任一条件不满足，按非本机/严格处理。本地反代、SSH 隧道或端口转发若改写 Host 且不加转发头，服务端无法识别，必须显式 `-require-local-auth`。
- **开关**：`truss serve` 新增 `-require-local-auth`（默认 `false`）；开启后即使是本机访问也要求登录。该值随 `-daemon` 透传，前台/后台行为一致。
- **工作台**：在 `GET /v1/workbench/me` 请求时，若没有有效 `truss_workbench` 会话且符合本机免登录条件，由服务端使用现有会话创建逻辑自动建立会话、下发 HttpOnly + SameSite=Strict cookie，并在响应中返回 `localNoAuth: true`；已有会话正常复用。`/v1/workbench/session` 与 `/v1/workbench/session/token` 响应也带该字段，工作台前端把它记入 `state.me`。
- **插件 UI**：在 `GET /ui/<name>/session` 请求时，若没有有效 `truss_ui` 会话且符合本机免登录条件，按现有会话签发逻辑自动建立 `truss_ui` 会话（HttpOnly、Path `/ui/<canonical>/`、SameSite=Strict、同样 TTL 与 asset token），返回 `{ok, csrf, asset, expiresAt, absoluteExpiresAt}`，并带 `Cache-Control: no-store` 等安全头。壳页的首次 `GET session` 因此不再需要 ticket 或工作台。短名/别名访问 `/ui/<alias>/...` 的 GET/HEAD 会 302 到规范身份 `/ui/<publisher%2Fname>/...`（保留 tail/query）；POST 直接按规范身份处理，会话/cookie Path/asset/API 统一用规范身份。过期的 `#ticket=` 链接在本机模式会回退 `GET session` 继续加载，严格模式仍显示 ticket 错误。
- **不强依赖工作台**：`/ui/<name>/` 直接访问的壳页、asset token、API 调用均不读取 `truss_workbench` cookie；工作台 Open UI 和 `truss plugin ui` 使用的一次性 ticket 流程保留并兼容。
- **保留写保护**：工作台写请求继续要求同源 `Origin` + `X-Truss-CSRF`；插件 UI 的 `POST /api/call`、`GET /api/calls` 继续要求 `truss_ui` cookie + CSRF + Origin；`/assets/` 仍用 asset token 或 cookie；iframe 仍是 `sandbox="allow-scripts"` 不含 `allow-same-origin`；任何响应不向页面 JS 暴露 admin token。
- **登录页/退出**：本机免登录生效时，工作台前端不显示登录页，并隐藏/禁用 Sign out（否则登出后下一次请求又被自动登录，产生误导）；显示“本机免登录 / Local no-login”标识。严格模式（`-require-local-auth` 或非本机）保留原登录页、手动 token 兜底和 Sign out。初始页面用 `#booting` 占位，避免本机模式先闪一下登录页。会话失效（401）时前端先重试 `GET /v1/workbench/me` 补会话；成功继续停留在工作台（写操作提示重试，不自动重放），只有补会话失败才回登录页。
- **CLI**：`truss workbench`、`truss plugin ui` 保留为一次性 ticket 快捷方式（自动完成登录，兼容严格模式/旧脚本，不要求管理员手动输入 token）；本机直接打开 `/workbench/` 和 `/ui/<name>/` 免登录。`-require-local-auth` 在 `truss serve` 与无子命令宿主入口均可用，`-daemon` 透传。

### 2. Workflow 用途说明

- `twc/project.WorkflowDAG` 增加可选 `Description string \`json:"description,omitempty"\``；`ParseWorkflowDAG` 接受并保留；旧 workflow 文件不带该字段仍然合法（向后兼容）。
- 工作台 snapshot 的 `workflows[]` 增加 `description`：优先取 workflow 文件的 `description`；为空时由后端回退到内置默认说明（`projecttemplates.WorkflowDescription` 扩展覆盖 default/devnote/cr/page/release）；仍为空则空字符串，前端显示“未填写用途说明”。
- 仓库 `truss.project/workflows/{default,cr,devnote,page}.json` 和内置 workflow 模板补上用途说明；说明要面向“什么时候用这条流”，不是只重复节点列表。
- Workbench Workflow choreographer 页面：每个 workflow 面板展示用途说明（缺失时明确提示）、节点列表；原始 JSON 继续默认折叠；增加中英文文案。`truss workflow list` 保持现有“一行一个 id”的输出，避免破坏脚本。
- 不引入 `explain` 别名；用户以后若要改名，可单独做兼容迁移。

### 3. Logs 页面

- **布局**：Logs 页改为左右分栏（左侧约 60% 日志列表，右侧详情面板；≤1180px 自动上下堆叠）；列表使用紧凑行风格，不再把每条日志做成占据整行的小卡片。列表顶部保留搜索、级别、项目筛选，并增加“隐藏 HTTP 请求”开关（默认隐藏 `http.request`）与当前/总数提示；列表按时间倒序（最新在上），选中默认最新可见条目；刷新/SSE 保持选中。
- **解释**：前端事件解释词典（中文/English）覆盖工作台真实事件流（`app.started`、`admin.token`、`http.request`、`plugin.*`、`bus.*`、`runs.cache.cleanup.failed`、`round.journal.*`、`capability.*` 等），解释可以引用字段（项目、插件、run、错误）；未知事件显示原始事件名和字段摘要，不回退到空白。`goals.recovered`、`runs.recovered`、`registry.recovered`、`datadir.permissions.repaired` 等启动/恢复行目前经 `slog` 写到 stderr/`<data>/truss.log`，不进入 `lg`/events.jsonl；词典可保留前向兼容条目，但不把它们当工作台事件流样例。`http.request` 的真实字段是 `method`/`path`/`ms`；展示层对 `/ui/<name>/assets/<token>/` 做 `<redacted>` 脱敏。
- **详情**：点击/选一行后右侧显示完整解释、级别/时间、全部字段（长值可滚动）和原始 JSON；默认选中当前列表第一条可见日志；刷新/SSE 更新时保持当前选中的事件 key（若仍存在）。`admin.token` 等事件只显示路径等既有字段，不泄露 token。
- **事件保留与采样**：`logging.Logger` 的内存 recent 窗口改为 2000 条环形缓冲（`Crash` 崩溃现场仍只写最近 200 条）。工作台专用日志源从 `lg.Recent(2000)` 精选“最近最多 200 条非 `http.request` 事件 + 最近最多 100 条 `http.request` 事件”，合并后按原始时间顺序返回；snapshot/SSE 优先使用该源，取 200 条。这样 `http.request` 洪水只挤掉更早的 HTTP 事件，不会挤掉真实事件；早于 2000 条窗口的事件无法恢复。`/v1/logs`、CLI `truss logs`、`events.jsonl`/`framework.log` 格式与行为保持原样，工作台只是比原来更合适地采样展示。

### 4. Hooks 编辑区

- 保持 17 个 key、占位符白名单、全局/项目覆盖与继承规则、保存前二次确认、非法配置忽略等 0101 语义不变，只重构页面呈现。
- 页面结构：顶部项目/作用域选择与路径信息；左侧按使用时机分组的模板导航（会话开始 / 编辑前 / 编辑后 / 停止与 Goal），每项显示 key、中文/English 名称、覆盖/继承状态；右侧显示当前模板的说明、覆盖开关、大 textarea（占满宽度、最小高度约 240px、可随内容增高）、字符计数、参数插入、实时预览、保存/重置按钮。
- 样式与整页统一：使用现有面板、圆角、边框、字体和明暗主题变量；textarea 与页面背景/边框一致，不再使用局促的 2 行小框。保留“实时预览不重绘 textarea/不丢焦点”的既有行为（CR-378），以及全局/项目保存确认（CR-379）。
- 未保存更改提示与离开保护保持；保存/重置失败提示保持；切换模板/作用域时正确处理草稿（沿用现有策略并在 UI 上可见）。

### 5. 文档与发布边界

- 同步更新 `docs/workbench.md`、`docs/plugin-ui.md`、`docs/cli.md`、`docs/quickstart.md`、`docs/twc-schemas.md`（workflow description 字段）；`README.md` 中如有“需要登录”的旧描述一并修正；更新 ROADMAP changelog 与 ledger 状态。
- 本轮不改 `.github/release-notes/v2.7.11-alpha.md` 的 tag 口径，不移动 tag、不触发 Release。

## 实施切片与详细任务

> 任务按依赖拆成 5 个切片；每个任务完成时必须有对应测试或明确的验证证据。最终由 lead 统一运行默认 workflow、浏览器检查并提交。

### Slice 0：devnote 与索引

- **T01** 写本 devnote，补全决策/备选方案/后果；运行 `index-build` 更新 `.devnote/README.md`、ROADMAP 决策索引；确认 `records-validate` 与 `index-check` 通过。
- **T02** 维护 ROADMAP 变更记录、ledger `stageNote/readmeStatus/acceptanceBaseline` 的必要状态（最终收尾时）。

### Slice 1：Workflow 用途说明（后端与数据）

- **T03** `twc/project` 增加 `WorkflowDAG.Description`，解析/校验/测试覆盖：有 description、无 description、非法 JSON 的既有行为不变。
- **T04** 内置 workflow 模板（default / devnote / cr / page / release 中实际存在的模板）补齐 `description`；`projecttemplates.WorkflowDescription` 覆盖 page 等内置说明；更新仓库 `truss.project/workflows/*.json` 四条 workflow 的用途说明。
- **T05** Workbench snapshot 的 `workflows[]` 增加解析后的 `description`（文件优先，内置默认回退）；补单测，确认现有字段不变、旧无 description 文件仍能读取。
- **T06** 更新 `docs/twc-schemas.md` 的 WorkflowDAG 字段说明与示例，标注字段可选与回退策略。

### Slice 2：本机免登录与插件 UI 独立访问（后端）

- **T07** 新增本机访问判定（回环 RemoteAddr + 已有 LocalHostOnly Host 白名单 + 扩展转发头 + `Sec-Fetch-Site`/同源 `Origin`）与 `-require-local-auth` 开关（serve/顶层宿主入口/daemon 透传）；补测试。
- **T08** 工作台：`/v1/workbench/me`（及 session/token 响应）在符合条件时自动建立现有 `truss_workbench` 会话并返回 `localNoAuth`；严格/非本机/转发请求保持 401 与登录页路径；写请求 Origin + CSRF 保护回归。
- **T09** 插件 UI：`GET /ui/<name>/session` 在符合条件时自动建立独立 `truss_ui` 会话；直接 `/ui/<name>/` 无需工作台；ticket 流程、cookie 路径/TTL、asset token、iframe sandbox 均不变；严格/非本机/转发请求仍走未登录或 ticket。
- **T10** 新增认证回归测试：本机自动会话成功、`-require-local-auth` 下失败、非回环 RemoteAddr/带 `X-Forwarded-For` 失败、非本机 Host 仍 403、无 CSRF/跨源写请求仍 403、旧 ticket 测试通过。

### Slice 3：Workbench UI（工作流说明 / Logs 双栏 / Hooks 编辑区 / 本机模式）

- **T11** Workflow choreographer：显示 workflow 用途说明（缺失提示）、节点列表、原始 JSON 折叠；中英文文案；不改 `truss workflow list`。
- **T12** Logs 前端解释词典（中英文）+ 字段模板；真实事件流解释、未知事件回退；不泄露敏感字段；asset token 展示层脱敏；补 JS 行为测试或浏览器断言。
- **T13** Logs 左右分栏布局/CSS：紧凑列表、选中详情、搜索/级别/项目筛选、默认隐藏 `http.request` 开关、最新在上（数组逆序，不按日内时间）、选中保持、响应式堆叠；保留 Build 页日志与快捷键行为；更新/新增 UI 测试。配套日志后端：recent 窗口 2000 环形 + 工作台采样 200 非 HTTP + 100 HTTP（`/v1/logs`/文件不变）。
- **T14** Hooks 编辑区重做：分组导航、当前模板说明/覆盖状态、宽 textarea（占满宽度、最小高度、自动增高）、字符计数、参数插入、实时预览、保存/重置固定操作、中英文；保留 CR-378/CR-379 行为；更新现有 hooks JS 测试。
- **T15** 本机模式 UI：使用 `/v1/workbench/me` 的 `localNoAuth` 隐藏登录页/退出并显示“本机免登录”标识；严格模式保留登录/退出；`#ticket` URL 兼容；补 JS/HTTP 测试。
- **T16** 浏览器 E2E/冒烟：本机无 cookie 直接打开 `/workbench/` 与 `/ui/<name>/`；Logs 双栏筛选/选中；Workflow 用途显示；Hooks 编辑区宽度/预览/保存；严格模式仍显示登录（若浏览器环境不可用则记录替代验证）。

### Slice 4：文档与收尾

- **T17** 更新 `docs/workbench.md`、`docs/plugin-ui.md`、`docs/cli.md`、`docs/quickstart.md`、`README.md` 中登录/插件 UI/Logs/Hooks/Workflow 说明；同步文档版本头（最后核对日期 2027-01-02）。
- **T18** 更新 ROADMAP changelog、ledger 状态与生成物；运行 `cr_ledger.py render`、`index-build`；执行 `truss run -workflow default .`（11 节点）与浏览器验证；确认 `.github/release-notes/v2.7.11-alpha.md` 未改、tag 未动。
- **T19** 独立 review：检查安全边界（本机判定、转发头、CSRF/Origin、cookie/iframe 隔离）、向后兼容、文档漂移、测试覆盖；修复 review 发现后再跑默认 workflow。
- **T20** 提交（DCO 签署）并只推送 `main`；round finish；记录验证 run id 与遗留项。

## 详细设计补充

### Logs 常见事件解释示例

- `app.started`：宿主已启动（地址、版本）；`admin.token`：管理员 token 文件位置（只显示路径）。
- 启动/恢复类 `slog` 行（`goals.recovered`、`runs.recovered`、`registry.recovered`、`registry opened`、`datadir.permissions.repaired`、`goals.recovery.issue` 等）写到 stderr/`<data>/truss.log`，不进入工作台事件流；工作台 Logs 的 `lg` 事件流以 `app.started`、`admin.token`、`http.request`、`plugin.*`、`bus.*`、`runs.cache.cleanup.failed`、`round.journal.*`、`capability.*` 等为主，另有非 HTTP 事件在 2000 条内存窗口内被优先保留。
- `plugin.installed` / `plugin.install.failed` / `plugin.activate.failed` / `plugin.uninstalled` / `plugin.uninstall.failed`：插件安装/卸载结果；`plugin.call.denied`、`plugin.call_record.failed`：插件调用被拒或调用记录失败。
- `host.ready.failed`：宿主就绪失败，展开 error；`http.panic`：HTTP 处理 panic；`http.request`：访问日志（默认隐藏；打开后显示真实字段 `method`/`path`/`ms`，路径中 asset token 脱敏）。
- `runs.cache.cleanup.failed`、`round.journal.append_failed`、`round.journal.error_record_failed` 等：运维异常，给出“发生了什么 + 可能影响 + 展开 error”。

### 本机判定的安全理由

- 0099 的核心威胁是“任意网页向 loopback 发请求”和“本机伪造 Host / DNS rebinding”。`LocalHostOnly` 已限制 Host；本机免登录只在 RemoteAddr 回环、无转发头、`Sec-Fetch-Site`/`Origin` 同源信号允许时自动建立**受保护会话**，不绕过写请求的 Origin + CSRF 与 cookie SameSite=Strict。被拒绝的跨站/同站其他端口/跨源请求不会创建会话或写会话文件。
- 不读取 `truss_workbench` cookie 给插件 UI 使用，避免扩大 cookie 作用域；插件 UI 与工作台各自独立会话，插件 UI 不要求工作台在线/已登录（除本机自动会话外，原有 ticket 仍可用）。
- 本机上的任意程序/扩展本来就可以读取本机文件、调用本机端口；本机免登录是用户明确选择的便利性取舍。严格模式开关保留给共享机器/排障场景。

### 验收标准

- 本机访问 `http://127.0.0.1:<port>/workbench/` 直接进入工作台，无登录页；本机访问 `/ui/<name>/` 直接加载壳页并可用插件工具，无需 ticket/工作台；短名/别名 302 到规范 URL 后会话/cookie Path/asset/API 一致；`-require-local-auth` 下恢复原登录/ticket 流程；非回环/转发头/跨站信号不能自动登录。
- 本机模式写操作仍需同源 Origin + CSRF，缺少/错误时 403；插件 iframe 仍为 sandbox，无 admin token 暴露；现有 ticket 测试与 cookie TTL 不变。
- Workflow 页显示每条 workflow 的用途说明；仓库四条 workflow 与内置模板有说明；无 description 的自定义 workflow 显示兜底提示；旧 workflow 文件不因缺字段失败。
- Logs 页左侧列表 + 右侧详情，最新在上、默认选中最新可见条目；常见事件有人话解释；原始 JSON 可查；搜索/级别/项目/隐藏 HTTP 请求筛选生效；自动刷新不打断选中；窄屏可堆叠；日志后端保留 2000 条内存窗口，工作台采样优先保留非 HTTP 事件，`/v1/logs`/文件/CLI 不变。
- Hooks 页左侧分组导航 + 右侧宽编辑器；textarea 占满编辑区且可写多行；预览实时更新不丢焦点；覆盖/继承/保存确认/全局-项目作用域行为与既有测试一致；明暗主题风格统一。
- 文档、ROADMAP、ledger、索引同步；`truss run -workflow default .` 通过；无 tag/Release 移动。

## 后果

- **正面**：本机打开工作台/插件 UI 不再反复登录；插件 UI 真正独立；Workflow 用途对用户和 agent 可见；Logs 从原始事件流变成可读的操作记录；Hooks 编辑长提示词更舒服，减少误操作。
- **成本与风险**：本机免登录扩大本地信任面（已明确取舍并保留严格开关）；认证/会话代码改动需要严格回归 CSRF/Origin/cookie/转发头边界；Workbench 前端单文件较大，Logs/Hooks/Workflow 多处结构改动需要更新现有 Node-in-Go UI 测试；Workflow 新增字段需要兼顾旧文件兼容与文档同步。
- **后续可做**：日志解释覆盖更多自定义事件、事件到 Run/Plugin 的快捷跳转、Hooks 模板搜索/草稿持久化、Workflow 用途在 Run/Goal 列表展示、强制登录的图形化开关等；均不影响本轮验收。

## 关联

- 0096 插件 Web UI（壳页、sandbox iframe、ticket/cookie/asset token、CSP）。
- 0099 工作台与工作台登录会话（ticket/cookie/CSRF、30 天滑动/90 天绝对上限）。
- 0101 工作台受控控制台（Slice 1–5、Hooks 模板配置、SSE、CR-378/CR-379）。
- 0087 / 0088 标准记录与 workflow inputs；0116 开发模式（本轮不涉及模式切换）。
- 本轮验证与实施记录见后续提交、ROADMAP changelog 与 `.codereview/`。

## 实施与验证记录

- 2027-01-02 实现完成：认证后端新增 `localNoAuth` 本机自动会话（`Sec-Fetch-Site`/同源 `Origin` + 扩展转发头校验、短名 302 规范身份、`no-store`、过期 ticket 回退）、Workflow `description` 字段与快照/页面展示、Logs 后端 2000 条环形窗口 + 200 非 HTTP/100 HTTP 工作台采样 + 前端双栏/解释/脱敏/恢复、Hooks 分组导航/宽编辑区/字节计数/dirty 确认；同步用户文档与 E2E 脚本。
- 集成验证：`truss run -workflow default .` 通过（run `20270102-084923-13cb` 首轮集成；最终 UI 集成后 run `20270102-090513-09e4`，11 节点全 ok）。浏览器 E2E（Edge headless，`tests/e2e/e2e_workbench_browser.mjs`）两种模式均通过：本机免登录（工作台直开、插件 UI 短名 302 直开且 iframe 加载、Logs 双栏/隐藏 HTTP、Hooks 17 模板/4 分组/宽编辑区、Workflow 4 条用途说明）与严格模式（登录页、token 登录、Sign out、上述页面检查）。
- 独立 review 结论：无 P0；原 P1 安全/实现项均在实现前修复。残余 P2 边界（如自动拉起宿主不继承严格模式、CSRF 并发 single-flight 已补）按需要后续处理；不阻塞本轮。
- 发布边界：本轮为 `v2.7.11-alpha` tag `@ 3fa1fd7` 之后的 post-release 改动，未升版本、未移动 tag、未触发 Release、未修改 `.github/release-notes/v2.7.11-alpha.md`。
- 2027-01-02 性能修复（Workflow runs 实测卡顿）：snapshot `runs[]` 改轻量摘要，完整记录由 `GET /v1/runs/{id}` 按需读取；前端默认显示最近 50 条摘要并支持 Load more，展开时才请求/缓存详情并支持失败重试，原始 JSON 仅在详情加载后出现；SSE/轮询在 run 摘要签名未变时跳过整页重绘，只更新顶栏信号，展开与滚动状态保留。实测 200 条 run JSON 920,776 → 85,233 字节、整份 snapshot 931,055 → 93,739 字节；`truss run -workflow default .` run `20270102-092953-14af` 通过（11 节点全 ok）；真实 Edge E2E 实测首屏 50 行且 0 个详情请求/预渲染、展开仅 1 次详情请求并显示 11 个步骤与原始 JSON、自动刷新 3.3 秒内表格节点未替换而时间戳更新、Load more 后 100 行且展开保持。
