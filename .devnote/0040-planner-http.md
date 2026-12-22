# 0040 · TWC planner 宿主 HTTP 入口（v2.1.0-alpha）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0040",
  "title": "TWC planner 宿主 HTTP 入口（v2.1.0-alpha）",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（已实现于 `v2.1.0-alpha`）

- 新端点：`POST /v1/twc/plan`（管理员令牌）：
  - body：`{"provider":"<TWC planner 插件短名>","request":{planner.Request}}`，严格 JSON（未知字段拒绝），上限 `maxBody`（1 MiB）；
  - 鉴权通过后清本请求写 deadline（planner 可能耗时）；
  - provider 必须显式传入；调用 `app.stack.planTWCHTTP` → `stack.planTWC`（`scheduler.CallByName` → `TwcPlan` → 临时目录 `twc/project.CheckProjectDir` → violations 回填重试，默认 2/上限 3）；
  - 成功响应 `{ok:true,result:{response,violations}}`；失败 409 `{error,result:{response,violations}}`；
  - 仍**不写真实项目**；候选由宿主在后续入口确认后再落地。
- 仍未接：CLI 入口、provider 的默认配置（目前请求里显式给）、通过 L1 后的写回、gate.Check/activate 校验。
- 测试：`TestTWCPlanHandler`（无令牌 403、非法 JSON 400 不调用、缺 provider 400、成功透传 provider/request）。

## 版本

验收后继续改代码，按 §0.2 进入 `v2.1.0-alpha`（CR 已验收 `v2.0.3-beta` 不动；文件头不批量追平）。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
