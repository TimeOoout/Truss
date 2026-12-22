# 0063 · consolidate 节点设计考虑（未实现）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0063",
  "title": "consolidate 节点设计考虑（未实现）",
  "date": "2026-12-18",
  "status": "draft",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：设计草案

## 目标

workflow 跑完 check → fix → test → doc-sync 后，`consolidate` 做“沉淀”：冻结验收基线、汇总变更与证据，产出可审阅记录。**不是再写一遍代码/文档**。

## 建议边界（确定性优先）

- **内置任务**（`consolidate` builtin），不调用 LLM；只产出 `release-report` JSON（作为节点 output / run 结果），不直接修改 ROADMAP、docs 或 .devnote。
- 输入来自本次 run 的步骤结果 + 仓库事实：
  - 当前版本（从 ROADMAP 顶部读，不信任调用方自述）；
  - 各步骤状态/输出摘要；
  - 可选：`go test -json` 计数、release 二进制大小（如由 CLI/宿主传入；没有就标未提供，不猜测）。
- 输出：
  - `runId`、project/workspace、完成时间、节点结果表；
  - 基线字段快照（version、pass/skip 计数、binary size）；
  - `pendingDocs`：建议由人类/文档会话写入 ROADMAP/.devnote 的条目（只是建议，不自动改）；
  - 若有失败步骤或基线读不到，则失败/标 warning，不写“成功”记录。

## 单写入者约束

- consolidate 只读事实文件；ROADMAP 仍只由主线会话写，docs 只由文档会话写。
- 未来的 `--apply` 也必须要求人工显式确认（类似 applyTWCCandidate 的显式参数），不能默认改写文档。

## 与 CR 节点的关系

- CR：审查 diff/代码；CR-fix：按 CR 台账修复；**consolidate 在它们之后**汇总证据并冻结基线。
- LLM/Agent 后端（CR）仍未选型（见 0018），因此本次不接 CR，只保留 consolidate 的设计。

## 本次没有做

- 没有新增 `consolidate` builtin 代码、没有改模板节点；先把设计留在此处，待 CR/consolidate 一起实现。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
