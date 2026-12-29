# 018 · 实例/MCP 缺少 docs 与项目注册管理接口，只能回 Truss 仓库翻资料

**场景**：做小窝插件 UI、以及把误注册在本实例的 Truss 仓库注销时，许多信息实例/MCP 不直接给，只能回 `E:\TimeOoout\.Projects\Truss` 翻 docs、源码和数据目录。

**翻了哪些（至少）**：
- docs：`docs/plugin-ui.md`（ui.entry / ticket→cookie / sandbox+CSP / postMessage bridge / UI API）；`docs/cli.md`、`docs/quickstart.md`、`docs/manifest.md`（命令与 ui 字段）；`docs/architecture.md`、`docs/twc-schemas.md`（路由/命令相关）
- 源码：`internal/adapters/httpapi/plugin_ui.go`（shell、/ui 路由、/session /api/instances /api/call、资产 CSP、cookie 属性）、`internal/app/plugin_ui.go`（instances 形状 `{id,kind,label,available}`、`project:<id>`、首次调用 503 starting 要重试、结果外包 `{plugin,version,data}`）、`internal/contract/manifest/ui.go`、`internal/platform/build/ui.go`（ui 字段校验、打包只收 ui 子目录）、`internal/adapters/httpapi/router.go` / `stop.go` / `install.go`（admin 路由、stop 要 admin token + pid）
- 数据目录：`.truss/projects/*/root.txt`（确认实例里注册了哪些项目）

**缺什么**：
- MCP 里没有查 docs / 源码 / 指南的入口（目前只能按已知路径读仓库文件），也没有插件 schema 发现（`plugin_list` / `plugin_describe`，已有 016）；
- 没有列出实例已注册项目（id + 根目录）的 CLI/接口，也没有注销/移除某个项目的接口；最后只能停宿主、删 `.truss/projects/<id>` 目录再重启；
- `truss stop` 只对应 `-daemon` 启动的宿主；前台窗口方式起的宿主没写怎么优雅停（要自己翻 `stop.go` 才知道 `/v1/admin/stop` 要 admin token + `{pid}`）。

**期望**：把这类信息做成实例/MCP 可见的文档资源（`truss://...`）或命令；补 `project list` / `project remove`（只注销、不删文件）；补充前台宿主停止方式与 admin API 说明。
