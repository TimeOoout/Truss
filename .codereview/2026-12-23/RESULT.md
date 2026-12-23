# 第十六轮结果：0092 拆分后接线与行为回归专项 CR（初评记录，后续已收口）

- 被评审基线：`a9ee5fd`
- 状态：**初评记录（后续已收口）**。初评时仅做 CR 与静态/现有测试核对，没有修改代码；修复提交 `664babc`，收口见 [01-acceptance-1.md](01-acceptance-1.md) 与文末。
- 结论：初评时 CR-355～CR-360 待修复；后续 CR-355～CR-359 已修并验收通过，CR-360 保留 P3 backlog。

## 逐条 finding（未修）

- **CR-355 [P1] 未修：RunDir 未传入 `workflow.Run`，运行目录 input/output 一直为空**
  - 位置：`internal/runhost/run.go`（`Service.Run` 创建 `runDir` 后调用 `workflow.Run` 的 `Options` 未带 `RunDir`）、`twc/workflow/workflow.go`（仅当 `opts.WorkspaceRoot != ""` 才设置 `res.RunDir`）、`internal/app/runhost_adapter.go`（`runHost` 未设置 `WorkspaceRoot`）。
  - 影响：`runstore.EnsureRunDir` 建出了 `<runsDir>/<runId>/{input,shared,output,tmp}`，但 `res.RunDir == ""`，节点 `input/*.json`、`output/*.json` 全部不落盘；`run.json` 的 `result.runDir` 与 builtin 的 `Env.RunDir` 为空。
  - 复现/证据：现有 `internal/runhost` 测试只断言 `res.Steps`、`run.json` 与调用端口，没有检查 input/output 文件；`twc/workflow` 测试仍走旧 `WorkspaceRoot` 路径。
  - 建议：`workflow.Options` 增加显式 `RunDir`（空值报错或显式 `NoRunDir`），`runhost.Service.Run` 传入创建好的 `runDir` 并断言 `res.RunDir == runDir`；补真实文件回归测试。

- **CR-356 [P1] 未修：`stack.load` 以方法值捕获零值 `capDeps`，根栈 wasm 能力桥失效**
  - 位置：`internal/app/stack.go`（`load()` 中 `OpenFileForPlugin: s.capDeps.OpenFileForPlugin`、`ExecForPlugin: s.capDeps.ExecForPlugin`）、`internal/app/app.go`（`st.load(ctx)` 先执行，`st.capDeps = capDeps` 在后）。
  - 影响：方法值在 `load` 时捕获 `s.capDeps` 的副本，首次装配时 `Host == nil`；根栈 wasm 插件 `fs.open`/能力调用会报“能力网关未接入”，且能力审计日志丢失。项目 runtime 因 `rt.capDeps` 在 `rt.load` 前已复制，不受影响。
  - 建议：改为调用期读取 `s.capDeps` 的闭包，并把 `capDeps` 装配提前到首次 `load` 之前；补真实 wasm 插件能力桥回归测试。

- **CR-357 [P2] 未修：`forkForProject` 未与主栈共享项目注册表，`rt.registerRun` 锁错 registry**
  - 位置：`internal/app/workflow_concurrent.go`（`forkForProject` 通过 `newStack` 生成新的空 projects registry）、`internal/app/workflow_runs.go`（`registerRun` 在 `s.projectReg().Lock()` 下读取 `s.ownContext.Runtime` / `RuntimeGen`）。
  - 影响：`ProjectContext.Runtime/RuntimeGen` 实际由主栈 registry 保护，项目 runtime 锁的是自己的另一把空锁，存在并发读写风险，且 fork 侧项目视图与主栈不一致。
  - 建议：fork/project runtime 共享主栈注册表（如 `rt.projects = s.rootStack().projectReg()`），并补并发/race 回归。

- **CR-358 [P3] 未修：`workflow_journal.go` 注释过期**
  - 位置：`internal/app/workflow_journal.go` 文件头仍写“round 收口 reconcile 留在此处”，实际已迁至 `internal/roundhost/reconcile.go`。
  - 建议：更新注释。

- **CR-359 [P3] 未修：`internal/roundhost` 依赖 `internal/host`**
  - 位置：`internal/roundhost/reconcile.go` 为复用 `host.CanonicalProjectDir` 导入 `internal/host`。
  - 建议：后续将 canonical 路径 helper 抽到中性包，降低服务层对 host 的耦合。

- **CR-360 [P3] 未修：`NewCapabilityHost` 固定空 workspace root / nil allowlist**
  - 位置：`internal/app/stack.go` 调用 `host.NewCapabilityHost(...)` 时传入固定空 workspace root 与 `EffectiveAllowlist(nil, ...)`。
  - 影响：workspace 级权限配置实际没有参与能力策略（历史遗留，非 0092 引入）。
  - 建议：后续单独评估 workspace 权限接入或明确废弃该配置字段。

## 收口结果（2026-12-23）

- CR-355～CR-359：**已修，验收通过**。修复提交 `664babc`，验收证据见 [01-acceptance-1.md](01-acceptance-1.md)。
- CR-360：**P3 backlog**，`ownerRound=workspace-permissions-followup`，未修。
- `go test ./...`、`cr_ledger.py check`、`records-validate` 均通过（收口提交见 git 历史）。

## 复核排除项

- `RuntimeManager.Get` 构建失败后旧 runtime 是否会被误判有效：复核 `Valid` 为 `rt != nil && rt.runtimeGen == pc.RuntimeGen`，失败路径下旧 runtime 的 generation 仍与悬空 generation 不一致，下次 `Get` 会重试 Build，确认不是缺陷。
