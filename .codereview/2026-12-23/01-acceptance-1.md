# 2026-12-23 验收记录 · CR-355～CR-360

- 被评审基线：`a9ee5fd`
- 修复提交：`664babc`
- 验收结论：**通过（CR-355～CR-359）**；CR-360 为 P3，按 backlog 带 ownerRound 关闭。

## 验证证据

- 本地全量 `go test ./...` 通过。
- `truss run -workflow default .` 全节点通过（runId `20261223-101322-ceaa`；补强测试后最终重跑 `20261223-101413-1a63`）。
- 默认 workflow 的 run 目录 `input/<node>.json`、`output/<node>.json` 已落盘；`run.json.result.runDir` 与实际运行目录一致。
- 修复提交 `664babc` 的 CI 五项全绿：Ubuntu test、Windows test、Build documentation、Deploy documentation、DCO sign-off。
- 新增回归：`TestWorkflowRunWritesRunFilesWithExplicitRunDir`、`TestServiceRunWritesNodeInputOutputFiles`、`TestPluginFactoryDepsReadsCapDepsAtCallTime`、`TestForkForProjectSharesProjectRegistry`，以及 `internal/repocheck` 的接线门禁。

## 逐条验收

- **CR-355 通过**：`workflow.Options.RunDir` 必填、空值报错；`runhost.Service.Run` 传 `EnsureRunDir` 结果并断言 `Result.RunDir`；真实 input/output 文件与 `run.json.result.runDir` 一致。
- **CR-356 通过**：`capDeps` 改为调用期闭包读取，且 app.Run 在首次 `st.load` 前装配；回归测试验证 factory 端口读取后置的 capDeps。
- **CR-357 通过**：`forkForProject` 共享根栈项目注册表；回归测试验证同一 registry 指针。
- **CR-358 通过**：`workflow_journal.go` 注释已改为 reconcile 迁至 roundhost。
- **CR-359 通过**：canonical 路径 helper 下沉到 `twc/project/paths.go`，roundhost 不再依赖 internal/host。
- **CR-360 P3 backlog（不修）**：workspace 级 allowlist 与 `WithWorkspaceRoot` 接入 `NewCapabilityHost` 属历史遗留、会影响权限语义，后续单独评估；`ownerRound=workspace-permissions-followup`。
