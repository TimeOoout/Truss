# 0024 · 工作区配置：WorkspaceSpec 与 workspace check

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0024",
  "title": "工作区配置：WorkspaceSpec 与 workspace check",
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
> 前置：`.devnote/0019-multi-session-state.md`（自描述目录、目录模型）、
> `.devnote/0022-twc-l1-schemas.md`（TWC L1 schema 的首批切片）

## 决定

### 1. `truss.workspace/workspace.json` 是工作区的自描述配置

字段（`schemaVersion: "twc/v1"`，严格 JSON）：

| 字段 | 说明 |
|---|---|
| `name` / `description` | 工作区名字（小写 slug）与给 agent 的简介 |
| `projects[]` | `{id, path}`；`path` 相对工作区根目录（`truss.workspace/` 的父目录），允许 `"."`；相对路径不得向上逃出工作区；外链用绝对路径 |
| `pluginDefaults` | 插件 id → `{config: JSON object}`；优先级：项目 `plugins.<id>.config` > 工作区 `pluginDefaults` > 插件默认（0019 §1） |
| `permissions` | 工作区默认能力白名单（元素非空）；v2 只作为配置保存，运行时执行在能力网关后续切片 |

### 2. 校验器 `truss workspace check`

- 规则号 `W-000`~`W-008`（与 `project` 的 `P-*` 同形、同为 `project.Violation` 类型）；
- 缺必需文件 / 解析失败 / 未知字段 / 顶层 null → `W-000`；
- 引用的项目目录缺失或缺 `truss.project/` → **`W-005` 警告**（允许先声明后创建，不让工作区失败）；
- 引用的项目存在 → 复用 `project.CheckProjectDir`，其 `P-*` 诊断加 `projects/<id>/` 前缀级联进来；
- 向上查找最近的 `truss.workspace/`（与 `project` 的发现方式一致）。

### 3. 本仓库自举

根目录新增 `truss.workspace/workspace.json`：`projects: [{id: "truss", path: "."}]`。
`truss workspace check .` 通过；`internal/repocheck` 的 `TestRepoWorkspaceSpec` 同时守门。

### 4. 本切片不做（M20 剩余）

- 默认工作区 `workspace/` 的自动创建；
- 工作区共享区 `input/shared/output/tmp`、`runs/<run-id>/` 运行目录；
- 逻辑根权限 `plugin:/project:/workspace:/run:` 的运行时解析；
- 工作区 `permissions` / `pluginDefaults` 在运行时的生效（目前只做离线配置校验）。

这些要等运行时（M20/M21）接上，**本切片不改变任何既有运行时行为**。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
