# SDK 能力清单

> 对应版本：`v2.7.9-alpha`（最后核对 2026-12-30）· 变更时同步 `.devnote` 与 ROADMAP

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
| `Call(ctx, plugin, tool, input)` | ✅ `plugin.call`（依赖边/深度/审计） | ✅ stdio 桥 → `plugin.call`（depth 取当前请求 depth +1） | ✅ `call(plugin, tool, input)`（depth header 传递） |
| `Publish(ctx, topic, data)` | ✅ `bus.publish` | ✅ stdio 桥 → `bus.publish` | ✅ `publish(topic, data)` |
| `Subscribe(ctx, topic, handler)` | ✅ `bus.subscribe` + `__truss_event` | ✅ stdio 桥 → `bus.subscribe` + `__truss_event` 分发 | ✅ `subscribe(topic, handler)` |
| 事件内建保留工具 `__truss_event` | ✅ | ✅ | ✅ |
| `Stat(ctx, path)` / `List(ctx, path)` | ✅ `sdk.Stat` / `sdk.List` | ✅ stdio 桥 fs.stat/fs.list | ✅ `stat(path)` / `list_dir(path)` |
| `OpenFile(ctx, path, "r")` + `FileHandle.ReadAt/Close` | ❌（仅 wasip1） | ✅ `fs.open` / `fs.read(handle)` / `fs.close`，offset/limit 分块、EOF | ❌ |
| Go `truss build` 打包 | ✅ `--target=exec` | ✅ `--target=wasm`（wasip1，魔数校验） | ✅ `--target=python`（plugin.py 入口 + 同目录其它 flat `.py` 附加脚本） |

符号：✅ 可用；⚠️ 有重要限制；❌ 不可用/未提供。

## Go SDK（exec / wasm 共用源码）

- 入口：`sdk.Serve(sdk.Plugin{Tools: []sdk.Tool{{Name, Description, Run}}, Startup})`
- 能力：`sdk.ReadFile`、`sdk.WriteFile`、`sdk.Stat`、`sdk.List`、`sdk.DataDir`、`sdk.Call`、`sdk.Publish`、`sdk.Subscribe`、`sdk.Config`（`FileInfo{Size,IsDir}`）
- M32 运行时权限：Go SDK `sdk.RequestPermission(ctx, capability, reason)`（返回 approval JSON；exec 走宿主 `/v1/permissions/request`，wasm 走 `permission.request` host_id 能力桥）；Python SDK `request_permission(capability, reason)`。仅对 manifest 已声明且被 allowlist 拦截的能力有效；审批通过前调用仍会 `ErrDenied`。审批记录带当前 workflow `runId`，run 结束时自动撤销对应的 pending/approved grant；request/approve/deny/expire/consume/use/revoke 写入宿主日志事件。
- wasip1 句柄式只读文件：`sdk.OpenFile(ctx, path, "r") (sdk.FileHandle, error)`、`h.ReadAt(ctx, offset, limit) ([]byte, bool, error)`、`h.Close(ctx) error`。wire 为 `fs.open {path,mode}→{handle}`、带 handle 的 `fs.read {handle,offset,limit}→{data(base64),eof}`、`fs.close {handle}→{ok}`；旧的不带 handle 的 `fs.read {path}` 仍是整文件字符串，`fs.write/stat/list` 不变。
- 说明：
  - exec 通过 localhost HTTP + `X-Truss-Token`；wasm 通过 wazero + stdin/stdout NDJSON 能力桥，不 preopen 文件系统、不接网络；
  - 启动参数：构建源 `plugin.json` 顶层 `args` 写入 `declared.runtime.args`；exec 作为进程参数，wasm 作为 WASI 参数。Windows 下 Truss 拉起的插件主进程、Python 探活与 venv/pip 辅助进程默认隐藏控制台窗口（`CREATE_NO_WINDOW` + `HideWindow`），不再为每个插件弹出黑框；
  - wasm 的 `__truss_event` 由 `sdk/serve_wasip1.go` 入口调用 `deliverWasmEvent`（`sdk/capability_wasip1.go`）按 topic 分发；wasm 的 `Call` 深度取当前请求的 `depth`（工具执行前绑定）并回传 `depth+1`；
  - wasm Startup 已可用宿主能力（initWasmIO 在 Startup 之前，宿主 ready 循环处理 host_id）；
  - `fs.stat`/`fs.list` 通过新增 `sdk.Stat` / `sdk.List` 可用。
  - 句柄表在 `runtime.Wasm` 实例内（`map[handle]fileHandle{path, openedBy, ...}`），`openedBy` = 当前插件名；伪造、已关闭、别的插件/实例的 handle 都被明确拒绝。`fs.open` 仍经 `capability.Host` 的逻辑根/白名单/符号链接检查与 `fs.open` 审计；`ReadAt` 用已打开文件的 `ReadAt` 分块，不读整个文件。实例超时、`Stop`、崩溃退出会关闭并清空全部句柄。
  - 宿主配额（插件不可设置）：单插件同时打开句柄 32 个；单次读取 1 MiB；单插件总读取 64 MiB、总写入 64 MiB（当前配额窗口；每次新 run 全量重置，每次 plugin Open 重置目标插件的读写计数，旧 `fs.read`/`fs.write` 也计入；`openHandles` 不清零）。超限（含 limit 超 1 MiB）返回带数字的明确错误，不静默截断。`eof` 只在 `ReadAt` 遇到 `io.EOF` 时为 true（恰好读满最后一块后需再读一次拿空块+true）。

## Python SDK（`sdk/python/truss_sdk.py`，仅标准库）

- 入口：`Plugin(name, tools=[Tool(name, run)], startup=None)`、`serve(plugin)`
- 能力：`config()`、`read_file`、`write_file`、`data_dir`、`stat`、`list_dir`、`call`、`publish`、`subscribe`
- 打包：`truss build --target=python`（`plugin.py` 入口 + 同目录其它 flat `.py`；**`truss_sdk.py` 由构建器自动注入内嵌 SDK**，无需从已安装插件复制）；源码副本在仓库 `sdk/python/truss_sdk.py`，存在同目录 `truss_sdk.py` 时覆盖内嵌版本；E2E 已验证 fs/stat/list/data_dir/config；构建源 `plugin.json` 字段见 [manifest.md](manifest.md) §8；
- 启动参数：`plugin.json` 顶层 `args` → 成品 `declared.runtime.args`，启动命令为 `python plugin.py <args...>`；未声明时不传额外参数。
- 依赖：manifest/plugin.json `python: {requiresPython, dependencies}` → 每插件 `<data>/.venv/<name>-<version>`；首次 Open 时由 base Python 的 pip（或显式 `TRUSS_UV` 的 uv）**自动安装依赖**（网络包按索引/本地 wheel 按路径），启动前版本约束 + `pip check` 自检；venv 用 `.new → 正式 → .old` 原子切换；`TRUSS_UV` 显式指定真实 uv，未设置不探测 PATH 的 uv；uv 0.5.9 真机 E2E 通过；
- `call`/事件总线 E2E 已补（`tests/e2e/e2e_python_call_bus.py`）；句柄式 FS 目前只有 Go wasip1 提供。
- 运行时：manifest `mode=python` + 用户解释器（`TRUSS_PYTHON` > 托管 toolchain > PATH）；托管 toolchain 的 Python 3.12.10 归档现在覆盖 **Windows/amd64、Linux/amd64、Linux/arm64**，全部使用 astral-sh/python-build-standalone 20250409 `install_only` tar.gz（**带 venv/pip**；SHA-256 固定）。Windows 原来的 python.org embeddable 已不再作为托管默认。三个平台的真实 E2E 均验证下载→解压→venv→pip 本地 wheel（Linux 由 ubuntu CI，Windows 由本地 `TRUSS_TEST_WINDOWS_PYTHON=1`）；其他未 pin 平台回退 `TRUSS_PYTHON`/PATH `python3`。
- **Standalone 直调边界**：`truss plugin call` / `POST /v1/plugins/call` 不解析项目、不建 workflow/run/round；此路径下 `project:` / `run:` 逻辑根不可用，`TRUSS_PROJECT_ROOT` 为空，也没有 `--project` 参数。需要项目根或项目配置的工具请走 `truss run` 的 workflow 节点，或让插件显式接收 root 参数。

## 宿主能力网关（SDK 以外的底层能力）

- 能力名：`fs.read`、`fs.write`、`fs.stat`、`fs.list`、`workspace.read/write`、`project.read/write`、`run.read/write`、`plugin.call`、`bus.publish`、`bus.subscribe`；
- HTTP 能力端点 `/v1/capability`（token 身份）、`/v1/plugin/call`、`/v1/bus/publish`、`/v1/bus/subscribe`；
- wasm 能力桥覆盖旧 `fs.read/write/stat/list`、句柄式 `fs.open/fs.read(handle)/fs.close`、`plugin.call`、`bus.publish/subscribe`；`fs.open`/`fs.close` 是 wasm wire op，不是新的 manifest 能力名（授权仍走对应逻辑根的读能力）。
- 资源配额在 `capability.Host` 执行：单插件同时打开的 wasm 句柄 32 个；单插件总读取/写入各 64 MiB（当前配额窗口：每次 run 全量重置、每次 plugin Open 重置目标插件，HTTP 能力端点的 `fs.read`/`fs.write` 与 wasm 桥共用同一计数，`openHandles` 保留）；wasm 句柄单次读取 1 MiB 由 `runtime.Wasm` 在分配前检查。超限返回明确错误，不静默截断。自动 Open（如 `plugin.call` 的硬依赖）不单独开新窗口，属已知 P3 边界。

## Python dependencies 安全边界（CR-178）

- python.dependencies 会传给 pip/uv 安装，pip 的构建钩子（setup.py / VCS / 本地路径依赖）在宿主当前用户权限下执行，绕过能力网关与 exec 的弱隔离。
- 当前只做形状校验（拒绝空项、换行、以 - 开头的 pip 选项），不等同于把依赖当成可信数据；不要在不可信 manifest 上启用未知依赖源。后续应改为只允许可信索引的 wheel 或有审计的白名单。
