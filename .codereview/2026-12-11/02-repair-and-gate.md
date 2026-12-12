# 02 · Repair 与 Gate 的语义

本文件覆盖结构规则可修复性、软依赖/`onFailure`、版本规范化、修复计划契约，以及规则表里“文档说做了、代码没做”的缺口。

三个未决语义决策的汇总在 [05-open-decisions.md](05-open-decisions.md)；本文件只记录现状和影响面，不替上一个会话拍板。

---

## CR-004 文档说“可修复”的结构规则，`repair` 实际修不了

- **Severity**：P0（契约）/ 待 D2
- **Status**：已复现
- **Where**：[docs/manifest.md](../../docs/manifest.md#L125-L141)、[internal/repair/repair.go](../../internal/repair/repair.go#L288-L366)

### 现象

文档把 6 条结构规则标成“可修复”：

| 规则 | 文档说法 | 代码实际 |
|---|---|---|
| `M-008` | 是（改声明） | `candidates` 不生成 |
| `M-009` | 是（删除） | `candidates` 不生成 |
| `M-010` | 是（删边） | 碰巧通过 G-001 自环候选删掉 |
| `M-011` | 是（改版本） | 非法 `versionRange` 会让 `graph.Build` 失败，`Repair` 直接返回 error |
| `M-012` | 是（重新分配） | `candidates` 不生成 |
| `M-015` | 是（改版本） | `candidates` 不生成 |

`repair.candidates` 只生成三类候选：

1. G-002/G-003：幻影/版本不匹配；
2. G-001：SCC 内部破环；
3. G-004/G-006：`observed.pluginRefs` / `capabilitiesUsed`。

### 证据

M-008（工具能力不在 `provides`）：

```json
{"feasible": false,
 "plan": {"ops": [], "total": 0,
          "unresolved": ["M-008 能力 \"x.read\" 未在 declared.capabilities.provides 中声明"]},
 "afterViolations": [{"ruleId": "M-008", "...": "..."}]}
```

M-011（非法 `versionRange: "^1.0.0"`）：

```text
POST /v1/repair → 400
{"error":"无法修复: repair: 初始校验失败: gate: 构建依赖图失败: ..."}
```

`/v1/check` 对同一份输入返回 200 + M-011，说明问题不是“没检测到”，而是“repair 无法开始”。

### 为什么不能一律自动修

这几条规则的“正确修法”并不唯一：

- `M-008`：可以把能力加进 `provides`，也可以删掉工具的 `capabilities`；前者是“声明本插件提供该能力”，后者是“改工具契约”。没有语义信息时，两个方向都可能错。
- `M-011` range：`^1.2.0` 到底想表达 `>=1.2.0`，还是“同大版本内的兼容升级”？v1 明确不支持 `^`，猜错会把依赖解析到错误版本。
- `M-015`：`requiresTruss` 是兼容性约束，不是缺陷；静默改版本可能让插件装到不兼容的宿主上。
- `G-005`：静态扫描可能漏掉动态调用，自动删“过度声明”会误伤合法插件（文档 [§7.4](../../docs/manifest.md#L262-L274) 自己写了这一点）。

### 候选方案（未决，详见 D2）

| 方案 | 做法 | 影响 |
|---|---|---|
| **A. 安全归一化 + 收窄文档** | 新增确定性 `Normalize`：M-009 删空串、M-012 删非法 id（让安装器分配）、M-010 删自依赖、M-011 非法 `onFailure` 按 Kind 归一；M-008/M-011 range/M-015 标“需重新生成”；G-005 只给建议 | 代码增量中等；`repair` 保持“图搜索”核心；文档与 API 三态更诚实 |
| **B. 只保留图修复** | 不新增 normalize；文档把所有结构规则改成“否” | 代码最小；但空 `requires`、非法 id 这类无歧义修复也要让 LLM 重生成 |
| **C. 全量结构修复** | 为所有可修复规则新增 `Op`、代价、候选 | 功能最全；代价模型/搜索空间膨胀，且要替作者猜语义 |

如果选 A，建议的边界是：

| 规则 | 处理 | 说明 |
|---|---|---|
| `M-009` | Normalize（免费/cost 0） | 删空串 |
| `M-012` | Normalize（免费/cost 0） | 删除非法 `id`，不生成随机 UUID；`id` 本来可选，安装器分配 |
| `M-010` | Normalize（免费/cost 0） | 删自依赖；不要再让 G-001 以 cost 5 修同一件事 |
| `M-011` `onFailure` | Normalize（按 D1 的 Kind 规则） | 非法值→默认值；不猜 `versionRange` |
| `M-008` | 不自动修 | 标记“需重新生成/人工确认” |
| `M-011` range | 不自动修 | 标记“需重新生成”；只对“合法但装不上”的 G-003 做改版本 |
| `M-015` | 不自动修 | 兼容性约束；单独报“需要更高版本 Truss” |
| `G-005` | 只给 warning/suggestion | 不自动删边 |

### 需要上一个会话回答

1. `repair` 的职责是“只修图结构”，还是“连 manifest 语法/身份字段一起修”？
2. `G-003`（合法但版本不满足）自动改版本，算不算替作者猜语义？如果算，是否也要降为建议？
3. Normalize 是否消耗预算？建议 0（确定性、可枚举），但要确认论文口径。
4. `G-005` 是否永远不自动修？

### 测试

- M-008：`/v1/repair` 返回 `feasible:false` + 明确 reason（如果按 A，则是“需重新生成”而不是“图无解”）；
- M-009/M-012/M-010/非法 `onFailure`：如果按 A，断言 `normalizations` 输出且最终 Gate 通过；
- M-011 非法 range：如果按 B/A，断言不会被静默改成某个版本；
- G-005：断言修复计划里没有 `drop-*`，只出现 warning/suggestion。

---

## CR-005 软依赖和 `onFailure` 的语义没有被执行

- **Severity**：P0（语义）/ 待 D1
- **Status**：已复现
- **Where**：[internal/manifest/manifest.go](../../internal/manifest/manifest.go#L120-L140)、[internal/gate/gate.go](../../internal/gate/gate.go#L98-L122)、[internal/graph/graph.go](../../internal/graph/graph.go#L262-L326)、[internal/graph/graph.go](../../internal/graph/graph.go#L418-L431)

### 现状

数据模型有两个独立维度：

```go
type Dependencies struct {
    Hard []Dependency `json:"hard"`
    Soft []Dependency `json:"soft"`
}

type Dependency struct {
    Name         string `json:"name"`
    VersionRange string `json:"versionRange"`
    OnFailure    string `json:"onFailure"` // abort | degrade | ignore
}
```

但实际只有 `Kind` 被使用：

| 层 | 使用的字段 | 行为 |
|---|---|---|
| Gate G-002/G-003 | 只看边是否存在 | 所有缺失都 `error`，软硬不分 |
| Gate G-001 | `Cycles` 使用全部边 | 纯软环也 `error` |
| 调度 `Layers` | 只看 `Hard` | 软依赖不阻塞启动 |
| Repair 代价 | 只看 `Kind` | drop-hard=5，drop-soft=3 |
| `onFailure` | 只在 `Validate` 校验枚举 | Gate/Repair/Runtime 都不读 |

因此当前允许两种自相矛盾的组合：

- `hard + onFailure:"ignore"`：硬依赖说“没有我不能启动”，`ignore` 说“没有也无所谓”；
- `soft + onFailure:"abort"`：软依赖说“可选”，`abort` 说“缺失就中止安装”。

代码对这两种组合静默忽略 `onFailure`，所以行为完全由 `Kind` 决定。

### 证据

```json
{
  "soft": [{"name":"ghost","versionRange":"1.0.0","onFailure":"ignore"}]
}
```

→ `/v1/check`：

```json
{"ok": false, "unverified": true,
 "violations": [{"ruleId":"G-002","severity":"error",
                 "path":"declared.dependencies.soft", "...": "..."}]}
```

`onFailure:"ignore"` 完全没有影响。纯软环同样会被 G-001 判成阻塞，而 `Layers` 又不会因为软环卡住——同一张图，Gate 和调度给出相反结论。

### 候选方案（未决，详见 D1）

| 方案 | 规则 | 代价 |
|---|---|---|
| **A. `Kind` 权威** | `hard` 必须 `abort`；`soft` 只能 `degrade`/`ignore`；severity 由 Kind 决定（hard error；soft+degrade warning；soft+ignore 不报）；G-001 继续按“图必须无环”处理 | 需要改 spec 和 `onFailure` 允许组合；但 Gate/调度/代价模型全部对齐 |
| B. `onFailure` 权威 | `abort`=error、`degrade`=warning、`ignore`=不报；Kind 只影响调度 | 需要改 `Layers`、代价模型、Gate；`hard+ignore` 仍需要额外规则处理 |
| C. 合并字段 | 删掉 `hard`/`soft`，只保留 `onFailure` | 最干净，但 manifest/API/文档迁移大 |

如果选 A，建议明确以下子规则：

- `soft + degrade`：warning（可以装，但功能会降级）；
- `soft + ignore`：不报违规（作者显式接受缺失）；
- `soft` 环：仍按 G-001 error（环是图的结构不变式，不是“可选缺失”）；如果希望软环只 warning，需要单独决定；
- `hard` 与 `onFailure` 不一致：新增 `M-016` 一致性规则；可以 Normalize 成 `abort`/`degrade`，也可以直接拒绝；
- `OpDropSoft` 在 A 下仍用于破软环；不会变成死代码。

### 需要上一个会话回答

1. `hard` 的定义是“启动前必须存在”还是“安装必须成功”？
2. `soft + ignore` 应该完全不报，还是保留 warning 以便观测？
3. 软环是 error 还是 warning？
4. `onFailure` 是运行期策略、安装策略，还是两者都是？

### 测试

- hard + ignore / soft + abort：按最终规则返回 M-016 或归一化；
- soft + degrade 缺依赖：warning，不阻塞；
- soft + ignore 缺依赖：无违规；
- 纯软环：按最终规则 error/warning；
- `Layers` 对软边的行为与 Gate 的严重度一致（不能 Gate 说不可装、调度说不用等）。

---

## CR-012 `observed` 的信任边界没有闭合

- **Severity**：P1（安全 / 证据可信度）/ 待 D3
- **Status**：代码阅读 + 探针
- **Where**：[internal/gate/gate.go](../../internal/gate/gate.go#L124-L132)、[docs/manifest.md](../../docs/manifest.md#L143-L155)、[docs/manifest.md](../../docs/manifest.md#L276-L287)、[internal/repair/repair.go](../../internal/repair/repair.go#L334-L363)

### 现象

`observed` 在 manifest 里，由生成方/构建工具提供；Gate 直接信任它：

```go
for _, m := range ms {
    obs := m.Observed
    if obs == nil {
        res.Unverified = true
        continue
    }
    res.Violations = append(res.Violations, checkObserved(m)...)
}
```

但当前没有 `truss build`，安装侧也没有校验 `observed` 的来源或 `artifact.sha256`。结果是：

- `observed` 可以由 manifest 自己声明；
- `observed.pluginRefs` / `capabilitiesUsed` 留空，就能让 G-004/G-006 看不到隐藏依赖；
- Repair 会基于这些数组生成加边/加能力操作（[repair.go](../../internal/repair/repair.go#L334-L363)）；
- 对 External 插件，`observed == nil` 会被诚实标成 `unverified`；对 Native 插件，自述的 `observed != nil` 反而被当成“已观测”，两者不对称。

### 证据

External 插件（无 `observed`）：

```text
/v1/check  → {"ok": true, "unverified": true, "violations": []}
/v1/repair → {"feasible": true, "plan": {...}}   // 但没有 unverified
```

详见 [06-evidence.md](06-evidence.md#65-cr-006external-无-observed)。

### 建议

见 [05-open-decisions.md](05-open-decisions.md#d3-observed-的信任等级) 的 D3。最小方向：

- 内部 `TrustObserved` 默认 false；false 时 G-004/5/6 只给 warning/suggestion，`unverified=true`；
- Repair 不基于不可信 `observed` 自动改清单；
- `/v1/repair` 必须透传 `unverified`（CR-006）；
- 长期只有 host-controlled `truss build` 的产物才可信。

> CR-011 讲的是 External 子进程的 OS 级沙箱/环境隔离；CR-012 讲的是 `observed` 这份“证据”是否可信，两者不要混为一谈。

### 测试

- manifest 自带 `observed` 但 `TrustObserved=false`：G-004/G-006 只 warning，`unverified:true`；
- `TrustObserved=true`：恢复当前阻塞行为；
- `TrustObserved=false` 时 Repair 不生成基于 observed 的 op。

---

## CR-009 版本规范化在 graph 和 repair 之间不一致

- **Severity**：P1（正确性 / 静默失败）
- **Status**：代码阅读 + 可推导
- **Where**：[internal/manifest/version.go](../../internal/manifest/version.go#L57-L77)、[internal/graph/graph.go](../../internal/graph/graph.go#L104-L115)、[internal/repair/repair.go](../../internal/repair/repair.go#L447-L458)、[internal/repair/repair.go](../../internal/repair/repair.go#L369-L373)

### 现象

`strconv.Atoi` 接受前导 `+`，所以：

```go
ParseVersion("+1.2.3") // 返回 Version{1,2,3}, nil
```

`ParseVersion` 还会 `TrimSpace` 外层空白，所以 `" 1.2.3"` 也合法。

但两个包生成节点 ID 的方式不同：

- `graph.Build` 用 `ParseVersion` 后的 `v.String()`（canonical）：`a@1.2.3`；
- `repair.nodeIDOf` 用原始字符串：`a@+1.2.3` 或 `a@ 1.2.3`。

`repair.findByID` 拿 `a@1.2.3` 去匹配 `a@+1.2.3` 找不到，`applyOp` 直接 `return`（静默 no-op）。结果是：

- 这份 manifest 在 `/v1/check` 里看起来通过（`+1.2.3` 是合法三段版本）；
- 到 `/v1/repair` 时，任何针对它的候选都应用不上，可能被误判为“修不掉”；
- `graph.Build` 的重复检测用 canonical ID，所以 `1.2.3` 和 `+1.2.3` 会被判重复，但 `manifest.Validate` 不会报。

外层空白同理。

### 建议

- `ParseVersion` 只接受严格的三段十进制数字：拒绝前导 `+`，拒绝外层空白（或先规范化再校验，但必须统一）；
- 提供唯一的 `manifest.NodeID(name, version)` / `ParseNodeID` 辅助函数，graph 和 repair 都调用它；
- `applyOp` 找不到节点时返回 error，不要静默 `return`；
- `repair` 的状态 key、candidate Plugin/Target 统一使用 canonical ID。

### 测试

- `ParseVersion("+1.2.3")` 应报错；
- `ParseVersion(" 1.2.3 ")` 的行为要明确（建议报错或 trim 后统一）；
- 带 `+` 版本的 manifest 在 `/v1/check` 和 `/v1/repair` 中行为一致，不能“check 通过、repair 找不到节点”；
- `findByID`/`applyOp` 找不到节点时返回错误，而不是静默无操作。

---

## CR-014 修复计划契约有空洞

- **Severity**：P2（计划可解释性）
- **Status**：代码阅读
- **Where**：[internal/repair/plan.go](../../internal/repair/plan.go#L142-L172)、[internal/repair/repair.go](../../internal/repair/repair.go#L380-L383)、[internal/repair/repair.go](../../internal/repair/repair.go#L95)、[internal/repair/repair.go](../../internal/repair/repair.go#L259)

### 1. `Op.Fixes` 永远为空

[Op.Fixes](../../internal/repair/plan.go#L167-L171) 的注释是“记录这条操作能消除的违规”，但 `candidates`、`applyOp`、`pickBest` 都没有给它赋值；`grep` 不到 `Fixes:` 或 `.Fixes` 的使用。

后果：API 里的 `plan.ops[].fixes` 永远不会出现；调用方无法知道“这条操作修的是哪条违规”，只能靠 `unresolved` 反推。

**建议**：要么在生成/应用候选时填上 `Fixes`（例如 `G-002 a@1.0.0->ghost`），要么删掉字段并改注释，不要留下空契约。

### 2. `OpChangeVersion` 不带 hard/soft 信息

`Op` 没有 `Kind` 字段；[applyOp](../../internal/repair/repair.go#L380-L383) 对 `OpChangeVersion` 是：

```go
if !changeRange(m.Declared.Dependencies.Hard, op.Target, op.To) {
    changeRange(m.Declared.Dependencies.Soft, op.Target, op.To)
}
```

如果同一个插件同时在 hard 和 soft 里声明了同名依赖，候选可能想改 soft，却先把 hard 改了（或者 hard 已经是目标值，`changeRange` 返回 true，soft 永远不被修改）。

**建议**：`Op` 增加 `DepKind`（hard/soft），`applyOp` 精确匹配；或者把 `OpChangeVersion` 的 `Plugin/Target` 换成 `(fromID, toID, depKind)`。

### 3. `Improve` 的 forbidden 在 lookahead 第二步失效

[repairWith](../../internal/repair/repair.go#L95) 对 `candidates` 做了 `forbid`，但 [pickLookahead](../../internal/repair/repair.go#L259) 内部调用 `candidates(mid, cfg.Cost)` 没有应用 `forbidden`。

后果：局部搜索想验证“不用某条操作能不能修得更好”时，被禁的操作仍可能作为两步解的第二出现；虽然只在总代价更低时接受，但“ban”不是绝对的，实验解释会失真。

**建议**：把 `forbidden` 传进 `pickLookahead`，对第一步和第二步都过滤；或者让 `candidates` 接受一个 `filter`。

### 4. `applyOp` 对找不到的节点静默返回

与 CR-009 同根：`findByID` 返回 nil 时直接 `return`，调用方无法知道操作没生效。建议返回 error，并在 `Repair` 中把它转成内部错误（不应发生）或明确诊断。

### 测试

- `plan.ops[].fixes` 非空且能对应到违规；
- hard/soft 同名依赖的 `change-version` 只改目标那一条；
- 被 `Improve` 禁用的操作不出现在最终计划里（包括两步解的第二步）；
- 找不到节点时 `applyOp` 返回错误。

---

## CR-016 M-007 的“合法 JSON Schema”名不副实

- **Severity**：P2（规则精度）
- **Status**：代码阅读
- **Where**：[internal/manifest/manifest.go](../../internal/manifest/manifest.go#L353-L360)、[internal/manifest/manifest.go](../../internal/manifest/manifest.go#L472-L487)、[docs/manifest.md](../../docs/manifest.md#L133)

### 现象

文档 M-007 要求“每个工具的 `inputSchema` / `outputSchema` 必须是合法 JSON Schema”，但实现只检查：

```go
var obj map[string]any
if err := json.Unmarshal(raw, &obj); err != nil { return false }
_, ok := obj["type"]
return ok
```

这会：

- 拒绝合法的 `{}`（JSON Schema 允许空对象，表示任意值）；
- 拒绝合法的 boolean schema（`true` / `false`）；
- 接受 `{"type": null}`、`{"type": 123}` 这类并非合法 schema 的值（只要 key 存在）。

代码注释说“浅校验”，但文档说“合法”；两者需要对齐。

### 建议

- 二选一：
  - 放宽到“合法 JSON 对象/boolean”并把文档改成“v1 只做浅校验”；
  - 或明确 v1 只接受带 `type` 的 object schema，文档写清楚这是子集，不要用“合法 JSON Schema”这种强表述；
- 如果接受 `{}`，要确认下游（未来 runtime/工具调用）不会假设 `type` 一定存在；
- 输出 schema 可选时，允许缺省而不是报错。

### 测试

- `{}`、`true`、`false`、`{"type":"object"}`、`{"type":null}` 各一组；
- 缺 `outputSchema` 的工具是否允许，要明确。

---

## 规则表其他实现缺口（规格/代码对齐）

这些不单独开 CR，但在 D2/D3 拍板时要一起看：

| 语义 | 文档说法 | 代码现状 |
|---|---|---|
| 依赖 `id` 强约束 | [§4.1.1](../../docs/manifest.md#L143-L155) 说 `id` 可选，依赖同时给了就必须匹配 | `Dependency` 结构里没有 `id` 字段，完全没实现 |
| `requiresTruss` | 最低框架版本 | 只校验三段版本号，不比较宿主版本 |
| `publisher` 比较 | 大小写不敏感，统一小写 | 只做正则校验，没有 normalize/compare |
| `observed` 证据 | `artifact.sha256` 由构建期写入、可信 | 没有格式校验，没有与真实产物比对 |
| `health` | `type` 支持 call/tcp/none | M-005 不校验；Runtime 只认 HTTP `/health`（见 [03-runtime.md](03-runtime.md#cr-015-healthtypetool-被忽略)） |
| `provides` | 能力声明 | 不校验空串/重复；`tools[].capabilities` 只检查 ⊆ provides |
| 依赖列表 | 硬/软各一组 | 不检查同名依赖重复、不检查 hard/soft 同名冲突 |
| `M-011` | 只管 `versionRange` 语法 | 同时用于 `onFailure` 枚举错误，规则 ID 语义不纯 |
| `G-005` | 可修复（删边） | 是 warning，`blockingViolations` 不修；且自动删有误伤风险 |

这些字段要么补实现，要么在 v1 spec 里标成“保留/未实现”，不要让文档和代码各说一套。
