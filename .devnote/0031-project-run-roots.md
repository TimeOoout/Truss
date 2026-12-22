# 0031 · project: / run: 逻辑根（M21）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0031",
  "title": "project: / run: 逻辑根（M21）",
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

- 能力网关新增能力名：`project.read` / `project.write`（`project:` 根）、`run.read` / `run.write`（`run:` 根）；
- `project:` 映射到**项目根**（`truss.project/` 的父目录）；由 `capability.WithProjectRoot` 注入（app 用 cwd 向上找到的活跃项目根）；
- `run:` 映射到**当前运行目录** `runs/<run-id>/`；由 `Host.SetRunRoot(dir)` 在 `workflow.Run` 前后设置/清空（无活动运行时明确报错）；
- SDK 的 `ReadFile`/`WriteFile` 按逻辑根选能力：`workspace:*` / `project:*` / `run:*` 分别用对应能力，其余 `fs.*`；
- 项目根/运行根都不是“普通插件默认可读”：需要声明对应能力；路径逃逸/链接检查沿用同一套路径约束；
- 当前 `run:` 根是进程级的一个活动运行（`stack.runMu` 串行化 workflow 运行）；并发多 run 的隔离留待多会话 milestone；
- 未配置对应根或没有活动运行时，`project:` / `run:` 明确报错（不是放行）。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
