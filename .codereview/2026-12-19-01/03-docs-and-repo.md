# 03 · Demo token 移除与 M30 文档一致性

本文件记录两项文档/契约一致性问题，以及评审中对 demo token 移除、scheduler reopen 和此前 CR 清理的复核结果。

---

<a id="cr-154"></a>
## CR-154（P2）demo token 移除后安全说明仍声称“服务端注入令牌”

- **位置**：[docs/demo.md:15-17](../../docs/demo.md#L15-L17)、[docs/architecture.md:242](../../docs/architecture.md#L242)
- **现象**：
  - `docs/demo.md` 仍写“打开 `http://127.0.0.1:7777/`……管理员令牌由服务端注入，不需要手工粘贴”；
  - `docs/architecture.md` 的安全边界表仍写“演示页由同一进程注入，跨站页面受同源策略保护（B2）”。
  - 本轮代码实际上已移除注入：`internal/httpapi/web.go` 的 `pageInfo` 不再有 `Token`；`GET /` 302 到 `/demo/`；demo 页要求用户手填 token（只存 `sessionStorage`）；`TestIndexPageHasNoInjectedToken` 通过。
- **证据**：`grep` 搜索结果与当前模板/路由代码对照；`docs/demo.md` 的版本头仍是 `v2.0.0-alpha`，是旧流程文档。
- **触发机制**：安全行为变更（移除 token 注入）只更新了 `README.md` / `templates/demo-web/README.md` 与测试，没有更新演示动线与架构安全表。
- **建议**：更新 `docs/demo.md`：打开 `/demo/`（或 `/` 302），明确 `<dataDir>/admin.token` 手工粘贴、仅 `sessionStorage`；更新 `docs/architecture.md` 安全表，删掉“同一进程注入”的理由，改为 Host 白名单 + 手工 token；最好给安全说明加一个指向 `TestIndexPageHasNoInjectedToken`/web 路由的测试交叉引用。
- **备注**：`internal/httpapi/localhost.go:3` 的注释也还写“首页会注入 admin token；若只靠同源策略……”——代码注释同属旧说法，见 CR-155。

---

<a id="cr-155"></a>
## CR-155（P3）M30 / MCP 文档和文件头仍写“未开始 / 后置 / 只读”

- **位置**：
  - [ROADMAP.md:220](../../ROADMAP.md#L220)：M30 行前部仍写“lease/fencing、git worktree 后置”，后文又写“lease/fencing 已落地”；还写“context pack 裁剪待做”，但本轮已实现 `ContextPack`/`twc_context`；
  - [docs/architecture.md:12](../../docs/architecture.md#L12)：仍写“多会话协议（M30）仍是规划”；
  - [docs/architecture.md:138](../../docs/architecture.md#L138)：仍写“lease / fencing 后置”；
  - [docs/architecture.md:76](../../docs/architecture.md#L76)：MCP 工具列表缺 `twc_context`（仍列 6 个）；
  - [README.md:27](../../README.md#L27)：只读 MCP 列表只列 5 个旧工具；[README.md:201](../../README.md#L201)：仍说“M30 多会话协议未开始”；
  - [twc/round/round.go:1](../../twc/round/round.go#L1)、[cmd/truss/twc_round.go:1](../../cmd/truss/twc_round.go#L1)：文件头仍写“无 lease”；
  - [internal/httpapi/localhost.go:1-5](../../internal/httpapi/localhost.go#L1-L5)：仍说首页注入 admin token；
  - [internal/mcp/tools.go:1-5](../../internal/mcp/tools.go#L1-L5)：标题写“只读治理工具”，但 round_start/round_finish 写 `.truss/rounds.json`。
- **证据**：以上行号在当前快照直接可读；`git diff` 显示这些文件在本轮被修改/新增，说明是未同步的注释/文档，不是历史快照问题。`ROADMAP` 220 行本身自相矛盾（同一格同时写后置与已落地）。
- **建议**：做一次文档/头注释审计（按 ROADMAP §0.1）：以当前实现为准更新 M30 行、architecture 依赖表与安全边界、README MCP 列表/状态、round/localhost/mcp 文件头；MCP 只读面与写工具分开描述；不要只改版本号。
- **备注**：这是 P3，不阻塞 M30 功能验证，但会影响验收材料与下一位开发者对协议的判断。

---

## 已核实通过/无问题的部分（本轮）

### demo token 移除（代码）

- `internal/httpapi/web.go` 的 `pageInfo{Version, DataDir}` 不再有 `Token`；`handleDemo` 只替换版本与数据目录；`router.go` 的 `/`/`/demo` 重定向，`/demo/` 走 `handleDemo`。
- 全仓搜索 `__TRUSS_ADMIN_TOKEN__`、`adminTokenPlaceholder`、`Token: deps.capability.Token` 无写入路径；`TestIndexPageHasNoInjectedToken` 通过。
- `LocalHostOnly` 已包在 `app.Run` 的最外层 handler；`TestIsLocalHost` 通过；只发现文档/注释漂移（CR-154/155），没有发现 token 仍被注入 HTML。

### scheduler reopen

- `startOne` 对 `StateStopped`/`StateFailed` 且 `Runtime != nil` 的实例执行 `rt.Stop` 后调用 factory 重建；`lazyPythonRuntime` 的 `Stop` 后也可重建。
- `TestOpenAfterCloseRecreatesRuntime` 通过（Close 后 Open 第二次 factory 调用，状态 running）；本轮 `go test ./internal/scheduler` 全绿。

### 此前 CR 剩余清理

- `ensureNoSymlinkPath` 在 Windows junction 探针中结果被拒绝（虽然代码只看 `ModeSymlink`，junction 的 `os.Lstat` 返回非目录，触发了 `!IsDir()` 分支）；探针 `TestReviewJunctionGuard` 通过后已删除。
- `go test ./...` 全绿；`go vet`/`gofmt` 通过；`project check`/`workspace check` OK；`tools/roundselfcheck` OK。
- 没有把旧 CR-051～146 中已验收的条目当作新 finding；只列本轮能复现或直接对应的项。

> 说明：`docs/demo.md` / `docs/architecture.md` 的旧说法不是“本轮新增的 bug”，但它们是本轮 demo token 移除后的安全文档不一致，因此作为 CR-154 记录。
