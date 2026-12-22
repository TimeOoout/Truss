# 0044 · TWC planner 候选校验接入激活检查（P-018）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0044",
  "title": "TWC planner 候选校验接入激活检查（P-018）",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（已实现于 `v2.1.0-alpha`）

## 决定

- `stack.planTWC` 的候选校验从「临时 `CheckProjectDir`（L1）」扩展为 **`validateTWCCandidateFull`**：
  1. 先跑 `twc/project.CheckProjectDir`（临时目录，L1 规则）；
  2. 无 error 后解析候选 `project.json` / `workflow.dag.json`，用 `twc/project.CheckActivation(spec, dag, installed)` 检查：
     - 引用插件是否已安装、版本匹配；
     - 硬依赖闭包是否满足（P-018）。
  3. 若 P-018 error → 作为 violations 回填下一次 `Request.Violations` 重试（仍受默认 2 / 硬上限 3 限制）。
- `applyTWCCandidate` 也调用同一完整校验（防御性；候选来自已校验循环）。
- **不重复 `gate.Check`**：候选只含项目规格/工作流，不携带插件清单；已安装清单的结构/依赖/能力规则在安装期 `gate.CheckInstall` 已过。`gate.Check` 仍可由调用方对任意清单单独使用（/v1/check、MCP `check`）。
- 未做：候选引用未安装插件时的自动安装/缺口生成（应由后续 planner 反馈或 gap 流程处理）。

## 测试

- `TestPlanTWCRejectsMissingPlugin`：候选引用未安装 `ghost`，L1 通过但 P-018 激活检查失败，返回 violations 含 P-018。
- 原有 `TestPlanTWCRetriesWithFeedback` / `TestPlanTWCExhaustsAttempts` 继续通过。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
