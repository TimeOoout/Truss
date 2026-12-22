# 0035 · permissions 运行时生效与并发多 run

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0035",
  "title": "permissions 运行时生效与并发多 run",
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

## permissions 白名单运行时生效

- 有效白名单：**项目 `permissions` 优先**（非空时），否则 **工作区 `permissions`**；都为空则无额外限制；
- `capability.Policy` 新增 `WithAllowlist(caps)`：`Allow` = 已声明能力 **且**（无白名单或能力在名单内）；否则 `ErrDenied`；
- 清单声明的能力不变（M-* 校验不变），白名单是运行时的第二道闸；
- `stack.load` 构造 Policy 时传入 `effectiveAllowlist(s.ws, s.proj)`（启动时从 cwd 向上找到的活跃项目/工作区）；
- 测试：`TestPolicyAllowlist`（名单内通过、名单外拒绝、无名单不限制）、`TestEffectiveAllowlist`（项目 > 工作区 > nil）。

## 并发多 run

- 去掉 `stack.runMu` 的整段串行化：多个 `runProject` 可并行，各自有独立 `runId`、`runs/<id>/` 目录、`run.json` 记录；
- `stack.activeRuns`（`runStateMu` 保护）记录每个活动 run 的 `{projectRoot, runDir}`；
  - 恰好 1 个活动 run：`project:` / `run:` 指向它；
  - 同时多个活动 run：无法无歧义归属 → `project:` / `run:` **fail closed**（空根，调用明确报错），避免跨 run 串读串写；
  - 全部结束后恢复启动时的项目根，并清空 `run:`；
- 能力 Host 的 projectRoot/runRoot 改为 `rootsMu` 保护，可运行期切换；
- 测试：`TestRunProjectConcurrentRuns`（两个 goroutine 并行 runProject 都成功，各有不同 runId 与 run.json）。

## 限制（如实记录）

- 并发 run 期间没有 per-run 的 `run:`/`project:` 路由：插件能力调用只带插件令牌，无法区分是哪个 run；因此并发时 fail closed，单 run 才可访问；
- 权限白名单在 stack 构造时按启动时的活跃项目/工作区计算；用 `POST /v1/project/run` 跑“非启动项目”时，白名单仍是启动项目的（逐 run 权限路由未做）；
- M21 主线的运行能力到此完成；新建项目脚手架、decisions/gate-report/plugins.lock 等产物未做；
- `-race` 测试在本机 CGO 关闭（CGO_ENABLED=0）下没跑起来（exit 2），未声称 race 通过。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
