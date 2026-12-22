# Truss Code Review · 2026-12-13-04（第五轮）

> 返回评审索引：[.codereview/README.md](../README.md)

- **评审日期**：2026-12-13
- **评审版本**：`v1.0.9-beta.5`（进入第五轮 CR，按 ROADMAP §0.2 同轮 `N+1`）
- **基线**：`main` @ `19e0f24`，评审开始时工作区干净
- **测试基线**：204 个 pass 事件（171 顶层 + 33 子测试；1 skip：`TestSymlinkEscapeRejected`，本机无符号链接权限）/ `go vet` / `gofmt` 全绿 / release 构建 8,568,832 B（约 8.17 MiB）
- **范围**：第五轮 CR。① 消化第四轮验收留给第五轮的 9 条（[R1–R3](../2026-12-13-03/05-acceptance.md#新发现残留归第五轮) + CR-057/058/059/060/062 + CR-037）；② 对第四轮未覆盖的面做独立评审：exec 执行命令、工具链获取、`truss build` 产物、repair 搜索口径、同名身份映射、可观测性
- **方法**：只读阅读 + `go vet` / `gofmt` / `go test -v` / `go test -cover` / release 构建 + 三路并行专题评审（build/toolchain、manifest/gate/graph、repair）+ 临时探针（全部删除，见 [06-evidence.md](06-evidence.md)）
- **未做**：M9 验收、wasm 运行时（M10）、Linux/macOS 实机、页面渲染、真实 HTTP 服务端到端（除 CR-051 引用的第四轮证据外）

---

## 结论摘要

**没有 P0。有一条 P1**，而且它推翻的是「安装期能拦住不可信声明」这条核心主张：

> **`runtime.command` 只校验非空。安装期把产物按 `filepath.Base(command)` 写进插件目录并据此计算哈希；运行期却按命令原文拼 `workDir` 后执行。两者可以指向完全不同的文件。**
>
> 清单写 `runtime.command: "C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe"`（或 `..\\..\\..\\Windows\\System32\\cmd.exe`）时，zip 里只要放一个同名的假产物就能通过 Gate 与哈希核对，宿主随后执行的是系统程序 + 清单里的 `args`。安装记录里的 `hash` 描述的不是实际执行的二进制。

第四轮遗留项复核结果：**3 条只完成主路径、6 条仍成立**（CR-051 的 R1、CR-052 的 R2、CR-053 的 R3、CR-057、CR-058、CR-059、CR-060、CR-062）。第三轮/第四轮已修项（CR-054/055/056/061）经复核**未回归**。

第五轮新增的问题集中在三处：

1. **安装失败路径**：`gate.Check` 对版本号/版本范围这类「LLM 最常见错误」返回 error 而不是 `RejectedError`，`POST /v1/plugins/install` 因此返回 **500 纯文本**，而同一份清单在 `/v1/check` 上是 200 + 结构化诊断（[CR-064](01-install-command-and-reload.md#cr-064)）；
2. **工具链**：`Ensure` 命中磁盘上已存在的压缩包时**完全跳过哈希校验**，与 `.devnote/0011`「内置哈希、失败关闭」的决策冲突；而全新目录下首次下载**必然失败**（`os.Create` 早于 `MkdirAll`），M7 的「按需下载 + 校验」实际从未跑通（[CR-065](02-toolchain-and-build.md#cr-065)、[CR-066](02-toolchain-and-build.md#cr-066)）；
3. **repair 的“不可修复”口径**：硬上限 400 次迭代，超过就静默停下并报 `feasible:false`，而接口允许 512 份清单；`Optimal` 因 `maxOps` 深度剪枝返回 `ok=false` 时不标 `computed=false`，让「穷举最优」对照与消融断言都不可靠（[CR-069](03-repair-and-experiments.md#cr-069)、[CR-070](03-repair-and-experiments.md#cr-070)）。

---

## P1

| ID | 问题 | 位置 |
|---|---|---|
| [CR-063](01-install-command-and-reload.md#cr-063) | `runtime.command` 未限制路径形态：安装哈希与执行对象脱钩，可执行插件目录外/系统任意程序；诚实插件写子目录命令则安装成功但永远启动失败 | [internal/manifest/manifest.go](../../internal/manifest/manifest.go#L417-L427)、[internal/registry/registry.go](../../internal/registry/registry.go#L390-L406)、[internal/runtime/exec.go](../../internal/runtime/exec.go#L222-L227) |

## P2

| ID | 问题 | 位置 |
|---|---|---|
| [CR-064](01-install-command-and-reload.md#cr-064) | 安装时 `gate.Check` 的 error 抢在 `RejectedError` 前返回，M-003/M-011 类清单安装得到 500 而非 400 + violations | [internal/gate/gate.go](../../internal/gate/gate.go#L134-L150)、[internal/registry/registry.go](../../internal/registry/registry.go#L224-L230)、[internal/httpapi/install.go](../../internal/httpapi/install.go#L79-L92) |
| [CR-065](02-toolchain-and-build.md#cr-065) | 工具链 `Ensure` 命中已有压缩包后直接解压，不校验内置哈希 | [internal/toolchain/ensure.go](../../internal/toolchain/ensure.go#L32-L45) |
| [CR-066](02-toolchain-and-build.md#cr-066) | 全新目录下首次下载必失败（`os.Create(tmp)` 早于 `MkdirAll`），托管工具链从未真正可用 | [internal/toolchain/toolchain.go](../../internal/toolchain/toolchain.go#L70-L96)、[internal/toolchain/toolchain.go](../../internal/toolchain/toolchain.go#L129-L131) |
| [CR-067](02-toolchain-and-build.md#cr-067) | `truss build` 把 `observed.source` 写成 `build`，但 `pluginRefs`/`capabilitiesUsed`/`imports` 全为 `null`：没有任何 AST 扫描 | [internal/build/assemble.go](../../internal/build/assemble.go#L83-L89)、[docs/manifest.md](../../docs/manifest.md#L240-L286) |
| [CR-068](02-toolchain-and-build.md#cr-068) | `truss build` 的 `pluginMeta` 缺 `requiresTruss`/`id`/`metadata`，且用宽松 `json.Unmarshal`，拼错的键被静默吞掉 | [internal/build/assemble.go](../../internal/build/assemble.go#L40-L62) |
| [CR-069](03-repair-and-experiments.md#cr-069) | repair 硬上限 400 次迭代，超限静默退出并报 `feasible:false`；无 ctx/超时，401 个候选实测 37.8 s | [internal/repair/repair.go](../../internal/repair/repair.go#L18-L22)、[internal/repair/repair.go](../../internal/repair/repair.go#L101-L123) |
| [CR-071](01-install-command-and-reload.md#cr-071) | 安装/卸载后的重建：错误被吞（HTTP 仍 200）、先停旧栈无回滚、无 reload 互斥、无运行状态出口 | [internal/app/app.go](../../internal/app/app.go#L250-L290)、[internal/app/stack.go](../../internal/app/stack.go#L66-L145) |
| [CR-072](01-install-command-and-reload.md#cr-072) | exec 产物以 `0644` 落盘（Linux/macOS 无法启动）；升级时旧进程仍在跑却先删目录，`RemoveAll` 错误被丢弃 | [internal/registry/registry.go](../../internal/registry/registry.go#L297-L329) |
| [CR-073](04-identity-auth-observability.md#cr-073) | 内层 `recoverMiddleware` 先吃掉 panic，外层 `withLogging` 的 `Crash` 永远看不到，`crash-*.json` 从不落盘 | [internal/app/app.go](../../internal/app/app.go#L296-L315)、[internal/httpapi/router.go](../../internal/httpapi/router.go#L144-L163) |
| [CR-074](04-identity-auth-observability.md#cr-074) | `loadInstalled`/Policy/token 映射都按插件名索引：同名不同 publisher 的两个插件共用产物目录与数据目录，其中一个运行的是另一个的二进制 | [internal/app/app.go](../../internal/app/app.go#L217-L236)、[internal/app/stack.go](../../internal/app/stack.go#L85-L99)、[internal/capability/capability.go](../../internal/capability/capability.go#L45-L55) |
| [CR-075](04-identity-auth-observability.md#cr-075) | `admin.token` 只出现在日志里，README/docs/`-h` 都没有「路径 + 用法」说明；M9 演示脚本无法按文档取得令牌 | [internal/app/app.go](../../internal/app/app.go#L104-L117) |
| [CR-076](04-identity-auth-observability.md#cr-076) | `filteredEnv` 用精确键名过滤，Windows 下小写 `truss_insecure` 仍被继承，SDK 读到后关闭 `/call` 鉴权 | [internal/runtime/exec.go](../../internal/runtime/exec.go#L118-L133)、[sdk/serve.go](../../sdk/serve.go#L95-L104) |

## P3

| ID | 问题 | 位置 |
|---|---|---|
| [CR-070](03-repair-and-experiments.md#cr-070) | `Optimal` 因 `maxOps` 深度剪枝返回 `ok=false` 时不标 `computed=false`，「穷举无解 ⇒ 贪心不可行」的断言与消融口径不可靠 | [internal/repair/search.go](../../internal/repair/search.go#L63-L66)、[internal/repair/search.go](../../internal/repair/search.go#L98-L100) |
| [CR-077](05-manifest-gate-docs.md#cr-077) | 默认数据目录三处口径不一致：`app.go` 注释/`-data` help/ROADMAP 都写 `%AppData%\truss`，实现是 `./.truss` | [internal/app/app.go](../../internal/app/app.go#L50-L52)、[cmd/truss/main.go](../../cmd/truss/main.go#L46-L49)、[ROADMAP.md](../../ROADMAP.md#L126) |
| [CR-078](02-toolchain-and-build.md#cr-078) | `truss build` 不带参数时输出名被削成 `-exec.zip` / `-manifest.json`（`Base(".")` + `Ext(".")`） | [internal/build/build.go](../../internal/build/build.go#L117-L118) |
| [CR-079](03-repair-and-experiments.md#cr-079) | `NewPlan` 不算 stage penalty 且覆写 `op.Cost`；`pickLookahead` 的第二候选不过滤 forbidden；`Op.Fixes` 仍恒为空 | [internal/repair/plan.go](../../internal/repair/plan.go#L248-L257)、[internal/repair/repair.go](../../internal/repair/repair.go#L293) |
| [CR-080](05-manifest-gate-docs.md#cr-080) | ROADMAP 写 release 8.12 MB（实测 8,568,832 B）；`docs/review-status.md` 头部标 beta.4「最后核对 2026-12-13」但基线是旧 commit/177 用例 | [ROADMAP.md](../../ROADMAP.md#L10)、[docs/review-status.md](../../docs/review-status.md#L3-L43) |
| [CR-081](05-manifest-gate-docs.md#cr-081) | 文档语义漂移：多版本共存、Bus 鉴权、代价模型无 stage penalty、手工 observed 写 `build`、缓存“运行时会收紧”、codename 按字节 | [docs/manifest.md](../../docs/manifest.md#L113-L113)、[docs/manifest.md](../../docs/manifest.md#L227-L236)、[docs/manifest.md](../../docs/manifest.md#L325-L339) |
| [CR-082](03-repair-and-experiments.md#cr-082) | `/v1/repair` 对结构错误返回 400 纯文本（check 是 200 + 结构化）；`CostModel` 部分字段为 0/负数时预算与总价失真 | [internal/httpapi/repair.go](../../internal/httpapi/repair.go#L85-L93)、[internal/repair/repair.go](../../internal/repair/repair.go#L235-L238) |
| [CR-083](02-toolchain-and-build.md#cr-083) | build 的 zip 条目不设 mode（0666），可执行位在包内不存在；`builtAt=now` + 未加 `-buildvcs=false` 使构建不可复现 | [internal/build/assemble.go](../../internal/build/assemble.go#L86)、[internal/build/assemble.go](../../internal/build/assemble.go#L132-L139) |
| [CR-084](05-manifest-gate-docs.md#cr-084) | `manifest.Parse` 的尾随检查用 `dec.More()`，`{...}]`、根 `null`、重复键都能过；HTTP check/repair 自建 Decoder 没有尾随检查 | [internal/manifest/manifest.go](../../internal/manifest/manifest.go#L345-L361) |
| [CR-085](05-manifest-gate-docs.md#cr-085) | 重复清单命中 M-016 后副本不再跑 Validate；同一依赖重复声明产出两条相同的 G-002/G-006 | [internal/gate/gate.go](../../internal/gate/gate.go#L116-L127)、[internal/gate/gate.go](../../internal/gate/gate.go#L168-L189) |
| [CR-086](04-identity-auth-observability.md#cr-086) | `/v1/capability` 请求体上限 64 MiB（fs 单次上限只有 16 MiB），且所有错误（含路径非法、IO 失败）一律 403 | [internal/httpapi/capability.go](../../internal/httpapi/capability.go#L56-L100) |
| [CR-087](04-identity-auth-observability.md#cr-087) | 日志轮转失败后事件句柄已关闭且不再重开；`Crash` 文件名精确到秒，同秒两次 panic 互相覆盖 | [internal/logging/logging.go](../../internal/logging/logging.go#L172)、[internal/logging/logging.go](../../internal/logging/logging.go#L181-L194) |
| [CR-088](04-identity-auth-observability.md#cr-088) | `publisher` 注释承诺「比较时统一转小写」，实现全程按原样使用：Windows 上大小写变体会落到同一数据目录，升级匹配却按大小写失败 | [internal/manifest/manifest.go](../../internal/manifest/manifest.go#L370-L372)、[internal/registry/registry.go](../../internal/registry/registry.go#L283-L290) |
| [CR-089](02-toolchain-and-build.md#cr-089) | `build` 的 wasm 分支是死代码；CLI 用 `context.Background()`，Ctrl+C 中断不了下载；错误前缀重复（`truss build: build: ...`） | [internal/build/build.go](../../internal/build/build.go#L51-L79)、[cmd/truss/build.go](../../cmd/truss/build.go#L43-L56) |

---

## 第四轮遗留复核

| 第四轮 ID | 第四轮结论 | 第五轮复核 |
|---|---|---|
| [R1](../2026-12-13-03/05-acceptance.md#r1-cr-051-的失败路径与并发重建p2) reload 失败/并发重建 | 归第五轮 | **仍成立**，并在第五轮细化为 6 个子项，见 [CR-071](01-install-command-and-reload.md#cr-071)（reload 错误被吞、无互斥、无回滚、start 错误被吞、首次启动竞态、无运行状态） |
| [R2](../2026-12-13-03/05-acceptance.md#r2-cr-052-的可发现性p2) admin token 可发现性 | 归第五轮 | **仍成立**：README/docs/`-h` 全无说明；仅 `app.go` 日志里出现路径。见 [CR-075](04-identity-auth-observability.md#cr-075) |
| [R3](../2026-12-13-03/05-acceptance.md#r3-cr-053-的大小写遗漏p2) 环境变量大小写 | 归第五轮 | **仍成立**：`filteredEnv` 仍是精确匹配；Windows 大小写不敏感。见 [CR-076](04-identity-auth-observability.md#cr-076) |
| CR-057 崩溃现场 | 未处理 | **仍成立**：`recoverMiddleware` 在 `NewRouter` 内部，`withLogging` 的 `Crash` 是死路径。见 [CR-073](04-identity-auth-observability.md#cr-073) |
| CR-058 registry 原子性/升级/0644/entryPath | 未处理 | **仍成立**：0644 与升级顺序见 [CR-072](01-install-command-and-reload.md#cr-072)；entryPath 与 Start 的口径差已升级为 P1，见 [CR-063](01-install-command-and-reload.md#cr-063) |
| CR-059 同名不同 publisher | 未处理 | **仍成立**，并新增「两个同名插件都运行最后一个的二进制」这一后果。见 [CR-074](04-identity-auth-observability.md#cr-074) |
| CR-060 build 无 observed 扫描 | 未处理 | **仍成立**：文档与实现冲突，本轮的实测结论是「Gate 会因 nil 字段标 unverified，因此不是静默放过，但证据等级虚高」。见 [CR-067](02-toolchain-and-build.md#cr-067) |
| CR-062 `NewPlan`/lookahead | 未处理 | **仍成立**，但影响面已修正：生产路径（`repairWith`）自己算了 stage penalty，`Plan.Total` 正确；问题在 `NewPlan` 这个导出入口与 `Improve` 的 forbidden 语义。见 [CR-079](03-repair-and-experiments.md#cr-079) |
| CR-037 默认数据目录注释/实现 | 未单开 | **仍成立**，三处文档 vs 实现不一致。见 [CR-077](05-manifest-gate-docs.md#cr-077) |

## 已核实未回归（第四轮通过项）

| ID | 第四轮结论 | 第五轮复核 |
|---|---|---|
| CR-054 | 通过 | 39 个文件、41 处版本串一致（`v1.0.9-beta.4`）；README 规则数 24+1+6 与实测 21+3+1+6 自洽 |
| CR-055 | 通过 | `checkReal` 的 `rel == ".." \|\| HasPrefix(".."+sep)` 在；Write 对目标 `checkReal` 在 |
| CR-056 | 通过 | `Start` 每层前检查 `stopped`、`startOne` 置位前复查；`TestStopDuringStart*` 覆盖 |
| CR-061 | 通过 | SDK server 的 `Read/Write/IdleTimeout` 在 |
| CR-046/049 | 通过 | 默认拒绝与构造失败建失败实例的代码未动 |

> 第五轮另外实测了两条「第四轮没测到」的点：`go test ./...` 的 1 个 skip 是环境限制（无符号链接权限），不是回归；`internal/app` 仍然是 **0% 覆盖**，本轮 P2 里 4 条都落在它身上。

---

## 文档索引

| 文件 | 内容 |
|---|---|
| [01-install-command-and-reload.md](01-install-command-and-reload.md) | CR-063 执行命令、CR-064 安装诊断、CR-071 重建生命周期、CR-072 产物权限与升级 |
| [02-toolchain-and-build.md](02-toolchain-and-build.md) | CR-065/066 工具链、CR-067/068 build 清单、CR-078/083/089 构建小项 |
| [03-repair-and-experiments.md](03-repair-and-experiments.md) | CR-069 迭代上限、CR-070 穷举不完整、CR-079 计划口径、CR-082 repair API |
| [04-identity-auth-observability.md](04-identity-auth-observability.md) | CR-073 崩溃现场、CR-074 同名身份、CR-075 令牌、CR-076 环境变量、CR-086 能力端点、CR-087 日志、CR-088 publisher |
| [05-manifest-gate-docs.md](05-manifest-gate-docs.md) | CR-077 数据目录、CR-080/081 文档口径、CR-084 Parse 加固、CR-085 诊断去重 |
| [06-evidence.md](06-evidence.md) | 基线、覆盖率、构建、探针输出、工作区状态 |
| [07-acceptance.md](07-acceptance.md) | **第五轮修复验收：不通过（返工）**——CR-090 回归、CR-091 记录虚报；含真机端到端证据 |
| [08-acceptance-2.md](08-acceptance-2.md) | **第二次验收：通过（有条件）**——两条阻塞项已修复并复现；4 条收尾条件 + 台账修正 |
| [09-ledger-audit.md](09-ledger-audit.md) | `.codereview/bugs` 台账审计：96 条真实状态、27 行状态错标、23 行描述损坏、6 处 RESULT 标注缺口 |
| [10-acceptance-3.md](10-acceptance-3.md) | **第三次验收（最终）：通过**——第五轮 CR 闭合；4 条收尾条件复核 + 台账复核 + 3 处验收勘误 |

---

## 修订记录

| 日期 | 变更 |
|---|---|
| 2026-12-13 | 评审归档（本文件 + 01–06），基线 `19e0f24`，版本 `v1.0.9-beta.5` |
| 2026-12-13 | 修复记录追加 `RESULT.md`～`RESULT-6.md`（按批次，未合并） |
| 2026-12-13 | 追加 [07-acceptance.md](07-acceptance.md)：独立探针 + 真机端到端验收，结论**不通过**；新增 CR-090（失败安装停全部插件）与 CR-091（CR-088 虚报），部分项见文件内表格 |
| 2026-12-13 | 修复记录追加 `RESULT-7.md`～`RESULT-10.md`（返工 + 收尾）；追加 [08-acceptance-2.md](08-acceptance-2.md)（**通过，有条件**）与 [09-ledger-audit.md](09-ledger-audit.md)（台账审计） |
| 2026-12-13 | 收尾记录 `RESULT-11.md`；追加 [10-acceptance-3.md](10-acceptance-3.md)：**最终验收通过**，版本落 `v1.0.9-beta`，第五轮 CR 闭合 |

---

## 建议处理顺序

1. **CR-063**（P1）：先补 M-023 限制 `runtime.command` 为单层文件名，再让 runtime 以 `record.Entry` 为准解析；两者都做，单独一层防护不够。
2. **CR-064 + CR-071**：安装路径的「失败要说清楚」——400 + violations、activation 状态、reload 互斥与回滚。M9 演示前必须完成。
3. **CR-065 + CR-066**：工具链两条一起改（先 `MkdirAll` 再下载；命中已有包也 verify）。改完 M7 才算真的可复现。
4. **CR-072 + CR-074 + CR-073**：产物权限/升级顺序、身份键改为 `publisher/name`（或安装 ID）、崩溃现场只保留一层 recover。
5. **CR-067 + CR-068 + CR-075 + CR-076 + CR-077**：build 的 observed 与文档、令牌说明、环境过滤大小写、默认数据目录。
6. **CR-069 + CR-070 + CR-079 + CR-082**：repair 的「不可修复/被截断」语义与实验口径；这条影响论文数据，和 M9 一起验收。
7. **P3 其余**：CR-078/080/081/083/084/085/086/087/088/089 可以合并成一到两个提交（文档同步 + 小加固）。

> 本轮只改文档（新增评审归档、版本头/阶段/基线），未改生产代码；所有探针已删除，工作区最终为干净状态（见 06-evidence）。

补充一致性（迁移）：
- CR-092
- CR-093
- CR-094
- CR-095
- CR-096
