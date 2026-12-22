# 0030 · 关闭 / 空闲回收 / 项目激活闭包检查

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0030",
  "title": "关闭 / 空闲回收 / 项目激活闭包检查",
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

## 关闭（`scheduler.Close`）

- 关闭一个插件时，先算它的直接/传递硬依赖方（reverse closure），按层逆序（先依赖方）停止 running 实例；
- 不用为每个依赖方单独调用 StopOne；失败状态标 `failed`，错误合并返回；
- 入口：`POST /v1/plugins/{id}/close`（管理员令牌）→ `stack.close`；页面插件行有「关闭」按钮。

## 空闲回收（`scheduler.ReapIdle`）

- `Instance.lastUsed`：`startOne` 成功、`Open` 启动/复用 running 实例时刷新；
- `WithIdleTimeout(d)`（0 关闭）；`ReapIdle(ctx)` 回收超过阈值未使用的 running 实例，被停止的 ID 返回；
- 若空闲实例仍有**非空闲的 running 依赖方**，跳过回收（不破坏正在使用的插件）；
- app 按 `-idle-timeout`（默认 30m，0 关闭）启动后台 goroutine；间隔 `min(idle/2, 1m)`，下限 1s；
- 已知限制：工作流调用（`scheduler.Call`）会刷新 lastUsed，但宿主 workflow 入口尚未接。

## 项目激活闭包检查

- `project.CheckActivation(spec, dag, installed)`（规则 **P-018**）：项目引用插件必须已安装且版本精确匹配，
  每个引用插件的硬依赖闭包必须在已安装集合内满足；节点引用插件需在项目声明；
- CLI：`truss project activate [-data .truss] [目录]`：先 `project check`，再读注册表已安装清单做闭包检查；
- 与安装期（`gate.CheckInstall` 允许缺依赖）和启动期（scheduler 标 failed）互补。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
