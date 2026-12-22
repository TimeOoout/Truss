# 0034 · 工作流 CLI / 页面入口与运行历史

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0034",
  "title": "工作流 CLI / 页面入口与运行历史",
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

## 运行历史

- 存储：`<工作区根>/runs/<run-id>/run.json`（与 workflow 运行目录同址）：
  - `runId` / `projectRoot` / `status`（running / succeeded / failed）/ `startedAt` / `finishedAt` / `result` / `error`；
  - `runProject` 在 `workflow.Run` 前写 `running`，结束写 `succeeded` 或 `failed`；
  - 无工作区（如部分测试）时不持久化。
- API：`GET /v1/runs`（列表，按开始时间倒序）、`GET /v1/runs/{id}`（详情）；run id 只接受安全 slug，防路径穿越。
- 页面（插件 view）新增「项目工作流（运行 / 历史）」：输入项目目录（可留空 → 宿主 cwd 向上找）、点击「运行工作流」、下方显示运行记录（runId / 状态 / 项目 / 步骤）。运行是同步请求，长流程会等待。

## CLI

`truss run [-addr 127.0.0.1:7777] [-data .truss] [项目目录]`：

- 读取数据目录的 `admin.token`，`POST /v1/project/run`（body `{"dir": 绝对路径}`），把结果 JSON 打到 stdout；失败打印 stderr 并返回 1；
- 需要 Truss 宿主已在运行；它是客户端，不是第二个运行时。

## 测试补充

- `TestRunProjectPluginNode`：插件节点工作流——P-018 通过 → `scheduler.Open` 打开插件 → `scheduler.Call` → 结果/状态 → `run.json` 运行记录；
- `TestRunProjectBuiltinOnly` 增加运行历史 `succeeded` 断言；
- `TestSchedulerCloseStopsDependents`（关闭连带依赖方、只重新打开目标）；
- `TestSchedulerReapIdleSkipsActiveDependent`（活跃依赖方保护、都空闲后一起回收）；
- `TestSchedulerCallOnlyWhenRunning`（未运行/关闭后拒绝、Call 刷新 lastUsed）。

## 发现并修复

- `ReapIdle` 原先的“活跃依赖方保护”方向写反了（按依赖方集合而不是被依赖的候选），被新测试抓到；已改为
  “若候选被某个 running 非候选实例依赖，则跳过回收该候选”。

## 仍未做

`permissions` 运行时生效、并发多 run 隔离（M20/M30）；运行历史没有清理策略；页面同步运行期间无进度事件流。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
