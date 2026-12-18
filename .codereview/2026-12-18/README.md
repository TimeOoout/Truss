# Truss Code Review · 2026-12-18（v2 第一轮 / 第六轮 CR）

> 返回评审索引：[.codereview/README.md](../README.md)

- **评审日期**：2026-12-18
- **评审版本**：`v2.0.3-beta.1`（进入 v2 第一轮 CR，按 ROADMAP §0.2）
- **基线**：代码基线 `main` @ `fc78c04`（评审开始时工作区干净）；归档时 HEAD `899f547`（仅评审目录与 ROADMAP 版本变更）
- **验收状态**：**通过**（`v2.0.3-beta.2`，基线 `2e91fe9`）——见 [06-acceptance.md](06-acceptance.md)
- **测试基线**：实测 315 个 pass（240 顶层 + 75 子测试）+ 1 skip / `go vet` / `gofmt` 全绿
- **范围**：v2 第一轮 CR。覆盖自 v1.0.9-rc.4 收尾、进入 `v2.0.0-alpha` 以来的全部 v2 改动（`b5e96ea^..fc78c04`，123 文件 / +7393 −350）：
  - TWC 内核迁到顶层 `twc/{project,workspace,workflow,planner}` 与 repocheck 扩展；
  - workspace 运行时（默认工作区 / shared / runs / 逻辑根 / permissions 白名单）；
  - workflow 引擎、`runProject`、运行历史、`truss run` CLI、页面入口、并发 run 与 `ReapIdle`；
  - 插件配置合并（M23）与疑似密钥拒绝；安装期缺依赖允许 + 激活期检查；
  - 按需 Open / Close、scheduler.Call / CallByName / CallDependency；
  - MCP 只读治理面（`internal/mcp`、`truss mcp`）；
  - M22 第一步 `plugin.call` 宿主代理（sdk.Call、/v1/plugin/call、深度上限、审计）与 `twc/planner` 契约/宿主适配 `planTWC`；
  - 文档 / README / ROADMAP / repocheck 一致性与测试缺口。
- **方法**：只读阅读 + `go vet` / `gofmt` / `go test` / `go test -cover` / 临时探针（已删除）；按主题分篇；
  不修改源码（评审阶段），每个发现写 CR ID 与证据。
- **未做**：多会话协议 M30、wasm 运行时 M10、Python SDK M11、Linux/macOS 实机、真实浏览器交互、`-race`（Windows 缺 gcc / 当前 `CGO_ENABLED=0`）。

---

## 结论摘要

**P0 无；P1 1 条；P2 3 条；P3 10 条。** v2 的骨架（TWC L1 契约、workspace/permissions、workflow、
按需 Open/Close、plugin.call、MCP、pluginconfig）读下来是自洽的，单元测试也明显比 v1 密；
问题集中在 **新能力的"拼接处"**——单包单测都是绿的，但 SDK→HTTP→Host、调度器↔Reaper、`project.json` 三种 id 口径
这些跨层契约没有用例守住。

1. **（P1，已实测）SDK 与宿主的能力名对不上**：SDK 对 `workspace:` / `project:` / `run:` 发
   `workspace.read` / `project.read` / `run.read`，但 `/v1/capability` 的 `exec` 只认 `fs.read/write/stat/list`，
   其余一律 `ErrDenied`。**v2 的逻辑根从 SDK 侧完全不可用**（[CR-097](01-runtime-and-contract.md#cr-097)）。
2. **（P2，已实测）`ReapIdle` 会停掉正在执行工具调用的插件**：`Call` 只在开始前 `touch`，没有 in-flight 计数；
   调用耗时超过 idleTimeout 就会被当成空闲杀掉（[CR-098](01-runtime-and-contract.md#cr-098)）。
3. **（P2，代码）无 publisher 的插件在 `runProject` 里永远解析不到**：`pluginconfig.PluginID` 与
   `CheckActivation` 都接受裸名，只有 `runProject` 用 `pub+"/"+name` 比较，空 publisher 得到 `"/name"`
   （[CR-099](02-workflow-config-and-entrypoints.md#cr-099)）。
4. **（P2，代码+量级实测）`/v1/project/run` 同步等 workflow，但 HTTP `WriteTimeout` 只有 60s**，
   而节点预算可以到 600/900s（[CR-100](02-workflow-config-and-entrypoints.md#cr-100)）。

P3 集中在：运行中 `reload` 丢 `run:`/`project:` 根；`failurePolicy: retry` 与 `slots` 只校验不生效；
`permissions: []` 无法表达全拒绝；MCP `status` 会建目录；`build.go` 文件头 `v1.0.9-rc` 不合规且 repocheck 正则放过；
`capability.go` 的过期注释；`twc-schemas.md` §6 过期；测试缺口（httpapi 覆盖 38.1%）；两处入口缺输入校验；
`Open` 持锁跨 Start/Health 使启动钩子内 `sdk.Call` 自阻塞。

---

## P0

无。

---

## P1

| ID | 问题 | 位置 |
|---|---|---|
| [CR-097](01-runtime-and-contract.md#cr-097) | SDK 按逻辑根发 `workspace.read`/`project.read`/`run.read`，宿主 `exec` 只认 `fs.*` → 三条逻辑根经 SDK 全部 403 | [sdk/capability.go](../../sdk/capability.go#L120-L153)、[internal/httpapi/capability.go](../../internal/httpapi/capability.go#L109-L139) |

## P2

| ID | 问题 | 位置 |
|---|---|---|
| [CR-098](01-runtime-and-contract.md#cr-098) | `ReapIdle` 无 in-flight 计数，正在执行的工具调用超过 idle 阈值会被 Stop | [scheduler.go](../../internal/scheduler/scheduler.go#L506-L518) |
| [CR-099](02-workflow-config-and-entrypoints.md#cr-099) | 无 publisher 插件的 id 在 `runProject` 永不匹配（与 `PluginID`/`CheckActivation` 口径不一致） | [app/workflow.go](../../internal/app/workflow.go#L86-L97) |
| [CR-100](02-workflow-config-and-entrypoints.md#cr-100) | `/v1/project/run` 同步等整条 workflow，HTTP WriteTimeout 60s；节点预算 600/900s | [httpapi/project_run.go](../../internal/httpapi/project_run.go#L27)、[app.go](../../internal/app/app.go#L223) |

## P3

| ID | 问题 | 位置 |
|---|---|---|
| [CR-101](02-workflow-config-and-entrypoints.md#cr-101) | 运行中 `stack.load` 新建 Host 不重放 `activeRuns` → `run:`/`project:` 根丢失 | [stack.go](../../internal/app/stack.go#L181-L198)、[workflow_runs.go](../../internal/app/workflow_runs.go#L125-L144) |
| [CR-102](02-workflow-config-and-entrypoints.md#cr-102) | `failurePolicy: retry`、`nodes[].slots`、`project workspace` 槽位：schema 收、校验过，运行时不消费 | [twc/project/project.go](../../twc/project/project.go#L203-L208)、[twc/workflow/workflow.go](../../twc/workflow/workflow.go#L106-L155) |
| [CR-103](02-workflow-config-and-entrypoints.md#cr-103) | `permissions: []` 被当作未配置（回退工作区/不限）；project permissions 无逐元素校验 | [stack.go](../../internal/app/stack.go#L71-L80) |
| [CR-104](03-security-mcp-plugincall.md#cr-104) | MCP `status` 调 `registry.Open` 会 `MkdirAll(.plugin)`，不是纯只读；MCP 单条消息无上限 | [mcp/tools.go](../../internal/mcp/tools.go#L189-L213) |
| [CR-105](04-docs-tests.md#cr-105) | `internal/build/build.go` 文件头 `v1.0.9-rc` 无序号；repocheck 正则 `[-a-zA-Z0-9.]*` 放过 | [build.go](../../internal/build/build.go#L5) |
| [CR-106](04-docs-tests.md#cr-106) | `httpapi/capability.go` 的 `Plugin` 注释仍写"令牌是全局的…"（台账 CR-061 记已修）；`CapabilityDeps.Token` 无说明 | [capability.go](../../internal/httpapi/capability.go#L50-L57) |
| [CR-107](04-docs-tests.md#cr-107) | `docs/twc-schemas.md` §6 还写 builtin 未实现、MCP project check 待做（均已实现） | [twc-schemas.md](../../docs/twc-schemas.md#L154-L160) |
| [CR-108](04-docs-tests.md#cr-108) | 测试缺口：SDK→HTTP→Host 逻辑根无 E2E；ReapIdle 在途、无 publisher、run handler 等无用例；httpapi 覆盖 38.1% | 见 04 |
| [CR-109](02-workflow-config-and-entrypoints.md#cr-109) | `/v1/project/run` 忽略 JSON 解码错误（跑 cwd 项目）；`/v1/build` 请求体无上限 | [project_run.go](../../internal/httpapi/project_run.go#L26)、[build.go](../../internal/httpapi/build.go#L70) |
| [CR-110](01-runtime-and-contract.md#cr-110) | `Open` 持 `openMu` 跨 `Runtime.Start`+`Health`：启动钩子里的 `sdk.Call` 会自阻塞到健康检查超时 | [scheduler.go](../../internal/scheduler/scheduler.go#L301-L397) |

---

## 已知限制：不重复报（README 已登记）

- `sdk.Call` / `/v1/plugin/call` 的 HTTP 端到端测试未补；深度 header 靠客户端配合（可被恶意插件绕过）——**不是权限边界**。
- `stack.planTWC` 无 HTTP/CLI 入口、无 provider 配置；只做 `CheckProjectDir`，未 `gate.Check`/activate；无真实写回。
- 并发多 run 时 `project:`/`run:` fail closed；逐 run 权限/root 路由未做；**permissions/配置按启动时活跃项目计算**
  （devnote 0035 写明；跑非启动项目时目标项目的 `permissions` 不生效——方向上会放宽，建议在 M30 前在文档里写成醒目约束）。
- `doc-sync` 只跑 repocheck 不改写；`fix` builtin / CR / consolidate 未做（M25）。
- SDK 仅 exec；wasm M10 / Python M11 / 事件总线未做。
- 演示页把管理员令牌注入 HTML（v1 既有，commit `d116498`，不在 v2 diff）；v2 后同一令牌还保护 `/v1/build`、`/v1/project/run`。

---

## 建议处理顺序

1. **CR-097**（P1）：先让 `workspace:` / `project:` / `run:` 从 SDK 真正可用（推荐 SDK 统一发 `fs.*`、由 Host 按根判能力），
   补 SDK→HTTP→Host 的端到端用例；这是 v2 三个里程碑的共同底座。
2. **CR-098 + CR-099 + CR-100**：ReapIdle 的 in-flight 保护；统一插件引用 id 口径；`/v1/project/run` 的超时形态
   （延长写 deadline 或改异步 runId + 轮询）。
3. **CR-101/102/103/104**：重载的根重放、schema 字段"未生效"标清或实现、permissions 空数组语义、MCP 只读。
4. **CR-105/106/107/108/109/110**：文件头与注释、过期文档、测试缺口、入口输入校验、Open 锁范围。

---

## 文档索引

| 文件 | 内容 |
|---|---|
| [01-runtime-and-contract.md](01-runtime-and-contract.md) | CR-097 SDK 逻辑根 403、CR-098 ReapIdle、CR-110 Open 锁；plugin.call / 逻辑根核对通过 |
| [02-workflow-config-and-entrypoints.md](02-workflow-config-and-entrypoints.md) | CR-099 id 口径、CR-100 60s 超时、CR-101 重载丢根、CR-102 retry/slots、CR-103 permissions []、CR-109 入口校验 |
| [03-security-mcp-plugincall.md](03-security-mcp-plugincall.md) | plugin.call / 白名单 / 逻辑根 / MCP 边界核对；CR-104 MCP 只读 |
| [04-docs-tests.md](04-docs-tests.md) | CR-105..108：文件头、过期注释、§6 文档漂移、测试缺口与覆盖率 |
| [05-evidence.md](05-evidence.md) | 基线、命令、探针输出、清理状态 |

---

## CR 编号作用域

本轮从 **CR-097** 起（全局递增；上一轮台账已用到 **CR-096**——`2026-12-13.md` 的 CR-095/CR-096 已占号）。
初始 README 草稿写的"从 CR-095 起"有误，已按台账更正。跨评审引用请写 `2026-12-18/CR-097`。

## 修订记录

- 2026-12-18：补齐 findings（P0 无 / P1×1 / P2×3 / P3×10），更新评审状态；CR 起始号更正为 CR-097。

## 修复记录（CR 结束后，追加）

修复轮版本：`v2.0.3-beta.2`。逐条状态与关键修复见 [RESULT.md](RESULT.md)；CR 台账见 [../bugs/2026-12-18.md](../bugs/2026-12-18.md)。

## 验收（v2 第一轮 CR 闭合）

**通过**。P1 ×1（CR-097）、P2 ×3（CR-098/099/100）实测通过；P3 7 条已修、3 条（CR-102/108/110）部分按
RESULT 声明接受。完整结论、独立探针与基线复核见 [06-acceptance.md](06-acceptance.md)。

验收后版本：`v2.0.3-beta`（跨轮计数的最终值；详见 ROADMAP 顶部与 06-acceptance.md）。
