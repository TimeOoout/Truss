# 05 · 待上个会话拍板的语义决策

> **重要**：本文件不是决策记录，也没有替上一会话做决定。
> 本轮（B）按用户要求把三块语义“先保留”。这里只整理现状、候选方案、影响面，供上一会话继续。
> 如果上一会话已经形成方向，**以那边为准**；下面的“本轮倾向”只是评审建议。

---

## 决策总览

| ID | 决策 | 当前状态 | 主要影响 |
|---|---|---|---|
| D1 | 软依赖与 `onFailure` 的权威来源 | 未决，代码保持现状 | Gate G-001/G-002/G-003、Repair 代价、Layers |
| D2 | 结构规则的“可修复”边界 | 未决，上一会话已有部分想法 | 文档规则表、`repair.candidates`、API 输出 |
| D3 | `observed` 的信任等级 | 未决，上一会话已有部分想法 | Gate G-004/5/6、Repair、产品安全边界 |
| D4 | `/v1/repair` 的“可行/已验证”输出契约 | 未决，依赖 D1–D3 | `feasible`、`unverified`、`status`、UI |

相关 CR：

- D1 → [CR-005](02-repair-and-gate.md#cr-005-软依赖和-onfailure-的语义没有被执行)
- D2 → [CR-004](02-repair-and-gate.md#cr-004-文档说可修复的结构规则repair-实际修不了)
- D3 → [CR-012](02-repair-and-gate.md#cr-012-observed-的信任边界没有闭合)、[CR-006](01-contract-and-api.md#cr-006-v1repair-丢掉了-unverified)
- D4 → CR-006、CR-001、CR-004

---

## D1 软依赖与 `onFailure` 的权威来源

### 代码事实

- `hard` / `soft` 字段存在，`OnFailure` 字段也存在；
- Gate 的 G-002/G-003 不区分 `Kind`，全部 `error`；
- G-001 用全部边做 SCC，软环也 `error`；
- 调度 `Layers` 只把 `hard` 当顺序约束；
- Repair 代价按 `Kind`：drop-hard=5，drop-soft=3；
- `onFailure` 只在 `manifest.Validate` 校验枚举，Gate/Repair/Runtime 都没读。

### 为什么必须决定

因为现在允许自相矛盾的组合：

- `hard + ignore`：硬依赖说“没有我不能启动”，ignore 说“没有也无所谓”；
- `soft + abort`：软依赖说“可选”，abort 说“缺失就中止安装”。

代码静默忽略 `onFailure`，所以“声明了什么”和“实际怎么处理”不一致。LLM 会按文档生成这些组合，Gate 却只看 `Kind`。

### 候选方案

#### A. `Kind` 权威（本轮倾向，仅参考）

- `hard` 只能 `onFailure: abort`；
- `soft` 只能 `degrade` / `ignore`；
- Gate severity 由 `Kind` 决定：
  - hard 缺失 → `error`；
  - soft+degrade → `warning`；
  - soft+ignore → 不报违规；
- G-001 仍按图结构 error（软环也 error）；
- 新增 `M-016` 一致性规则；可 Normalize 成默认值，或直接拒绝；
- `OpDropSoft` 仍用于破软环。

**优点**：与调度/代价模型一致，代码最少，文档最简单。
**代价**：丢掉了 `soft+abort` 的表达力（那种情况应写成 hard）；需要改 spec。

#### B. `onFailure` 权威

- `abort`=error、`degrade`=warning、`ignore`=不报；
- `Kind` 只影响调度；
- `Layers` 仍只看 hard，但 Gate 的 severity 按 `onFailure`；
- `hard+ignore` 需要额外处理（要么禁止，要么按 ignore 但调度仍等待，语义很怪）。

**优点**：表达力强，显式支持 soft+abort。
**代价**：Gate/Repair/调度三套判断；`hard+ignore` 仍然矛盾；代价模型要按“有效严重性”而不是 Kind。

#### C. 合并成单一字段

- 删除 `hard`/`soft`，只保留 `dependencies` + `onFailure`；
- `abort` = 硬，`degrade`/`ignore` = 软；
- 调度、Gate、Repair 都从 `onFailure` 派生。

**优点**：数据模型最干净，没有两个事实来源。
**代价**：manifest/API/文档迁移大，现有测试/样本全部要改；不适合当前阶段。

### 需要上一会话回答

1. `hard` 的定义是“启动前必须存在”，还是“安装必须成功”？
2. `soft+ignore` 应该完全不报，还是保留 warning 以便观测？
3. 软环是 error 还是 warning？
4. `onFailure` 是运行期策略、安装策略，还是两者都是？
5. 是否接受新增 `M-016`（Kind 与 OnFailure 一致性）？

### 影响面

- [internal/manifest/manifest.go](../../internal/manifest/manifest.go#L120-L140)、[internal/manifest/manifest.go](../../internal/manifest/manifest.go#L391-L396)（校验/一致性规则）
- [internal/gate/gate.go](../../internal/gate/gate.go#L98-L122)（G-001/G-002/G-003 severity）
- [internal/graph/graph.go](../../internal/graph/graph.go#L262-L326)（Layers；如果 B/C 改变软边语义）
- [internal/repair/repair.go](../../internal/repair/repair.go#L299-L330)（drop-hard/drop-soft 代价）
- [docs/manifest.md](../../docs/manifest.md#L125-L166)（规则表）
- 测试：soft/hard × abort/degrade/ignore 的矩阵

---

## D2 结构规则的“可修复”边界

### 代码事实

[docs/manifest.md](../../docs/manifest.md#L125-L141) 把 M-008/M-009/M-010/M-011/M-012/M-015 标成“可修复”；

[repair.candidates](../../internal/repair/repair.go#L288-L366) 只生成：

1. G-002/G-003 幻影/版本不匹配；
2. G-001 破环；
3. G-004/G-006 observed 欠声明/能力。

M-008 实测 `feasible:false` + unresolved；M-011 非法 range 在建图阶段就失败，`/v1/repair` 返回 400。

### 关键分类

| 规则 | 安全自动修？ | 原因 |
|---|---|---|
| M-009 空 requires | ✅ | 删空串无歧义 |
| M-012 非法 id | ✅ | id 可选；删除后由安装器分配 |
| M-011 非法 onFailure | ✅（配合 D1） | 按 Kind 归一到 abort/degrade |
| M-010 自依赖 | ✅ | 自依赖无语义，删边即可 |
| M-008 工具能力不在 provides | ❌ | 加 provides / 删工具能力都在改契约，方向不唯一 |
| M-011 非法 versionRange | ❌ | `^1.2.0` 的意图不确定；不要猜 |
| M-015 非法 requiresTruss | ❌ | 兼容性约束，不是缺陷；静默改版本危险 |
| G-005 过度声明 | ❌ | 静态扫描会漏动态调用；自动删边会误伤 |

### 候选方案

#### A. 安全归一化 + 收窄文档（本轮倾向，仅参考）

新增一个确定性 `Normalize` 阶段：

- M-009：删空串；
- M-012：删非法 id（不生成随机 UUID）；
- M-010：删自依赖；
- M-011 onFailure / M-016：按 D1 归一；
- 费用：0（确定性、可枚举，不进入图搜索预算）；
- M-008 / M-011 range / M-015：标“需重新生成/人工”；
- G-005：只给建议，不自动删；
- API 输出区分 `normalized` / `repairable` / `rejected`。

#### B. 只保留图修复

- 不新增 Normalize；
- 文档把所有结构规则改成“否”；
- 优点：代码最小；
- 缺点：空 requires、非法 id 这类无歧义问题也要 LLM 重生成。

#### C. 全量结构修复

- 为所有可修复规则新增 `Op`、代价、候选；
- 优点：功能最全；
- 缺点：代价模型/搜索空间膨胀；M-008 等规则要替作者猜语义；论文口径会变复杂。

### 需要上一会话回答

1. `repair` 的职责是“只修图结构”，还是“连 manifest 语法/身份字段一起修”？
2. Normalize 是否消耗预算？本轮倾向 0，但要确认论文口径。
3. `G-003`（合法但版本不满足）自动改版本，算不算替作者猜语义？
4. `G-005` 是否永远不自动修？
5. M-012 是删 id，还是生成新 UUIDv7？

### 影响面

- 新增 `Normalize` 的位置：`internal/repair` 还是 `internal/manifest`；
- `Plan` 增加 `normalizations` 或 `structuralFixes`；
- `/v1/repair` 增加 `status`；
- 文档规则表的“可修复”列；
- eval 样本和论文的“修复率”口径（Normalize 算不算修复？）。

---

## D3 `observed` 的信任等级

### 代码事实

- `Observed` 在 manifest 里，由生成方/构建工具提供；
- Gate 的 G-004/5/6 直接信任它；
- `observed == nil` 时 Gate 标 `unverified`；
- `observed != nil` 时默认当作“真”；
- `truss build` 不存在；
- 安装侧没有校验 `observed` 的来源或 `artifact.sha256`；
- Repair 会基于 `observed.pluginRefs` / `capabilitiesUsed` 生成加边/加能力操作。

### 当前信任链

```text
agent/LLM ── manifest（含 observed）──▶ Gate ── G-004/5/6 ──▶ 阻塞/修复
```

但真正的可信链应该是：

```text
host-controlled build ── observed + artifact hash ──▶ host store
agent ── manifest（不含可信 observed）──▶ Gate（只读 host store）
```

### 风险

1. **绕过**：`observed.pluginRefs` / `capabilitiesUsed` 留空，G-004/G-006 就看不到隐藏依赖；
2. **反向驱动修复**：不可信的 observed 直接驱动 `repair` 改清单；
3. **过度承诺**：外部插件没有 observed 时 Gate 很诚实，但自述 observed 反而被当成证据；这是不对称的。

### 候选方案

#### A. 默认 advisory，实验态可信（本轮倾向，仅参考）

- 增加内部 `TrustObserved`（默认 false），不暴露为 HTTP 参数；
- false：G-004/5/6 只给 warning/suggestion，`unverified=true`；Repair 不基于 observed 改清单；
- true：eval / 受控构建使用，保留当前的阻塞行为；
- 长期：只有 host-controlled `truss build` 的产物才把 `TrustObserved` 置 true（或写入 host store）；
- `/v1/repair` 必须透传 `unverified`。

#### B. 保持现状，限定范围

- 继续按 error 阻塞；
- 文档声明“只接受可信构建产物”；
- 等 `truss build` 再补证明。

**问题**：当前没有构建证明，产品路径有信任洞；论文可以说“实验环境假设可信”，但代码默认值不能假装。

#### C. 先做构建证明

- 实现 `truss build` 的回执/哈希校验；
- 只有验证通过才信任 observed，否则不启用 G-004/5/6；
- 最严谨，但推迟功能。

#### D. 把 observed 移出 manifest

- 变成宿主侧证据库，按 artifact hash 关联；
- manifest 不再携带 observed；
- 信任模型最干净，但推翻“同一个文件保证配对”的 spec 论证，格式变更大。

### 需要上一会话回答

1. manifest 是否**永远**视为不可信输入？
2. `truss build` 是否是唯一可信的 observed 生产者？
3. 不可信 observed 仍然显示 warning，还是完全跳过？
4. Repair 是否允许基于不可信 observed 生成“建议”但不自动应用？
5. 如何标记“可信”？内部 flag、host store，还是签名回执？

### 影响面

- [internal/gate/gate.go](../../internal/gate/gate.go#L124-L132)（G-004/5/6 severity/skip）
- [internal/repair/repair.go](../../internal/repair/repair.go#L334-L363)（observed 候选）
- [internal/httpapi/check.go](../../internal/httpapi/check.go)、[internal/httpapi/repair.go](../../internal/httpapi/repair.go)（`unverified`）
- 文档 [§7](../../docs/manifest.md#L212-L287) 的“observed 由构建工具产生”
- eval / 论文的“可信 observed”假设

---

## D4 `/v1/repair` 的“可行/已验证”输出契约

这一项依赖 D1–D3，但需要提前想清楚，否则 CR-006 改完仍然会语义混乱。

### 现状

- `feasible` = `Unresolved` 为空且 `Total <= Budget`；
- 它只代表“结构上没有阻塞违规”，不代表插件能启动；
- 没有 `unverified`；
- 没有区分“计划内操作”和“归一化操作”；
- 没有区分“结构验证”和“运行期验证”。

### 候选字段（仅讨论，不决定）

```json
{
  "status": "clean | normalized | repairable | rejected",
  "structurallyFeasible": true,
  "unverified": true,
  "verification": "structural_only | runtime | none",
  "normalizations": [],
  "plan": { ... }
}
```

### 需要上一会话回答

1. `feasible` 保留还是改名/拆分？
2. `unverified` 放在顶层还是 plan 里？
3. Normalize 的操作算不算 `plan.ops`？
4. 运行期验证未接入时，`verification` 固定 `structural_only` 是否可接受？
5. API 兼容性：现有调用方只认 `feasible`，是否需要保留兼容字段？

---

## 映射：决策 → CR → 代码

| 决策 | CR | 主要文件 |
|---|---|---|
| D1 | CR-005 | `manifest.go`、`gate.go`、`graph.go`、`repair.go`、`docs/manifest.md` |
| D2 | CR-004、CR-014（部分） | `repair.go`、`plan.go`、`docs/manifest.md`、`httpapi/repair.go` |
| D3 | CR-012、CR-006 | `gate.go`、`repair.go`、`httpapi/*`、`docs/manifest.md` |
| D4 | CR-006、CR-001、CR-004 | `plan.go`、`httpapi/repair.go`、`web/index.html` |

---

## 如果上一会话暂时不想做决策

即使 D1–D3 都保持现状，以下修复仍然可以独立进行，不会把语义定死：

- CR-021 默认监听；
- CR-001 `budget=0`；
- CR-002 重启 panic；
- CR-003 重复/`null` 输入；
- CR-006 先把 `unverified` 字段透传（字段语义后续再定）；
- CR-007 Health 超时；
- CR-008 无界 I/O；
- CR-009 版本 canonical 化；
- CR-010 HTTP 超时；
- CR-013 诊断归属；
- CR-017 文档数量/目录等事实性错误。

建议上一会话先判断：哪些是“事实错误”（可直接修），哪些是“语义选择”（必须先拍板）。不要用实现细节倒推语义。
