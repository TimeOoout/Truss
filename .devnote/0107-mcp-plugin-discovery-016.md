# 0107 016 插件发现：MCP `plugin_list` / `plugin_describe` 与 HTTP/CLI 对齐

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0107",
  "title": "016 插件发现：MCP plugin_list/plugin_describe 与 HTTP/CLI 对齐",
  "date": "2026-12-29",
  "status": "accepted",
  "milestones": [],
  "roundId": "20261229T144939-9265a29c",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

反馈 016 指出：接入 Truss MCP 后，模型只有通用的写工具 `plugin_call {plugin, tool, input}`，没有只读入口能知道：

- 已安装/按需可打开的插件有哪些，各是什么版本、当前处于什么运行状态；
- 每个插件暴露了哪些工具，各工具的 `description` 与 `inputSchema` 是什么，`plugin_call` 的 `input` 该怎么填。

同时（用户补充）CLI 与 HTTP 也需要对齐同一份发现能力：此前 `truss plugin list` 只给 UUID/名称/版本/hash，`/v1/plugins/{id}/manifest` 只返回整份原始清单，`truss plugin call` 与 MCP `plugin_call` 的选择器口径也没有在同一个发现视图里解释清楚。015 已把 `docs/mcp.md` 的工具清单做成与代码同步校验，本轮继续沿用该约束。

## 备选方案

- **A. 只在 MCP 内离线读取 `index.json`**：实现最小，但拿不到宿主调度器的实时状态，且 HTTP/CLI 仍需各自解析 manifest，三端字段容易再次漂移。
- **B. MCP + HTTP + CLI 共用一份发现模型**：新增服务层目录模型，HTTP 暴露列表与详情，CLI 与 MCP 都调用同一组端点/模型；宿主可达时用实时状态，不可达时回退离线注册表。采用 B。
- **模型位置**：最初放在 `internal/host`，但 `internal/platform/runtime` 的测试导入 `httpapi`，而 `httpapi` 新增导入 `host` 后形成 `runtime(Test) → httpapi → host → platform/runtime` 的 import cycle。改为 `internal/services/plugincatalog`：只依赖 `contract/manifest` 与 `storage/registry`，不依赖 runtime/platform，HTTP/MCP/服务层都可引用（同时更新 `docs/architecture.md` 依赖表与 README 包结构，repocheck 门禁通过）。
- **列表字段粒度**：A. 列表直接带完整 `inputSchema`，响应臃肿；B. 列表只带 `tools:[{name,description}]` 摘要，详情才带完整 schema。采用 B，工具 schema 在 `plugin_describe` / `GET /v1/plugins/describe` 获取。
- **离线行为**：A. 宿主不可达直接报错；B. 回退离线注册表并明确标注 `source:"offline"`、`status.state:"unknown"`、`hostError` 与 `note`，工具 schema 仍来自 manifest。采用 B（MCP 只读工具在宿主未启动时仍可用）。

## 决策

1. **共享模型（`internal/services/plugincatalog`）**：`PluginSummary`（身份 + `status` + 工具名/简述）、`PluginDetail`（身份 + `status` + 每个工具的 `description`/`inputSchema`/`outputSchema`/`capabilities`）、`ResolvePluginRecord`（安装记录 UUID、`publisher/name`、唯一短名、`name@version`；短名歧义返回候选列表）；`__truss_event` 等保留工具不出现在可调用工具列表里。清单损坏时列表仍给出基础身份（工具为空、状态 `unknown`），详情报错。
2. **HTTP**：`GET /v1/plugins` 条目扩展为 `id`/`name`/`publisher`/`plugin`/`version`/`nodeId`/`mode`/`hash`/`installedAt`/`status`/`tools` 摘要，状态来自宿主 `statuses()`；新增 `GET /v1/plugins/describe?plugin=<selector>` 与 `GET /v1/plugins/{id}/describe`，返回 `{"plugin": PluginDetail}`；仅 admin token（沿用 GET `/v1/*` 鉴权中间件）；未知插件 404、歧义/缺少选择器 400、清单损坏 500。`POST /v1/plugins/install` 的 `installed` 复用同一摘要模型。
3. **MCP**：默认只读工具增加 `plugin_list` 与 `plugin_describe`（`plugin_call` 仍只在 `-allow-write`）；`plugin_list` 优先 `GET /v1/plugins`，`plugin_describe` 优先 `GET /v1/plugins/describe?plugin=...`，结果附 `source:"host"` 与实时状态；宿主不可达/无 `admin.token` 时分别用 `registry.ListReadOnly` + `PluginCatalogSummaries` / `ResolvePluginRecord` + `PluginCatalogDetail` 离线构造，附 `source:"offline"`、`dataDir`、`hostError`、`note`。`plugin_describe` 接受 `plugin` 或 `id` 别名；空选择器报清晰错误。
4. **CLI**：新增 `truss plugin describe <id|publisher/name|name|name@version> [-addr] [-data]`，直接调用 `/v1/plugins/describe?plugin=...` 并打印 JSON；`truss plugin list` 因列表端点扩展自动带 `plugin`/`nodeId`/`status`/`tools` 摘要；`usagePlugin`、`truss help plugin` 同步。`plugin list/describe` 需要宿主可达（旧宿主没有 describe 路由时返回 404，需匹配版本的 exe）。
5. **选择器与调用**：`plugin_describe`/HTTP/CLI 接受安装记录 UUID 或 `publisher/name`/唯一短名/`name@version`；`plugin_call` 的 `plugin` 参数仍按现有 standalone 语义接受 `publisher/name` 或 `name`（可带 `@version`，也可直接用列表里的 `nodeId`），不接受安装记录 UUID——文档明确“先发现、再调用”。短名歧义时 HTTP 400 / CLI 列表错误提示候选。
6. **测试与文档**：新增 `internal/services/plugincatalog/catalog_test.go`、`internal/adapters/httpapi/plugin_describe_test.go`、`internal/adapters/mcp/plugin_discovery_test.go`、`cmd/truss/plugin_describe_test.go`；更新 MCP 工具数量断言（默认 15、共 29）、`docs/mcp.md` 工具表/插件发现说明、`docs/cli.md` 表与新增“插件发现与调用”一节、`docs/quickstart.md`、`cmd/truss/assets/AGENTS.md.tmpl`、`docs/architecture.md` 依赖表与 README 包结构。`docs_sync_test.go` 继续保证工具表与 `toolDefinitions` 一致。

## 后果

- 模型/用户现在可以：`plugin_list` → `plugin_describe` 获取 `plugin` 与工具 `inputSchema` → `plugin_call`（需 `-allow-write`）；CLI 对应 `truss plugin list` / `truss plugin describe` / `truss plugin call`，HTTP 对应 `/v1/plugins`、`/v1/plugins/describe`、`/v1/plugins/call`，三端字段与选择语义一致。
- 离线回退时 `status.state` 为 `unknown`，不能据此判断插件是否运行；需要实时状态时启动宿主并使用同一 `-data` 的 `admin.token`。旧宿主没有 describe 路由与 v2.7.6 列表字段，需要新 exe 重启。
- 列表响应比旧版多出 `tools`（仅名称/简述）与 `status` 字段；旧的 `id/name/version/publisher/hash/installedAt` 字段保留，按字段读取的客户端兼容。
- `plugin_describe` 返回的 `inputSchema` 原样来自 manifest（M-007 已校验为合法 JSON Schema）；不额外做调用期 schema 校验，`plugin_call` 仍只要求 `input` 是 JSON 对象。
- 版本推进 `v2.7.5-alpha → v2.7.6-alpha`（PATCH +1，版本名沿用 `Still_Here`）；本轮不创建/推送 tag。新增 devnote 0107，015/016 原文补归档到 `.issues/feedback-2026-12-29/`。
- 验证记录：`truss run -workflow default .` run `20261229-150021-e7c3` 通过（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate 全 ok，版本 `v2.7.6-alpha`）；`truss run -workflow devnote .` run `20261229-150044-5b19` 通过（records-validate：107 份 devnote、115 份 journal；index-build changed 2）；`cr_ledger.py check` 通过。
