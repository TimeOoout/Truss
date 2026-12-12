# Truss Code Review · 2026-12-13-02（第三轮）

> 返回评审索引：[.codereview/README.md](../README.md)

- **评审日期**：2026-12-13（系统时间 01:2x，与第二轮同一天；按归档规则 3 用 `-02` 后缀）
- **评审版本**：`v1.0.9-beta.2`（本轮修复后按 ROADMAP §0.2 应落到 `v1.0.9-beta.3`）
- **基线**：`main` @ `037136f`，工作区干净
- **测试基线**：200 个用例（含子用例，167 个顶层）/ `go vet` / `gofmt -l` 全绿
- **验收状态**：**通过（第三次验收）**（2026-12-13，`v1.0.9-beta.3`）；
  CR-049 返工通过，待按 ROADMAP §0.2 落到 `v1.0.9-beta`，见
  [09-acceptance-3.md](09-acceptance-3.md)
- **范围**：第三轮 CR。重点复核第二轮新增与修复的代码：能力身份、能力文件边界、
  `RejectedError`、Gate 的 `nil` vs `[]`、exec 令牌与工作目录、安装鉴权
- **方法**：全量阅读 + `go vet` / `gofmt` / `go test` / `go test -cover`
  + 临时探针（Gate 序列化往返、`RejectedError` + HTTP 映射、空配置鉴权、
  junction、exec 调用头、调度压测；已删除）+ 真机启动 `truss` 验证
- **未做**：源码与现有文档修改、M9 验收、wasm 运行时、Linux 实机验证
  （junction 只在 Windows 上实测）

**严重级别口径**：P0 = 阻塞验收；P1 = 应在验收前修；P2 = 可本轮修，或记入技术债并写归属；
P3 = 文档 / 整洁 / 低风险。

---

## 结论摘要

第二轮的修复方向全部是对的：per-plugin token、Gate 拒绝的结构化诊断、publisher 穿越、
stage penalty、读写上限都有代码与测试，`CR-025/027/028/030` 可以判为通过。第三轮的问题集中在
**"修复只走了一半"**——边界加上了，但边界两侧的路径没有接完：

1. **安装/卸载端点事实上不可用（[CR-041](01-install-and-http-auth.md#cr-041)）**：
   令牌校验加上了，但全局 token 没有任何下发渠道（日志、页面、`/healthz`、文件、CLI 都没有），
   插件拿到的是 per-plugin token。实测：无 token 403、乱猜 token 403、**合法 token 不存在**。
   第二轮 CR-026 要求的"合法 token + 合法 zip → 200"无法满足，M4 的"安装/卸载 HTTP 接口已完成"不成立。
2. **符号链接防线在 Windows 上被 junction 绕过（[CR-042](02-capability-fs-boundary.md#cr-042)）**：
   `checkReal` 把 `EvalSymlinks` 的任何错误都当"文件不存在"放行；junction 下
   `EvalSymlinks(root/link/secret.txt)` 返回 `ERROR_PATH_NOT_FOUND`，而 `os.ReadFile/WriteFile`
   照常跟随。实测读到数据目录外的 `SECRET`，并写穿了 `outside/newdir/x.txt`；
   `Stat`/`List` 更是完全没有调用 `checkReal`。
3. **`nil` vs `[]` 的语义过不了 JSON（[CR-043](03-gate-observed-semantics.md#cr-043)）**：
   `pluginRefs,omitempty` 把"扫描过、没有引用"序列化成字段缺失；registry 存的正是 JSON，
   回读后变成 `nil`。实测：内存对象报 G-005，落盘回读后变成 `unverified=true`、G-005 消失。
   第二轮 CR-024 的核心不变量在真实安装路径上不成立。
4. **能力端点请求体仍然无上限（[CR-044](02-capability-fs-boundary.md#cr-044)）**：
   第二轮 CR-034 第 3 条明确要求 `MaxBytesReader`，未做；`json.NewDecoder(r.Body)`
   可以把任意大 body 读进宿主内存。

另有 5 条 P2 与 1 条 P3，见下表。

---

## P0

无。

第二轮的三条 P0（CR-024/025/026）没有回归成新的 P0：数据目录穿越已挡住，
安装 CSRF 的入口虽然"锁死"了（见 CR-041），但没有重新打开跨站写入的能力。

## P1

| ID | 问题 | 位置 |
|---|---|---|
| [CR-041](01-install-and-http-auth.md#cr-041) | 安装/卸载令牌没有任何下发渠道，合法调用不可达 | [internal/app/app.go](../../internal/app/app.go#L107)、[internal/httpapi/router.go](../../internal/httpapi/router.go#L125-L128) |
| [CR-042](02-capability-fs-boundary.md#cr-042) | `checkReal` 被 Windows junction 绕过；`Stat`/`List` 不检查；`Write` 先建目录、叶节点不检查 | [internal/capability/capability.go](../../internal/capability/capability.go#L105-L195) |
| [CR-043](03-gate-observed-semantics.md#cr-043) | `nil`/`[]` 语义被 `omitempty` 抹掉，G-005 在安装后永不触发 | [internal/manifest/manifest.go](../../internal/manifest/manifest.go#L281)、[internal/gate/gate.go](../../internal/gate/gate.go#L200) |
| [CR-044](02-capability-fs-boundary.md#cr-044) | `/v1/capability` 请求体无上限（第二轮 CR-034.3 未闭环） | [internal/httpapi/capability.go](../../internal/httpapi/capability.go#L54) |

## P2

| ID | 问题 | 位置 |
|---|---|---|
| [CR-045](01-install-and-http-auth.md#cr-045) | `RejectedError.Error()` 取 `Violations[0]`，可能是 warning；HTTP `error` 字段误导 | [internal/registry/registry.go](../../internal/registry/registry.go#L64-L70) |
| [CR-046](01-install-and-http-auth.md#cr-046) | 三处鉴权 fail-open 默认（install token 为空放行、capability 无映射退回 body、exec 无 token 静默） | [internal/httpapi/install.go](../../internal/httpapi/install.go#L32-L37)、[internal/httpapi/capability.go](../../internal/httpapi/capability.go#L46-L51) |
| [CR-047](04-runtime-and-scheduler.md#cr-047) | 调度器 `Stop` 与进行中的 `Start` 仍有 check-then-act 窗口（CR-029 收窄未闭合） | [internal/scheduler/scheduler.go](../../internal/scheduler/scheduler.go#L243-L253) |
| [CR-048](03-gate-observed-semantics.md#cr-048) | 三个观测字段只对 `PluginRefs` 做了 nil 判定，`CapabilitiesUsed` 缺失时不标 unverified | [internal/gate/gate.go](../../internal/gate/gate.go#L198-L206) |
| [CR-049](04-runtime-and-scheduler.md#cr-049) | 装一个合法的 wasm 插件后，框架下次启动直接退出（存量） | [internal/app/app.go](../../internal/app/app.go#L132-L146) |

## P3

| ID | 问题 | 位置 |
|---|---|---|
| [CR-050](05-docs-and-tests.md#cr-050) | 注释/文档漂移、SDK 超时缺口、鉴权实现细节与测试缺口 | 见文档 |

---

## 第二轮修复复核

| 第二轮项 | 复核结果 |
|---|---|
| CR-024 观测语义 | **部分**：`nil` vs `[]` 的判定写对了，但 `[]` 过不了 JSON 序列化（CR-043）；扫描部分仍按设计未做 |
| CR-025 publisher 穿越 | **通过**：M-013 增加空段/`.`/`..` 检查，`DataDirFor` 有兜底；穿越与正常 publisher 都有测试 |
| CR-026 安装鉴权 | **部分**：鉴权存在，但 token 不可获得（CR-041）；空配置 fail-open（CR-046）；`Origin`/`Content-Type` 校验仍未做 |
| CR-027 能力身份 | **通过**：身份由令牌解析并覆盖 body，冒充/未知令牌测试在；空映射时仍退回 body（CR-046） |
| CR-028 安装拒绝诊断 | **通过**：400 + `violations` 数组，实测；`Unwrap` 语义正确（`errors.Is(err, ErrRejected)` 为 true）。摘要取错条见 CR-045 |
| CR-029 Stop/Start 竞态 | **部分**：检查点加了，但检查与置位之间仍有窗口（CR-047）；20k 次压测未复现 |
| CR-030 stage penalty | **通过**：进入 `Optimal` 与前瞻，两条用例断言 8/10 |
| CR-031 插件 `/call` 鉴权 | **部分**：`/call` 校验 `TRUSS_HOST_TOKEN`，实测无 token 403；SDK server 超时未补（CR-050） |
| CR-034 能力读写边界 | **部分**：16 MiB 上限与 `checkReal` 在；body 无上限（CR-044）；`checkReal` 被 junction 绕过（CR-042）；测试只覆盖 Read 且本机 skip |

> 明确的"设计如此"（本轮不报）：`truss build` 产物一律 `unverified`、exec 插件的文件操作
> 无法强制（devnote 0009）、符号链接测试在本机被 skip。CR-042 报的是"宣称的检查在 Windows 上
> 不成立"，不是"exec 应该被沙箱"；CR-043 报的是"证据存不住"，不是"build 应该被信任"。

---

## 第二轮未闭环（存量，本轮不重复展开）

| 第二轮 ID | 状态 | 备注 |
|---|---|---|
| CR-032 exec 产物 `0644`、`entryPath` 与 `Start` 口径不一致 | 未处理 | [registry.go](../../internal/registry/registry.go#L302)、[entryPath](../../internal/registry/registry.go#L387) |
| CR-033 崩溃现场实际不会被写 | 未处理 | 内层 `recoverMiddleware` 吃掉 panic，外层 `withLogging` 的 `Crash` 看不到 |
| CR-036 安装非原子、升级不停旧实例 | 未处理 | `installOne` 直接改 `r.records`，中途失败不回滚 |
| CR-037 默认数据目录注释/实现不一致 | 未处理 | 注释 `%AppData%\truss`，实现 `./.truss`（[app.go](../../internal/app/app.go#L76)） |
| CR-038 同名不同 publisher 的映射互相覆盖 | 未处理 | 现已扩散到能力身份：policy、dataRoot、token 映射都按 `name` |
| CR-039/040 build 测试缺口、新路径覆盖率 | 部分改善 | httpapi 62.4% → 75.3%，sdk 27.8% → 30.1%，app 仍 0% |
| 第一轮 CR-004/D2、CR-014/016/018/019/022/023 | 未见变化 | 保持第一轮记录的状态 |

---

## 文档索引

| 文件 | 内容 |
|---|---|
| [01-install-and-http-auth.md](01-install-and-http-auth.md) | CR-041 安装令牌不可用、CR-045 `RejectedError`、CR-046 fail-open 鉴权；存量 CR-036/037/038 |
| [02-capability-fs-boundary.md](02-capability-fs-boundary.md) | CR-042 符号链接/junction、CR-044 body 上限；能力端点错误语义 |
| [03-gate-observed-semantics.md](03-gate-observed-semantics.md) | CR-043 JSON 往返丢失 `[]`、CR-048 三字段 nil 语义不一致 |
| [04-runtime-and-scheduler.md](04-runtime-and-scheduler.md) | `WithToken`+`WithWorkDir` 复核结论、CR-047 调度窗口、CR-049 wasm 启动失败 |
| [05-docs-and-tests.md](05-docs-and-tests.md) | CR-050 文档漂移、实现细节、测试缺口与覆盖率 |
| [06-evidence.md](06-evidence.md) | 基线命令、探针输出、复现片段、归档状态 |
| [07-acceptance.md](07-acceptance.md) | 修复验收（第一次）：逐项结果、未通过项证据、返工清单 |
| [08-acceptance-2.md](08-acceptance-2.md) | 修复验收（第二次）：CR-042/CR-046 通过，CR-049 panic 返工 |
| [09-acceptance-3.md](09-acceptance-3.md) | 修复验收（第三次）：**通过**，第三轮 CR 闭合 |

---

## 建议处理顺序

1. **CR-041**：先让安装/卸载可用（否则 M9 演示脚本连装插件这一步都走不通）；
2. **CR-042 + CR-044**：能力边界的两条真实逃逸/资源路径，且 wasm（M10）会直接继承；
3. **CR-043 + CR-048**：Gate 观测语义统一，避免"修好了判定、存坏了证据"；
4. **CR-045 + CR-046 + CR-047**：诊断质量、fail-open 默认、调度窗口；
5. **CR-049**：一行守卫（registry/gate 在 M10 前拒绝 wasm，或 scheduler 跳过并记录）即可；
6. **CR-050** 与存量 CR-032/033/036/037/038：按第二轮建议的优先级继续。

---

## CR 编号作用域

本轮编号从 **CR-041** 起（接第二轮 CR-040），只在 `2026-12-13-02` 内唯一。
跨文件夹引用请写 `2026-12-13-02/CR-041`，不要与 `2026-12-13/CR-041`（不存在）或
`2026-12-11/CR-001` 混用。

## 归档说明

- 文件夹名取**评审归档日期**（Asia/Shanghai，2026-12-13）。第二轮已占用 `2026-12-13`，
  按 [.codereview/README.md](../README.md) 规则 3，同一天第二次评审用 `2026-12-13-02`，
  不新建 `2026-12-14`。
- 本轮只新增评审材料，未修改源码；临时探针已删除，`git status` 干净。
- `RESULT.md` / `RESULT-2.md` 已由项目负责人补写（`v1.0.9-beta.3`）；
  验收结论见 [09-acceptance-3.md](09-acceptance-3.md)（第三次验收，通过）。
