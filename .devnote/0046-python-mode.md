# 0046 · Python SDK / 执行模式第一版（M11）；wasm 待依赖决策

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0046",
  "title": "Python SDK / 执行模式第一版（M11）；wasm 待依赖决策",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：Python 已实现（`v2.1.0-alpha`）；wasm 未做

## Python 模式（本版做了什么）

- `manifest.mode` 新增 **`python`**（M-004 允许 wasm / exec / python）；`runtime.command` 为插件目录内的脚本文件名（bare filename，M-005 同 exec 规则）；
- 新运行时：`runtime.NewPythonFromManifest`（`internal/runtime/python.go`）：
  - 解释器：`TRUSS_PYTHON` 环境变量 > PATH 的 `python3` / `python` / `py -3`；
  - 启动 `python <脚本> <runtime.args...>`，其余协议与 exec 一致（stdout `TRUSS_ADDR`、`/health`、`/call`、令牌、能力、Call、事件总线都走既有宿主路径）；
  - `Exec` 新增 `WithExternalCommand()`（仅宿主自选解释器使用，允许命令位于插件目录外）；脚本名仍校验为纯文件名；
- Python SDK：`sdk/python/truss_sdk.py`（仅标准库）：`Plugin` / `Tool` / `serve()`、`config()`、`read_file()` / `write_file()`（统一 fs.read/write，由宿主按逻辑根判权）、`/health` 与 `/call`、`X-Truss-Token` 校验；
- `app.stack` 工厂按 `manifest.mode` 选择 exec / python 运行时（其他模式走原 exec 分支，wasm 仍不可用）；
- 测试：`TestNewPythonFromManifestValidation`；`TestPythonRuntimeCall`（有 Python 时启动真实 Python 插件并调用 Echo；无 Python 时 skip）。本机实测 pass 342（267 顶层 + 75 子测试，skip 1；`TRUSS_PYTHON` 指向本机 Python）。
- 未做：Python SDK 的 `Call`、事件总线、venv 创建 / 依赖安装 / 版本自检（M11 后续）、`truss build --target=python` 打包（目前需手工打 zip：`manifest.json` + 脚本 + `truss_sdk.py`）。

## wasm（未做，等待决策）

- 当前工程约束：**零第三方依赖**（CONVENTIONS：新增依赖必须在 devnote 论证）；wasm 运行时按 ROADMAP M10 需引入 **wazero**（第三方 Go 模块），会改变验收基线；
- 本次未修改 `go.mod`，也未伪造 wasm 执行；`manifest.mode=wasm` 仍仅通过 schema、`truss build --target=wasm` 仍明确拒绝；
- 需要决定：是否允许 wazero 打破零依赖（并更新验收基线/文档），或改用外部 wasmtime 可执行文件/继续后置。决定后再做 wasm SDK build tag + runtime 实现。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
