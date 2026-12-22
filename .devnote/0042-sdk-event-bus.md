# 0042 · SDK 事件总线（Publish / Subscribe）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0042",
  "title": "SDK 事件总线（Publish / Subscribe）",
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

## 契约

- 新可选能力：**`bus.publish`** / **`bus.subscribe`**（声明 + permissions 白名单双重检查；未声明即拒绝）；
- SDK：
  - `sdk.Publish(ctx, topic string, data []byte) error`：data 必须是合法 JSON（空 → `null`）；
  - `sdk.Subscribe(ctx, topic string, handler func(ctx context.Context, data []byte) error) error`：向宿主登记 topic，并在本进程保存 handler；
  - SDK 自动注册**保留工具 `__truss_event`**（`bus.EventToolName`），宿主用它把事件投递给订阅插件；用户工具不应使用该名字。
- 宿主端点（X-Truss-Token 解析调用方；严格 JSON，body ≤1MiB）：
  - `POST /v1/bus/publish` `{topic,data}`；
  - `POST /v1/bus/subscribe` `{topic}`；
  - 成功/拒绝审计事件 `bus.publish` / `bus.subscribe` / `*.denied`。
- topic：非空、≤128 字节、无空白/控制字符、不允许 `*`/`#` 通配符；发布与订阅按字符串精确匹配。

## 实现

- 新包 `internal/bus`：线程安全订阅表（topic → 插件短名集合）、`ValidateTopic`、`Retain`（load 时清掉已卸载插件的订阅）；
- `stack.busPublish`：检查 `bus.publish` → 校验 topic/data → 快照排序后的订阅者 → `scheduler.CallByName(sub, "__truss_event", {"topic","data"})` 同步投递 → 单个订阅者失败不影响其它订阅者，错误合并返回；
- 订阅者可被按需 Open（`CallByName` 的语义，含硬依赖闭包）；`sdk.Serve` 在 `/call` 中专门处理 `__truss_event`，按 topic 调本进程注册的所有 handler 并返回 `{delivered:n}`；
- `sdk.Subscribe` 可以在 Startup 钩子里调用（只做登记，不触发宿主 Open）；不要从 Startup 里 `Publish`（可能遇到既有 CR-110：Open 持锁等健康检查）。订阅生命周期跟栈进程一致，reload 不会丢已安装插件的订阅（Retain 只清已卸载）。
- 未做：通配符、事件历史/重放、持久化、失败重试/死信、异步队列、跨进程/跨机总线、事件嵌套深度限制。

## 测试

- `internal/bus`：topic 校验、去重排序订阅、Retain；
- `internal/app`：`bus.publish` 权限拒绝、发布 → 订阅插件 `__truss_event` 载荷；
- `sdk`：Publish 请求形状、Subscribe 登记 + deliverEvent；
- `internal/httpapi`：令牌缺失 403、非法 JSON 400、publish/subscribe 参数透传。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
