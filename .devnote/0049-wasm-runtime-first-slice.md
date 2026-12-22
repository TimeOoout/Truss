# 0049 · wasm 运行时 / SDK wasip1 第一版（M10）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0049",
  "title": "wasm 运行时 / SDK wasip1 第一版（M10）",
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

## 契约（第一版）

- `manifest.mode=wasm`、`runtime.entry=plugin.wasm`；`truss build --target=wasm` 现在会以
  `GOOS=wasip1 GOARCH=wasm` 编译 Go SDK 插件，并校验 `\x00asm` 魔数后照常打 zip（之前明确拒绝）。
- **传输**：stdin/stdout **NDJSON**。宿主 runtime.Wasm 用 wazero 启动模块后：
  - 插件先写一行 `{"truss":"ready","tools":[...]}`；
  - 请求 `{"id":1,"method":"Echo","data":{...}}`，应答 `{"id":1,"data":...}` 或 `{"id":1,"error":"..."}`；
  - 工具调用顺序化（runtime 内部 callMu），有 Startup/健康/Call 超时与错误分类。
- **SDK**：新增 `//go:build wasip1` 的 `sdk/serve_wasip1.go`；同一份 `sdk.Serve(sdk.Plugin{...})` 业务代码在 wasm 目标下改用 stdio 协议；`sdk.Config()` 读 WASI 环境。
- **宿主**：`internal/runtime/wasm.go`（`NewWasmFromManifest` / `Start` / `Health` / `Call` / `Stop`），
  wazero v1.12.0；不自动调用 `_start`（`WithStartFunctions()` 清空）后由宿主在 goroutine 启动；
  WASI 实例不 preopen 插件目录、不接网络。
- **app**：`stack` 工厂按 mode 分派 exec / python / wasm；wasm 环境只注入插件配置与名称/版本。
- **边界（第一版未做）**：wasm 里的 SDK 能力（ReadFile/WriteFile/Call/事件总线）不可用（`capability.go` 仍 `!wasip1`），
  没有句柄式 fs.open/read/close / 分块读；不提供 preopen；不调用 `gate.Check` 以外的新能力审计；`observed` 能力扫描仍未覆盖 wasm 专属。
  Startup 钩子会执行但不能使用宿主能力。wasm 模块必须导出 `_start`（Go wasip1 默认可执行模块）。

## 测试

- `TestWasmRuntimeEcho`：临时 Go module 引入本地 `truss/sdk`，真实 `GOOS=wasip1 GOARCH=wasm go build`，wazero 启动并调用 Echo，校验返回 JSON。
- 构建/运行时依赖：`wazero v1.12.0`（Apache-2.0）已从 indirect 变 direct（`go mod tidy`），`golang.org/x/sys v0.44.0` 为其间接依赖。
- 本机全量 **346 pass（271 顶层 + 75 子测试，1 skip）**，release 构建 12,140,544 B（wazero 使二进制约 +2.7MB）。

## 后续

- wasm 能力网关（WASI 预打开句柄/能力调用协议）与 SDK 对应 API；
- wasm 的 `Call` / 事件总线 / plugin config 以外的安全审计；
- wasm 模块缓存/编译缓存、限制内存与 WASI 资源配额。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
