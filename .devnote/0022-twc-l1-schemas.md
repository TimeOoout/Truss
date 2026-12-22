# 0022 · TWC L1 首批：twc/v1 schema 与 project check

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0022",
  "title": "TWC L1 首批：twc/v1 schema 与 project check",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（已实现于 `v2.0.0-alpha`）
> 前置：`.devnote/0017-twc-composer.md` §8（先定 Schema 再用 TWC 自举）、
> `.devnote/0019-multi-session-state.md`（自描述目录）

## 决定

### 1. 先做四份 L1 schema + 离线校验器

`twc/project` 定义 `twc/v1` 的四份契约，并给出 `truss project check`：

| 文件 | schema | 是否必需 |
|---|---|---|
| `truss.project/project.json` | ProjectSpec | 是 |
| `truss.project/workflow.dag.json` | WorkflowDAG | 是 |
| `truss.project/gap-plugins/<id>.json` | GapPluginSpec | 否 |
| `truss.project/templates/<id>.json` | TemplateContract | 否 |

解析沿用 manifest 的做法：标准库 JSON + `DisallowUnknownFields` + 显式 `schemaVersion: "twc/v1"`；
顶层 `null` 与结尾多余内容拒绝。诊断与 `manifest.Violation` 同形，规则号用 `P-` 前缀
（`P-000` 解析 / 缺失，`P-001` 版本……完整表见 `docs/twc-schemas.md`）。

### 2. 映射上的取舍

- 0019 列出的 `spec.json` **本切片不定义**：项目身份/槽位/验收/权限/失败策略/工作区前缀都放进 `project.json`
  的 ProjectSpec；`spec.json` 留给后续 L2 的 Clarification / Assumptions / Decisions 形状（0017 §8），
  避免同义文件并存。
- `plugins` 用 map（键是插件 id）而不是数组：与 0019「`project.json` 的 `plugins.<id>.config`」一致，
  每个插件直接挂 `config`。
- 插件配置在项目里（`plugins.<id>.config`），优先级与密钥规则见 0019 §1/§3：密钥不进项目配置。
- GapPluginSpec / TemplateContract 只校验声明形状；未知字段拒绝。

### 3. 只做离线部分

- **不**检查插件是否安装、tool 是否存在——需要安装清单 / Gate，属于激活期（M21）。
- **不**解析/校验 `inputs` 的绑定表达式（`"${read.output}"` 暂作为字符串）。
- 未知字段一律拒绝（与 manifest 相同理由：LLM 拼错字段名不应静默通过）。

### 4. 入口与诊断

- 包入口：`project.FindProjectRoot(dir)`（向上找 `truss.project/`，与 0019 一致）、
  `project.CheckProjectDir(projectDir)` → `Report{dir, files, violations, ok}`。
- 单份解析入口：`ParseProjectSpec` / `ParseWorkflowDAG` / `ParseGapPluginSpec` / `ParseTemplateContract`
  （供后续 MCP 工具 / TWC 复用）。
- CLI：`truss project check [-json] [目录]`，有 error 时退出码 1。

### 5. 测试

`twc/project/project_test.go`：四份 schema 的有效样例 + 逐条规则反例（期望规则号）、
严格解析（未知字段 / 顶层 null）、可选目录、跨文件引用（P-017）、缺文件的 P-000、向上查找。

## 刻意不做（本切片）

- 自举：还没把 Truss 仓库本身写成 `truss.project/`（下一步，与 M24 一起）；
- MCP 工具 `project check`；
- TWC L2 / L2.5（模板选择、澄清、候选 DAG、缺口展开）。

## 影响

- 新增包 `twc/project`（依赖：标准库）。
- `README.md` / `docs/architecture.md` 包清单加入 `twc/project`；`docs/twc-schemas.md` 为 schema 文档。
- ROADMAP：M24 状态改为「进行中」（schema + project check 已落地；自举检查与 MCP 治理面待做）。
- 版本：进入 v2 周期，`v2.0.0-alpha`。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
