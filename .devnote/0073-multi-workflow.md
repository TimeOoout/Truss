# 0073 · 一个 project 多条 workflow

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0073",
  "title": "一个 project 多条 workflow",
  "date": "2026-12-20",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-20
- 状态：已定（已落地）
- 对应里程碑：M21

## 背景

此前一个 `truss.project/` 只能有一条 `workflow.dag.json`。实际使用中项目需要并行拥有多种流程：普通推进流、CR 流、页面编辑流等。它们共享同一个项目规格与插件集合，但节点/顺序/超时不同；拆成多个 project 会让 `project.json` 与插件配置重复，且 `truss run` 无法一键选择。

## 备选方案

- **A. 改 `workflow.dag.json` 为 `{workflows: {...}}`**：单文件但破坏旧格式与所有模板/工具；拒绝。
- **B. 用独立 project 目录**：无需改 schema，但项目规格重复、项目管理更重；只能作为权宜方案。
- **C. 保留 `workflow.dag.json` 为默认 workflow，并新增 `workflows/<id>.json`（采用）**：旧项目零迁移；新项目可放多条命名 DAG；选择规则清楚。

## 决策

- 旧 `workflow.dag.json` 仍合法，id 固定为 `default`；
- 可选 `workflows/<id>.json`（同 WorkflowDAG schema），id 取文件名，需匹配 `[a-z0-9][a-z0-9._-]*`；不得与 `default` 重复；
- 两者至少存在一个；`workflows/*.json` 非 json 文件忽略，非法 id/重复 id 报 P-020/P-021；
- 未指定 workflow：有 `workflow.dag.json` → default；否则唯一命名 workflow → 它；多个 → 必须显式指定；没有 → 报错；
- 选择入口：`truss run -workflow <id>`；`POST /v1/project/run {"workflow":"<id>"}`；`round.StartWithWorkflow` / `ContextPackWithWorkflow`（CLI `twc round start -workflow` / `twc context -workflow`，MCP 同名可选 `workflow` 参数）；
- `project check` 遍历所有 workflow，逐条做 plugin 引用跨文件检查并保留真实路径（如 `workflows/cr.json#nodes[0].plugin`）。

## 后果

- 旧项目、模板、CI 全兼容，无需迁移；
- `round` 记录新增 `workflow` 字段与 context；旧 rounds 文件反序列化时字段为空（按默认）；
- `workflow` 选择只影响执行/校验哪一个；项目级 `plugins`、workspace 与 `acceptance` 仍共享；
- 动态/生成 workflow 文件不在本轮范围；`twc planner` 仍只写默认 `workflow.dag.json`。
