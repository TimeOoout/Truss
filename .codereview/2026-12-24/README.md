# 第十八轮：Truss 全仓独立 CR（未修记录）

- 日期：2026-12-24
- 轮次：`2026-12-24`
- 基线：`b3bb903`（`v2.7.0-alpha`，提交说明 `fix(runtime): 单飞 UI/workflow 项目 runtime 构建并收口 UI 续期细节`；全仓快照 764 个跟踪文件，其中 387 个 Go 文件约 5.3 万行、175 个 `*_test.go`、18 个 Python 文件，另有 Go/Python SDK、第一方插件与模板）
- 代码状态：**本轮只记录 findings，未改任何生产代码**（评审结束时工作区与 `b3bb903` 一致；仅新增本目录 `README.md`、`RESULT.md`、`round.json`，并在 `.codereview/ledger.json` 登记 CR-371～CR-374 后由 `cr_ledger.py render` 重建索引与热层）
- 范围：整个仓库生产代码——`cmd/truss`、`internal/adapters/{httpapi,mcp}`、`internal/app`、`internal/host`、`internal/platform/{capability,runtime,scheduler,pythonenv,build,toolchain}`、`internal/services/{roundhost,runhost,twcplan,goalservice,pluginconfig,recordsbuiltins,devbuiltins}`、`internal/storage/{registry,runstore}`、`internal/contract/{manifest,graph,gate,repair,records}`、`internal/support/{logging,bus}`、`twc/{round,project,workflow,workspace}`、`sdk`（Go 与 Python）、`truss-plugins`（`timeooout-cr-ledger`、`timeooout-site-workflow`）、`templates`。
- 方法：
  1. 独立全仓静态审查：分模块深读生产代码，并交叉追踪调用方/被调用方（例如 `httpapi → app → runhost → runstore`、`workbench withAuth → router → app` 全链路）。
  2. 每条候选必须给出固定提交下的 `file:line` 代码证据、具体触发路径与影响，不接受“风格/文档/纯理论风险”。
  3. **候选交由两个独立验证器（验证器 A / 验证器 B）并行复核**：在互不可见的前提下逐条检查存在性、行号、严重级别与误报风险；仅保留 2/2 确认项，级别分歧与边界备注保留在 RESULT 的「验证」小节。
  4. 对仓库既有 CR 台账（CR-001～CR-370，含 `.codereview/ledger.json`、`.codereview/STATUS.md`、`.codereview/BACKLOG.md`）做去重检查，已知 backlog 与既有设计明确接受的边界不重复报。
- 结论：确认 4 条 finding（**P1 ×1、P2 ×2、P3 ×1**），**全部处于未修状态**，待后续修复与独立复验。
  - 严重级别映射：交互报告中的 `major` 记 P1，`minor` 按影响面记 P2/P3；本轮 4 条均为两个独立验证器 2/2 确认。

> 说明（评审时）：`round.json` 中 `round.status = "open"`；因 `truss.cr-round/v1` 的 finding 状态枚举不含 `open`，本轮未修条目在 `round.json` 中统一记为 `status = "deferred"`（含义是**未修待处理**，不是 P3 押后）；台账 `.codereview/ledger.json` 中对应条目的真实状态为 `status = "open"`、`fixed = false`。

## Finding 清单（编号范围 CR-371～CR-374）

- CR-371 [P1]：异步启动的 starting 占位记录在主栈写不进去，3 秒等待超时后必然报错
- CR-372 [P2]：工作台会话跨重启持久化实际永不生效：admin token 每次启动重新生成
- CR-373 [P3]：每个已认证工作台请求在持锁状态下同步重写 workbench_sessions.json
- CR-374 [P2]：会话在请求处理中途被删除（如并发 logout）时仍按管理员放行

## 评审范围与覆盖程度

### 深读并逐行覆盖（发现问题所在模块）

| 模块 | 主要文件 |
|---|---|
| 异步 workflow 启动与 run 记录 | `internal/services/runhost/{async,run,decision,journal}.go`、`internal/storage/runstore/{runstore,cache,recovery}.go`、`internal/app/{workflow_async,workflow_runs,workflow,workflow_concurrent,runhost_adapter,app,stack,project_runtime,projects}.go` |
| 工作台与 HTTP 鉴权 | `internal/adapters/httpapi/{workbench,router,runs,approvals,capability,plugin_call,bus,project_round,project_run,project_run_async,twc_plan,install,build,check,repair,...}.go`、`internal/adapters/httpapi/workbench_assets/workbench.js`、`internal/app/workbench.go` |
| 插件 Web UI 与能力网关 | `internal/adapters/httpapi/plugin_ui.go`、`internal/app/{plugin_ui,plugin_calls,plugin_standalone}.go`、`internal/contract/manifest/ui.go`、`internal/platform/capability/{capability,approvals,depth}.go`、`internal/platform/runtime/{exec,wasm,wasm_fs,python,runtime,depth,callmarker,tree_other,tree_windows}.go`、`internal/platform/scheduler/scheduler.go` |
| round / goal 检查点 | `twc/round/{round,journal,store,recovery,rollback,read_rounds,lock_unix,lock_windows}.go`、`internal/services/{roundhost,goalservice}/*.go`、`internal/app/{goal,round_service,round_admission}.go` |
| MCP 治理面与 CLI / hook | `internal/adapters/mcp/{server,tools,write_tools,round_http,resources,goal_tools}.go`、`cmd/truss/{main,serve,hook,hook_install,repl,run,run_history,twc,twc_round,twc_answer,plugin,plugin_call,approval,goal,api,build,check,status,project,project_init,project_templates,template,mcp,host,hostaddr,projectctx,workbench,flags_reorder,builtin_bundles,daemon_unix,pidcheck_unix,pathlink_unix}.go` |
| 安装 / 存储 / 构建 / 工具链 / 契约算法 | `internal/storage/registry/{registry,zip}.go`、`internal/platform/{build/*,pythonenv/*,toolchain/*}`、`internal/contract/{manifest/*,graph/*,gate/*,repair/*,records/*}`、`sdk/{serve,serve_wasip1,sdk,config,capability,capability_wasip1}.go`、`sdk/python/truss_sdk.py`、`truss-plugins/timeooout-cr-ledger/cr_ledger.py`、`truss-plugins/timeooout-site-workflow/*.py` |
| 宿主层与支撑 | `internal/host/*.go`、`internal/support/{logging,bus}/*.go`、`twc/{project,workflow,workspace}/*.go` |

### 抽查或未逐行覆盖

- 测试文件（`*_test.go`，175 个）仅在核对缺陷与现有覆盖缺口时按需抽查，未逐行覆盖；`docs/`、`.devnote/` 仅查阅与工作台/设计口径相关的 0099 文档；
- 部分脚本未逐行读完：`truss-plugins/timeooout-dev-workflow` 脚本、`cmd/truss/newproject.go` 后半段、`truss-plugins/timeooout-site-workflow/build_site.py` 后半段；`templates/` 未逐行覆盖。
- 上述未读区域未纳入本轮已读清单，也不作为本轮“无缺陷”的依据。

### 去重与排除（详见 RESULT「复核排除项」）

- `.codereview/BACKLOG.md` 既有 P3 backlog（CR-062/082/085/094/110/135/139/140/191 等）不重复报；
- 过期 lease 下 `AppendDecision` / `AppendChecks` 返回 nil：CR-337 已明确“过期 lease 不再绑定 active round”，属有意设计，不报；
- `ResetUsage` 在项目 runtime 分支：`internal/app/workflow.go:134-136` 在 `ownContext` 分支同样调用，排除；
- `/v1/build` 目录模式 `..` 与 `activate.go` 版本候选选择：分别受 `parseIdentity` 的 `name` 校验与 registry 同名唯一版本约束，排除。

## 验证与边界声明

- 本轮**只做静态审查**，未运行 `go test` / `go vet` / `go build`，未启动宿主做运行态复现；结论基于固定提交 `b3bb903` 的控制流与数据流分析。
- 4 条候选均由验证器 A、B 独立读码复核，**存在性与行号 2/2 确认**；边界备注：
  - CR-371：验证器 B 备注，若 worker 已在 3 秒内进入 `Run` 并写出 running 记录，超时分支可通过 `Store.Get` 的 `Roots()` 扫描读到并返回 `status=running`（正常路径）；缺陷集中在 worker 尚未进入 `Run` 的窗口。
  - CR-373：验证器 B 备注，工作台前端并不自动轮询（`workbench.js` 仅在进入、登录与手动 Refresh 时拉取快照）；本项只主张“每个已认证请求一次同步落盘”，不主张持续轮询写放大。
- 触发前提已在各条标明：CR-371 需项目已有活动 run 或项目 runtime 首次构建/加载超过等待窗口；CR-372 每次宿主重启必现；CR-373 任意已认证工作台请求；CR-374 需请求与并发 logout 的窄窗口重叠；均未做运行态复现。
- 本轮已登记 `.codereview/ledger.json`（CR-371～CR-374）与 `round.json`，并运行 `python truss-plugins/timeooout-cr-ledger/cr_ledger.py render` 重建生成块（本次实际变更 `.codereview/README.md` 评审索引、`STATUS.md`、`BACKLOG.md`；根 README / ROADMAP 生成块无变化），`cr_ledger.py check` 通过。修复时请以 `RESULT.md` 给出的回归测试建议补测试后再做独立复验。

## 阅读顺序

1. 本文件：范围、方法、结论、排除项
2. [RESULT.md](RESULT.md)：逐条问题位置、代码证据、根因、触发路径、影响、验证结论、修复与回归建议（原始未修记录）
3. [round.json](round.json)：结构化记录（`status=open`，4 条 finding 均 `deferred`，无 acceptance）
4. 本轮尚未生成修复记录 / acceptance 文档（待修复与独立复验后补）
