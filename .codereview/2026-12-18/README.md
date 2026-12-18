# Truss Code Review · 2026-12-18（v2 第一轮）

> 返回评审索引：[.codereview/README.md](../README.md)

- **评审日期**：2026-12-18
- **评审版本**：`v2.0.3-beta.1`（进入 v2 第一轮 CR，按 ROADMAP §0.2；自 `v2.0.3-alpha` 更正版本记录）
- **基线**：`main` @ `fc78c04`（评审开始时工作区干净）
- **测试基线**：315 个 pass 事件（241 顶层 + 74 子测试；1 skip）/ `go vet` / `gofmt` 全绿 / release 构建 9,363,968 B（约 8.93 MiB）
- **范围**：v2 第一轮 CR。覆盖自 v1.0.9-rc.4 收尾、进入 `v2.0.0-alpha` 以来的全部 v2 改动：
  - TWC 内核迁到顶层 `twc/{project,workspace,workflow,planner}` 与 repocheck 扩展；
  - workspace 运行时（默认工作区 / shared / runs / 逻辑根 / permissions 白名单）；
  - workflow 引擎、`runProject`、运行历史、`truss run` CLI、页面入口、并发 run 与 `ReapIdle`；
  - 插件配置合并（M23）与疑似密钥拒绝；安装期缺依赖允许 + 激活期检查；
  - 按需 Open / Close、scheduler.Call / CallByName / CallDependency；
  - MCP 只读治理面（`internal/mcp`、`truss mcp`）；
  - M22 第一步 `plugin.call` 宿主代理（sdk.Call、/v1/plugin/call、深度上限、审计）与 `twc/planner` 契约/宿主适配 `planTWC`；
  - 文档 / README / ROADMAP / repocheck 一致性与测试缺口。
- **方法**：只读阅读 + `go vet` / `gofmt` / `go test -v` / release 构建 + 按主题分篇评审；不修改代码（评审阶段），每个发现写 CR ID 与证据。
- **未做**：多会话协议 M30、wasm 运行时 M10、Python SDK M11、Linux/macOS 实机、真实浏览器交互、`-race`（Windows 缺 gcc / 当前 `CGO_ENABLED=0`）。

---

## 结论摘要

**评审进行中（尚未得出结论）。** 当前只有开放范围与检查清单，没有 P0 清单；后续发现写进按主题拆分的报告，并在 [.codereview/README.md](../README.md) 更新状态。

CR 编号作用域：沿用全局递增，从 **CR-095** 起（上一轮已用到 CR-094；以实际查台账为准）。

---

## 建议阅读/评审顺序（按风险）

1. **契约与权威边界**：`twc/` 四个包、`docs/twc-schemas.md`、`docs/manifest.md`、README/CONVENTIONS；TWC 内核是否真的是唯一规则执行点；旧路径/版本头是否漂移。
2. **运行时边界**：`internal/capability`（逻辑根/白名单）、`internal/runtime`（depth header）、`internal/scheduler`（Open/Close/ReapIdle/Call/CallByName/CallDependency）、`internal/app`（stack 生命周期、并发 run、activeRuns、permissions）。
3. **工作流与项目**：`twc/workflow`、`internal/app/workflow*.go`、`twc/planner` 契约与 `planTWC`、`twc/project` 激活检查 P-018；运行历史与 `truss run`。
4. **插件配置与安装语义**：`internal/pluginconfig`、`gate.CheckInstall`、registry、manifest config/M-023、疑似密钥。
5. **入口与协议**：`internal/httpapi`（open/close/run/plugin.call/plugin config/权限）、`internal/mcp`（stdio JSON-RPC 工具边界）、CLI 子命令。
6. **安全/隔离**：`plugin.call` 的令牌/依赖边/嵌套深度/超时/审计，`project:`/`run:` 根 fail-closed 与并发 run；MCP 只读保证。
7. **测试/文档**：专项测试缺口（plugin.call HTTP 端到端、planner 成功写回未做、conncurrency/ReapIdle 已有单测）、版本/基线/旧 devnote 路径、文档与代码漂移。

---

## 已知待评审项（来自实现记录，不预设严重度）

- `sdk.Call` / `/v1/plugin/call` 的 HTTP 级端到端测试尚未补；深度 header 依赖客户端配合，恶意插件可绕（仅约定，不是权限边界）。
- `stack.planTWC` 还没有 HTTP/CLI 入口与 provider 配置；通过 L1 后的真实写入未做；只做 `CheckProjectDir`，未做 `gate.Check`/activate 校验。
- 并发多 run 期间 `project:`/`run:` fail closed；逐 run 权限/root 精确路由未做；permissions 按启动时活跃项目/工作区计算。
- `doc-sync` builtin 只做 repocheck 检查，不改写文档；`fix` builtin / CR/consolidate 未做（M25）。
- SDK 执行模式仍只有 exec（Go）；wasm M10 / Python M11 未实现；事件总线未做。
- `.devnote` 历史记录中可能残留旧 `internal/...` 路径（历史记录按原样保留）。

---

## 评审产物（待补）

- `01-runtime-and-contract.md`
- `02-workflow-config-and-entrypoints.md`
- `03-security-mcp-plugincall.md`
- `04-docs-tests.md`
- `RESULT.md`（评审后逐条记录已修 / 部分 / 未处理）
- `07-acceptance.md`（CR 结束验收）
