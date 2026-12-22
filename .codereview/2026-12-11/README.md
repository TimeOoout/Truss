# Truss Code Review · 2026-12-11

> 返回评审索引：[.codereview/README.md](../README.md)

- **日期**：2026-12-11
- **基线**：`main` @ `5fb673d`
- **工作区状态**：有 1 个未提交修改 `cmd/truss/main.go`（不是本次评审产生的，见 [CR-021](01-contract-and-api.md#cr-021-默认监听从-127001-变成-0000高风险)）
- **评审方式**：只读阅读 + `go vet` / `go test` / `go test -cover` / eval 实验 / release 构建 / 临时 HTTP 探针
- **未做**：页面渲染、源码或文档修改、性能压测、真实插件安装与调用、三个语义决策的拍板

> 本轮选择了“先做语义评审”的 B 方案，但三块语义（软依赖/onFailure、结构规则可修复性、observed 信任边界）按你的要求先保留。
> 本目录记录**现状、问题、证据和建议**；三个未决点（外加下游 D4）的候选方案集中在 [05-open-decisions.md](05-open-decisions.md)，供上一个会话继续。

---

## 一句话结论

**算法层（manifest / graph / gate / repair）质量明显高于一般原型：纯函数、零第三方依赖、输出确定、测试快、评估可复现。**
真正需要处理的问题不在图算法，而在三处：

1. **API/契约边界**：`budget=0` 语义、重复/`null` 输入、`unverified` 透传；
2. **运行时生命周期**：`Exec` 重启 panic、Health 请求无真正超时、响应/stdout 无上限、External 无沙箱；
3. **规格超前于实现**：文档说可修复/可信/有超时，代码里还没有对应保证。

---

## 先说做得好的

- **依赖纪律真实存在**：`internal/graph`、`internal/gate`、`internal/repair` 没有网络/进程/WASM 依赖；`go.mod` 零第三方依赖。
- **确定性**：节点、边、违规、修复候选都有稳定排序；同样的输入产出一致的计划和诊断。
- **结构化诊断**：`Violation` 带规则 ID、严重级别、JSON 路径，确实能支撑“LLM 按路径修”的设想。
- **算法层可测试**：73 个顶层用例，gate 85.4% / graph 81.4% / repair 85.6% 覆盖率；日常 `go test ./...` 约 1 秒。
- **实验可复现**：`go test -tags eval -run TestAblation` 的输出与 [docs/repair-eval.md](../../docs/repair-eval.md) 完全一致。
- **注释和决策记录质量高**：[.devnote](../../.devnote/README.md) 记录“为什么”，[.debug](../../.debug/README.md) 记录踩坑，这在同类项目里少见。

---

## 必须先处理（不依赖三个语义决策）

| ID | 严重度 | 问题 | 位置 |
|---|---|---|---|
| [CR-021](01-contract-and-api.md#cr-021-默认监听从-127001-变成-0000高风险) | **P0 / 安全** | 工作区把默认监听从 `127.0.0.1` 改成 `0.0.0.0`，但注释仍写只绑本机；API 无鉴权 | [cmd/truss/main.go](../../cmd/truss/main.go#L35) |
| [CR-001](01-contract-and-api.md#cr-001-budget-0-被当作零预算修复成功却返回不可行) | **P0 / 正确性** | `budget: 0` 表示不限预算，但 `Plan.Feasible()` 判成“预算为零”，修复成功后返回 `feasible:false` | [internal/repair/plan.go](../../internal/repair/plan.go#L220-L223) |
| [CR-002](03-runtime.md#cr-002-exec-重启会-panicclose-of-closed-channel) | **P0 / 崩溃** | `Exec` 第一次 `Start` 失败后重试，第二次 `Wait` 会 `close` 已关闭的 `exited` channel，直接 panic | [internal/runtime/exec.go](../../internal/runtime/exec.go#L168-L172) |
| [CR-003](01-contract-and-api.md#cr-003-重复清单--null-清单没有结构化诊断) | **P0 / 契约** | 重复 manifest → 200 + 空 violations；`manifests:[null]` → panic → 500 | [internal/gate/gate.go](../../internal/gate/gate.go#L86-L96) |

这四条都不依赖软依赖/observed 的语义选择，可以先修、先加回归测试。

## 需要语义决策后才能收敛

| ID | 关联决策 | 问题 | 位置 |
|---|---|---|---|
| [CR-004](02-repair-and-gate.md#cr-004-文档说可修复的结构规则repair-实际修不了) | D2 | 文档说 M-008/M-009/M-010/M-011/M-012/M-015 可修复；`repair` 实际只生成图规则/observed 候选 | [docs/manifest.md](../../docs/manifest.md#L125-L141) |
| [CR-005](02-repair-and-gate.md#cr-005-软依赖和-onfailure-的语义没有被执行) | D1 | `hard/soft` 与 `onFailure` 两个事实来源；Gate 全部按 error，`onFailure` 只有校验、没有读取 | [internal/gate/gate.go](../../internal/gate/gate.go#L108-L122) |
| [CR-006](01-contract-and-api.md#cr-006-v1repair-丢掉了-unverified) | D3/D4 | `/v1/check` 有 `unverified`，`/v1/repair` 没有；external 插件修复结果看起来像“全查过了” | [internal/httpapi/repair.go](../../internal/httpapi/repair.go#L24-L34) |
| [CR-012](02-repair-and-gate.md#cr-012-observed-的信任边界没有闭合) | D3 | `observed` 是自述的，Gate 却当作可信证据；G-004/5/6 可被空 `observed` 绕过 | [internal/gate/gate.go](../../internal/gate/gate.go#L124-L132) |

---

## 文档索引

| 文件 | 内容 |
|---|---|
| [00-context.md](00-context.md) | 评审时的项目理解、模块地图、边界与假设（给上个会话对齐用） |
| [01-contract-and-api.md](01-contract-and-api.md) | `/v1/check`、`/v1/repair` 的契约、输入边界、超时/DoS、默认监听安全 |
| [02-repair-and-gate.md](02-repair-and-gate.md) | 结构规则可修复性、软依赖/onFailure、版本规范化、计划契约 |
| [03-runtime.md](03-runtime.md) | `Exec` 生命周期、Health 超时、无界 I/O、External 信任与沙箱 |
| [04-docs-tests-repo.md](04-docs-tests-repo.md) | 文档漂移、实验统计口径、测试缺口、脚本/环境/CI |
| [05-open-decisions.md](05-open-decisions.md) | **三个未决语义决策**的现状、候选方案、影响面（未拍板） |
| [06-evidence.md](06-evidence.md) | 复现命令、探针输出、临时重启测试与 panic 栈 |

---

## 建议的修复顺序

### Round 1：先把“错误结论/崩溃”钉住（不依赖语义）

1. CR-021 确认默认监听；如果不是有意为之，恢复 `127.0.0.1`；
2. CR-001 `budget=0` 语义；
3. CR-002 `Exec` 重启 panic；
4. CR-003 重复/`null` 清单的结构化 4xx；
5. CR-006 `unverified` 透传（字段先加上，语义按 D3/D4 再定）；
6. 补对应回归测试。

### Round 2：语义决策（交给上一个会话）

按 D1 → D2 → D3 的顺序拍板，再决定 CR-004/CR-005/CR-012 的实现方向。
D1 会影响 D2 的代价模型和 G-001 严重度；D3 会影响 CR-006 的输出契约。

### Round 3：运行时加固

CR-007 Health 超时 → CR-008 无界 I/O → CR-011 External 沙箱/环境 → CR-015 health 配置。

### Round 4：API 安全、文档、实验、工程卫生

CR-010 请求超时与 DoS、CR-013 批量诊断归属、CR-017 文档同步、CR-018 实验口径、CR-019 测试、CR-020 仓库卫生。

---

## 给上一个会话的交接方式

建议这个顺序读：

1. 先读本文件的“一句话结论”和两张 P0 表；
2. 需要对齐项目状态时读 [00-context.md](00-context.md)；
3. 再读 [05-open-decisions.md](05-open-decisions.md)，只处理三个未决点；
4. 需要实现细节时按 CR 编号读 01–04；
5. 需要复现时读 06。

可以使用下面的回复模板：

```text
D1: A / B / C（补充：...）
D2: A / B / C（补充：...）
D3: A / B / C / D（补充：...）

CR-001: fix / defer
CR-002: fix / defer
...
```

当前 [05-open-decisions.md](05-open-decisions.md) **不包含已拍板的结论**；里面的“本轮倾向”只是评审建议，不覆盖上一个会话已有的设计。

---

## 复现说明

完整命令和输出见 [06-evidence.md](06-evidence.md)。关键基线：

- `go vet ./...` 通过；`gofmt -l cmd internal` 无输出；
- `go test ./...` 全绿，73 个顶层用例；
- `go test -tags eval -run TestAblation`：190 组、交集 183、纯贪心不可行 7、均值 6.311 / 6.311 / 6.262；
- release 构建 7,383,552 B；
- 覆盖率：gate 85.4%、graph 81.4%、httpapi 76.2%、manifest 64.2%、repair 85.6%、runtime 71.2%，`cmd/truss` 与 `internal/app` 为 0%。

> 行号基于 `5fb673d` + 当前工作区。`cmd/truss/main.go` 有未提交修改，引用前请以实际文件为准。

补充一致性（迁移）：
- CR-009
- CR-014
- CR-016
- CR-022
- CR-023
