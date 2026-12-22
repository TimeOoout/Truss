# 0039 · TWC Planner 宿主适配：TwcPlan → L1 校验 → 反馈重试

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0039",
  "title": "TWC Planner 宿主适配：TwcPlan → L1 校验 → 反馈重试",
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

## 宿主适配（`internal/app/twc_plan.go`）

`stack.planTWC(ctx, provider, planner.Request)`：

1. `provider` 是已安装插件短名；`scheduler.CallByName(provider, "TwcPlan", reqJSON)` 打开/复用该插件并调用（宿主侧调用，不受依赖边限制，由宿主负责权限）；
2. planner 返回 `twc/planner.Response`（候选 `project.json` / `workflow.dag.json` / gap plugins）；
3. 宿主把候选写到**临时目录**的 `truss.project/`（绝不直接写真实项目），跑同一个 `twc/project.CheckProjectDir`；
4. 有 error 级 violation → 把 violations JSON 追加到下次请求的 `Request.Violations`，有限次重试：
   - 默认 2 次，`Limits.MaxAttempts` 可设，硬上限 3；
5. 通过后返回 `Response + violations`；耗尽尝试返回错误与最后的 violations。

新增 `scheduler.CallByName`（按插件短名选最高版本，按需 Open 后 Call）。

## 还没做

- 没有 HTTP/CLI/页面入口，也没有 provider 的配置项（目前只有库方法/单测调用）；
- 通过 L1 后的**写入真实项目**（宿主确认）未实现；
- 未做 `gate.Check`（插件清单）校验或 `project activate` 的安装闭包校验；只做 `project.CheckProjectDir`；
- 实现方仍是任意 SDK 插件（exec 目前唯一可运行模式）；SDK py/wasm 模式、事件总线未做。

## 测试

- `TestPlanTWCRetriesWithFeedback`：首次非法候选 → 第二次请求带上 violations → 通过；
- `TestPlanTWCExhaustsAttempts`：始终非法时最多尝试 2 次并报错。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
