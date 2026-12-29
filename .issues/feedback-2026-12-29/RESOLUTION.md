# 处理记录：017–018（v2.7.5-alpha）

基线：`ee539ca`（`v2.7.4-alpha`）。本轮处理使用反馈 017、018，并顺手补齐 015 的 MCP 文档工具清单漂移；016 的插件 schema 发现（`plugin_list` / `plugin_describe`）不在本轮范围。

## 逐条结论

| 编号 | 结论 | 实现 | 证据 |
|---|---|---|---|
| [017](017-plugin-ui-sandbox-external-assets.md) | 已修（宿主 + 文档） | 宿主为 UI 会话签发 48 位 hex 只读 asset token；壳页把 iframe 地址改为 `/ui/<name>/assets/<asset>/<entry>`，相对 CSS/JS/图片自动继承前缀、无需 cookie；API 仍要求 `truss_ui` cookie + CSRF。保留旧 `/assets/<rel>` cookie 路径兼容。新增 HTTP/JS 测试覆盖无 cookie 取资源、跨插件、无效 token、API 不授权、会话过期清理。`docs/plugin-ui.md` 补 asset token 路径与相对路径限制、`/api/instances` 形状、`project:<id>` 选择、`/api/call` 两层返回、503 `starting` 重试与错误表 | `internal/adapters/httpapi/plugin_ui.go`、`plugin_ui_test.go`、`plugin_ui_ticket_reload_ui_test.go`、`docs/plugin-ui.md` |
| [018](018-instance-missing-docs-project-api.md) | 已修（MCP 资源 + 项目注册管理 + 停止说明） | ① MCP `resources/list` 现在枚举固定资源 + 补齐的 `guide/cli|mcp|architecture|templates|notes` + 全部 `truss://doc/<topic>`；`resources/read` 支持通用 doc 入口（与 `truss docs <topic>` 同源）。`docs/mcp.md` 补 Resources 一节，并按真实 `toolDefinitions` 对齐工具清单（默认 13 / `-allow-write` 14；`plugin_call` 属 allow-write）。② 新增 `truss project list [-json]` / `truss project remove <id|根目录|project:<id>>` 与 admin API `GET /v1/admin/projects`、`DELETE /v1/admin/projects/{id}`；注销只删 `<data>/projects/<id>/{root.txt,project.token}`，保留源码与 rounds/runs/插件数据，在线时失效内存注册表/token 并停止空闲 runtime，有活动/starting run 时 409。③ 前台宿主就绪后也写 `truss.pid`/`truss.addr`，`truss stop` 对前台/daemon 均可用；`docs/cli.md` 补 Ctrl+C、`truss stop` 与 `POST /v1/admin/stop`（admin token + `{pid}`）说明 | `internal/adapters/mcp/resources.go`、`resources_test.go`、`docs_sync_test.go`、`docs/mcp.md`；`internal/host/registration.go`、`registry.go`、`runtime.go`、`run_state.go`；`internal/app/project_admin.go`；`internal/adapters/httpapi/project_admin.go`；`cmd/truss/project_registry.go`、`host.go`、`serve.go`；`docs/cli.md`、`docs/quickstart.md` |
| [015](../feedback-2026-12-28/README.md)（关联） | 已修（文档对齐 + 回归测试，不另归档） | `docs/mcp.md` 的工具表与 `toolDefinitions(false|true)` 精确一致；`internal/adapters/mcp/docs_sync_test.go` 正向/反向校验默认表、allow-write 表与 Resources 覆盖，防止再次漂移 | 同 018 的 MCP 文档/测试 |
| 016（关联，未做） | 未实现 | MCP 只读的 `plugin_list` / `plugin_describe`（插件与工具 input schema 发现）仍待单独处理；`plugin_call` 已存在于 `-allow-write` 工具并在文档中标注 | — |

## 关键语义

- **asset token**：每次会话独立生成；只允许该插件、该会话的 `GET/HEAD /assets/`，不能调用 `/api/*`；随会话 30 分钟滑动 / 2 小时绝对上限、插件升级/卸载/宿主重启失效。跨插件误用 token 只返回 401，不销毁原插件有效会话。iframe 内必须写相对路径；绝对根路径 `/ui/.../assets/...`、`../` 越界或外部 URL 不继承 token。
- **项目注销**：`project remove` 只注销注册，不删项目源码/工作区；保留 `rounds/`、`runs/`、插件数据；注册目录仅在变空时删除。宿主可达时走 admin API；仅连接失败（或同 dataDir 宿主未运行且无 admin.token）才离线删除注册文件。有活动/排队/starting run 时返回 409。注销后下次 ensure/run 可重新注册（生成新 project token）。
- **前台停止**：前台与 daemon 宿主都在 OnReady 后写 `truss.pid` 与 `truss.addr`；退出只清理自己的 PID。`truss stop` 读 PID 与 addr 调 `POST /v1/admin/stop`；前台也可 Ctrl+C / REPL `quit`，或直接带 `X-Truss-Token: admin.token` 调 admin API（`pid` 必须等于宿主自身 PID，否则 409）。

## 验证

- 预集成 `truss run -workflow default .`：run `20261229-143719-e941` 通过（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate 全 ok）。
- 最终集成 `truss run -workflow default .`：run `20261229-144204-a594` 通过（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate 全 ok；版本 `v2.7.5-alpha`）。
- `truss run -workflow devnote .`：run `20261229-144226-e348` 通过（records-validate：devnotes 106 / journals 114；index-build changed 2；recheck ok）。
- `cr_ledger.py check`：通过（rounds=20, findings=375, fixed=321, p3_backlog=22, policy_blockers=0）。
- 版本：PATCH +1 至 `v2.7.5-alpha`（版本名沿用 `Still_Here`）；本轮**不创建/推送 tag**、不触发 GitHub Release。

## 遗留 / 注意

- 016（MCP 插件发现）未实现。
- 运行中的旧宿主（v2.7.4-alpha）没有新的 admin 项目端点与前台 PID 逻辑；需要用新 exe 重启宿主后生效。旧宿主上 `project list` 会离线回退，`project remove` 不会绕过健康宿主的内存状态。
- asset token 暴露在 iframe URL 中，是只读静态资源凭据；不要依赖它保护敏感内容，API 访问仍受 cookie + CSRF + 工具白名单控制。
