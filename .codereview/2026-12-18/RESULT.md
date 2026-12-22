# RESULT · v2 第一轮 / 第六轮 CR 修复记录

- **更新前 → 更新后**：`v2.0.3-beta.1 → v2.0.3-beta.2`
- **对应评审**：[README.md](README.md)（v2 第一轮，CR-097 ~ CR-110）
- **验证**：全量 `go test ./...` 325 个 PASS（251 顶层 + 74 子测试，1 环境 skip）/ `go vet` / `gofmt` / release 构建 9,376,768 B（约 8.94 MiB）
- **结论**：P1 ×1、P2 ×3 全部已修；P3 10 条中 6 条已修、3 条部分（文档或测试补齐，行为/重构未做）、1 条仅文档说明。逐条如下。

| ID | 等级 | 状态 | 摘要 |
|---|---|---|---|
| CR-097 | P1 | **已修** | SDK 统一发 `fs.read/write`，由宿主 `capForRoot` 按逻辑根判 `workspace.read`/`project.read`/`run.read`；补 SDK→httpapi→Host E2E |
| CR-098 | P2 | **已修** | `Instance.inFlight` 计数；`Call` 结束也 touch；`ReapIdle` 跳过在途实例；补测试 |
| CR-099 | P2 | **已修** | `runProject` 用 `pluginconfig.PluginID` 匹配插件 id；补无 publisher 插件测试 |
| CR-100 | P2 | **已修** | `/v1/project/run` 鉴权后 `ResponseController.SetWriteDeadline(time.Time{})`；补慢 runner 测试 |
| CR-101 | P3 | **已修** | `stack.load` 替换 Host 后重放 activeRuns 的 roots；补 reload 相关测试 |
| CR-102 | P3 | **部分** | `docs/twc-schemas.md` §6 明确 retry/slots/workspace 槽位仅校验、运行时未消费；运行时不实现（留 M25） |
| CR-103 | P3 | **已修** | 用 nil vs 非 nil 空切片区分 permissions；`[]` = 全拒绝；P-019 校验 project permissions 空元素；补测试 |
| CR-104 | P3 | **已修** | 新增 `registry.ListReadOnly`，MCP status 不再 `registry.Open`；MCP 单条 JSON-RPC 行消息上限 2 MiB；补 status 不建目录测试 |
| CR-105 | P3 | **已修** | `internal/build/build.go` 头改回 `v1.0.9-rc.4`；repocheck 文件头正则收紧为合法阶段后缀 |
| CR-106 | P3 | **已修** | 更正 `httpapi/capability.go` 的 `Plugin` 注释与 `CapabilityDeps.Token` 注释；旧台账 CR-061 状态同步 |
| CR-107 | P3 | **已修** | `docs/twc-schemas.md` §6 去掉过时 builtin/MCP 两条，补上 retry/slots/inputs 等真正未覆盖项 |
| CR-108 | P3 | **部分** | 补齐逻辑根 E2E、ReapIdle 在途、publisherless runProject、project_run handler、reload roots、MCP 只读、permissions 语义测试；仍缺 plugin.call HTTP 端到端、build body 超限、MCP 超大消息专项测试与覆盖率整体提升 |
| CR-109 | P3 | **已修** | `/v1/project/run` 严格 JSON 解码（非法 400、空 body 兼容）+ `MaxBytesReader`；`/v1/build` 请求体 16 MiB 上限；补非法 JSON 测试 |
| CR-110 | P3 | **部分** | 在 `sdk.Call` 与 `scheduler.Open` 文档注明 Startup 钩子调用 sdk.Call 会自阻塞；未重构 Open 的锁范围 |

## 关键修复说明

- **CR-097**：之前 `sdk.ReadFile/WriteFile` 按路径前缀发 `workspace.read` 等，而 `/v1/capability` 的 exec 只认 `fs.*`，v2 三个逻辑根经 SDK 全 403。现在 SDK 永远发 `fs.read`/`fs.write`，`capability.Host.prepare → capForRoot` 按 path 前缀要求对应能力；新增 `sdk/capability_e2e_test.go` 用真实 httpapi router + Host 验证三条根读写及未声明拒绝。
- **CR-098**：`Call` 期间 `inFlight++`，结束（defer）`inFlight--` 并 touch；`ReapIdle` 的候选条件加 `!busy()`；`TestReapIdleSkipsInFlightCall` 覆盖阻塞中不回收、结束后空闲回收。
- **CR-103**：`effectiveAllowlist` 改为 `proj.Permissions != nil` 判断；`WithAllowlist(nil)` 表示不限制，`WithAllowlist([]string{})` 表示全拒绝；`ProjectSpec` 的 permissions 加 P-019（元素非空）并写进 `docs/twc-schemas.md`。
- **CR-100/109**：`project_run.go` 新增 `MaxBytesReader(w, r.Body, maxBody)`、`DisallowUnknownFields` 解码（非法 JSON 返回 400，`io.EOF` 仍允许空 body）；鉴权通过后清本请求写 deadline。`httpapi/project_run_test.go` 验证非法 JSON 不执行 runner、150ms runner + 50ms WriteTimeout 仍返回 200。

## 仍未解决 / 后续归属

- `failurePolicy: retry`、`slots`、项目 `workspace` 槽位的运行时消费：CR-102，M25。
- `plugin.call` 的 HTTP 端到端测试、`/v1/build` 体限专项测试、MCP 超大消息/覆盖率缺口：CR-108，后续 CR。
- `Open` 持锁跨 Start/Health 的锁范围重构：CR-110，留后续；目前只在文档提醒。
- 自 CR 基线以来的已知未做项不变：planner 无 HTTP/CLI 入口与 provider 配置、真实写回未做；SDK 事件总线/py/wasm 未做；`-race` 未跑（Windows 当前 CGO_ENABLED=0）。

补充一致性（迁移）：
round 2026-12-18
