# 0052 · wasm 事件总线桥 + SDK 能力清单

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0052",
  "title": "wasm 事件总线桥 + SDK 能力清单",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已落地（`v2.1.0-alpha`）

- wasip1 `sdk.Publish` / `sdk.Subscribe` 走 stdio 能力桥：`bus.publish` / `bus.subscribe` → app 的 wasm `Capability` 回调 → `stack.busPublish` / `stack.busSubscribe`（能力声明、白名单、审计一致）；
- wasip1 `sdk.Serve` 的请求循环增加保留方法 `__truss_event`：按 topic 调本进程注册的 handlers，返回 `{delivered:n}`；订阅 handler 与 native 语义一致；
- 测试 `TestWasmRuntimeEcho` 增加 Sub/Pub 工具、`__truss_event` 调用与 Last 工具验证：`bus.subscribe topic`、`bus.publish topic` 记录正确，handler 收到 `{"x":1}`；
- 新增 `docs/sdk-capabilities.md`（exec / wasm / Python 的能力矩阵与限制）；
- 仍未做：CLI build→install→run E2E 冒烟、wasm DataDir、fs.stat/list SDK API、WASI 句柄式 FS/配额、`go mod verify` 联网复核。

全量 **346 pass（271 顶层 + 75 子测试，1 skip）**，release 12,146,176 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
