# 第二十轮：Truss 全仓独立 CR（CR-384～CR-396）

- 日期：2026-12-31
- 轮次：`2026-12-31`
- 评审版本：`v2.7.10-alpha`
- 评审基线：`083e8f5`（上一验收基线）→ 当前 HEAD `12ea99e`
- 范围：`083e8f5..12ea99e` 的 55 个提交（238 文件 +19509/−2922）以及 `.issues/ISS-001…018` 候选清单的逐条复核
- 方法：静态核对当前 HEAD 代码 + 针对性运行探针（临时探针 `zz_*` 已删除）；`cr` workflow 的 `project-check` / `records-validate` 由宿主编排执行，不手工重放重复检查
- 工作区说明：评审开始时除未跟踪的 `.issues/`、`.trae/`、`film/`、`overview/` 外干净；`env.ps1` 把 `GOTMPDIR` 设在仓库 `.cache\tmp` 内，复现了 CR-384 的测试污染（见下）

## 结论摘要

**P0 0；P1 1；P2 7；P3 5。**

1. **CR-384（P1）**：`truss hook install --host dsh -dir <workspace>` 用 `FindProjectRoot(dirAbs)` 向上查找 `truss.project`；当 `-dir` 是位于某个外层 Truss 项目内部的工作区/临时目录时，会把外层项目误当目标，写坏外层 `truss.project/hook.json`。本机运行 `go test ./cmd/truss` 时日志明确写出 `E:\...\Truss\truss.project\hook.json` 被写入；随后仓库自己的 `hook.json` 让 `dshroute` 等 8 个测试失败。测试使用 `.cache\tmp`（在仓库内）暴露此问题。
2. **CR-385（P2）**：G-006 允许 `provides` 作为能力声明，运行期策略只认 `requires`。
3. **CR-386（P2）**：build 的清单自检把 warning（C-002/C-003）当失败；安装期只阻塞 error。
4. **CR-387（P2）**：`onFailure: skip` 的失败节点记为 skipped，run 顶层仍 `succeeded`，journal 不记录 failed check。
5. **CR-388（P2）**：`${node.output}` 只校验被引用节点存在，不要求它是 `after` 可达上游；`project check` 全绿而运行期才失败。
6. **CR-389（P2）**：空字符串 decision answer 被接受并写入，随后 journal 校验失败使 run 变 failed（无 active round 时却能成功）。
7. **CR-390（P2）**：run 准入只比 roundId+fencing，不校验 active round 的 workflow/node 与本次 run 一致。
8. **CR-391（P2）**：Goal 没有启动恢复/崩溃收口；`waiting_human` 是只有读取没有写入的残留状态。
9. **CR-392（P3）**：read round 无显式 finish，只能等 30 分钟 TTL（或 prune）。
10. **CR-393（P3）**：read round 空 owner 重复 start 不幂等；`round finish` CLI usage 漏 `-fencing`。
11. **CR-394（P3）**：项目插件 config 覆盖只校验对象/密钥，不校验声明 type、不消费 required。
12. **CR-395（P3）**：CR-142 仍记 deferred P3 backlog，但 `buildPython` 已自动注入 `truss_sdk.py`。
13. **CR-396（P3）**：死代码/文档卫生：`handleDemo` 不可达、`mustVersion` 无调用方、TWC 规则文档缺 P-030～P-033 且 P-020 复用。

> 去重：CR-384 是本次新复现的跨项目路径问题，台账中无同题条目（CR-345 是旧 matcher 升级，不同）；其余为 `.issues/` 候选在当前 HEAD 重新核实，未与既有 `fixed` 条目重复。

## 阅读顺序

1. 本文件：范围、结论摘要与编号
2. [RESULT.md](RESULT.md)：逐条位置、现象、触发机制、证据与建议
3. [round.json](round.json)：结构化 canonical 记录（本评审开放 `status: open`，findings 待修）

## 本轮状态

本目录是**原始评审记录**（append-only）；未修 findings，未改生产代码；`round.json` 为 `open`，等待后续修复与独立验收。`records-validate` 对 journal 的额外校验由 `cr` workflow 编排执行；本机修复/验收轮需要先处理 CR-384 引入的仓库 `truss.project/hook.json` 污染（该文件为测试产物，已从工作区清理，但测试默认的 `GOTMPDIR` 下会再次生成）。

## 后续修复（2027-01-01 追加）

CR-384～CR-396 已由修复会话处理并补回归测试，逐条根因、修复与验证见 [01-fix-report.md](01-fix-report.md)；原始评审正文保持不变。`round.json` 置为 `open`（`acceptance: null`），findings 记 `deferred` + disposition 指向修复报告，`.codereview/ledger.json` 中本轮保持 `closed: false`、13 条均为 `fixed` 待独立复验。修复后的 `truss run -workflow default .` 通过（run `20270101-064644-08f2`）。

## 独立验收（2027-01-01 追加）

CR-384～CR-396 已通过独立验收（见 [01-acceptance-1.md](01-acceptance-1.md)）：修复提交 `43afcb4`，`default` workflow run `20270101-065421-5775` 8 节点全过；`round.json` `status=accepted`、13 条 finding 均为 `fixed`，ledger 该轮 `closed=true`。
