# SDK 能力清单

> 版本：`v2.1.0-alpha`（2026-12-18）· 变更时同步 `.devnote` 与 ROADMAP

## 运行时矩阵

| 能力 | Go SDK · exec | Go SDK · wasm（wasip1） | Python SDK |
|---|---|---|---|
| `Serve(Plugin{Tools})` 工具服务 | ✅ localhost HTTP | ✅ stdin/stdout NDJSON | ✅ stdlib HTTP（`truss_sdk.serve`） |
| `Plugin.Name/Version` | ✅ | ✅ | ✅ |
| `Plugin.Startup` | ✅ 可用宿主能力 | ✅ 可用（Startup 前初始化能力桥；宿主 Start 处理 host_id 能力请求） | ✅ 可选 `startup()`（可用 read_file/write_file 等） |
| `Tool` / `Tools` 调用 | ✅ | ✅ | ✅ `Tool(name, run)`、`Plugin(tools=...)` |
| `Config()` | ✅ 环境变量 | ✅ WASI 环境变量 | ✅ `config()` |
| `ReadFile(ctx, path)` | ✅ `fs.read` | ✅ stdio 能力桥 → 宿主网关/审计 | ✅ `read_file(path)`（走 /v1/capability） |
| `WriteFile(ctx, path, data)` | ✅ `fs.write` | ✅ stdio 能力桥 → 宿主网关/审计 | ✅ `write_file(path, data)` |
| `DataDir(ctx)` | ✅ 宿主数据目录 | ✅ `TRUSS_PLUGIN_DATA` 环境变量 | ✅ `data_dir()` |
| `Call(ctx, plugin, tool, input)` | ✅ `plugin.call`（依赖边/深度/审计） | ✅ stdio 桥 → `plugin.call`（depth 传递 `CallDepth(ctx)` +1） | ✅ `call(plugin, tool, input)`（depth header 传递） |
| `Publish(ctx, topic, data)` | ✅ `bus.publish` | ✅ stdio 桥 → `bus.publish` | ✅ `publish(topic, data)` |
| `Subscribe(ctx, topic, handler)` | ✅ `bus.subscribe` + `__truss_event` | ✅ stdio 桥 → `bus.subscribe` + `__truss_event` 分发 | ✅ `subscribe(topic, handler)` |
| 事件内建保留工具 `__truss_event` | ✅ | ✅ | ✅ |
| `Stat(ctx, path)` / `List(ctx, path)` | ✅ `sdk.Stat` / `sdk.List` | ✅ stdio 桥 fs.stat/fs.list | ✅ `stat(path)` / `list_dir(path)` |
| Go `truss build` 打包 | ✅ `--target=exec` | ✅ `--target=wasm`（wasip1，魔数校验） | ✅ `--target=python`（plugin.py 入口 + 同目录其它 flat `.py` 附加脚本） |

符号：✅ 可用；⚠️ 有重要限制；❌ 不可用/未提供。

## Go SDK（exec / wasm 共用源码）

- 入口：`sdk.Serve(sdk.Plugin{Tools: []sdk.Tool{{Name, Description, Run}}, Startup})`
- 能力：`sdk.ReadFile`、`sdk.WriteFile`、`sdk.Stat`、`sdk.List`、`sdk.DataDir`、`sdk.Call`、`sdk.Publish`、`sdk.Subscribe`、`sdk.Config`（`FileInfo{Size,IsDir}`）
- 说明：
  - exec 通过 localhost HTTP + `X-Truss-Token`；wasm 通过 wazero + stdin/stdout NDJSON 能力桥，不 preopen 文件系统、不接网络；
  - wasm 的 `__truss_event` 由 `sdk/serve_wasip1.go` 按 topic 分发；wasm 的 `Call` 深度来自 `CallDepth(ctx)` 递推（请求带 depth，SDK 回传 depth+1）；
  - wasm Startup 已可用宿主能力（initWasmIO 在 Startup 之前，宿主 ready 循环处理 host_id）；
  - `fs.stat`/`fs.list` 通过新增 `sdk.Stat` / `sdk.List` 可用。

## Python SDK（`sdk/python/truss_sdk.py`，仅标准库）

- 入口：`Plugin(name, tools=[Tool(name, run)], startup=None)`、`serve(plugin)`
- 能力：`config()`、`read_file`、`write_file`、`data_dir`、`stat`、`list_dir`、`call`、`publish`、`subscribe`
- 打包：`truss build --target=python`（包含同目录 `truss_sdk.py`）；E2E 已验证 fs/stat/list/data_dir/config；
- 依赖：manifest/plugin.json `python: {requiresPython, dependencies}` → 每插件 `<data>/.venv/<name>-<version>`（需完整 Python，embeddable 不含 venv）；启动前版本约束 + `pip check` 自检；`TRUSS_UV` 显式启用 uv；
- `call`/事件总线 E2E 未测；
- 运行时：manifest `mode=python` + 用户解释器（`TRUSS_PYTHON` > 托管 toolchain > PATH > 自动下载 Windows/amd64 3.12.10 embeddable zip）。

## 宿主能力网关（SDK 以外的底层能力）

- 能力名：`fs.read`、`fs.write`、`fs.stat`、`fs.list`、`workspace.read/write`、`project.read/write`、`run.read/write`、`plugin.call`、`bus.publish`、`bus.subscribe`；
- HTTP 能力端点 `/v1/capability`（token 身份）、`/v1/plugin/call`、`/v1/bus/publish`、`/v1/bus/subscribe`；
- wasm 能力桥当前只覆盖 `fs.read/write`、`plugin.call`、`bus.publish/subscribe`；`fs.stat/list` 的执行在网关里已有，但 SDK 侧未导出。
