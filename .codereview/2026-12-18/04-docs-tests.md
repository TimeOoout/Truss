# 04 · 文档一致性与测试缺口

> 对应评审：[2026-12-18/README.md](README.md) · 评审版本：`v2.0.3-beta.1` · 基线 `fc78c04`

---

<a id="cr-105"></a>
## CR-105 [P3] `internal/build/build.go` 的文件头写成 `v1.0.9-rc`（无序号）；repocheck 的正则放过它

- **Severity**：P3（版本规范 / 机械门禁）
- **Status**：代码阅读 + `gofmt`/`repocheck` 均通过
- **Where**：[internal/build/build.go:5](../../internal/build/build.go#L5)、[internal/repocheck/repocheck_test.go:94](../../internal/repocheck/repocheck_test.go#L94)

```go
// internal/build/build.go:5
// truss: v1.0.9-rc
```

ROADMAP §0.2 规定阶段后缀只有 `-alpha` / `-beta.N` / `-beta` / `-rc.N` / `-release`，**rc 必须带序号**
（`每次进 rc 从 .1 开始`）。这份文件是 v2 diff 里把 `rc.4` 改成 `rc` 的（顺带一提：它在 v2 里只改了头）。
`go test ./internal/repocheck` 没拦住，因为校验正则只要求 `vX.Y.Z` 后跟任意 `[-a-zA-Z0-9.]*`：

```go
var headerRE = regexp.MustCompile(`(?m)^// truss: v[0-9]+\.[0-9]+\.[0-9]+[-a-zA-Z0-9.]*$`)
```

**建议**：把头改成该文件最后一次实质编辑时的合法版本号；把 `headerRE` 收紧为
`-(alpha|beta(\.\d+)?|rc(\.\d+)?|release)$`，让门禁能拦住下次同样的笔误。

---

<a id="cr-106"></a>
## CR-106 [P3] `httpapi/capability.go` 的 `Plugin` 注释仍停在旧实现（台账 CR-061 却记为已修）

- **Severity**：P3（注释漂移）
- **Status**：代码阅读
- **Where**：[internal/httpapi/capability.go:50-57](../../internal/httpapi/capability.go#L50-L57)

```go
type capabilityRequest struct {
	// Plugin 是插件名。令牌是全局的，所以这个名字目前只是"自述"，
	// 真正的身份绑定要等每个插件独立的令牌（M8 后续）。
	Plugin string `json:"plugin"`
```

现在 46-51/72-90 行已经是"per-plugin token → 覆盖 body 的 plugin"，注释正好说反。
`.codereview/bugs/2026-12-13.md` 的 CR-061 写的是"已修"，这条注释仍在。
另外 `CapabilityDeps.Token` 实际是**管理员令牌**（install/uninstall/open/close/project-run/build 用它），
名字看起来像能力鉴权令牌——`httpapi` 里没有任何注释解释这一点。

**建议**：改注释为"为兼容旧 SDK 保留；身份以 X-Truss-Token 解析结果为准，请求体值会被覆盖"；
给 `CapabilityDeps.Token` 补一行"管理员令牌（来自 `<data>/admin.token`）"；顺手把台账 CR-061 的状态改回"部分"。

---

<a id="cr-107"></a>
## CR-107 [P3] `docs/twc-schemas.md` §6「尚未覆盖」已过期：还写着 builtin 未实现、MCP project check 待做

- **Severity**：P3（文档漂移）
- **Status**：代码阅读
- **Where**：[docs/twc-schemas.md:154-160](../../docs/twc-schemas.md#L154-L160)、[internal/app/workflow.go:151-175](../../internal/app/workflow.go#L151-L175)、[internal/mcp/tools.go:69-71](../../internal/mcp/tools.go#L69-L71)

文档第 6 节还写着：

```text
- builtin 任务的执行（project-check / go-test / go-vet / cross-build / doc-sync）尚未实现：…归 M25
- MCP project check 工具：交给后续 M24。
```

实际上 `builtinTasks()` 已注册全部五个 builtin（`internal/app/workflow.go`，M25 已进行中），
`truss mcp` 也已有 `project_check` 工具（`internal/mcp/tools.go:70`，M24 已完成）。
同一节的第 157-158 行又写着这些能力"已实现"——文档自己前后矛盾。

**建议**：删掉/改写 §6 的过时两条（builtin 已实现、MCP 已上），并补上真正未覆盖的：
`failurePolicy: retry` 与 `slots` 只校验未生效（见 [CR-102](02-workflow-config-and-entrypoints.md#cr-102)）、
`inputs` 绑定表达式 `project check` 不校验但运行时会解析（`twc/workflow` 的 `buildInput`）。

---

<a id="cr-108"></a>
## CR-108 [P3] 测试缺口：新能力的最短链路没有端到端用例

- **Severity**：P3（测试）
- **Status**：代码阅读 + 覆盖率实测
- **Where**：见下表

v2 单测很齐全（`twc/*`、`scheduler`、`capability`、`mcp`、`pluginconfig` 都有新增），但下面几条"拼接处"
没有用例，本轮两条可复现问题正是从这些缝里漏出来的：

| 缺口 | 本轮后果 | 建议用例 |
|---|---|---|
| SDK → `httpapi` → `exec` → `capability.Host` 的逻辑根读写 | **CR-097**（`workspace:` 等经 SDK 永远 403） | `httptest` 起 router + 真实 Host + 一个 SDK `ReadFile("workspace:...")`；三条根 × 读/写，再加未声明的拒绝 |
| `ReapIdle` 与进行中的 `Call` | **CR-098**（在途调用被停） | 阻塞的 fake runtime：`Call` 未完时 `ReapIdle` 不得返回/停止；调用结束后再回收 |
| 无 publisher 插件的 `runProject` 插件节点 | **CR-099** | 安装 `publisher=""` 的清单，project 引用裸名，断言 `runProject` 能调到 |
| `/v1/project/run` 的 handler 级测试 | CR-100/CR-109 | 慢 runner + 短 WriteTimeout；非法 JSON → 400（现在会去跑 cwd 项目） |
| run 进行中 `install`/`uninstall`（`stack.load`） | **CR-101** | 活动 run 期间 `reload`，断言 `run:` 根仍指向当前 run |
| `plugin.call` 的 HTTP 端到端 | README 已登记 | `sdk.Call` → `/v1/plugin/call` → `CallDependency` → 目标 `/call`；深度 1/2/3/4 |
| `/v1/build`、`/v1/project/run` 的 body 上限 | CR-109 | 超限 body 返回 400/413 |
| `mcp` 的跨 session/大小上限 | CR-104 | 超大单条消息不 OOM；status 不建目录 |

### 覆盖率（`go test -count=1 -cover ./...`，本轮实测）

```text
internal/app          45.4%   internal/httpapi      38.1%   internal/mcp        57.0%
internal/capability   83.1%   internal/scheduler    77.6%   internal/pluginconfig 85.3%
internal/build        48.2%   internal/runtime      66.9%   sdk                 45.6%
internal/gate         82.1%   internal/registry     64.8%   twc/project         87.1%
internal/graph        81.4%   internal/manifest     66.1%   twc/workflow        93.7%
internal/logging      71.8%   internal/repair       84.5%   twc/workspace       78.4%
internal/toolchain    50.2%   cmd/truss              0.0%
```

`internal/httpapi` 从 v1 的 75% 掉到 **38.1%**：v2 新增的 `open.go` / `close.go` / `runs.go` /
`project_run.go` / `plugin_call.go` 等 handler 没有对应的 httptest 级用例（`router.go` 的注册本身也
只在 `contract_test.go` 里被间接覆盖）。新增 20 个端点的同时，HTTP 层的测试没有同步长。
