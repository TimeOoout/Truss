# 0051 · wasm 的 sdk.Call 能力桥（plugin.call）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0051",
  "title": "wasm 的 sdk.Call 能力桥（plugin.call）",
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

- wasip1 的 `sdk.Call(ctx, plugin, tool, input)` 现在走同一条 stdio 能力桥：
  `{"host_id":..,"capability":"plugin.call","args":{"target":..,"tool":..,"input":"<原始 JSON 文本>"}}`；
- app 的 wasm `Capability` 回调识别 `plugin.call` → 解析 `input` 为 `json.RawMessage` → 调 `stack.callPlugin(ctx, 插件名, target, tool, 1, input)`；
  仍经过 `plugin.call` 能力声明/白名单、依赖边版本范围、按需 Open、审计；
- **已知限制**：wasm 侧的嵌套深度固定按 `depth=1` 传入（第一版协议不放 depth）；wasm↔wasm 的循环不会按每个 hop 递增到 3，仍有宿主超时/调度保护，后续应在工具请求里带调用深度；
- 测试：`TestWasmRuntimeEcho` 新增 `Relay` 工具调用 `sdk.Call(ctx,"other","T", ...)`，fake Capability 收到 `plugin.call other T` 并返回 `{"ok":true}`，断言通过；
- 仍未做：wasm 事件总线、DataDir、fs.stat/list 的 SDK API、WASI 句柄式 fs/配额、CLI build→install→run 冒烟、联网 go mod verify。

本机全量 **346 pass（271 顶层 + 75 子测试，1 skip）**，release 12,145,664 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
