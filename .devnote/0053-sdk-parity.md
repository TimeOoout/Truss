# 0053 · SDK 完整化一轮：wasm 深度/Startup/DataDir/Stat/List + Python Call/总线/FS

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0053",
  "title": "SDK 完整化一轮：wasm 深度/Startup/DataDir/Stat/List + Python Call/总线/FS",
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

## Go SDK（exec / wasm 共用 API）

- 新增 `sdk.Stat(ctx, path) (FileInfo, error)`（`fs.stat`）与 `sdk.List(ctx, path) ([]string, error)`（`fs.list`），exec 走 `/v1/capability`，wasm 走 stdio 能力桥；`FileInfo{Size, IsDir}` 与宿主响应一致。
- wasm `DataDir(ctx)` 从 WASI 环境 `TRUSS_PLUGIN_DATA` 读取（app 的 wasm Env 已注入该变量）。
- wasm Startup 钩子现在在 `initWasmIO()` 之后执行，宿主 `Wasm.Start` 的 ready 读取循环也识别 `host_id` 能力请求并回写应答——Startup 里的能力调用可用。
- wasm 调用深度：runtime 发给插件的请求带 `depth: CallDepth(ctx)`；SDK 在工具执行前记录 `wasmCurrentDepth`，`sdk.Call` 发 `depth+1`；app 的 wasm 回调解析 `depth` 传给 `stack.callPlugin`（不再固定 1）。调度器已把 `runtime.WithCallDepth(ctx,…)` 原样传给 `runtime.Call`。

## Python SDK（stdlib-only）

- 新增 `call(plugin, tool, input)`（`/v1/plugin/call` + `X-Truss-Call-Depth` 用线程局部 depth+1）、`publish(topic, data)`（`/v1/bus/publish`）、`subscribe(topic, handler)`（`/v1/bus/subscribe`）；
- 服务器 `/call` 增加 `__truss_event` 分发（`{delivered:n}`），处理 `X-Truss-Call-Depth` 并写入线程局部 depth；
- 新增 `data_dir()`、`stat(path)`、`list_dir(path)`。
- 测试：仅 `py_compile` 语法检查；未做 Python SDK 的真 HTTP 端到端测试。

## 仍待

- `truss build --target=python` 打包 / venv / pip/uv 依赖自检；
- CLI 级 wasm `build → install → call/run` 完整 E2E 冒烟；
- Python SDK 的 `stat/list/call/bus` 真宿主 E2E；
- 联网 `go mod verify`。

全量 **346 pass（271 顶层 + 75 子测试，1 skip）**，release 12,148,224 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
