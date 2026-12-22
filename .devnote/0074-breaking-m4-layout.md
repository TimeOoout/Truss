# 0074 · v2.4.0-alpha 破坏性布局：移除 workflow.dag.json、runs 命名空间

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0074",
  "title": "v2.4.0-alpha 破坏性布局：移除 workflow.dag.json、runs 命名空间",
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
- 对应里程碑：M21 / M30

## 背景

v2.3.2-alpha 起同时存在 `workflow.dag.json`（legacy default）与 `workflows/<id>.json`（多 workflow），以及 round 与 workflow 运行都直接放在 `runs/<id>/` 下。两套路径在 `runs/` 里混用，且 legacy 文件让“每个 workflow 都有明确 id”不成立。项目决定不再兼容旧布局，按版本规则 MINOR+1 开 `v2.4.0-alpha`。

## 备选方案

- **保留兼容并继续加类型前缀**：旧项目无需迁移，但永远有两套解析与两套路径，新代码必须反复判断 legacy；拒绝。
- **直接把 workflow.dag.json 当 default 保留**：运行有默认值，但多 workflow 时必须显式指定，legacy 与 `workflows/default.json` 的重复/优先级更难解释；拒绝。
- **破坏性统一（采用）**：只认 `workflows/<id>.json`；runs 用 `runs/rounds/<round-id>/` 与 `runs/workflows/<run-id>/`。旧项目必须迁移，旧运行目录不自动搬。

## 决策

- 移除 legacy `workflow.dag.json` 解析/模板/示例；项目至少一个 `workflows/<id>.json`。未指定 workflow 仅当只有一个文件时自动选中，多个时必须显式指定。
- 移除“default id 特殊含义”：id 就是文件名，文件可叫 `default.json`。
- `twc/workspace.NewRunDir` 创建 `runs/workflows/<run-id>/{input,shared,output,tmp}`；`app` run 历史记录在 `runs/workflows/<run-id>/run.json`。
- `twc/round` 创建 `runs/rounds/<round-id>/` 与 `handoff.json`；context/lease/handoff 不迁移旧目录。
- `twc_apply` / `twc_plan` 写 `workflows/default.json`；项目模板内嵌 `workflows/default.json`。
- 版本 `v2.3.2-alpha → v2.4.0-alpha`（按用户要求 MINOR+1）。

## 后果

- 旧 `workflow.dag.json` 的项目 `project check` 会报缺少 workflows/<id>.json；需手工迁移文件。
- 旧的 `runs/<id>/` 不再被列表/常规读取识别，只保留磁盘数据（不删除）；新 round/workflow 各用独立命名空间。
- 升级后首个测试基线更新为 399 pass（新增 legacy 拒绝测试）/ 3 skip，构建大小见 ROADMAP 顶部。
