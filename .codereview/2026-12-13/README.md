# Truss Code Review · 2026-12-13

> 返回评审索引：[.codereview/README.md](../README.md)

- **评审日期**：2026-12-13
- **评审版本**：`v1.0.9-beta.1`（按项目负责人决定 B：本轮不升 `N`，不触发 `.2`）
- **基线**：`main` @ `14f026d`，工作区干净
- **范围**：第二轮 CR，重点审 M0–M8 新增代码；先读 [ROADMAP.md](../../ROADMAP.md) 与 [CONVENTIONS.md](../../CONVENTIONS.md)
- **方法**：只读阅读 + `go vet` / `go test` / `go test -cover` / release 构建 + 临时探针（已删除）
- **未做**：页面渲染、源码/文档修改、M9 验收、wasm 运行时

---

## 结论摘要

第一轮 CR 的 P0 修复基本可信：`budget:0`、重复/`null`、`unverified`、严格版本解析、HTTP 超时、health 类型、one-shot `Exec` 都有代码与回归测试；[RESULT.md](../2026-12-11/RESULT.md) 的状态与当前代码一致。

第二轮的主要风险不在算法层，而在**新接入的构建、安装、能力与调度链路**：

1. **`truss build` 把 `observed.source` 标成 `build`，却没有写入 `pluginRefs` / `capabilitiesUsed` / `imports`**。Gate 因此把空证据当成可信证据：G-004/G-006 永远查不出隐藏依赖/能力，G-005 反而会对所有声明依赖报 warning。**这是第二轮最严重的问题**（CR-024）。
2. **`publisher` 可以把数据目录带出注册表根目录**：M-013 允许 `..`/`/`，`DataDirFor` 直接 `filepath.Join`（CR-025，已用探针确认）。
3. **安装/卸载 HTTP 端点没有鉴权**，且不校验 `Content-Type`/`Origin`；本机浏览器页面可以跨站 POST 一个 zip（CR-026）。
4. **能力网关的“插件身份”是请求体自述的**，令牌又是所有插件共用的，插件 A 可以冒充 B 调用 B 的能力（CR-027）。
5. **安装被 Gate 拒绝时返回 500**，且只返回拼接字符串，丢掉结构化诊断（CR-028，已用探针确认）。
6. **调度器 `Stop` 与进行中的 `Start` 存在竞态**：Stop 返回后，Start 仍可能把插件置为 running（CR-029，已用探针确认）。
7. **stage penalty 没有进入前瞻与最优解对照**：release 插件的删边在前瞻路径里仍按 5 计，预算和论文口径都会错（CR-030，已用探针确认）。

---

## P0

| ID | 问题 | 位置 |
|---|---|---|
| [CR-024](01-build-and-trust.md#cr-024-truss-build-把-observed-标成-build却没有写入关键证据) | build 的 observed 缺 `pluginRefs`/`capabilitiesUsed`/`imports`，却标记为可信 | [internal/build/assemble.go](../../internal/build/assemble.go#L77-L82) |
| [CR-025](02-install-and-http.md#cr-025-publisher-路径穿越可以把数据目录带出-root) | `publisher` 路径穿越，安装时可在 root 外创建/写入数据目录 | [internal/registry/registry.go](../../internal/registry/registry.go#L389-L398) |
| [CR-026](02-install-and-http.md#cr-026-安装卸载端点没有鉴权且可被跨站触发) | 安装/卸载无 token、无 Origin/Content-Type 校验，可被本机浏览器 CSRF | [internal/httpapi/router.go](../../internal/httpapi/router.go#L121-L129) |

## P1

| ID | 问题 | 位置 |
|---|---|---|
| [CR-027](01-build-and-trust.md#cr-027-能力网关的插件身份是自述的) | 能力请求的 `plugin` 是自述字段，所有插件共用一个 token；A 可冒充 B | [internal/httpapi/capability.go](../../internal/httpapi/capability.go#L18-L45) |
| [CR-028](02-install-and-http.md#cr-028-安装被-gate-拒绝时返回-500且丢掉结构化诊断) | Gate 拒绝安装 → HTTP 500，只回拼好的错误字符串 | [internal/httpapi/install.go](../../internal/httpapi/install.go#L44-L59) |
| [CR-029](03-scheduler-repair-and-logging.md#cr-029-stop-与进行中的-start-存在竞态) | Stop 返回后 Start 仍可把实例置为 running | [internal/scheduler/scheduler.go](../../internal/scheduler/scheduler.go#L179-L263) |
| [CR-030](03-scheduler-repair-and-logging.md#cr-030-stage-penalty-没有进入前瞻和最优解对照) | 前瞻/Optimal 漏算 stage penalty，预算与 eval 口径失真 | [internal/repair/repair.go](../../internal/repair/repair.go#L263-L295) |
| [CR-031](01-build-and-trust.md#cr-031-sdk-的-call-端点没有鉴权) | 插件 HTTP `/call` 无鉴权，本机任意进程可调用插件工具 | [sdk/serve.go](../../sdk/serve.go#L83-L106) |
| [CR-034](01-build-and-trust.md#cr-034-capability-没有读写上限且-resolve-没有真正挡住符号链接) | capability 无大小上限；`resolve` 没做 symlink 检查；HTTP body 无上限 | [internal/capability/capability.go](../../internal/capability/capability.go#L77-L123) |

## P2

| ID | 问题 | 位置 |
|---|---|---|
| [CR-032](02-install-and-http.md#cr-032-exec-产物写-0644且-entrypath-与-start-的路径口径不一致) | exec 产物在 Unix 上不可执行；`entryPath` 用 basename，Start 用原始 command | [internal/registry/registry.go](../../internal/registry/registry.go#L283-L288)、[internal/runtime/exec.go](../../internal/runtime/exec.go#L191-L205) |
| [CR-033](03-scheduler-repair-and-logging.md#cr-033-http-崩溃现场实际不会被写) | handler panic 被内层 recover 吃掉，外层 `withLogging` 的 `Crash` 永远看不到 | [internal/app/app.go](../../internal/app/app.go#L302-L321) |
| [CR-035](04-docs-and-tests.md#cr-035-文档与代码的规则数量与能力表述不一致) | README 规则数量、M-019 表格/可修复性、wasm 可用性、`verified` 语义 | [README.md](../../README.md#L35) |
| [CR-036](02-install-and-http.md#cr-036-registry-批量安装不是原子的升级也不停旧实例) | 多包安装失败不回滚；升级不停止运行中的旧版本；索引路径未校验 | [internal/registry/registry.go](../../internal/registry/registry.go#L217-L233) |
| [CR-037](02-install-and-http.md#cr-037-默认数据目录的注释和实现不一致) | `main` 注释/ROADMAP 说 AppData，`app` 默认 `./.truss` | [internal/app/app.go](../../internal/app/app.go#L69-L75) |
| [CR-038](03-scheduler-repair-and-logging.md#cr-038-同名不同-publisher-的映射会互相覆盖) | `app`/capability 按插件名建 map；同名不同 publisher 会撞车 | [internal/app/app.go](../../internal/app/app.go#L234-L251) |
| [CR-039](04-docs-and-tests.md#cr-039-构建与工具链的边界没有测试) | build/toolchain 覆盖低；已有工具链不校验；env 透传 | [internal/build/build.go](../../internal/build/build.go#L39-L128) |
| [CR-040](04-docs-and-tests.md#cr-040-第二轮新增路径的测试缺口) | build 29%、httpapi 62.4%、registry 57.9%、sdk 27.8%、app 0% | 见覆盖率表 |

---

## 第一轮修复复核

| 项 | 复核结果 |
|---|---|
| CR-001 `budget:0` | **已修**：`Plan.Feasible` 只在 `Budget <= 0` 时跳过总价检查 |
| CR-002 `Exec` 重启 panic | **已修**：one-shot，失败后 `ErrNotRestartable` |
| CR-003 重复/`null` | **已修**：M-016 批次规则，带 `manifests[i]` 路径 |
| CR-005 D1 | **已修**：M-017 + 按 Kind 的 G-002/G-003 严重级别 |
| CR-006 D4 | **已修**：`/v1/repair` 返回 `unverified` + `status` |
| CR-007 Health 超时 | **已修**：每次尝试派生剩余时间的 context |
| CR-008 无界读取 | **已修**：health 64 KiB、call 8 MiB、地址行 1 MiB |
| CR-009 版本规范化 | **已修**：严格解析 + `manifest.NodeID` |
| CR-010 HTTP 超时 | **已修**：Read/Write/Idle/MaxHeader + 512 份清单上限 |
| CR-015 health.type | **已修**：http/call/tcp/none 四种 probe |
| CR-020 仓库卫生 | **已修**：`scripts/` 移出版本控制，`.codereview/` 忽略规则见 .gitignore |
| CR-004/D2 | **未完成**：结构原语仍未实现（文档已诚实标注） |
| CR-011 | **部分**：只校验回环地址；沙箱/env 隔离仍未做 |
| CR-012 | **部分**：`observed.source` 标记；签名未做 |
| CR-013 | **部分**：批次有归属，逐条 M 规则仍缺 manifest 字段 |
| CR-014/016/018/019/022/023 | **仍未处理**，与本轮新发现合并评估 |

---

## 文档索引

| 文件 | 内容 |
|---|---|
| [01-build-and-trust.md](01-build-and-trust.md) | build/observed、SDK、能力身份与文件边界 |
| [02-install-and-http.md](02-install-and-http.md) | registry 安装、publisher 路径、HTTP 鉴权/状态码/原子性 |
| [03-scheduler-repair-and-logging.md](03-scheduler-repair-and-logging.md) | 调度竞态、stage penalty、崩溃日志、同名映射 |
| [04-docs-and-tests.md](04-docs-and-tests.md) | 文档漂移、构建/工具链、测试缺口与覆盖率 |
| [05-evidence.md](05-evidence.md) | 第二轮基线、探针、临时测试输出 |

---

## 建议处理顺序

1. **CR-024 + CR-025 + CR-026**：在继续扩展 M9 之前，先把“可信证据/数据目录/安装入口”三条边界修好；
2. **CR-027 + CR-028 + CR-031**：能力身份、安装错误语义、插件 HTTP 鉴权，三条都属于“本机任意进程/插件可以越权”；
3. **CR-029 + CR-030**：调度器生命周期与修复预算/论文口径；
4. **CR-032/033/034/036/037/038**：运行时与注册表的加固；
5. **CR-035/039/040**：文档、构建工具链与测试补齐；
6. 再回到第一轮遗留的 CR-004/D2、CR-014/016/018/019/022/023。

> 本轮没有修改源码或现有文档；临时探针已删除，`git status` 干净。

---

> 后续：第三轮评审（第二轮修复复核）见
> [../2026-12-13-02/README.md](../2026-12-13-02/README.md)。
