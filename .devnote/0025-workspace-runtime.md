# 0025 · M20 运行时切片：默认工作区、共享区与 workspace: 逻辑根

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0025",
  "title": "M20 运行时切片：默认工作区、共享区与 workspace: 逻辑根",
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
> 前置：`.devnote/0019-multi-session-state.md`（自描述目录、逻辑根）、
> `.devnote/0024-workspace-config.md`（WorkspaceSpec 与 workspace check）

## 决定

### 1. 启动时发现 / 创建默认工作区

`app.Run` 启动时：

1. 从**当前工作目录**向上查找 `truss.workspace/`（类似 git 找 `.git`）；找到就用它
   （在 Truss 仓库里运行会被仓库根的自举 `truss.workspace/` 命中）；
2. 找不到则使用**与数据目录同级的默认工作区** `workspace/`，首次启动自动创建
   `truss.workspace/workspace.json`（`twc/v1`，name=default）；
3. 工作区配置非法（error 级诊断）→ 启动失败，不覆盖用户配置；引用项目缺失（W-005 warning）不影响启动。

### 2. 共享区目录与 `workspace:` 逻辑根

- 工作区共享区固定为 `<工作区根>/shared/`（工作区根 = `truss.workspace/` 的父目录），启动时确保存在；
- 能力网关新增逻辑根语法：`plugin:`（缺省）/`workspace:` / `project:` / `run:`；
- `workspace:` 映射到共享区，需要 **`workspace.read`**（读 / stat / list）或 **`workspace.write`**（写）能力，
  与插件私有目录的 `fs.*` 分开授权；
- `workspace:` 只映射共享区，**不包含** `truss.workspace/workspace.json`、`truss.project/`、`.truss/`；
- `project:` 与 `run:` 暂未提供（返回明确错误），等 M21/M30 引入项目运行与 `runs/<run-id>/` 后再接；
- SDK 的 `ReadFile` / `WriteFile` 根据逻辑根前缀自动选择能力名（`workspace:` / `run:` → `workspace.*`）；
  其它前缀保持原行为（`fs.*`）。

### 3. 本切片不做

- `runs/<run-id>/{input,shared,output,tmp}` 运行目录（需要 M21 工作流执行）；
- `project:` / `run:` 逻辑根的物理映射；
- 工作区 `permissions` / `plugins` 的运行时语义（`permissions` 仍只做配置保存）；
- 工作区 `pluginDefaults` 的运行时生效在 M23 实现（见 `.devnote/0026`）。

### 4. 自举说明

仓库根的 `truss.workspace/` 会被启动发现；共享区因此位于仓库根 `shared/`，已加入 `.gitignore`。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
