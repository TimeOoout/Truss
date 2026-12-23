# 第十六轮：0092 拆分后接线与行为回归专项 CR（未修记录）

- 日期：2026-12-23
- 轮次：`2026-12-23`
- 基线：`a9ee5fd`（0092 切片 0–12 完成后的 origin/main）
- 代码状态：**本轮只记录 findings，未改任何代码**（工作区代码与 `a9ee5fd` 一致）。
- 范围：0092 迁移后的 `internal/app` / `internal/runhost` / `internal/host` / `twc/workflow` / `internal/roundhost` / `internal/goalservice` / `internal/recordsbuiltins` / `internal/runstore` 接线与行为对照；重点找“重构后静默丢接线/丢落盘/锁错对象”类问题。
- 方法：读代码对照 0092 前后实现差异 + 跑现有测试对照；未修改代码、未补新回归。
- 结论：确认 6 条 finding（2 条 P1、1 条 P2、3 条 P3），**全部处于未修状态**，待后续修复与独立复验。

> **收口更新（2026-12-23）**：修复提交 `664babc`；CR-355～CR-359 已修并验收通过，CR-360 保留 P3 backlog；验收记录见 [01-acceptance-1.md](01-acceptance-1.md)。原评审结论保留如上。

## Finding 清单（编号范围 CR-355～CR-360）

- CR-355 [P1]：RunDir 未传入 `workflow.Run`，运行目录 `input/`、`output/` 与 `result.runDir` 一直为空
- CR-356 [P1]：`stack.load` 以方法值捕获零值 `capDeps`，根栈 wasm 能力桥失效
- CR-357 [P2]：`forkForProject` 未与主栈共享项目注册表，`rt.registerRun` 锁错 registry
- CR-358 [P3]：`workflow_journal.go` 注释仍称 round reconcile 留在此处
- CR-359 [P3]：`internal/roundhost` 依赖 `internal/host` 仅为复用 `CanonicalProjectDir`
- CR-360 [P3]：`NewCapabilityHost` 固定空 workspace root / nil allowlist，workspace 级权限未参与

## 阅读顺序

1. 本文件：范围与结论
2. [RESULT.md](RESULT.md)：逐条问题位置、影响、复现/根因、建议修复方向（全部未修）
