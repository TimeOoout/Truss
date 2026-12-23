# 第十七轮：Truss 全仓独立 CR（未修记录）

- 日期：2026-12-23
- 轮次：`2026-12-23-02`
- 基线：`7cafdfd`（全仓快照；相对根提交 `493fd9d` 全量 702 个文件，约 4.5 万行 Go 及 Go/Python SDK、插件与模板脚本）
- 代码状态：**本轮只记录 findings，未改任何生产代码**（评审结束时工作区与 `7cafdfd` 一致；仅新增本目录与台账登记）。
- 范围：整个仓库生产代码——`cmd/truss`、`internal/adapters/{httpapi,mcp}`、`internal/app`、`internal/host`、`internal/platform/{capability,runtime,scheduler,pythonenv,build,toolchain}`、`internal/services/{roundhost,runhost,twcplan,goalservice,pluginconfig,recordsbuiltins,devbuiltins}`、`internal/storage/{registry,runstore}`、`internal/contract/{manifest,repair}`、`twc/{round,workflow,project}`、`sdk`（Go 与 Python）、`truss-plugins`、`templates/demo-web`。
- 方法：
  1. 独立全仓静态审查：分模块深读生产代码，并交叉追踪调用方/被调用方（例如 `httpapi → app → scheduler → runtime → capability → approvals` 全链路）。
  2. 每条候选必须给出固定提交下的 `file:line` 代码证据、具体触发路径与影响，不接受“风格/文档/纯理论风险”。
  3. **候选交由两个独立验证器（验证器 A / 验证器 B）并行复核**：在互不可见的前提下逐条检查存在性、行号、严重级别与误报风险；仅保留 2/2 确认项，级别分歧保留在 RESULT 的「验证」小节。
  4. 对仓库既有 CR 台账（CR-001～CR-360，含 `.codereview/ledger.json`、`.codereview/STATUS.md`、`.codereview/BACKLOG.md`）做去重检查，已知 backlog 与既有设计明确接受的边界不重复报。
- 结论：确认 10 条 finding（**P1 ×4、P2 ×5、P3 ×1**），**全部处于未修状态**，待后续修复与独立复验。

> **收口更新（2026-12-23）**：修复提交 `ae7407e`；CR-361～CR-370 已修并独立验收通过，修复记录见 [01-fix-report.md](01-fix-report.md)，验收记录见 [01-acceptance-1.md](01-acceptance-1.md)。收口后 `round.json` 为 `status = "accepted"`、10 条 findings 均为 `fixed`；原评审结论与下方说明保留如上（“未修”为评审时状态）。

> 说明（评审时）：`round.json` 中 `round.status = "open"`；因 `truss.cr-round/v1` 的 finding 状态枚举不含 `open`，本轮未修条目在 `round.json` 中统一记为 `status = "deferred"`（含义是**未修待处理**，不是 P3 押后）；台账 `.codereview/ledger.json` 中对应条目的真实状态为 `status = "open"`、`fixed = false`。

## Finding 清单（编号范围 CR-361～CR-370）

- CR-361 [P1]：`/v1/build` 粘贴源码用未校验的 "publisher" 拼目录并先删后写
- CR-362 [P2]：Bash 只读前缀未过滤 shell 元字符，链式命令绕过 pre-tool 守卫
- CR-363 [P1]：Python SDK `__truss_event` 分支不写调用深度，发布环检测失效
- CR-364 [P1]：WASM 自订阅的延迟投递带着重入标记，被 wasm 重入守卫拒绝
- CR-365 [P1]：活动 round 的 journal 损坏后无法自愈，round 协议永久卡死
- CR-366 [P2]：一次性审批 grant 的检查与消费非原子，并发请求可重复放行
- CR-367 [P2]：只读 GET 鉴权中间件只判 GET，HEAD 请求绕过鉴权
- CR-368 [P3]：激活结果存在共享字段，并发安装或卸载会串读导致 activated 误报
- CR-369 [P2]：`AnswerRun` 不校验 run 状态，已终止 run 仍接受回答并成功返回
- CR-370 [P2]：run 登记失败被容忍，后续 journal 校验把成功的 run 改判失败

## 评审范围与覆盖程度

### 深读并逐行覆盖（发现问题所在模块）

| 模块 | 主要文件 |
|---|---|
| 宿主 HTTP API | `internal/adapters/httpapi/{router,install,build,capability,approvals,bus,plugin_call,runs,logs,status,plugin_detail,...}.go` |
| 能力网关与审批 | `internal/platform/capability/{capability,approvals,depth,reparse_*}.go` |
| 插件运行时与调度 | `internal/platform/{runtime/wasm,runtime/wasm_fs,runtime/exec,scheduler/scheduler,pythonenv/venv,pythonenv/lazy}.go`、`internal/host/pluginruntime.go`、`internal/app/bus.go` |
| SDK 与协议 | `sdk/{serve,capability}.go`、`sdk/python/truss_sdk.py` |
| round/run 状态机 | `twc/round/{round,journal,recovery,rollback,store,lock_windows}.go`、`internal/services/{roundhost,runhost}/*.go`、`internal/storage/runstore/*.go` |
| CLI 与 agent hook | `cmd/truss/{hook,hook_install,newproject,twc_round,twc_answer,projectctx}.go` |
| 注册表安装/激活 | `internal/storage/registry/{registry,zip}.go`、`internal/host/plugin_store.go`、`internal/adapters/httpapi/install.go` |
| 宿主服务与入口 | `internal/host/*.go`、`internal/app/*.go`、`internal/adapters/mcp/*.go`、`internal/platform/build/*.go`、`internal/platform/toolchain/*.go`、`internal/services/{twcplan,goalservice,pluginconfig,recordsbuiltins,devbuiltins}/*.go` |

### 抽查或未逐行覆盖

- `internal/contract/graph`、`internal/contract/gate` 仅抽查；
- `twc/project`、`twc/workflow`、`internal/contract/manifest`、`internal/contract/repair` 做了边界抽查，未发现超出既有台账的新增问题；
- `templates/demo-web/index.html` 抽查了 `innerHTML`/`escapeHtml` 使用点；`truss-plugins` 两个 Python 插件通读；
- 测试文件（`*_test.go`）、文档（`docs/`、`.devnote/`、`.doc/`）与本轮生产代码缺陷结论无关，未逐行阅读。

### 去重与排除（详见 RESULT「复核排除项」）

- `EffectiveAllowlist(nil, ...)` / `pluginconfig.Resolve(m, nil, ...)` 未接入 workspace permissions 与 pluginDefaults：属既有 P3 backlog **CR-360** 同类历史遗留，不重复报。
- 过期 lease 下 `AppendDecision` / `AppendChecks` 返回 nil：**CR-337** 已明确“过期 lease 不再绑定 active round”，属有意设计，不报。
- `Policy.declared` / token 映射按插件名索引：注册表一次只允许同名插件存在一个版本，当前不可利用，且与 CR-038/059/074 同源，不报。
- `handleBusSubscribe` 对任何错误统一回 403：与已记录 P3 **CR-139** 同类，不报。
- `Scheduler.Call` 与 `ReapIdle` 在 `beginCall` 之前的窄窗口：最多导致该次调用失败，无状态破坏，未达候选门槛。

## 验证与边界声明

- 本轮**只做静态审查**，未运行 `go test` / `go vet` / `go build`，未启动宿主做运行态复现；结论基于固定提交 `7cafdfd` 的控制流与数据流分析。
- 10 条候选均由验证器 A、B 独立读码复核，**存在性与行号 2/2 确认**；级别分歧：CR-362（A: major / B: minor，最终记 P2）、CR-365（B 提示恢复代码注释称“有意保留非法 journal”，最终仍按无恢复出口记 P1）。
- 触发前提已在各条标明：CR-361 需 admin 令牌；CR-367 仅泄露状态码；CR-366/368/369/370 需并发、崩溃或 I/O 失败的窄窗口；均未做运行态复现。
- 本轮新增台账后，`py -3 truss-plugins/timeooout-cr-ledger/cr_ledger.py check` 与渲染保持一致；修复时请以 `RESULT.md` 给出的回归测试建议补测试后再做独立复验。

## 阅读顺序

1. 本文件：范围、方法、结论、排除项
2. [RESULT.md](RESULT.md)：逐条问题位置、代码证据、根因、触发路径、影响、验证结论、修复与回归建议（原始未修记录）
3. [01-fix-report.md](01-fix-report.md)：修复提交 `ae7407e` 的修复内容、回归测试与本地验证记录
4. [01-acceptance-1.md](01-acceptance-1.md)：独立验收记录（CR-361～CR-370 全部验收通过）
5. [round.json](round.json)：结构化记录（`status=accepted`，findings 均 `fixed`，含 acceptance）
