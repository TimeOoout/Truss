# 0036 · 单会话自举试跑（M25 起点）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0036",
  "title": "单会话自举试跑（M25 起点）",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：试跑通过（v2.0.0-alpha）

## 怎么跑

1. 在 Truss 仓库根启动宿主（temp 数据目录，repo 作为 cwd → 使用仓库 `truss.project/` / `truss.workspace/`）：
   `bin\truss.exe -addr 127.0.0.1:7788 -data <temp>\.truss`
2. 另一个终端：
   `bin\truss.exe run -addr 127.0.0.1:7788 -data <temp>\.truss .`
3. 查看：CLI 输出的 result / `GET /v1/runs` / 页面「项目工作流」/ `runs/<run-id>/run.json`。

## 结果（实测）

- runId `20261218-123814-3a63`；`status = succeeded`；CLI exit 0；总耗时约 4.5 秒；
- 5 个节点全部 ok：
  - check（project-check）
  - test（go-test，约 1956 ms）
  - vet（go-vet，约 617 ms）
  - cross-build（约 1461 ms）
  - doc-sync（约 428 ms）
- 运行目录：`runs/20261218-123814-3a63/{input,shared,output,tmp,run.json}`；
- `.gitignore` 新增 `/runs/`（workspace 运行产物不进 git）。

## 说明

- 这是 **单会话**自举试跑：用仓库自带 workflow 跑完 check → test → vet → cross-build → doc-sync；
- 还没有 fix 节点、CR/consolidate 模板、多会话 round 协议（M30）、per-run 权限隔离；
- 后续 M25：补 fix builtin、把 dev-workflow 模板化；M22 跨插件调用、M30 多会话仍未开始。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
