# 0092 internal/app 拆分与宿主分层收口

- 日期：2026-12-22
- 状态：已定（CR 收口后执行；不阻塞当前暂停与体验验证）
- 相关：0091（架构维护与周期收口）、0090（短上下文包）、0088（RoundJournal）、0082（Host/项目 runtime）、0089（standalone 插件直调）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0092",
  "title": "internal/app 拆分与宿主分层收口",
  "date": "2026-12-22",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

`internal/app` 已增长为约 6 千行非测试代码，并形成了以 `*stack` 为中心的上帝对象：

- `stack.go`、`projects.go`、`project_runtime.go`、`activity.go`：Host/root stack、项目 runtime、项目上下文、token、审批、活动发布；
- `workflow.go`、`workflow_runs.go`、`workflow_async.go`、`workflow_concurrent.go`、`workflow_decisions.go`、`workflow_journal.go`：workflow 执行、run 记录、异步/并发、decision、journal 采集；
- `goal.go`：goal 状态机、阶段推进、预算、验收；
- `records_builtins.go`：records-validate / index-build / CR record builtin；
- `python_venv.go`、`python_lazy.go`、`python.go`：Python 解释器、venv 准备、懒启动 runtime；
- `twc_plan.go`、`twc_apply.go`：TWC planner 调用、候选校验与写回；
- `round_service.go`、`round_admission.go`：Host 侧 round 适配、活动 run 互斥与 round 镜像。

这些职责共享 `*stack` 字段和方法，导致：

- 改一个功能需要同时理解 workflow、round、run 记录、activity、调度器生命周期；
- 状态和路径容易产生第二份实现（例如 round 状态镜像、run 缓存、MCP 直连状态）；
- 测试很重，很多逻辑只能在完整 Host/HTTP 环境下验证；
- 新功能自然往 `app` 里加文件，`app` 继续膨胀；
- 与 0091 要求的单一 owner 和周期收口冲突。

## 备选方案

A：保持 `internal/app` 现状，只靠 CR 修 bug。改动成本低但耦合继续累积，同类问题会以新的形式反复出现。

B：整体重写 Host 和新包结构。边界更干净，但会破坏已验收的 fencing/lease、goal 预算、插件运行时、审批、records 校验、HTTP/MCP 行为，回归风险大。

C：按职责做分阶段提取，保留现有行为和协议，先拆低耦合子系统，再拆 workflow/host 核心；每个切片独立验收，机器门禁防止回潮。选择 C。

## 决策

采用分阶段拆分，核心原则是：**不是按文件名搬目录，而是按依赖边界拆包；下层包通过窄接口接收依赖，不反向知道 `app`。**

### 1. 目标包结构

| 目标包 | 职责 | 主要来源 | 依赖策略 |
|---|---|---|---|
| `internal/app` | 组合根：`Config`、`Run`、dataDir/锁/监听、依赖装配、HTTP 回调、进程退出 | `app.go`、`listen.go` 及少量 wiring | 只认识各子系统公开入口，不承载领域逻辑 |
| `internal/host` | Host/root stack、项目 runtime、项目上下文、token、审批、activity、stack 生命周期 | `stack.go`、`projects.go`、`project_runtime.go`、`activity.go` 等 | 不 import `app`；为 runhost/roundhost 实现端口 |
| `internal/runhost` | workflow run 编排、异步/并发、decision、journal 采集、builtin 注册调用 | `workflow.go`、`workflow_async.go`、`workflow_concurrent.go`、`workflow_decisions.go`、`workflow_journal.go` | 依赖 `runstore`、`twc/workflow`、`twc/round.Store` 和注入端口 |
| `internal/roundhost` | Host round 动作适配、活动 run 互斥、round 镜像/activity 桥接 | `round_service.go`、`round_admission.go` | 依赖 `twc/round.Store` 和 run 活动查询端口 |
| `internal/goalservice` | goal 状态机、阶段/预算/验收推进、goal 模板展开与持久化 | `goal.go` 的领域逻辑 | 通过 `StartRound` / `RunStage` / `FinishRound` 等端口调用 round/run |
| `internal/runstore` | `run.json` 读写、run 目录、列表/清理、缓存淘汰、活动/已登记 run 查询 | `workflow_runs.go` 的存储部分 | 不依赖 stack/Host；供 runhost、records-validate 使用 |
| `internal/recordsbuiltins` | records-validate / index-build / CR record builtin | `records_builtins.go` | 只依赖 `internal/records`、项目目录与必要契约类型 |
| `internal/pythonenv` | Python 查找、venv 准备、依赖安装、pip/uv 和懒启动 runtime | `python.go`、`python_venv.go`、`python_lazy.go` | 输入 dataRoot/manifest/toolchain，输出运行时信息 |
| `internal/twcplan` | TWC planner 调用、候选校验、apply 与失败回滚 | `twc_plan.go`、`twc_apply.go` | 通过端口获取已安装插件/调度器能力，不持有 `*stack` |

命名可按实现调整，但职责与依赖方向不变。

### 2. 依赖与接口规则

- 被提取的包不得 import `internal/app`；
- `runhost` 需要的 runtime 解析、scheduler 调用、活动查询由 `host` 通过窄接口实现；`runhost` 不 import `host`；
- `goalservice` 不直接认识 `*stack`，只依赖阶段推进端口；
- `roundhost` 只通过 `twc/round.Store` 操作 round 状态，不直接拼路径、不复制 journal 校验规则；
- `httpapi` 继续只做 HTTP 编解码和回调转发；`mcp`/CLI 继续只做协议适配；
- 不为每个函数造 interface：只在真实跨包边界定义最小端口，包内优先具体类型；
- 不改变现有 CLI/HTTP/MCP 协议、dataDir 布局、记录 schema 和工具行为。

### 3. 拆分顺序（切片）

**前置 0：先完成 CR 收口与 round 状态收口**

- 修 CR-346 / CR-338 残余，确保失败路径有基线测试；
- 按 0091/架构清洗方向引入 `round.Store`（注入 dataDir、锁、事务），移除 `round.SetDataDir` 和本地 `.truss` fallback；
- 后续 roundhost/runhost 只依赖 `round.Store`，不依赖全局函数。

**切片 1：`internal/recordsbuiltins`**

- 迁出 `records_builtins.go` 的解析、校验、索引重建、CR record；
- `app` 只保留 builtin 注册和结果适配；
- 完成标准：records-validate/index-build 行为与输出不变，测试随包迁移，`app` 不再包含轻量文件操作细节。

**切片 2：`internal/runstore`**

- 迁出 run 记录类型/路径/读写/列表/目录清理/缓存策略；
- 活动 run 与调度器注册仍留在 host/runhost，但存储和淘汰决策由 runstore 提供；
- 把 active journal 已登记 run 的缓存保护作为明确策略；
- 完成标准：可用小数据集测试缓存淘汰与跨 run 校验，`workflow_runs.go` 只剩协调层。

**切片 3：`internal/pythonenv`**

- 迁出 Python 查找、版本比较、venv 路径/哈希、pip/uv 安装、懒启动 runtime；
- 完成标准：显式传入 dataRoot/manifest，不再依赖 `*stack` 的隐式字段。

**切片 4：`internal/goalservice`**

- 先迁出纯领域：`GoalState`/`GoalStage`/`GoalBudget`、模板展开、digest、acceptance 判断、持久化；
- 再迁出阶段推进服务，通过端口调用 round/run；
- 完成标准：goal 预算、重试、阶段推进测试不需要启动完整 Host HTTP。

**切片 5：`internal/twcplan`**

- 迁出 planner 调用、候选校验、apply/rollback；
- 依赖通过少量端口注入；
- 完成标准：候选校验和回滚测试独立跑通。

**切片 6：`internal/runhost`**

- 迁出 workflow 执行、异步、并发 fork、decision、journal 采集；
- `runhost` 定义显式依赖：runstore、runtime resolver、scheduler caller、round store、builtins、activity、clock/ID；
- 完成标准：`runhost` 可用假 runtime/假 store 单测；`app` 不再包含 workflow 执行流程。

**切片 7：`internal/host` + `internal/roundhost`**

- 迁出 stack/project runtime/项目上下文/token/审批/activity；
- round 动作适配、活动 run 互斥、镜像迁入 roundhost；
- `app.go` 只保留 Config/dataDir/单实例锁/监听/构造 Host/注册 HTTP/优雅退出；
- 完成标准：`internal/app` 非测试代码只保留组装与生命周期，不再有 `*stack` 大杂烩方法。

### 4. 切片交付规则

- 每个切片独立实现、测试和独立 CR，不同时改多个大包；
- 行为保持：重构切片不改协议、不混入新功能；验收基线是同一组 CLI/HTTP/MCP 测试全绿；
- 每个切片迁移对应测试，并为新包补包级单测；涉及失败路径的提取优先补失败注入测试；
- 出现行为回归或跨包循环依赖时立即停止并回退该切片，不在错误边界上继续拆；
- 文档/注释随切片更新：`docs/architecture.md` 的包表、依赖表同步调整。

### 5. 门禁与验收指标

在 `internal/repocheck` 增加并执行：

- 禁止 `internal/app` 之外的包 import `internal/app`；
- `internal/app` 不允许新增领域逻辑文件，只允许组合根/生命周期文件；按允许名单管理；
- 包依赖边白名单：`runhost`、`host`、`roundhost`、`goalservice` 等只允许约定的依赖方向；
- 提醒/拦截 `internal/app` 非测试代码行数持续增长；
- 每个提取包是否有独立测试、是否反向 import 上层。

完成标准：

- `internal/app` 非测试代码降到只负责组装与生命周期；
- `runstore`、`roundhost`、`runhost`、`goalservice`、`recordsbuiltins`、`pythonenv`、`twcplan` 可独立单测；
- `go test ./...`、race、e2e、records/index/doc 门禁全绿；
- 修改一个功能不再同时牵动多类 app 内部状态；新增功能默认进对应领域包而不是 `app`。

### 6. 不做

- 不整体重写 Host；
- 不借拆分改变协议/数据格式/schema；
- 不做纯文件搬运后仍共享 `*stack` 的“假拆分”；
- 不为了 future-proof 引入通用插件框架或大量接口层；
- 不在同一 CR 中混合 CR bug 修复与大规模结构迁移。

## 后果

- `internal/app` 从“上帝对象容器”回到组合根，改功能时能定位到单一职责包；
- round/run/goal/records 的 owner 明确，减少双写、双路径和重复校验；
- 测试从只能整机验证变为可按包失败注入，回归定位更快，长会话排查成本下降；
- 迁移过程会增加短期改动量和评审量，但切成小切片、行为保持和机器门禁可控制风险；
- 后续 TYI、RedStoneLauncher 等多插件项目遇到宿主层需求时，直接在对应包扩展，不再继续挤压 `internal/app`。

## 实施记录

### 切片 1：`internal/recordsbuiltins`

- 新建 `internal/recordsbuiltins`：`records.go`（records-validate / index-build / cr-result 与 ROADMAP/记录解析校验）、`cr.go`（latestCRDir / cr / cr-fix 记录门禁）、`builtins.go`（Builtins 注册表与 RunRecordsBuiltin 入口）。
- `internal/app/records_builtins.go` 收缩为兼容薄入口；`builtinTasks()` 只保留 app 自己拥有（含 Go 工具/consolidate）的注册项，并合并 `recordsbuiltins.Builtins()`。
- 原 `records_builtins_test.go` 的标准记录校验、索引重建、非法记录测试迁到新包，并增加 cr/cr-fix 最新轮次记录测试；app 侧 journal 集成回归保留。
- `README` 包结构表与 `docs/architecture.md` 包依赖表已加入新包；app 的依赖表移除 records（不再直接 import）并加入 recordsbuiltins。
- 不改协议、schema 或 dataDir 布局；app 外不得 import `internal/app`，新包直接依赖仅 `internal/records`、`twc/round`、`twc/workflow`。

### 切片 2：`internal/runstore`

- 新建 `internal/runstore`：`runstore.go` 迁出 `Record`、`ValidRunID`、`ProjectRunsDir`、`EnsureRunDir`、`Store{DataDir,RunsDir}` 的 `Save` / `List` / `Get` / `FindRoot` / `ReadAt` 与 Windows `renameRunRecord` 重试；`cache.go` 从 `twc/workspace` 迁入 `CleanRunCache`；`recovery.go` 迁入 `RecoverInterruptedRuns`。
- `internal/app/workflow_runs.go` 只留协调层：`RunRecord` 兼容别名、活动 `activeRuns`/`activeRunIDs`/`activeProjects` 注册与 host root 切换、项目归属过滤、审批注入、`preserveRunIDs`；存储路径与读写/列表/查找都委托 `runstore.Store`。
- app 的 `maintainRunsCache` 仍负责计算 preserve（活动 run + active round journal 已登记 run），再调用 `runstore.CleanRunCache`；schema/路径/输出保持不变。
- `recordsbuiltins.validateRoundJournals` 改用 `runstore.Store.List()` 读取 run.json，不再手拼 run 目录与 JSON 解析。
- 测试：原 `twc/workspace/cache_test.go` 与 app `recovery_test.go` 迁入新包，新增 runstore 路径安全/跨项目读写/列表查找测试；app 既有 journal/cache 集成回归保持。
- `README` 与 `docs/architecture.md` 包表/依赖表同步：新包直接依赖 `capability`、`twc/workflow`，recordsbuiltins 增加 `runstore`；`twc/workspace` 不再拥有 runs 缓存清理。

### 切片 3：`internal/pythonenv`

- 新建 `internal/pythonenv`：`python.go`（`Config{ToolchainRoot,DataRoot}`、`Interpreter`）、`venv.go`（`PrepareRuntime`、版本约束、venv 路径/哈希、pip/uv 自检与依赖安装、崩溃残留 `.old`/`.new` 恢复）、`lazy.go`（`NewLazyRuntime` 懒启动 runtime）从 app 迁入。
- `internal/app/python.go` 收缩为薄适配：按 `stack` 的 `toolchainRoot`/`reg.Root()` 组装显式 `pythonenv.Config`；`stack.go` 的 Python runtime factory 改用 `pythonenv.NewLazyRuntime`；app 不再直接依赖 `toolchain`。
- 测试随包迁移：解释器优先级、版本约束、`TRUSS_UV` 显式路径；新增 venv 路径/requirements hash 和懒启动 runtime 独立测试。
- 顺带修复既有 `TestCR321AsyncFastWorkflowReturnsRunID` 的 TempDir cleanup 竞态：`startProjectWorkflowAsync` 在 run.json 首次可见即返回，测试结束前需等全部后台 run 从 `activeRunIDs` unregister。
- 同步 `README` 包结构表与 `docs/architecture.md` 包依赖表（pythonenv 直接依赖 `manifest`、`runtime`、`toolchain`；app 增加 `pythonenv` 并移除 `toolchain`）。

### 切片 4：`internal/goalservice`

- 新建 `internal/goalservice`：`types.go`（GoalBudget / GoalStageSpec / GoalStage / GoalState）、`store.go`（goals 目录、Active、原子 Save）、`domain.go`（模板展开、workflow 快照校验、project digest、context、验收节点判定）、`service.go`（Start / Finish / Check、关闭阶段 round、预算/重试/无进展/快照漂移/阶段推进状态机）。
- `Service` 用显式端口注入：`StartRound`、`FinishRound`、`RunStage`（返回 runId / RunRecord / runErr / recordErr）、`PublishActivity`；`ActLock` 由调用方传入（app 为 `pc.ActMu`）。不依赖 app stack/projectContext，也不 import internal/httpapi/workspace。
- `internal/app/goal.go` 收缩为 action 适配：解析项目/spec、`GoalMu`/`ActMu` 锁顺序、按 action 分派、构造端口；Goal 类型保留为 goalservice 的兼容别名，JSON schema 不变。`goalProjectDigest` 等纯实现移出 app。
- 测试：纯 `GoalProjectDigest` 与 `GoalAcceptanceError` 测到 goalservice；新增 `Service` 假 round/run 端口测试覆盖 Start→Check→done 与 maxRounds=1 成功推进前 blocked；原 app goal 集成测试保留验证端口接线与锁/HTTP 语义。
- `README`、`docs/architecture.md` 包表/依赖表更新（goalservice 直接依赖 `runstore`、`twc/project`；app 增加 `goalservice`）。

### 切片 5：`internal/twcplan`

- 新建 `internal/twcplan`：`twcplan.go` 承载 planner 调用与有限重试、violations 反馈、候选 L1（临时目录 `ValidateCandidate`）与激活检查 P-018；`apply.go` 承载真实项目写回、临时备份、写后 project check、失败回滚、`ensureNoSymlinkPath`。
- `Service` 通过显式函数端口注入 `Call(ctx, provider, raw)` 与 `InstalledManifests()`，`ErrSchedulerNotReady` 保留调度器未就绪语义；`ResolveProvider(explicit, projectPlanner)` 纯函数保留显式 > project > env 的解析顺序。不依赖 stack/Host，不 import httpapi。
- `internal/app/twc_plan.go` 收缩为 HTTP/provider 适配：默认 workflow 选择、`httpapi.ErrProviderRequired` 映射、把 scheduler.CallByName 与 registry 清单注入 `twcplan.Service`；`applyTWCCandidate` 只补默认项目根后委托，`internal/app/twc_apply.go` 删除。
- 测试迁移：`twc_plan_test.go` 用 fake planner `Call` 端口重试/反馈/耗尽/缺插件，新增 scheduler 未就绪及 provider 纯函数测试；`twc_apply_test.go` 改为 `Service.Apply` 独立测试备份写回/非法候选拒绝/唯一非 default workflow。
- `README`、`docs/architecture.md` 包表/依赖表更新（twcplan 直接依赖 `capability`、`manifest`、`twc/planner`、`twc/project`；app 增加 `twcplan`）。

### 切片 6：`internal/runhost`

- 新建 `internal/runhost`：`run.go` 承载单次 workflow 执行管线（run record 初始/终态落盘、builtin/插件调用、scheduler open、open error 记录、check 采集失败重写）；`async.go` 迁移 forced run id 与非阻塞入口；`decision.go` 迁移 `Interactor` 等待/回答与 `AnswerRun`；`journal.go` 迁移 `ActiveRoundID` / `RecordWorkflowChecks` / `RecordRunEvent`。
- `Service` 显式端口：`Store`(runstore)、`Builtins`、`Inputs`、`NewRunID`、`Now`、`RegisterRun`/`UnregisterRun`、`OpenPlugin`/`CallPlugin`、`MaintainCache`、`RunWorkflow`；不持有 app stack/projectContext，不 import app/httpapi。`app` 的 `runHost(strictFinalSave)` 把 scheduler、活动 run 注册、审批撤销、journal/builtin 回调装配进去。
- `workflow.go` 仅保留项目解析/admission/project runtime 分发与 builtin 定义；主路径和 builtin-only fork 的 run 执行共用 `runhost.Service.Run`。`workflow_async.go`、`workflow_decisions.go` 收缩为 app 薄入口；`workflow_concurrent.go` 只留 fork stack 字段装配；`workflow_journal.go` 为 runhost 兼容包装，round finish reconcile 仍留 app（属 round 生命周期）。
- 测试：`decision_test.go` 用真实 runstore 测 decision pause/answer/错误节点；新增 `run_test.go`（fake builtin + 真 runstore：run 记录/端口调用/失败记录）与 `async_test.go`（forced run id + 异步首份 run.json）；原 app workflow/goal/concurrency 集成测试继续覆盖接线与既有行为。
- 顺带修复 Windows 并发 reader 在 run.json 原子替换瞬间的 access denied / ERROR_SHARING_VIOLATION：`runstore.readRecordAt` 在 Windows 对非 NotExist 的读错误做 2s/5ms 重试（与既有 rename 重试对称），`TestCR321AsyncFastWorkflowReturnsRunID` 压力通过。
- `README`、`docs/architecture.md` 包表/依赖表更新（runhost 直接依赖 `runstore`、`twc/project`、`twc/round`、`twc/workflow`、`twc/workspace`；app 增加 `runhost`）。

### 切片 7（第一批）：`internal/roundhost` + `internal/host`

- 新建 `internal/roundhost`：`service.go` 迁出 `roundStartLocked` / `roundFinishLocked` 的 gate 逻辑与 `projectRoundAction` 的全部 action 分派（state/journal/context/start/finish/renew、handoff/decisions、reconcile 失败包装）；`admission.go` 迁出 run 准入 roundId+fencing 校验。`Service` 以 `HasActiveRun` / `PendingRuns` / `Reconcile` / `PublishActivity` 回调与 `DataDir/Root` 显式依赖装配，不依赖 app stack；app `round_service.go` 只解析项目、持 ActMu、构造 Service，`round_admission.go` 只抽取 HTTP credentials。
- 新建 `internal/host`：`paths.go` 迁出 `canonicalProjectDir` / `projectIDFor` / `canonicalProjectRoot` / `projectRootFromTokenDir`；`activity.go` 迁出 activity 快照结构与原子发布。app `host_adapter.go` 提供兼容薄入口，`publishActivity` 只收集 activeRunID 后调用 `host.PublishActivity`。
- 测试：新增 `host` 的项目路径/ID 与 activity 快照测试；新增 `roundhost` 的准入凭据测试与 `Service.Action` 活动 run 端口阻止/发布/state 回读测试。app 既有 round/goal/run/admission 集成测试继续通过。
- `README`、`docs/architecture.md` 包表/依赖表更新（roundhost 直接依赖 `twc/round`，host 直接依赖 `twc/project`，app 增加 host/roundhost）。
- **剩余（切片 7 后续批次）**：`stack.go`/`projects.go`/`project_runtime.go` 的 stack 生命周期、项目上下文/token/审批注册与 runtime 生成，以及 `app.go` 的 HTTP handler/装配收窄仍留在 app；本批不改变 schema/dataDir 布局。

### 切片 7b（第一批）：Host 项目上下文合同

- `internal/host` 新增 `context.go`：泛型 `ProjectContext[T]`（Root/PjDir/ID/Token/Spec/Approvals/Runtime、RunMu/ActMu/GoalMu、PendingRuns/RuntimeGen）与 `NewProjectContext`；`WriteProjectRegistration` 迁出项目 token/root 文件写入；`SpecApprovalConfig` / `ApprovalManagerMatches` 迁出审批配置纯逻辑。
- app 的 `projectContext` 变为 `host.ProjectContext[*stack]` 类型别名；`pendingRuns` 改为导出字段 `PendingRuns`（仅 3 处访问），app 原方法/锁/字段使用方式不变；`ensureProjectContext` 使用 host.NewProjectContext 与 host.WriteProjectRegistration。
- 测试：新增 `internal/host/context_test.go` 覆盖上下文字段、项目注册文件、审批配置匹配。
- **仍留在 app 的 7b 后续**：`stack.go` 的 scheduler/host 生命周期与能力网关重建、`projects.go` 的 map/token 锁与 ensure/authorize 流程、`project_runtime.go` 的 runtime 生成/失效、`app.go` 的 HTTP handler 组装与 `Run` 生命周期。

### 切片 7b（第二批）：Host 进程基础设施

- `internal/host` 新增：`listen.go`（`LockDataDir` / `ListenWithFallback` / dial 地址）、`alive_windows.go` / `alive_other.go`（PID 存活判断）、`token.go`（`NewToken`）、`installed.go`（`LoadInstalled`：清单解析与产物/附加文件哈希校验）、`logging.go`（`WithLogging` HTTP 访问日志与 panic 捕获中间件）。
- `internal/app` 删除 `listen.go` 与 alive 文件，`app.go` 删除 token/loadInstalled/withLogging 实现并改调 host；`stack.go`/`projects.go` 使用 `host.NewToken`/`host.LoadInstalled`；`host_adapter.go` 保留 `lockDataDir`/`listenWithFallback`/`loadInstalled` 测试兼容薄包装。
- 行为保持：单实例锁 stale 处理、端口最多顺延 2 个、已安装产物哈希校验、panic 500+crash 现场、日志形状不变；既有 app 测试通过同实现 wrapper 继续覆盖。
- **仍留在 app**：`stack.go` 的 scheduler/host/capability 重建与插件运行生命周期、`projects.go` 的 map/token 锁与 ensure/authorize 流程、`project_runtime.go` 的 runtime 生成/失效、`app.go` 的 `loggedStore` 与 `Run` 编排/HTTP 组装。

### 切片 7b（第三批）：审批 manager 与权限白名单

- `internal/host/approval.go` 迁出 `NewProjectApprovalManager`（含项目审计字段）与 `EffectiveAllowlist`（project permissions > workspace permissions > nil 的 nil/non-nil 语义）。
- app `newProjectApprovalManager` / `effectiveAllowlist` 收缩为薄调用；原有测试继续覆盖。
- 新增 `internal/host/approval_test.go` 覆盖白名单优先级与审批 manager 配置/审计。
- **仍留在 app**：`stack.go` 生命周期、`projects.go` 的上下文 map/token 锁与 ensure/authorize、`project_runtime.go` runtime 管理、`app.go` 的 `loggedStore`/`Run`/HTTP 组装。

### 剩余工作切片详细计划（7b 之后，按交付顺序）

#### 切片 9：Host RuntimeLifecycle（本轮）

- **范围**：`internal/app/project_runtime.go` 的 runtime 缓存与 generation 生命周期。
- **交付**：
  - `internal/host/runtime.go`：泛型 `RuntimeManager[T]` + `RuntimeHooks[T]`（Valid/Stop/Build/Prepare/SetRuntimeGen）。
  - `Hooks.Valid` 在注册表锁内比较期望/实际 generation；`Get` 在锁外 Stop 旧 runtime、Build；Build 后重新加锁校验 generation，若期间被 reload/spec invalidate 则 Stop 新 runtime 并重试（CR-278）。
  - `Invalidate()` 在注册表锁内递增所有项目 `RuntimeGen`；`Runtimes(include)` 在锁内做 runtime 快照，保持原 `runtimeStacks`/`stackForPluginToken` 的可见性规则。
- **app 保留**：`buildProjectRuntime`（forkForProject、scheduler/host/capability 端口装配，属于切片 10 的栈生命周期）、`hostForPluginToken`/`callPluginForToken`/`bus*ForToken` HTTP/回调适配。
- **测试**：新增 `internal/host/runtime_test.go` 覆盖缓存命中、build 中 generation 变化重试、Invalidate 后旧 Stop/新 Build、Runtimes 过滤；既有 CR-278/CR-298 项目 runtime 测试继续通过。
- **验收**：`projectRuntime`/`invalidateProjectRuntimes`/`runtimeStacks`/`stackForPluginToken` 不再直接持有项目注册表锁；锁顺序与原有行为不变；`go test ./...` 与 default workflow 通过。

#### 切片 10：Host Stack 生命周期（计划，建议分 3 批）

- **10a 构建输入与插件 runtime 装配**：迁出 `stack.load` 中从已安装清单组装 scheduler/host/capability/event/token 状态的纯构建流水线；`host.LoadInstalled` 已在前序完成。保留 app 中 `startErr/reload/close` 的跨组件锁顺序与失败回滚。
- **10b 运行态转换**：迁出 `startErr`、`reload`、`close`、`reapIdle`、`open`、`stopAll`、`stop` 及 `statuses`/`pluginsNow` 的状态计算到 host 显式端口；app 只保留进程级入口与通知/日志适配。
- **10c 端口收口**：为 scheduler/runtime factory/python/toolchain/bus/流程回调建立清晰端口；确认 `stack` 不再认识 project token 路由/HTTP 细节。
- **测试**：复用 app 现有插件安装/重载/失败回滚/关闭/空闲回收测试，新增 host 状态机单测；验收为全量 `go test ./...`、default workflow、Windows/Ubuntu CI 全绿且无锁顺序改变。

#### 切片 11：活动 run 状态与 run 记录协调（计划）

- **范围**：`internal/app/workflow_runs.go`。
- **交付**：把 `activeRuns`、root 的 `activeRunIDs`/`activeProjects`、`registerRun`/`unregisterRun` 的纯状态部分、`hasActiveRunForProject`、`preserveRunIDs`、`syncRunRootsLocked`/`applyRunRootsLocked` 迁到 `internal/host` 的 RunState/Registry；app 只保留 round journal/event、saveRun 错误回填、publishActivity 与审批注入回调。
- **边界**：runStore 的 store/path 委托已在 `runstore`；不改变 active run 多实例时的 project:/run: fail-closed 语义，不改变 preserve cache 的 root 汇总语义。
- **测试**：新增 host run state 单测（单 run/多 run fail closed、root 计数、preserve、注销回退）；原 app run 生命周期/round journal/并发测试保持。

#### 切片 12：app.go 收尾与最终验收（计划）

- **范围**：`internal/app/app.go` 的进程装配与 HTTP 组装。
- **交付**：迁出 `loggedStore` 的注册表/日志装饰逻辑、`newHandler`/HTTP handler 组装与可复用启动/关闭步骤到合适的 host/httpapi 端口；`Run` 只保留 Config → 数据目录/锁 → registry/logging/token → stack → HTTP server → shutdown 的 composition 顺序。
- **测试/验收**：新增 host store decorator/HTTP 组装测试；全量测试、default workflow、文档同步与 CI 双平台通过；最终 `internal/app` 只含 composition/入口适配，不直接持有项目/token/run map 或 scheduler 状态机实现。

状态：切片 8、9 已交付；切片 10a 本轮交付；切片 10b/10c 与 11–12 待做。

### 切片 8：Host ProjectRegistry

- `internal/host/registry.go` 新增泛型 `ProjectRegistry[T]`：`Lock/Unlock`、`ProjectsLocked/TokensLocked`、`Ensure`、`RefreshSpecIfChanged`、`EnsureApprovals`、`ProjectDirForToken`、`EnsureTokenForDir`、`AuthorizeProjectRun`、`AuthorizeRunProject`；项目规格加载/错误文案与 10 分钟审批 manager、token/root 注册写入按原语义迁移。
- app `projects.go` 收缩为 ProjectRegistry 薄 wrapper；`stack` 用 `host.NewProjectRegistry[*stack]()` 替换 `projectsMu/projects/projectTokens` 三个字段，所有直接 map/lock 访问（project_runtime、round_service、stack、workflow_runs、tests）改走注册表。
- 测试：新增 `internal/host/registry_test.go` 覆盖 ensure 复用、token/authorize、EnsureTokenForDir、approval spec 刷新与 manager 替换；原有 app 项目/审批/运行集成测试通过。
- `README`、`docs/architecture.md` host 描述更新；依赖不新增（沿用 capability、twc/project）。
- **仍留在 app**：`project_runtime.go` runtime 生命周期、`stack.go` scheduler/host/capability 生命周期、`workflow_runs.go` 活动 run 注册、`app.go` 的 `loggedStore`/HTTP/Run。

### 切片 9：Host RuntimeLifecycle

- `internal/host/runtime.go` 新增泛型 `RuntimeManager[T]` 与 `RuntimeHooks[T]`（Valid/Stop/Build/Prepare/SetRuntimeGen）：锁内缓存判断、锁外 Stop/Build、build 后 generation 不匹配重试、`Invalidate`、`Runtimes` 过滤快照。
- app `project_runtime.go` 通过 `runtimeManager()` 注入 stack 的 scheduler stop/build/approval manager 端口；`projectRuntime`、`invalidateProjectRuntimes`、`runtimeStacks`、`stackForPluginToken` 改走 RuntimeManager；`buildProjectRuntime`/HTTP+token 回调仍是 app 适配。
- 测试：新增 `internal/host/runtime_test.go`（缓存、Build 中 generation 变化重试、Invalidate 后旧 runtime Stop、Runtimes 过滤）；原有 app project runtime/CR-278/CR-298 测试继续通过。
- 文档：`README`、`docs/architecture.md` host 描述更新；依赖不新增（runtime.go 仅标准库 context）。

### 切片 10a（第一批）：插件 runtime 构建的纯装配阶段

- `internal/host/pluginruntime.go` 新增 `PluginTokens`/`NewPluginTokens`（按插件名去重分配 token 与反查 map）、`NewPluginScheduler`（continue-on-error、deferred dependency check、idle timeout 策略集中到 host）、`NewCapabilityHost`（manifests + project spec + approvals + dataDirs + projectRoot → capability.Policy/Host）。
- app `stack.load` 改用以上 host helper：token 生成、scheduler.New 选项、dataRoot/Policy/Host 构造迁出；runtime factory 的 exec/wasm/python 接线、WASM capability 回调、load 的锁顺序与开始/替换/停止旧栈流程仍在 app（属于 10b/10c）。
- 测试：新增 `internal/host/pluginruntime_test.go` 覆盖 token 去重/反查、capability host 构造、scheduler 构造。
- 依赖：host 新增 runtime、scheduler；`docs/architecture.md` 已更新。
- **仍留在 app**：`stack.load` 中 factory 与旧栈停止/替换（10b/10c）、startErr/reload/close/reapIdle/open/stopAll/stop/statuses/pluginsNow、活动 run 状态（11）、app.go 收尾（12）。

### 切片 10b（第一批）：Host PluginRuntimeState

- `internal/host/runtime_state.go` 新增 `PluginRuntimeState`：持有一次 load 的 scheduler、capability host 与不可变 token/ctl map，提供锁安全的 `Scheduler`/`Host`/`Start`/`Replace`/`CTL`（复制）/`HasCTL`；`Replace` 原子替换并返回旧 scheduler，保持“先构建、后替换、锁外 Stop”的契约。
- app `stack` 删除 `mu`、`sched`、`host`、`ctl`、`tokens` 五个字段，改为 `pluginState *host.PluginRuntimeState`；`hostNow`/`schedNow`/`pluginsNow`/`statuses`/`load`/`startErr` 与 `stackForPluginToken` 改走 host state。测试夹具不再直接构造 `&stack{ctl:...}`，改走 `newStack + pluginState.Replace`。
- 新增 `internal/host/runtime_state_test.go`：空状态、Replace 返回旧 scheduler、CTL 复制隔离、HasCTL、空 scheduler Start 安全。
- 顺手更新 `project_runtime.go` 文件头版本到 v2.5.8-alpha。
- **仍留在 app**：`load` 的 runtime factory 接线、旧 scheduler Stop 后 hook；`reload`/`close`/`reapIdle`/`open`/`stopAll`/`stop` 与 `statuses` 合并/排序策略留 10b 后续/10c。

### 切片 10b（第二批）：scheduler 生命周期辅助

- `internal/host/plugin_lifecycle.go` 新增：`RunningPluginIDs`、`ReopenRunningPlugins`、`CloseOnSchedulers`（ErrStopped/“未找到插件”归并、errors.Join、调度器未就绪错误语义）、`ReapIdleSchedulers`（跨 scheduler 去重）、`StopAllSchedulers`（WithoutCancel 停止）、`MergePluginStatuses`（同 ID running 优先、否则 later runtime 覆盖）。
- app `stack.go`：新增 `schedulersNow()` 统一收集主栈+runtime scheduler；`reload` 改 `RunningPluginIDs`/`ReopenRunningPlugins`；`close` 改 `CloseOnSchedulers`；`reapIdle`/`stopAll` 改 host；`statuses` 只按原顺序收集 sets 后交 `MergePluginStatuses`；删除不再使用的 errors import。
- 测试：新增 `internal/host/plugin_lifecycle_test.go` 覆盖状态 running 优先合并与空 scheduler 集合安全；原 app 安装/重载/关闭/空闲回收测试继续通过。
- **仍留在 app**：`load` 的 runtime factory 接线、旧 scheduler Stop 后 hook，`open` 的 record→name/version 查找与 host.ResetUsage，`reload`/`stop` 的控制流（调用 host helper 的 app wrapper），`statuses`/`pluginsNow` 的 runtime 收集与排序；后续 10c 端口收口。

### 切片 10c（第一批）：插件 runtime factory 端口化

- `internal/host/pluginruntime.go` 新增 `PluginFactoryDeps` 与 `NewPluginRuntimeFactory`：迁出 exec/wasm/python 的 runtime 构建策略（pluginconfig 合并、exec options/env/timeouts、Python lazy runtime、WASM OpenFile/Capability 的 permission.request/plugin.call/bus.* 分发与审计日志）。
- app `stack.load` 不再内嵌 factory 大闭包，改为向 host 传 `PluginFactoryDeps` 端口（tokens/spec/hostAddr/projectRoot/logf/newRuntime/pythonInterpreter/preparePythonRuntime/capDeps.OpenFileForPlugin/hostNow/callPlugin/busSubscribe/busPublish/capDeps.ExecForPlugin）；factory 行为保持。
- 测试：`pluginruntime_test.go` 新增缺 token 的 factory 错误测试；app plugin runtime 现有集成测试验证 factory 路径。
- 依赖：host 增加 pluginconfig、pythonenv；docs/architecture.md 已更新。
- **仍在 app**：`stack.load` 中 scheduler 创建后的替换/Stop/applyRunRoots（10c 剩余）、`open`、`reload`、`stop` 控制流；切片 11 Run 状态、12 app.go 收尾。

### 切片 10c（第二批）：load 替换与 open 端点收薄

- `internal/host/runtime_state.go` 新增 `ReplaceAndStop`：原子替换后锁外 `Stop(context.WithoutCancel(ctx))` 旧 scheduler，保持 load 的替换顺序。
- `internal/host/plugin_lifecycle.go` 新增 `FindInstalledPlugin`（recordID→name/version，保留“未找到插件记录”错误）与 `OpenInstalledPlugin`（record 查找、调度器未就绪、Host.ResetUsage、sched.Open 的完整顺序）。
- app `stack.load` 改 `ReplaceAndStop`；`close`/`open` 的 record 查找与 open 流程改绑 host helper；`reload`/`stop` 仍为 app 控制流（调用已迁 host helper）。
- 测试：`plugin_lifecycle_test.go` 新增缺失 record 的 Find/Open 错误测试；现有 app 插件生命周期测试覆盖 open/close/reload。
- **仍留在 app**：`load` 的 scheduler 创建前的 manifest/event 保留与 ID 生成顺序、applyRunRoots activeRun 重放回调、`reload`/`stop` 控制流；下一批为切片 11 Run 状态。

### 切片 11：Host RunState 活动 run 状态与 root 汇总

- `internal/host/run_state.go` 新增 `RunScope` 与 `RunState`：本地活动 run scopes（Register/Unregister/ApplyHostRoots/HasActiveRuns/ActiveRunIDForProject），以及 root 宿主汇总（AddRootRun/RemoveRootRun/HasActiveProject/PreserveIDs）；单 run 写 `project:/run:/runID`、多 run fail-closed 的根状态应用迁入 `applyRootsLocked`。
- app `stack` 删除 `runStateMu`、`activeRuns`、`activeIDsMu`、`activeRunIDs`、`activeProjects` 五个字段与 `runScope` 类型，改持 `runState *host.RunState`；`registerRun`/`unregisterRun`/`hasActiveRunForProject`/`preserveRunIDs`/`hasActiveRuns`/load 重放/activity activeRunID 改走 host state；round journal/event、saveRun 错误回填、Approval 注入与 ownContext activity/retire 回调仍留 app。
- app 测试夹具改用 RunState 方法（AddRootRun/Register/Unregister），不再直接锁字段或构造 map。
- 测试：新增 `internal/host/run_state_test.go` 覆盖 scope register/unregister、ActiveRunIDForProject、root project 计数、Remove 回退、PreserveIDs 副本。
- 文档：README/architecture host 描述加 RunState；ROADMAP/0092 记录同步。
- **仍留在 app**：`workflow_runs.go` 的 runstore 读取/项目过滤/审批注入/round journal，`project_runtime.go` runtime 端口，`reload`/`stop` 控制流及 app.go 收尾（切片 12）。

### 切片 12（第一批）：Host LoggedStore 与卸载前停插件

- `internal/host/plugin_store.go` 新增 `LoggedStore`/`NewLoggedStore`：迁出安装/卸载/带数据 purge 的日志与激活状态装饰器；`Reload`/`StopPlugin` 端口由构造注入，保留日志事件名、`LastActivation`、`InstallZip`/`Uninstall`/`UninstallPurge`/`ManifestJSON`/`List` 行为。
- `internal/host/plugin_lifecycle.go` 新增 `StopInstalledPlugin`：按 recordID 找 name/version 并对给定 schedulers `StopOne(context.WithoutCancel)`；app 新增 `stopInstalledRecord`（先 invalidateProjectRuntimes，再取 schedulersNow，调用 host.Start/stop 端口）作为 LoggedStore 的 StopPlugin 端口。
- app `app.go` 删除旧 `loggedStore` 类型及全部方法，改用 `host.NewLoggedStore(reg, lg, st.reload, st.stopInstalledRecord)`；删除 sync/manifest/scheduler imports。
- 测试：新增 `internal/host/plugin_store_test.go` 覆盖激活状态读取、缺失 record 卸载失败与 StopPlugin 回调先于 registry.Uninstall。
- **仍留在 app**：`Run` 的进程编排、server 配置/serve/shutdown、active run/route 端口注入；`newHandler` 三行适配仍可保留为 composition；下一批收尾 `Run`。

### 切片 12（第二批）：HTTP server 生命周期与收尾清理

- `internal/host/http_server.go` 新增 `NewHTTPServer`（ReadHeaderTimeout/ReadTimeout/WriteTimeout/IdleTimeout/MaxHeaderBytes 原配置）与 `ServeHTTP`（serve goroutine/ErrServerClosed 过滤、空闲插件回收 ticker + log 端口、ctx 取消后的 5s Shutdown、serve/shutdown 错误包装与 truss stopped 日志）。
- app `Run` 末尾改为 `host.NewHTTPServer(handler)` + `defer st.stop(...)` + `host.ServeHTTP(..., cfg.IdleTimeout, st.reapIdle, lg.Info)`，删去 app 内 server 配置/serveErr/idle ticker/shutdown 块和 errors import；`newHandler` 三行组合 helper 仍保留。
- 测试：新增 `internal/host/http_server_test.go` 覆盖超时/HeaderBytes 配置与 ctx 取消后的优雅关闭。
- 顺手清理：`ProjectRegistry.Ensure` 保留 `WriteProjectRegistration` 的细分错误（mkdir 为创建项目数据目录失败，token 写入为写项目 token 失败）；`RefreshSpecIfChanged` 注释明确必须持 RunMu；RuntimeManager `Get` 的 build 失败保留旧指针语义与 `Runtimes` filter 不得回调 Registry 的注释；host/app tests 中对 ProjectsLocked 的直接写入加锁；project_runtime.go 版本头已为 v2.5.8-alpha。

### 0092 最终清理批：devbuiltins、round reconcile、兼容 wrapper

- 新建 `internal/devbuiltins`（`builtins.go`、`filelinks_windows.go`、`filelinks_unix.go`、`fix_test.go`、`builtins_test.go`）：迁出 `builtinTasks`→`Builtins()`（project-check/go-test/go-vet/cross-build/doc-sync/fix/consolidate 并合并 recordsbuiltins）、`runGoFmtFix`、`goBin`、`runGoTask`、`runConsolidate` 与硬链接检测；`app/workflow.go` 只保项目解析/admission/runtime 分发；`runhost_adapter` 改 `devbuiltins.Builtins`；`TestDocSyncBuiltin` 与 `workflow_fix_test` 迁 new package。
- `internal/roundhost/reconcile.go` 新增 `ReconcileRoundRuns(store, runs)`：从持久化 run 记录修复缺失 terminal run actions；`round_service` 的 Reconcile 回调改为调用该函数并传 `s.listRuns()`，`app/workflow_journal.go` 删除 reconcile 实现与 round import。
- 兼容 wrapper 清理：删除 `internal/app/host_adapter.go`（app/tests 直接用 host.CanonicalProjectDir/ProjectIDFor/CanonicalProjectRoot/ProjectRootFromTokenDir/LockDataDir/ListenWithFallback/LoadInstalled）；删除 `internal/app/records_builtins.go`（app/cmd 测试直接 import recordsbuiltins）；更新 README/architecture（新增 devbuiltins 行、roundhost 依赖 host/runstore，app 移除 recordsbuiltins 依赖）。
- 验证：新增 devbuiltins 独立测试/迁测试；`go test ./...`、default workflow（run 20261223-055018-eccb）通过；CI 双平台。
