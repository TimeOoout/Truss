# 01 · HTTP 契约与 API 边界

本文件只记录 `/v1/check`、`/v1/repair` 及本地 HTTP 服务的问题。
语义类问题（软依赖、结构规则可修复性、observed 信任）在 [02-repair-and-gate.md](02-repair-and-gate.md) 和 [05-open-decisions.md](05-open-decisions.md)。

---

## CR-001 `budget: 0` 被当作零预算，修复成功却返回不可行

- **Severity**：P0（正确性 / API 契约）
- **Status**：已复现
- **Where**：[internal/repair/plan.go](../../internal/repair/plan.go#L220-L223)、[internal/repair/repair.go](../../internal/repair/repair.go#L83)、[internal/httpapi/repair.go](../../internal/httpapi/repair.go#L11-L18)

### 现象

`/v1/repair` 的请求体注释写的是：`budget` 为 0 或不传 = 不限制预算。但 `Plan.Feasible()` 的实现是：

```go
func (p Plan) Feasible() bool {
    return len(p.Unresolved) == 0 && p.Total <= p.Budget
}
```

`repairWith` 把 `cfg.Budget` 原样写进 `Plan.Budget`，所以 0 就变成“预算为零”，任何非空修复都会判为不可行。

### 证据

请求：一条硬依赖指向不存在的 `ghost`，不传 `budget`：

```json
{"feasible": false,
 "plan": {"ops": [{"kind": "drop-hard", "plugin": "a@1.0.0", "target": "ghost", "cost": 5}],
          "budget": 0, "total": 5},
 "beforeViolations": [{"ruleId": "G-002", "...": "..."}],
 "afterViolations": []}
```

操作已经执行、`afterViolations` 已清零，但 `feasible:false`。同时 [Improve](../../internal/repair/search.go#L197-L199) 会因为 `!best.Plan.Feasible()` 直接跳过局部搜索，等于“不限预算”模式下局部搜索永远不生效。

### 建议

- 把“不限预算”变成单一事实来源：
  - 方案一：`Feasible()` 在 `Budget <= 0` 时只检查 `Unresolved`；
  - 方案二：`Repair` 在入口把 `Budget == 0` 归一化成 `math.MaxInt`，再写入 `Plan`；
  - 方案三：把 `Budget` 改成指针/`Unlimited` 字段，彻底区分“零预算”和“不限”。
- 无论选哪种，**只允许一个地方解释 0**，不要在 API 注释、`Config` 注释、`Plan` 实现里各写一套。
- 如果 `Plan.Feasible` 的语义要改成“结构可行”，见 CR-006 与 D4。

### 测试

- `budget` 省略 + 非空修复 → `feasible:true`，`total > 0`；
- `budget=0` + 非空修复 → 同上；
- `budget=1` + 只够一个 `add-edge` → 可行；不够 `drop-hard` → 不可行 + `budgetExhausted`；
- 对 `Improve` 在 `Budget=0` 下断言局部搜索确实运行（可用一个需要局部搜索才能降到最优的固定样本）。

---

## CR-003 重复清单 / `null` 清单没有结构化诊断

- **Severity**：P0（输入契约 / 可诊断性）
- **Status**：已复现
- **Where**：[internal/graph/graph.go](../../internal/graph/graph.go#L104-L111)、[internal/gate/gate.go](../../internal/gate/gate.go#L86-L96)、[internal/httpapi/check.go](../../internal/httpapi/check.go#L66-L77)、[internal/httpapi/router.go](../../internal/httpapi/router.go#L62-L73)

### 现象 A：同名同版本重复

[graph.Build](../../internal/graph/graph.go#L104-L111) 对重复节点返回 error；[gate.Check](../../internal/gate/gate.go#L86-L96) 把 error 原样返回；[handleCheck](../../internal/httpapi/check.go#L66-L77) 只写 `OK:false`，`Violations` 用结构规则的结果（重复不在结构规则里）。实测：

```json
{"ok": false, "unverified": false, "violations": []}
```

调用方/LLM 拿到 `ok:false` 却没有任何可操作信息。`/v1/repair` 则返回 400 的原始字符串：

```json
{"error": "无法修复: repair: 初始校验失败: gate: 构建依赖图失败: ... 重复出现"}
```

### 现象 B：`manifests:[null]`

[gate.Check](../../internal/gate/gate.go#L86-L88) 直接对 `m` 调用 `Validate()`，nil 指针 panic；[recoverMiddleware](../../internal/httpapi/router.go#L62-L73) 兜住后返回 500：

```json
{"error": "internal error"}
```

客户端输入错误不应该以 500 呈现，也不应该只留下日志。

### 建议

- 新增一条结构规则 `M-016`（或等价规则）：
  - 同一批清单内 `name@version` 重复；
  - `manifests` 中出现 `null`；
  - 建议同时覆盖：同一清单内重复依赖名、空 manifest。
- `gate.Check` 对 nil 元素做防御：要么跳过并记一条 `M-016`，要么让 handler 在解码后直接 400。
- `handleCheck` 不应把 `gate.Check` 的 error 变成“200 + 空 violations”；至少把 error 转成一条带 `ruleId`/`path` 的 Violation，或返回 400 的结构化错误。
- 批量诊断的归属问题见 CR-013。

### 测试

- 两份完全相同的 manifest → `ok:false`，至少一条可读的重复诊断；
- `{"manifests":[null]}` → 400（不是 500）；
- `{"manifests":[]}` 仍然合法（空集合没有违规）；
- `/v1/repair` 对上述输入返回一致的结构化错误。

---

## CR-006 `/v1/repair` 丢掉了 `unverified`

- **Severity**：P0（诚实性 / 契约）
- **Status**：已复现
- **Where**：[internal/gate/gate.go](../../internal/gate/gate.go#L45-L49)、[internal/repair/repair.go](../../internal/repair/repair.go#L34-L47)、[internal/httpapi/repair.go](../../internal/httpapi/repair.go#L24-L34)

### 现象

`gate.Result` 有 `Unverified` 字段，`/v1/check` 会输出；但 `repair.Result` 只保留 `Before`/`After` 两个 Violation 切片，`repairResponse` 也没有对应字段。

实测一个 external 插件（没有 `observed`）：

```text
POST /v1/check
→ {"ok": true, "unverified": true, "violations": []}

POST /v1/repair
→ {"feasible": true, "plan": {"ops": [], "budget": 0, "total": 0}, ...}
```

`/v1/repair` 看起来像“所有检查都通过了”，但实际上 G-004/G-005/G-006 根本没执行。这个项目在 [docs/manifest.md](../../docs/manifest.md#L276-L287) 里明确写了“如实标注这几条查不了，好过假装查过”，API 层应该一致。

### 建议

- `repair.Result` 增加 `Unverified bool`；
- `repairResponse` 增加 `unverified`，与 `/v1/check` 同名同义；
- 如果采用 D4 的输出契约，再加 `verification` 字段（`structural_only` / `runtime` / `unverified`）；
- 不要用 `feasible:true` 单独表达“可以装了”；至少让调用方能看出“这次修复只做了结构检查”。

### 测试

- external + 无 observed：`/v1/repair` 的 `unverified` 必须为 `true`；
- native + 有 observed（在可信模式下）：`unverified:false`；
- 混合一批插件（部分有 observed、部分没有）：`unverified:true`。

> 该问题的最终字段名取决于 D3/D4；但“不能丢信息”不依赖任何语义决策。

---

## CR-013 批量诊断缺少清单归属

- **Severity**：P1（可诊断性 / LLM 闭环）
- **Status**：代码阅读
- **Where**：[internal/manifest/manifest.go](../../internal/manifest/manifest.go#L242-L247)、[internal/gate/gate.go](../../internal/gate/gate.go#L86-L88)

### 现象

`Violation` 只有 `ruleId`、`severity`、`path`、`message`，没有“这是哪份 manifest”的字段。`gate.Check` 对一批清单逐份调用 `m.Validate()` 后直接合并。

如果同批次有两份清单都违反 M-002：

```json
[
  {"ruleId":"M-002","severity":"error","path":"declared.name","message":"名字必须非空..."},
  {"ruleId":"M-002","severity":"error","path":"declared.name","message":"名字必须非空..."}
]
```

两条完全相同，调用方无法知道该改哪一份。G 规则的消息里通常带 `a@1.0.0`，所以问题主要在 M 规则。

### 建议

- 给 `Violation` 增加 `manifest` 字段（`name@version`，无法解析时用索引）；
- 或者统一在 `path` 前加 `manifests[i].`；
- 批量规则（M-016 重复）也需要能指向两个对象，建议消息里带两个 ID。

### 测试

- 两份不同 manifest 同时违反 M-002，断言每条诊断能定位到具体清单；
- 两份相同 manifest 触发 M-016，断言消息包含两个 `name@version`。

---

## CR-010 HTTP 层没有请求超时，修复路径有 CPU 放大面

- **Severity**：P1（稳定性 / DoS）
- **Status**：代码阅读
- **Where**：[internal/app/app.go](../../internal/app/app.go#L49-L55)、[CONVENTIONS.md](../../CONVENTIONS.md#L50-L52)、[internal/repair/repair.go](../../internal/repair/repair.go#L182-L282)

### 现象

`http.Server` 只设置了 `ReadHeaderTimeout`：

```go
srv := &http.Server{
    Handler:           newHandler(cfg.Version),
    ReadHeaderTimeout: 5 * time.Second,
}
```

没有 `ReadTimeout`、`WriteTimeout`、`IdleTimeout`，也没有 `MaxHeaderBytes`。`CONVENTIONS.md` 要求“所有对外的入口（HTTP handler、插件调用）必须有超时与 panic 恢复”，目前只有 panic 恢复。

同时 `/v1/repair` 的 `pickBest` / `pickLookahead` 会对每个候选做一次 `gate.Check`，其中包含 `graph.Build`；`pickLookahead` 是 O(C²) 次校验。`maxBody` 只限制 1 MiB，没有限制 manifest 数量/边数，也没有 context 取消。

### 建议

- `http.Server` 设 `ReadTimeout`、`WriteTimeout`、`IdleTimeout`、`MaxHeaderBytes`；
- handler 用 `r.Context()` + `context.WithTimeout`，把 deadline 传进 `repair.Repair`；
- `Repair` 循环里检查 `ctx.Err()`，支持取消；
- 给输入加结构上限：最大 manifest 数、最大依赖数、最大候选数；
- 对 `repair` 增加超时/取消测试。

> 本地服务且当前只有 check/repair，风险比公网服务低；但一旦接入 `/v1/plugins` 安装、`/v1/invoke`，同样的入口会直接暴露给本地其他进程，超时必须在那之前补上。

---

## CR-021 默认监听从 `127.0.0.1` 变成 `0.0.0.0`（高风险）

- **Severity**：P0（安全 / 暴露面）
- **Status**：**工作区未提交修改，已确认**
- **Where**：[cmd/truss/main.go](../../cmd/truss/main.go#L35)、注释在 [同文件 L37-L38](../../cmd/truss/main.go#L37-L38)

### 现象

`git status` 显示：

```text
 M cmd/truss/main.go
```

diff 是：

```diff
-	addr := flag.String("addr", "127.0.0.1:8420", "HTTP 监听地址")
+	addr := flag.String("addr", "0.0.0.0:7777", "HTTP 监听地址")
```

但紧接着的注释仍然是：

```go
// 注意默认值绑的是 127.0.0.1 而不是 0.0.0.0：
// 这是本地软件，只应被本机访问，不该暴露到局域网。
```

这个修改**不是本次评审产生的**；评审开始时工作区已经是这个状态。

### 为什么是 P0

- 服务没有任何鉴权、token、CORS/Origin 校验或 TLS；
- `/v1/check` 和 `/v1/repair` 会消耗 CPU，`/v1/repair` 还有 O(C²) 放大面；
- 一旦按路线图加入 `/v1/plugins`（安装）、`/v1/invoke`（调用）、`/v1/permissions`，默认绑 `0.0.0.0` 等于把“安装并执行插件/批准权限”的入口暴露给整个局域网；
- 文档 [.doc/TrussProject.md](../../.doc/TrussProject.md) §8.3 已经指出“本地 HTTP 对本机任何进程可见，能调用授权接口就等于能提权”，`0.0.0.0` 比这个更宽。

### 建议

- 如果这个修改不是有意为之：恢复默认 `127.0.0.1:8420`，并同步注释；
- 如果是为了答辩/演示需要局域网访问：不要改默认值，保留 `-addr` 参数让使用者显式指定；
- 如果确实要默认对外开放：在同一个提交里补 token、Origin 校验、防火墙说明和文档，否则建议直接 revert；
- 提交前用 `git diff` 确认这一行不是误改。

### 测试/检查

- 默认启动后 `netstat`/`Get-NetTCPConnection` 只监听 `127.0.0.1`；
- 非 loopback 地址访问应被拒绝（或在鉴权后才允许）；
- README 的启动示例明确写出默认地址。

---

## CR-022 `/v1/plugins` 是空占位，API 表面大于实现

- **Severity**：P2（文档/契约）
- **Status**：代码阅读
- **Where**：[internal/httpapi/router.go](../../internal/httpapi/router.go#L37-L43)、[README.md](../../README.md#L24-L30)

### 现象

`GET /v1/plugins` 永远返回：

```json
{"plugins": []}
```

README 的“能力”表把它列为“插件列表”；[.doc/TrussProject.md](../../.doc/TrussProject.md) §5.3 还列了 `POST /v1/plugins`、`POST /v1/invoke`、`GET /v1/events`，这些路由都不存在。

这本身是路线图未完成，不是 bug；但如果演示页/论文/答辩把它当成已实现能力，会形成错误预期。

### 建议

- README 标注“占位，返回空列表，registry 未实现”；
- 或在响应里增加 `placeholder: true`；
- 或者在 registry 未就绪前返回 501，而不是看起来像成功的空列表；
- 论文/答辩明确区分“已实现契约”和“计划契约”。

---

## CR-023 `manifest.Parse` 在生产路径没有调用，HTTP 解码也不拒绝尾随内容

- **Severity**：P2（一致性 / 死代码）
- **Status**：代码阅读
- **Where**：[internal/manifest/manifest.go](../../internal/manifest/manifest.go#L253-L274)、[internal/httpapi/check.go](../../internal/httpapi/check.go#L39-L55)、[internal/httpapi/repair.go](../../internal/httpapi/repair.go#L40-L52)

### 现象

`manifest.Parse` 有严格解析逻辑（`DisallowUnknownFields`、拒绝尾随内容），但生产路径没有调用它；唯一调用点是 [identity_test.go](../../internal/manifest/identity_test.go#L182)。

HTTP handler 各自做 `json.Decoder` + `DisallowUnknownFields`，但没有检查尾随内容。`{"manifests":[]} trailing` 会被静默接受；`manifest.Parse` 反而会拒绝。

### 建议

- 二选一：让 HTTP handler 复用 `manifest.Parse` 的“解析 + 尾随检查”逻辑，或删掉 `Parse`，避免两套严格解析规则漂移；
- 批量输入建议封装 `DecodeManifests`，统一处理 `null`、未知字段、尾随内容；
- 加测试：尾随内容、未知字段、`null`、空对象。

---

## 其他低优先级 API 观察

- [recoverMiddleware](../../internal/httpapi/router.go#L62-L73) 只记录 `panic` 值，没有 `debug.Stack()`；生产环境排查 panic 会缺上下文。
- [writeJSON](../../internal/httpapi/router.go#L80-L94) 先 `WriteHeader` 再编码；编码失败时无法改状态码，只能记日志。对当前这些结构体风险很低，但如果以后返回流式/大对象，建议先编码到 buffer 再写。
- 没有 `Content-Type` 校验、`Origin` 校验或本地 token；CR-021 里已经按“未来会暴露”处理，当前 check/repair 只读计算，风险相对低，但 `/v1/plugins` 安装接线前必须补。
- `/v1/check` 的 `OK` 字段语义是“没有阻塞级问题”，不是“完全没有问题”；这一点文档里写了，但字段名容易误读，建议在 OpenAPI/README 里重复说明。
