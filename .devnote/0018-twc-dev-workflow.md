# 0018 · 用 TWC 治理 Truss 自身的开发流程（dogfooding workflow）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0018",
  "title": "用 TWC 治理 Truss 自身的开发流程（dogfooding workflow）",
  "date": "2026-12-17",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-17 · 状态：已定（已落地：dev-workflow 自举）
> 前置：`.devnote/0017-twc-composer.md`（TWC 的定位、L1/L2 分层与自举方向）

## 背景

开发期间几乎所有工作都放在同一个 dsh 会话里完成：主线推进、文档编写、CR、修复混在一起。
上下文一旦压缩，记忆会丢、工作流会串——**文档漂移是最好的例子**：
`architecture.md` 的依赖表、README 的包清单、`.devnote/0013` 的状态字段都与代码事实脱节，
而检查时没有发现。

0017 定下的 TWC L1（确定性契约 + `project check`）与 MCP 治理面，正好提供了
「状态外置 + 边界可校验」两件事。因此可以把 **Truss 自己的开发流程** 本身做成一个
TWC 项目，既是 dogfooding，也是可复用的模板与自举案例。

## 决定

### 1. 开发流程即 TWC 项目

用 `truss.project/` 描述开发 workflow：**节点 = 会话角色 / 任务，槽位 = 产物，Gate / `project check` = 验收**。
流程本身可被校验、可复现、可交接，不再依赖对话记忆。

### 2. 分层：规则归 L1，动作归 workflow，概率归 LLM

| 类型 | 例子 | 放在哪 |
|---|---|---|
| 确定性检查 | 文件头（含 build tag 顺序）、依赖方向、文档版本 / 状态、测试基线、schema 合法性 | **TWC L1 `project check` 内置规则**，不做成 LLM 插件 |
| 确定性修复 | 补文件头、同步文档版本号、生成依赖表 | `project check --fix` 或内置任务（像 gofmt） |
| 自动化动作 | `go test` / `go vet` / 交叉编译、生成报告、更新 CR 台账 | workflow 节点：**内置任务**优先，受信插件其次 |
| 概率步骤 | CR 审查意见、文档改写、缺口规划 | workflow 里的 LLM / Agent 节点，结果必须再过 check / Gate |

原因：exec 插件的隔离是「约定 + 审计」，跑 `go test` 本身就是任意进程执行，不应伪装成
能力网关保护；确定性规则做成插件反而多一层不可信代码。

### 3. 多会话单一职责 + 单写入者

| 会话 | 只读 | 只写 | 收尾必须跑 |
|---|---|---|---|
| 主线推进 | ROADMAP 当前断点、audit 清单、架构文档 | 代码、测试、ROADMAP 状态 | `go test` / `go vet` / `project check` |
| 文档与漂移矫正 | 代码事实（`go list -deps`、实际包列表、测试数） | `docs/*`、README、文件头 | `project check`（文档版本、依赖表、文件头） |
| CR / CR 修复 | diff、基线、CR 台账 | `.codereview/`、`RESULT.md`（修复会话写代码） | 修复后 `project check` + 测试 |

**每个产物只有一个写入者**：ROADMAP 只由主线会话写；docs 只由文档会话写；
`.codereview/` 只由 CR 会话写；修复会话只改代码与 `RESULT.md`。并行时不互相覆盖，也不需要复杂锁。

### 4. 交付形态：dev-workflow 模板

`templates/dev-workflow/`（或 `truss init --template dev-workflow`）包含
`truss.project/`（ProjectSpec + WorkflowDAG + 内置任务声明）与说明；
先做 **check → fix → test** 三个节点跑通，再加 doc-sync / CR / consolidate。

### 5. MCP 治理面提前

`project check` / `check` / `repair`（dry-run）/ status / logs 作为**只读 stdio MCP tools** 提前暴露；
写操作（apply / install / run）单独授权、单独工具。TWC L1 是规则唯一执行点，MCP 只是入口，
两者共同构成自举闭环（与 0017 §8 一致）。

## 设计：dev-workflow 的 DAG 草图

```text
inputs: 源码 / ROADMAP / docs / audit 清单
  │
  ▼
[check]      project check + gate.check（确定性）        → slots: violations
  │
  ▼
[fix]        project check --fix / gate.repair（dry-run→apply） → slots: changes
  │
  ▼
[test]       go test / vet / 交叉编译（内置任务）         → slots: test-report
  │
  ▼
[doc-sync]   从代码事实更新文档（确定性生成 + 人工确认）   → slots: doc-diff
  │
  ▼
[cr]         CR 审查（LLM / Agent，只写 .codereview/）     → slots: cr-ledger
  │
  ▼
[cr-fix]     按 CR 台账修复（单写入者）                    → slots: fix-report
  │
  ▼
[consolidate] 沉淀：基线冻结 + ROADMAP / devnote 更新       → slots: release-report
```

## 必须守住的边界与风险

1. **不重造 CI / lint / gofmt / git**：workflow 只做编排 + Truss 特有的治理（契约、槽位、审计、修复）。
2. **确定性规则不做成 LLM 插件**；LLM 节点不直接写终稿，必须经 check / Gate + 人工确认。
3. **exec 插件隔离弱**：跑测试 / 构建用内置任务或受信插件，不把任意进程执行伪装成受能力网关保护。
4. **范围控制**：先做 check → fix → test 三个节点，跑通单写入者与槽位传递，再扩展 doc-sync / CR。
5. **不做多用户**：沿用 0017 §9（v2 不做多用户，workspace 作未来租户边界，本地协作交给 git）。

## 落地路径

| 阶段 | 内容 |
|---|---|
| v2.0.0-alpha 前 | TWC L1 最小切片 + `project check` + MCP 治理面；用 Truss 仓库自举报出已知问题（缺头文件、依赖表、状态误用） |
| v2.0.0-alpha | dev-workflow 模板（check → fix → test + doc-sync）；用两个会话试跑「主线推进 + 文档矫正」 |
| 之后 | 补 CR / CR-fix / consolidate 节点与 release 模板；dev-workflow 作为默认模板随 Truss 分发 |

## 尚未决定（后续 devnote / schema）

- dev-workflow 模板的节点命名与槽位 schema 最终形态；
- 内置任务与插件的边界（哪些必须内置，哪些允许第三方插件）；
- CR 节点的 LLM / Agent 后端选择，以及如何记录可复现的输入；
- dev-workflow 是否作为默认模板随 Truss 分发，还是独立仓库维护。

## 影响

- **ROADMAP**：待同步——v2 主线补充 TWC 自举 / dev-workflow 模板相关条目；
- **代码**：本决定仅文档，不动代码；实现从 TWC L1 的 `project check` 与 MCP 治理面开始；
- **文档**：dev-workflow 模板落地后，需在 ROADMAP §3 文档地图中登记。

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
