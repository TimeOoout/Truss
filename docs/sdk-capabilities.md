# SDK 能力清单

> 版本：`v2.1.0-alpha`（2026-12-18）· 变更时同步 `.devnote` 与 ROADMAP

## 运行时矩阵

| 能力 | Go SDK · exec | Go SDK · wasm（wasip1） | Python SDK |
|---|---|---|---|
| `Serve(Plugin{Tools})` 工具服务 | ✅ localhost HTTP | ✅ stdin/stdout NDJSON | ✅ stdlib HTTP（`truss_sdk.serve`） |
| `Plugin.Name/Version` | ✅ | ✅ | ✅ |
| `Plugin.Startup` | ✅ 可用宿主能力 | ⚠️ 会执行，但能力桥尚未初始化（不能用 ReadFile 等） | ✅ 可选 `startup()`，但无调用宿主能力 API |
| `Tool` / `Tools` 调用 | ✅ | ✅ | ✅ `Tool(name, run)`、`Plugin(tools=...)` |
| `Config()` | ✅ 环境变量 | ✅ WASI 环境变量 | ✅ `config()` |
| `ReadFile(ctx, path)` | ✅ `fs.read` | ✅ stdio 能力桥 → 宿主网关/审计 | ✅ `read_file(path)`（走 /v1/capability） |
| `WriteFile(ctx, path, data)` | ✅ `fs.write` | ✅ stdio 能力桥 → 宿主网关/审计 | ✅ `write_file(path, data)` |
| `DataDir(ctx)` | ✅ 宿主数据目录 | ❌ 返回“暂不支持” | ❌ 未提供 |
| `Call(ctx, plugin, tool, input)` | ✅ `plugin.call`（依赖边/深度/审计） | ✅ stdio 桥 → `plugin.call`（depth 固定 1） | ❌ 未提供 |
| `Publish(ctx, topic, data)` | ✅ `bus.publish` | ✅ stdio 桥 → `bus.publish` | ❌ 未提供 |
| `Subscribe(ctx, topic, handler)` | ✅ `bus.subscribe` + `__truss_event` | ✅ stdio 桥 → `bus.subscribe` + `__truss_event` 分发 | ❌ 未提供 |
| 事件内建保留工具 `__truss_event` | ✅ | ✅ | ❌ |
| `fs.stat` / `fs.list` 的 SDK 函数 | ❌（宿主能力网关/HTTP 有，SDK 未导出） | ❌ 同左 | ❌ |
| Go `truss build` 打包 | ✅ `--target=exec` | ✅ `--target=wasm`（wasip1，魔数校验） | ❌ 尚需手工 zip（manifest + 脚本 + `truss_sdk.py`） |

符号：✅ 可用；⚠️ 有重要限制；❌ 不可用/未提供。

## Go SDK（exec / wasm 共用源码）

- 入口：`sdk.Serve(sdk.Plugin{Tools: []sdk.Tool{{Name, Description, Run}}, Startup})`
- 能力：`sdk.ReadFile`、`sdk.WriteFile`、`sdk.DataDir`、`sdk.Call`、`sdk.Publish`、`sdk.Subscribe`、`sdk.Config`
- 说明：
  - exec 通过 localhost HTTP + `X-Truss-Token`；wasm 通过 wazero + stdin/stdout NDJSON 能力桥，不 preopen 文件系统、不接网络；
  - wasm 的 `__truss_event` 由 `sdk/serve_wasip1.go` 按 topic 分发；wasm 的 `Call` 目前 depth 固定为 1（无嵌套深度传递）；
  - wasm 版 `DataDir` 返回“暂不支持”；wasm 的 Startup 在能力桥初始化前执行；
  - `fs.stat`/`fs.list` 宿主能力存在，但 Go/Python SDK 都没有导出函数。

## Python SDK（`sdk/python/truss_sdk.py`，仅标准库）

- 入口：`Plugin(name, tools=[Tool(name, run)], startup=None)`、`serve(plugin)`
- 能力：`config()`、`read_file(path)`、`write_file(path, data)`
- 未提供：`Call`、事件总线、`DataDir`、stat/list、`truss build --target=python` 打包；
- 运行时：manifest `mode=python` + 用户解释器（`TRUSS_PYTHON` > 托管 toolchain > PATH > 自动下载 Windows/amd64 3.12.10 embeddable zip）。

## 宿主能力网关（SDK 以外的底层能力）

- 能力名：`fs.read`、`fs.write`、`fs.stat`、`fs.list`、`workspace.read/write`、`project.read/write`、`run.read/write`、`plugin.call`、`bus.publish`、`bus.subscribe`；
- HTTP 能力端点 `/v1/capability`（token 身份）、`/v1/plugin/call`、`/v1/bus/publish`、`/v1/bus/subscribe`；
- wasm 能力桥当前只覆盖 `fs.read/write`、`plugin.call`、`bus.publish/subscribe`；`fs.stat/list` 的执行在网关里已有，但 SDK 侧未导出。
