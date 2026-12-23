# 0093 重构接线丢失防护与真实依赖测试

- 日期：2026-12-23
- 状态：已定（随 0092 剩余切片及后续重构执行）
- 相关：0092（internal/app 拆分与宿主分层）、0091（架构维护与周期收口）、0088（RoundJournal）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0093",
  "title": "重构接线丢失防护与真实依赖测试",
  "date": "2026-12-23",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

0092 将 workflow 单次执行迁入 `internal/runhost` 后，出现了一类编译通过、单测全绿但运行结果缺失的问题：

- `runhost.Run` 通过 `runstore.EnsureRunDir` 创建了 `<dataDir>/projects/<id>/runs/workflows/<run-id>/{input,shared,output,tmp}`；
- 但随后调用 `workflow.Run` 时没有传入这个运行目录；
- `twc/workflow` 只在 `Options.WorkspaceRoot != ""` 时才创建并设置 `Result.RunDir`；
- `app.runHost()` 没有设置 `WorkspaceRoot`，因此 `res.RunDir` 始终为空，所有 `writeRunFile` 被跳过，`input/` 与 `output/` 长期为空。

现有测试没有发现，是因为：

- `twc/workflow` 的测试走的是 `Options{WorkspaceRoot: ...}` 旧路径；
- `internal/runhost` 的测试只断言 `res.Steps`、`run.json` 和端口调用，没有检查最终文件副作用；
- 可选字符串字段为空时走静默降级分支，不报错。

这不是孤立 bug。0092 的后续切片、目录重组、store 拆分都会继续搬运字段、端口和构造函数；只要仍采用“可选字段 + 空值跳过”的接线方式，同类漏接会反复出现，而 CR 往往只能在用户实际使用后才发现。

## 备选方案

A：保持现状，发现问题后逐条 CR 修复。改动最少，但每次重构都可能产生新的静默缺失，用户承担验证成本。

B：引入完整的依赖注入框架/大构造器体系，用框架强制装配。约束最强，但对当前零第三方依赖、单 exe 的小型代码库过重，也会引入新抽象层。

C：对关键接线采用“必填参数 + 构造校验 + 边界断言”，配合真实依赖集成测试、可观察行为清单、少量 `repocheck` 规则和切片验收流程。成本可控，且能直接覆盖这类问题。选择 C。

## 决策

采用 C。核心原则：**重构可以搬文件，但不能让行为依赖隐式空值；关键接线必须可失败、可观测、可回归。**

### 1. 先闭合当前 RunDir 漏接

- `workflow.Options` 增加显式 `RunDir`，作为宿主执行的正式路径；`WorkspaceRoot` 不再作为隐式创建入口（必要的历史测试路径只保留明确的测试 helper 或在迁移期删除）；
- `workflow.Run` 在没有 `RunDir` 且没有显式声明不需要运行目录时返回错误，而不是静默跳过落盘；
- `runhost.Run` 将 `EnsureRunDir` 的结果传入 `workflow.Options.RunDir`；
- `runhost.Run` 在 workflow 返回后断言 `res.RunDir == runDir`，不一致直接报错；
- 确认 `Env.RunDir`、decision、`consolidate` 等 builtin 与 `run.json.result.runDir` 都指向同一个目录；
- 补两条回归测试：
  - `TestWorkflowRunWritesRunFilesWithExplicitRunDir`：断言 `input/<node>.json`、`output/<node>.json` 与 `Result.RunDir`；
  - `TestServiceRunWritesNodeInputOutputFiles`：使用真实 `runstore` + 真实 `workflow.Run`，断言 run 目录下文件、`run.json.result.runDir` 与步骤结果一致。

### 2. 关键依赖改为必填并构造期校验

- `runhost.Service` 增加构造函数或 `Validate()`：`DataDir`、`Store.RunsDir`、宿主必需的端口在启动时校验，缺失则返回错误，不允许运行到一半才发现；
- 对 `workflow.Options` 这类跨层参数，优先传“成对结构”或必需字段，而不是多个可空字符串；
- 如果某个能力确实可选，使用显式选项（如 `NoRunDir`、`DisableJournal` 等）表达“我知道这里不启用”，而不是用空字符串或 nil 静默跳过；
- 同样的审计覆盖 `RoundID`、`journalPath`、`RegisterRun`、`OpenPlugin` 等迁移过的端口，区分“测试可选”和“生产必填”。

### 3. 真实依赖集成测试与可观察行为清单

每个被拆出的领域包，至少保留一组不依赖 fake 替代核心链路的测试：

| 领域 | 必须断言的可观察结果 |
|---|---|
| workflow run | `run.json`、`result.runDir`、`input/*.json`、`output/*.json`、steps 状态、journal actions/checks |
| round | `rounds.json`、journal 文件、锁/租约、崩溃恢复、finish reconciler |
| goal | goal state 文件、round 推进次数、预算/重试、阶段结果 |
| records | validate 结果、index-build 重建文件、CR record 外键 |
| plugin/standalone | 返回 JSON、审批、usage、日志、dataDir 产物 |

要求：

- 测试用真实 `runstore`、真实 `workspace/workflow`、真实文件系统临时目录，只在外部系统处使用假实现；
- 保留一条从入口到产物的 smoke/集成测试：
  `round start → truss run（builtin + plugin + decision）→ round finish → records-validate → index-build`；
- 重构前记录旧实现的关键观测（忽略时间戳），重构后做一次差异对比；新增/消失的文件必须解释；
- 相关测试默认进入 `go test ./...` 或 CI 明确的 e2e job，不能只留在手动脚本。

### 4. `repocheck` 增加针对性接线规则

不做通用数据流分析，只守已知高价值接线点：

- 检查 `workflow.Run` 调用处 `Options` 必须设置 `RunDir`（或在迁移期允许的显式无目录测试 helper 中调用另一入口）；
- 检查 `runstore.EnsureRunDir` 的返回值被使用，不得只创建目录后丢弃；
- 检查 `runhost.Service` 的宿主构造处填写 `DataDir`、`Store.RunsDir` 等必填字段；
- 禁止生产代码重新引入“空 `RunDir`/空 `WorkspaceRoot` 静默跳过落盘”的 fallback；
- 新增的跨层 `Service`/`Options` 若存在必填字段，要求提供构造校验或构造期测试；
- 规则失败信息指向具体文件和字段，方便切片迁移时直接定位。

### 5. 切片级重构协议

每个 0092 剩余切片或后续目录/包迁移都执行：

1. 先列旧实现的“可观察行为清单”及对应测试；
2. 迁移只做机械搬运，不混功能改动；
3. 迁移后补真实调用方集成测试，覆盖文件、JSON、HTTP/CLI 结果；
4. 在同一提交移除被替代的旧 fallback，避免双路径掩盖漏传；
5. 切片验收明确检查：所有由新包创建的目录/文件/状态是否有消费者，所有必填端口是否都有构造校验；
6. 提交保持可整片 revert；验收前跑 `gofmt`、`vet`、`go test ./...`、`-race`、关键 e2e。

### 6. 实施顺序

1. 修复当前 `RunDir` 漏接并补上述两条回归测试；
2. 给 `runhost.Service`/相关跨层 Service 加必填依赖校验；
3. 在 `repocheck` 增加接线规则；
4. 补 workflow/round/goal/records 的真实依赖集成测试与 e2e smoke；
5. 将以上清单纳入 0092 切片 10–12 及后续目录重组、Store 迁移的验收；
6. 清理旧 `WorkspaceRoot`/空字段 fallback 与对应文档/注释。

## 后果

- `workflow.Run` 等接口会更严格，测试必须提供临时 `RunDir`；由于项目尚无正式发布，直接调整契约，不保留兼容负担；
- 漏接接线会在构造/运行/测试阶段快速失败，不再依赖用户实际运行后查看空目录发现；
- 集成测试数量增加，CI 略慢，但换来重构期间的行为可追踪；
- `repocheck` 规则需要随真实接线点维护，规则应保持少而明确，不演变成通用静态分析框架；
- 今后新增可选能力时，必须用显式开关或可选类型表达，不能再用空字符串/零值隐式关闭行为。

## 实施记录（2026-12-23）

- **CR-355 已修**：`workflow.Options` 新增必填 `RunDir` 并删除 `WorkspaceRoot` 隐式创建；`workflow.Run` 无 RunDir 直接报错，节点 input/output 落盘不再有空值跳过；`runhost.Service.Run` 传入 `EnsureRunDir` 结果、删除 `WorkspaceRoot` 分支并断言 `Result.RunDir` 一致；补 `TestWorkflowRunWritesRunFilesWithExplicitRunDir`、`TestServiceRunWritesNodeInputOutputFiles`、RunDir 空值失败、Env.RunDir/DecisionRequest.RunDir/run.json.result.runDir 同目录断言。
- **runhost.Service.Validate**：Run 启动前强制 `DataDir` 与 `Store.RunsDir`；`StartAsync` 主栈允许空 RunsDir（仅做 launcher，实际 Run 在项目 runtime）；补 Validate 测试。
- **CR-356 已修**：`stack.pluginFactoryDeps` 的 `OpenFileForPlugin` / `ExecForPlugin` 改为调用期读取 `s.capDeps` 的闭包；`app.Run` 把 capDeps 装配提前到首次 `st.load` 之前；补 `TestPluginFactoryDepsReadsCapDepsAtCallTime`。
- **CR-357 已修**：`forkForProject` 共享 `rootStack().projectReg()`；补 `TestForkForProjectSharesProjectRegistry`。
- **CR-358 已修**：`workflow_journal.go` 文件头注明 reconcile 已迁 roundhost。
- **CR-359 已修**：canonical 项目目录 helper 下沉到 `twc/project/paths.go`，roundhost reconcile 使用 `project.CanonicalProjectDir`，不再依赖 internal/host。
- **CR-360 未修（P3 待评估）**：workspace 级权限接入 `NewCapabilityHost` 仍是历史遗留，按 finding 建议后续单独评估，不在本轮改变权限语义。
- **repocheck 接线规则**：新增 `internal/repocheck/wiring_test.go`，检查 workflow.Run Options 显式 RunDir、EnsureRunDir 返回值不被丢弃、production workflow/runhost 不再出现 WorkspaceRoot、runhost.Service 有 Validate 且在 Run 调用、app 的宿主 Service 构造填 DataDir/Store。
- **验证**：本地 `go test ./...` 通过；default workflow run `20261223-101322-ceaa` 与测试补强后的最终重跑 `20261223-101413-1a63` 全节点 ok；该 run 的 `input/`、`output/` 文件已落盘，`run.json.result.runDir` 与运行目录一致。
