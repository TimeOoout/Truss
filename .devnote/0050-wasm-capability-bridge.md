# 0050 · wasm 能力桥第一版（ReadFile / WriteFile）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0050",
  "title": "wasm 能力桥第一版（ReadFile / WriteFile）",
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

## 这次做了什么

- **宿主 stdio 能力桥**：wasm 工具里 `sdk.ReadFile` / `sdk.WriteFile` 现在可用：
  - 插件向 stdout 写一行 `{"host_id":1,"capability":"fs.read","args":{"path":"plugin:data/x"}}`；
  - `runtime.Wasm.Call` 的读取循环识别 `host_id` 行，调用 `WasmConfig.Capability(ctx, capability, args)`，
    把 `{"host_id":1,"data":...}` 或 `{"host_id":1,"error":"..."}` 写回 stdin，然后继续等工具应答；
  - 支持一次工具调用里多轮能力调用；仍按整个 Call 的超时计时。
- **app 接线**：`stack.capDeps` 保存 `httpapi.CapabilityDeps`；wasm 工厂的 `Capability` 回调调
  `capDeps.ExecForPlugin(pluginName, cap, args)`（新导出方法复用同一个 `exec` + 审计日志 `capability.call/denied`，
  调用方身份由宿主按清单名解析，不走 HTTP token）。
- **能力范围**：只桥 `fs.read` / `fs.write`（`ReadFile`/`WriteFile`）；`DataDir`、`Call`、`Publish/Subscribe` 在 wasip1 下显式返回“暂不支持”错误（不再编译缺符号）。
- **测试**：`TestWasmRuntimeEcho` 扩展：真实 wasm 工具 `Read`/`Save` 经能力回调分别收到 `fs.read plugin:data/x` / `fs.write plugin:data/out`，并返回预期数据。

## 仍未做

- `fs.stat` / `fs.list` 的 wasm SDK API 与桥接（host 端 `ExecForPlugin` 的 exec 已支持，SDK 还没有对应函数）；
- wasm 的 `sdk.Call` / 事件总线 / `DataDir`；WASI 句柄式 fs.open/read/close / 分块读 / 配额；
- CLI 级 `truss build --target=wasm` + install + run 的完整 E2E 冒烟（本轮只验证了 runtime 的真 wasm 编译调用；CLI build 路径还待实际跑一次）；
- 联网 `go mod verify` 复核（仍待）。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
