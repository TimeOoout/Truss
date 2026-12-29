# 0106 017–018 反馈：插件 UI 资源令牌、项目注册管理与 MCP 文档入口

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0106",
  "title": "017–018 反馈：插件 UI 资源令牌、项目注册管理与 MCP 文档入口",
  "date": "2026-12-29",
  "status": "accepted",
  "milestones": [],
  "roundId": "20261229T144011-97acaa06",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

Bot-Lienis 的 `lienis-site` 插件 UI 与实例管理在 v2.7.4-alpha 上遇到两条反馈：

- **017**：插件 HTML 在内联 `<link>` / `<script src>` 中用相对路径引用 `ui/style.css`、`ui/app.js`。壳页把插件页放进 `sandbox="allow-scripts"`（无 `allow-same-origin`）的 iframe 后，浏览器把不透明源发起的资源请求当作跨站，不携带 `SameSite=Strict` 的 `truss_ui` cookie；资源路由只认 cookie，于是 `/ui/<name>/assets/style.css` 返回 401，页面只剩裸 HTML。文档同时漏写了项目 runtime 冷启动的 503 `starting` 重试、`/api/call` 的两层返回，以及 `/api/instances` 的形状与 `project:<id>` 选择方式。
- **018**：实例/MCP 没有一个可发现的文档入口，只能回 Truss 仓库翻 `docs/` 与源码；没有列出和注销已注册项目的 CLI/接口，误注册的仓库只能停宿主、删 `.truss/projects/<id>` 再重启；`truss stop` 只对应 `-daemon` 宿主，前台宿主如何优雅停止只能翻 `stop.go` 才知道要 admin token + `{pid}`。同目录的 015 还指出 `docs/mcp.md` 工具清单与代码实际暴露的工具不一致。

## 备选方案

- **017 资源鉴权**
  - A. 只改文档，要求 CSS/JS 全部内联；放弃文档中“包内相对资源可以直接引用”的承诺。
  - B. 把 `truss_ui` cookie 改成 `SameSite=None`；本地 HTTP 不设 `Secure` 时浏览器会拒绝，且会扩大 cookie 暴露面。
  - C. 为每次 UI 会话签发独立的只读 asset token，壳页用它作为 iframe 资源路径前缀；相对资源自然继承前缀，API 仍用 cookie + CSRF。采用 C，同时保留旧的 cookie 资源路径兼容。
- **018 项目注销**
  - A. 继续停宿主后手工删 `.truss/projects/<id>`；会连 rounds/runs/插件数据一起删掉，且没有在线失效 token 的路径。
  - B. 增加 admin 列表/注销接口与 `truss project list|remove`；注销只删注册文件、保留 rounds/runs/插件数据与项目源码/工作区，在线时使内存注册表与 token 失效并停止空闲 runtime，有活动 run 时拒绝。采用 B。
- **018 前台宿主停止**
  - A. 只补文档（Ctrl+C / admin API）；`truss stop` 仍只认 daemon。
  - B. 前台宿主就绪后也写 `<data>/truss.pid` 与 `truss.addr`，退出时只清理自己的 PID，使 `truss stop` 对前台/daemon 一致可用，同时保留 Ctrl+C 与 admin API 文档。采用 B。
- **018 MCP 文档入口**
  - A. 只补静态 `truss://guide/*` 资源；客户端仍需猜有哪些文档。
  - B. 保留并补齐固定 guide，同时新增 `truss://doc/<topic>` 覆盖 `contractdocs.Topics()` 全部专题，并在 `resources/list` 中枚举，让客户端无需硬编码即可发现。采用 B。
- **015 MCP 文档漂移**
  - A. 手工更新 `docs/mcp.md`；下次加工具仍可能漂移。
  - B. 更新文档并新增同步测试：默认工具表必须等于 `toolDefinitions(false)`，`-allow-write` 表必须等于 `toolDefinitions(true)` 的差集，Resources 一节必须覆盖所有固定 URI 与 `truss://doc/<topic>`。采用 B。

## 决策

1. **会话级 asset token（017）**：`uiGrant` 增加 `asset`（48 位 hex），`pluginUI.assetTokens` 映射 asset token → session id。`POST /ui/<name>/session` 与 `GET /ui/<name>/session` 返回 `{ok,csrf,asset}`；壳页将 iframe 地址改为 `/ui/<name>/assets/<asset>/<ui.entry>?nonce=...`。资源路由识别 `/assets/<48hex>/<rel>`：有效且属于该插件、未过期、插件版本未变的 token 直接放行并剥离前缀；其他路径保持 cookie 鉴权。asset token 不能访问 `/api/*`，随会话 30 分钟滑动 / 2 小时绝对上限失效，插件升级/卸载/宿主重启即失效。跨插件误用 token 只返回 401，不销毁原插件的有效会话。旧 `/assets/<rel>` cookie 路径保留兼容。
2. **插件 UI 文档（017）**：`docs/plugin-ui.md` 写清 asset token 路径、为什么 sandbox iframe 不能依赖 cookie、必须使用相对路径（绝对根路径/`../`/外部 URL 不会继承 token）；并补充 `/api/instances` 的 `{id,kind,label,available}` 形状、`project:<id>` 直接作为 `instance` 使用（不再二次拼前缀）、`/api/call` 的 `{ok,data}` → `{plugin,version,data}` 两层包装与 bridge 解包方式、项目 runtime 首次调用 503 `starting` + `Retry-After` 的重试语义，以及 `runtime_busy`/`approval_required`/`starting_failed`/`timeout` 等状态。
3. **项目注册管理（018）**：`internal/host/registration.go` 提供注册文件读取/列表/移除；`ProjectRegistry` 增加 `Unregister`/`Current`/`ContextByID`，注销时标记 `retired` 阻止晚到的 runtime 重建，并清除该项目的全部 token 映射；`RuntimeManager.Get` 检查 retired（含 Build 期间被注销则丢弃新 runtime）。app 的 `unregisterProject` 在 `ActMu` + `RunMu` 下确认无活动/排队/starting run 后，先删 `<data>/projects/<id>/{root.txt,project.token}`，再注销内存上下文并停止空闲 runtime；`listAdminProjects` 合并磁盘注册与内存 runtime/active 状态。`GET /v1/admin/projects` 与 `DELETE /v1/admin/projects/{id}` 仅接受 admin token，错误映射 400/404/409。
4. **CLI 语义（018）**：`truss project list [-json] [-addr] [-data]` 在线优先（含运行态），宿主不可达或旧宿主 404 时离线扫描注册目录；`truss project remove <id|项目根目录|project:<id>>` 在线优先，仅连接失败（或未配置 admin.token 且同一 dataDir 宿主未运行）才离线删除注册文件。只要同一 dataDir 的宿主仍健康，就拒绝离线绕过其内存注册表。注销绝不删除项目源码/工作区；rounds/runs/插件数据保留，注册目录仅在变空时删除。
5. **前台宿主停止（018）**：`runHostWith` 在 `OnReady`（已取得 dataDir 单实例锁并绑定端口后）写 `truss.pid` 与 `truss.addr`，退出时仅当内容仍是自己的 PID 才删除；第二个启动失败的宿主不会覆盖正在运行宿主的 PID。`truss stop` 因此同时支持前台与 daemon；`Ctrl+C` 与 `POST /v1/admin/stop`（admin token + `{pid}`）仍可用并写入 `docs/cli.md`、`docs/quickstart.md`、help 与 AGENTS 模板。
6. **MCP 文档资源（018）**：`resources/list` 列出原有固定资源 + 补齐的 `guide/cli|mcp|architecture|templates|notes` + 全部 `truss://doc/<topic>`（描述来自 `contractdocs.Topics()`）；`resources/read` 支持 `truss://doc/<topic>`（与 `truss docs <topic>` 共用 `contractdocs.ReadTopic`）、固定 guide/schema、`truss://rule/<ID>`。`docs/mcp.md` 工具清单与真实 `toolDefinitions` 对齐（默认 13 个、`-allow-write` 14 个），由同步测试锁定。
7. **范围**：015 的 MCP 工具清单漂移随本次文档对齐与同步测试解决；016 的 `plugin_list` / `plugin_describe`（插件 schema 发现）仍未实现，继续单列。

## 后果

- 插件 UI 的相对 CSS/JS/图片在 sandbox iframe 中无需 cookie 即可加载；绝对根路径（`/ui/.../assets/...`）、`../` 越界或外部 URL 仍不能继承 asset token，必须在插件中写相对路径。asset token 是只读静态资源凭据（暴露在 iframe URL 中），不授权 API；API 仍依赖 HttpOnly cookie 与 CSRF。
- 注销项目后，项目仍可被下一次 ensure/run 重新注册（生成新 project token）；旧 rounds/runs/插件数据保留但不会被 `project list` 当作已注册项目。有活动 run（含 starting 占位）时注销会被拒绝，需等 run 结束或取消。
- 旧宿主没有 `/v1/admin/projects` 时，`project list` 会回退离线扫描并提示；`project remove` 连旧宿主时会收到 404/连接结果并按安全边界处理，不会静默绕过健康宿主的内存状态。
- 前台宿主现在也会留下 `truss.pid`/`truss.addr`；进程异常退出可能留下过期 PID，`truss stop` 会按进程镜像与 `/v1/admin/stop` 的 PID 校验处理，不误杀无关进程。
- 版本推进 `v2.7.4-alpha → v2.7.5-alpha`（PATCH +1，版本名沿用 `Still_Here`）。本次不创建/推送 tag，不触发 GitHub Release；需要发布时再按 `scripts/release.ps1 -Tag v2.7.5-alpha` 与 tag 流程执行。
- 验证记录：`truss run -workflow default .` run `20261229-144204-a594` 通过（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate 全 ok）；`truss run -workflow devnote .` run `20261229-144226-e348` 通过（records-validate：106 份 devnote、114 份 journal；index-build changed 2）；`cr_ledger.py check` 通过。
