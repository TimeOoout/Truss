# Truss Code Review · 2026-12-13-03（第四轮）

> 返回评审索引：[.codereview/README.md](../README.md)

- **评审日期**：2026-12-13
- **评审版本**：`v1.0.9-beta.4`（按 ROADMAP §0.2 同一 beta 轮次 `N+1`；第三轮验收后尚未做“去 `.N` 落 `-beta`”的收尾）
- **基线**：`main` @ `ea527e5`，评审开始时工作区干净
- **测试基线**：204 个 pass 事件（171 个顶层）/ `go vet` / `gofmt` 全绿
- **验收状态**：**通过（有条件）**；P1 主路径通过，P2/P3 残留归第五轮，见 [05-acceptance.md](05-acceptance.md)
- **范围**：第四轮 CR。复核第三轮验收通过项，重点找 M9 之前仍会露出的集成、鉴权、文档与存量边界问题
- **方法**：只读阅读 + `go vet` / `gofmt` / `go test` / `go test -cover` / release 构建 + 临时探针（已删除）
- **未做**：M9 验收、wasm 运行时、Linux/macOS 实机验证、页面渲染

---

## 结论摘要

第三轮验收通过项（CR-041～049）在代码中成立，`go test` 全绿；第三轮验收列为“非阻塞”的条目大多仍在。第四轮**没有新的 P0**，但发现一个会影响 M9 演示的 P1 集成缺口：

> **运行期通过 `POST /v1/plugins/install` 安装/升级插件后，registry 更新了，但 scheduler、capability policy、token 映射都还是启动时的快照；新插件不会启动，新能力不生效，卸载/升级也不会撤销旧 token。**

其余是第三轮验收已知项与第四轮新增的加固/文档问题：

1. **安装/升级不激活、卸载不撤销 token**（[CR-051](01-runtime-install-and-token.md#cr-051)）；
2. **管理员令牌文件的安全/可发现性**（[CR-052](01-runtime-install-and-token.md#cr-052)）；
3. **`TRUSS_INSECURE` 从宿主环境透传，可能意外关闭 SDK `/call` 鉴权**（[CR-053](01-runtime-install-and-token.md#cr-053)）；
4. **版本/规则数量/文档头仍未同步**（[CR-054](03-registry-build-docs.md#cr-054)）；
5. **`..` 前缀文件名误拒、Write 叶节点 symlink**（[CR-055](02-residual-boundaries.md#cr-055)）；
6. **调度器 Stop 残留窗口**（[CR-056](02-residual-boundaries.md#cr-056)）；
7. **HTTP 崩溃现场仍不会被写**（[CR-057](02-residual-boundaries.md#cr-057)）；
8. **registry 原子性/升级/exec 权限**（[CR-058](03-registry-build-docs.md#cr-058)）；
9. **同名不同 publisher 的映射覆盖**（[CR-059](02-residual-boundaries.md#cr-059)）；
10. **build 仍没有 observed 扫描器，文档却把它写成 build 的一部分**（[CR-060](03-registry-build-docs.md#cr-060)）。

---

## P1

| ID | 问题 | 位置 |
|---|---|---|
| [CR-051](01-runtime-install-and-token.md#cr-051) | 运行期安装/升级不更新 scheduler / capability policy / token；卸载不撤销旧 token | [internal/app/app.go](../../internal/app/app.go#L291-L321)、[internal/app/app.go](../../internal/app/app.go#L258-L277) |

## P2

| ID | 问题 | 位置 |
|---|---|---|
| [CR-052](01-runtime-install-and-token.md#cr-052) | `admin.token` 的 mode 可能沿用旧文件权限；无文档说明如何取得 | [internal/app/app.go](../../internal/app/app.go#L111-L116) |
| [CR-053](01-runtime-install-and-token.md#cr-053) | `TRUSS_INSECURE=1` 从宿主环境透传给 SDK 插件，关闭 `/call` 鉴权 | [sdk/serve.go](../../sdk/serve.go#L89-L98)、[internal/runtime/exec.go](../../internal/runtime/exec.go#L212-L225) |
| [CR-054](03-registry-build-docs.md#cr-054) | 顶层 beta.4，但代码/4 份 docs 仍 beta.2；README 规则数 25 vs 实际 24；positioning 仍写 186 用例 | [README.md](../../README.md#L35)、[docs/positioning.md](../../docs/positioning.md#L28) |
| [CR-055](02-residual-boundaries.md#cr-055) | `checkReal` 把 `..hidden.txt` 误判越界；`Write` 对叶节点 symlink 仍会跟随 | [internal/capability/capability.go](../../internal/capability/capability.go#L174-L211) |
| [CR-056](02-residual-boundaries.md#cr-056) | Stop 返回后，进行中的 Start 仍会为后续层拉起进程（随后停掉） | [internal/scheduler/scheduler.go](../../internal/scheduler/scheduler.go#L210-L244) |
| [CR-057](02-residual-boundaries.md#cr-057) | 内层 `recoverMiddleware` 先吃掉 panic，外层 `withLogging` 的 `Crash` 看不到 | [internal/app/app.go](../../internal/app/app.go#L327-L347) |
| [CR-058](03-registry-build-docs.md#cr-058) | 批量安装失败不回滚；升级不停止旧实例；exec 产物 0644；entryPath 与 Start 口径不一致 | [internal/registry/registry.go](../../internal/registry/registry.go#L239-L339) |
| [CR-059](02-residual-boundaries.md#cr-059) | `loadInstalled`/Policy/token 映射都按插件名，同名不同 publisher 覆盖 | [internal/app/app.go](../../internal/app/app.go#L258-L277)、[internal/capability/capability.go](../../internal/capability/capability.go#L44-L54) |
| [CR-060](03-registry-build-docs.md#cr-060) | build 标 `source=build` 但不写 refs/caps；docs/manifest §7.3 仍写成 build 的一部分 | [internal/build/assemble.go](../../internal/build/assemble.go#L77-L82)、[docs/manifest.md](../../docs/manifest.md#L237-L285) |

## P3

| ID | 问题 | 位置 |
|---|---|---|
| [CR-061](03-registry-build-docs.md#cr-061) | SDK server 只有 ReadHeaderTimeout；`httpapi/capability.go` 注释仍写旧实现 | [sdk/serve.go](../../sdk/serve.go#L53-L56)、[internal/httpapi/capability.go](../../internal/httpapi/capability.go#L33-L40) |
| [CR-062](03-registry-build-docs.md#cr-062) | `NewPlan` 仍不计算 stage penalty；`pickLookahead` 的 second 候选未应用 forbidden | [internal/repair/plan.go](../../internal/repair/plan.go#L244-L255)、[internal/repair/repair.go](../../internal/repair/repair.go#L293-L315) |

---

## 第三轮验收复核

第三轮 [09-acceptance-3.md](../2026-12-13-02/09-acceptance-3.md) 判定通过，当前代码与之一致：

| ID | 第三轮结论 | 第四轮复核 |
|---|---|---|
| CR-041 | 通过（admin token 落盘） | 代码在；可发现性/权限见 CR-052 |
| CR-042 | 通过（junction 拦截） | `checkReal` 在；`..` 前缀误拒见 CR-055 |
| CR-043 | 通过（nil/[] 语义） | `PluginRefs`/`CapabilitiesUsed` 已去 `omitempty`；Gate 处理在 |
| CR-044 | 通过（body 上限） | `httpapi/capability` 有 `MaxBytesReader` |
| CR-045 | 通过（RejectedError 取 error 级） | 代码在 |
| CR-046 | 通过（默认拒绝） | 代码在；`TRUSS_INSECURE` 透传见 CR-053 |
| CR-047 | 部分（残留窗口） | 仍为 CR-056 |
| CR-048 | 通过（证据缺失标 unverified） | 代码在 |
| CR-049 | 通过（构造失败不 panic） | 代码在 |
| CR-050 | 部分（只加 call timeout） | 见 CR-061 |

---

## 第二轮未闭环（第四轮仍在）

| ID | 状态 | 归属 |
|---|---|---|
| CR-032 exec 0644 / entryPath 与 Start | 仍在 | CR-058 |
| CR-033 崩溃现场不被写 | 仍在 | CR-057 |
| CR-036 安装非原子 / 升级不停旧实例 | 仍在 | CR-058 |
| CR-037 默认数据目录注释/实现 | 仍在 | 文档小项，未单开 |
| CR-038 同名不同 publisher 映射 | 仍在 | CR-059 |
| CR-039/040 build 测试、新路径覆盖 | 部分改善 | build 29.0%、sdk 30.3%、app 仍 0% |
| 第一轮 CR-004/D2、CR-014/016/018/019/022/023 | 未见变化 | 保持归档 |

---

## 文档索引

| 文件 | 内容 |
|---|---|
| [01-runtime-install-and-token.md](01-runtime-install-and-token.md) | CR-051 安装不激活、CR-052 admin token、CR-053 `TRUSS_INSECURE` |
| [02-residual-boundaries.md](02-residual-boundaries.md) | CR-055 文件边界、CR-056 调度残留、CR-057 崩溃日志、CR-059 同名映射 |
| [03-registry-build-docs.md](03-registry-build-docs.md) | CR-054 版本/文档、CR-058 registry、CR-060 build 扫描、CR-061/062 小项 |
| [04-evidence.md](04-evidence.md) | 第四轮基线、覆盖率、构建、探针输出 |

---

## 建议处理顺序

1. **CR-051**：安装/升级/卸载与 scheduler、capability、token 生命周期接线；M9 演示前必须明确“是否重启生效”；
2. **CR-052 + CR-053**：令牌文件权限/文档、`TRUSS_INSECURE` 生产隔离；
3. **CR-054**：版本头、规则数量、positioning 用例数一次性同步；
4. **CR-055 + CR-056 + CR-057**：文件边界、调度残留、崩溃现场；
5. **CR-058 + CR-059**：registry 事务/升级/同名身份；
6. **CR-060/061/062**：build 观测、SDK 超时、repair 小项。

> 本轮只改了 README/ROADMAP/CONVENTIONS 的版本头（beta.4），未改生产代码；临时探针已删除。
