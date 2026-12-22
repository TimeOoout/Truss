# 0038 · M22 第一步：`plugin.call` 宿主代理 + TWC Planner 契约骨架

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0038",
  "title": "M22 第一步：`plugin.call` 宿主代理 + TWC Planner 契约骨架",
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

## 跨插件调用（插件 → 插件，经宿主代理）

调用链：

```
插件 B: sdk.Call(ctx, "a", "Lookup", inputJSON)
  → POST /v1/plugin/call  (X-Truss-Token: B 的令牌；X-Truss-Call-Depth: depth+1)
  → httpapi: 令牌解析为 B（不信自述 body）、depth 上限检查、审计
  → app.stack.callPlugin: Host.Allow(B, "plugin.call")
  → scheduler.CallDependency(ctx with depth, "b", "a", "Lookup", input)
       目标必须是 B 声明过的依赖边（hard/soft）之一；
       按依赖版本范围选可用目标（高版本优先）；
       scheduler.Open(target) 按需启动其硬依赖闭包（复用已运行）；
       scheduler.Call → runtime.Call → 目标插件 /call
```

- **`plugin.call` 是可选能力**：没有在 manifest 声明 → `Policy.Allow` 返回 `ErrDenied`；依赖边之外的目标拒绝、自调用拒绝；
- **嵌套深度上限 3**（`capability.MaxPluginCallDepth`）：`runtime` header `X-Truss-Call-Depth` 传入插件，SDK Serve 把它放进工具 ctx，`sdk.Call` 发 depth+1；httpapi 在入口拒绝超限；这是防失控的约定门槛，恶意插件可绕，权限仍靠能力+依赖边；
- **超时**：`sdk.Call` 沿用 `TRUSS_CALL_TIMEOUT`（默认 30s），请求 context 传到宿主/目标 runtime；
- **审计**：成功写 `plugin.call` 事件（caller/target/tool/depth）；拒绝写 `plugin.call.denied`；
- `sdk.Call(ctx, plugin, tool, input []byte) ([]byte, error)`：plugin 为目标插件短名（manifest 依赖声明里的 name）；输入输出原始 JSON。

**现状**：工作区/文件能力、`sdk.Config` 已有；SDK 的**事件总线**（Publish/Subscribe）未做；M22 仍进行中。
`plugin.call` 不经 `capability.Host` 的文件 ops；`Host.Allow` 暴露策略检查。

## TWC Planner 契约骨架（`twc/planner`）

- 新包 `twc/planner`（README 包清单、architecture 依赖表已加；标准库依赖）：
  - `ToolName = "TwcPlan"`；`Request{Intent, Workspace, Plugins, Templates, Limits, Violations}`；
  - `Candidate{Project, Workflow, GapPlugins}`（原始 JSON）；`Response{Candidate, Decisions, Notes}`；
  - `Planner` 接口 `Plan(ctx, Request) (Response, error)`。
- 实现方按 `docs/architecture.md` 的约定是 **SDK 插件**（exec/wasm/py 任一模式）；宿主侧的适配（通过 `scheduler.Call` 调 `TwcPlan`、把候选用 `twc/project` 校验并反馈）**尚未接线**；当前只落类型/契约，不改变现有 TWC L1 行为。

## 测试

- `TestSchedulerCallDependency`（声明依赖边可调、未声明目标拒绝、自调用拒绝）；
- `TestCallHostProxy`（SDK Call 的 target/tool/input/token/depth header 正确传递）；
- `twc/planner` 契约 JSON 往返测试；
- 全量 **313 用例**。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
