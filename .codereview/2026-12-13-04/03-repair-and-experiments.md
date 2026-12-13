# 03 · Repair 搜索与实验口径

> 对应评审：[README.md](README.md) · 版本 `v1.0.9-beta.5` · 基线 `19e0f24`
> 本轮 `cr-repair` 分片跑了常规测试与 `-tags eval` 消融实验，结论与 `docs/repair-eval.md` 一致（见 06-evidence）。

---

## CR-069

**repair 的 400 次迭代硬上限会把合法输入误判成「不可修复」**

- **严重度**：P2
- **位置**：[internal/repair/repair.go:18-22](../../internal/repair/repair.go#L18-L22)、[internal/repair/repair.go:101-123](../../internal/repair/repair.go#L101-L123)、[internal/httpapi/check.go:24-29](../../internal/httpapi/check.go#L24-L29)

### 现象

```go
// maxIterations 是贪心循环的硬上限……取值依据：每次迭代至少消除一条违规，
// 而违规数不会超过「插件数 × 依赖数」，乘以 4 已经足够宽松。
const maxIterations = 400
```

实际上限是**固定 400**，与输入规模无关；注释里「违规数 × 4」的推导没有进入代码。`/v1/check` 与 `/v1/repair` 允许 512 份清单（`maxManifests = 512`），修复循环内的 `for iter := 0; iter < maxIterations; iter++` 到 400 次就退出，且**不设置任何「被截断」标记**：

- `Plan.Ops` 只有 400 条，`Plan.Unresolved` 非空 → `Plan.Feasible() == false`；
- `Plan.BudgetExhausted == false` → 按 `plan.go:211-222` 的注释，调用方会把它理解为「客观上修不掉，加预算也没用」；
- `httpapi/repair.go:100-107` 据此给出 `status = "unverified"`。

`Repair` 不接 `context.Context`（`httpapi/repair.go:85` 直接调用），HTTP 的 60 s `WriteTimeout` 到点时只是关掉连接，后台计算还在跑。

### 影响

- 401 条幻影硬依赖（`budget=0`）时：`ops=400`、`unresolved=1`、`feasible=false`；同样输入 400 条时 `feasible=true`。判定的分界线是「迭代次数」而不是「可不可修」。
- 这是论文主张「预算内自动修复」的反例：输入在接口允许范围内，结论却是错的。
- 单请求实测 37.8 s（401 个候选），没有 ctx 就无法在客户端断开后停下。

### 证据

`cr-repair` 分片探针（`internal/repair/zz_probe_cr_test.go`，已删除）：

```text
1 份清单 401 条幻影硬依赖、budget=0 → ops=400, unresolved=1, feasible=false
400 条 → feasible=true
401 个候选单次 /v1/repair 级别调用耗时 37.8s
```

### 建议

- 上限改为「初始阻塞级违规数 × 4」（并保留一个绝对上限，比如 4096），或在超限时设置 `Plan.Truncated = true`，并在 `repairResponse` 里映射成「可重试/需拆分请求」，不要与「修不掉」「超预算」共用 `unverified`。
- `Repair` 接受 `ctx`，每次迭代检查取消（HTTP handler 把 `r.Context()` 传进来）。
- 补测试：`maxManifests` 量级、每条违规需要两条操作的输入，断言 `Truncated` 语义。

---

## CR-070

**`Optimal` 因 `maxOps` 剪枝返回 `ok=false`，但不标记「没算完」**

- **严重度**：P3（只影响实验对照，不影响运行期；但影响 M9 论文数据）
- **位置**：[internal/repair/search.go:61-120](../../internal/repair/search.go#L61-L120)、[internal/repair/search.go:249-271](../../internal/repair/search.go#L249-L271)、[internal/repair/search_test.go:113-118](../../internal/repair/search_test.go#L113-L118)、[internal/repair/ablation_test.go:78](../../internal/repair/ablation_test.go#L78)

### 现象

`Optimal` 的两个剪枝：

```go
if explored > maxOptimalStates { complete = false; return }   // 状态数超限 → complete=false（正确）
if len(ops) >= maxOps { return }                              // 深度超限 → 直接 return，complete 仍为 true
```

`maxOps` 是调用方给的深度上限（`Compare` 用 8）。当最优解需要 9 条操作时，`Optimal` 返回 `(空结果, false, true)`——调用方无法区分「确实无解」与「深度不够」。后果：

- `search_test.go` 的「贪心可行 ⇒ 穷举也可行」断言在深度不足时会假失败或假通过；
- `Compare` 把 `optimal<0` 统一记为 `-1`；
- `ablation_test.go:78` 把 `optimal<0` 的样本整组丢弃，恰好掩盖「贪心可行、穷举深度不够」的样本。

### 证据

`cr-repair` 分片探针：9 条幻影依赖时 `Repair` 可行 `total=45`；`Optimal(maxOps=8)` → `ok=false, computed=true`；`maxOps=9` → `ok=true, total=45`；`Compare` → `optimal=-1`。

当前 190 组消融样本（每组 2–4 个插件）没有触发，输出仍是 `交集 183/183 最优`，所以**论文现有数字不受影响**；但一旦扩样本或提高缺陷密度，这个口径就会悄悄失效。

### 建议

- `len(ops) >= maxOps` 时同样置 `complete = false`；`Compare` 用 `-2`（或第三个返回值）区分「已证无解」与「没算完」。
- `ablation_test.go` 在 `optimal<0` 时断言三策略也不可行（而不是直接丢样本），否则「183/183」这个数字的样本口径不可复现。
- 补测试：构造一个需要 `maxOps+1` 条操作的最小样本，断言 `computed=false`。

---

## CR-079

**修复计划的口径：`NewPlan` 不算 stage penalty、`pickLookahead` 的第二候选不过滤 forbidden、`Op.Fixes` 恒空**

- **严重度**：P3（第四轮 CR-062 的准确化）
- **位置**：[internal/repair/plan.go:248-257](../../internal/repair/plan.go#L248-L257)、[internal/repair/repair.go:293](../../internal/repair/repair.go#L293)、[internal/repair/plan.go:171-176](../../internal/repair/plan.go#L171-L176)

### 现象与更正

第四轮把 CR-062 描述为「`NewPlan` 不计算 stage penalty，因此计划总价会错」。本轮核实：

- **生产路径没有用 `NewPlan`**：`repairWith` 自己写 `plan.Ops = ops; plan.Total = total`，并在 `repair.go:154`、`pickBest:235`、`pickLookahead:270,297`、`Optimal:search.go:106` 都用 `cfg.Cost.Cost(kind) + stagePenalty(...)` 计价。所以 `Repair`/`Optimal` 返回的计划总价**是对的**，`docs/repair-eval.md` 的 6.311/6.262 不受影响（随机样本不设 stage，惩罚为 0）。
- 问题收窄为 `NewPlan` 这个**导出入口**：它只算 `model.Cost(op.Kind)`，还**覆写**调用方已经算好的 `op.Cost`。`cr-repair` 探针：同一组操作 `Repair` 的 `total=8`，`NewPlan(ops, 6)` 得 `total=5` 且 `Feasible()==true`，而 `Repair(budget=6)` 实际不可行。当前只有测试调用它，所以是「陷阱」而非线上错误。
- `pickLookahead` 的第二候选直接来自 `candidates(mid, cfg.Cost)`，**没有**过 `forbid(..., forbidden)`（对比 `repair.go:107` 的第一层）。`Improve` 用 forbidden 做「禁一条重跑」，第二层就可能把被禁操作重新放回计划。探针：禁用 `drop-hard|c@1.0.0|b||` 后 `repairWith` 的计划仍含该 op。
- `Op.Fixes` 仍无任何写入点（`plan.go:171-176`，`omitempty` 让它永不出现）。ROADMAP §2 已登记为低优先级。

### 建议

- 抽一个 `opCost(ms, op)`，给 `repairWith`/`pickBest`/`pickLookahead`/`Optimal`/`NewPlan` 共用；`NewPlan` 要么接受 `ms`，要么保留非零 `op.Cost` 不覆写。
- `pickLookahead` 增加 `forbidden` 参数，对 `seconds` 走 `forbid`。
- `Op.Fixes`：在 `pickBest` 的 trial 前后取违规差集填充；或在 v1 明确删掉字段并把注释改成「未实现」。

---

## CR-082

**`/v1/repair` 的错误口径与 check 不一致；`CostModel` 零/负值不回落**

- **严重度**：P3
- **位置**：[internal/httpapi/repair.go:85-93](../../internal/httpapi/repair.go#L85-L93)、[internal/httpapi/check.go:94-108](../../internal/httpapi/check.go#L94-L108)、[internal/repair/repair.go:85-87](../../internal/repair/repair.go#L85-L87)、[internal/repair/repair.go:235-238](../../internal/repair/repair.go#L235-L238)

### 现象

1. **端点口径**：同一份 `version: "1.x"` 的清单，`/v1/check` 返回 `200 {ok:false, violations:[M-003 …]}`；`/v1/repair` 返回 `400 {"error":"无法修复: repair: 初始校验失败: gate: 构建依赖图失败: …"}`。规则 ID、路径、级别全丢，前缀叠了四层。
2. **CostModel**：`if cfg.Cost == (CostModel{})` 只处理「整个结构体为零」；部分字段为 0（如只设 `DropHard:5`）时，其它原语代价为 0；`pickBest` 把 `cost<=0` 当 1 打分，`repairWith` 却按 0 入账；负代价会让 `Total` 为负且 `Feasible()` 为真。HTTP 层不暴露 CostModel，所以这是实验/内部 API 的问题。

### 证据

`cr-repair` 分片探针：

```text
version="1.x": check → 200 {"ok":false,…,"M-003"…}
               repair → 400 {"error":"无法修复: repair: 初始校验失败: gate: 构建依赖图失败: …"}
CostModel{DropHard:5} → add-edge cost=0, total=0, feasible=true
CostModel{DropHard:-10} → total=-10, feasible=true（Optimal 同为 -10）
```

### 建议

- `repair` 与 `check` 对齐：结构错误也返回 200 + `violations`（`repairResponse` 已有 `before` 字段，可以直接填），或至少把 gate 的 Violations 一起返回并去掉重复包装。
- `CostModel` 构造时校验非负；`Config.Cost` 的零值回落改成逐字段回落（0 → DefaultCost 对应项）。
- 补测试：部分零值、负值两组。

---

## 已核实无问题

- 预算语义：0/负数 = 不限（HTTP 拒绝负数，内部接受）；正预算不足时 `ops=0`、`unresolved` 非空、`budgetExhausted=true`；`status` 三档（verified / structural_only / unverified）与 README 第 74 行一致。
- `DefaultCost` 5/3/2/1/1 与 `docs/manifest.md` §6 的次序、`TestCostOrdering` 一致。
- `Repair` 不修改输入、确定性（`SortOps`/`dedupOps` 排序稳定）、`Plan` JSON 往返；`vet` clean。
- `Optimal` 的状态去重、`cost >= best` 剪枝、`gate.Check` 错误处理正确；随机对照 192 组在 `maxOps` 足够时未发现「贪心可行而穷举无解」。
- `-tags eval` 消融实验可复现：190 组、交集 183、纯贪心 7 组不可行 / 均值 6.311 / 劣于最优 4；前瞻 0/6.311/4；局部搜索 0/6.262/0，与 `docs/repair-eval.md` §2 逐项一致。
