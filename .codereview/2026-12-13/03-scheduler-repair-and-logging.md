# 03 · 调度、修复与运行期可观测性

本文件覆盖 M2/M3/M0 的第二轮问题：调度器启停竞态、stage penalty 在搜索中的漏算、HTTP 崩溃现场失效，以及按插件名建 map 的同名冲突。

---

## CR-029 `Stop` 与进行中的 `Start` 存在竞态

- **Severity**：P1（生命周期 / 并发）
- **Status**：已用临时测试确认
- **Where**：[internal/scheduler/scheduler.go](../../internal/scheduler/scheduler.go#L179-L263)、[internal/scheduler/scheduler.go](../../internal/scheduler/scheduler.go#L224-L243)

### 现象

`Start` 先设置 `s.started = true`，然后释放锁，逐层并发启动；`Stop` 只把 `s.stopped = true` 并停止当前 `StateRunning` 的实例。

如果 `Stop` 在一次 `Start` 还没完成时被调用：

1. `Stop` 看到实例是 `StatePending`（`startOne` 还没 set running），直接跳过；
2. `Start` 的 `startOne` 随后完成，把状态设为 `StateRunning`；
3. 函数返回后，调度器标记为 `stopped`，但实例仍在运行。

临时测试 `TestReviewStopDuringStart`（已删除）输出：

```text
stopErr=<nil> startErr=<nil> status=[{ID:a@1.0.0 State:running Layer:0}]
Stop 返回后插件仍被 Start 置为 running，调度器已标记 stopped
```

`StopOne` 与进行中的 `Start` 也有同类问题；`app` 在关闭时先 `srv.Shutdown` 再 `sched.Stop`，如果启动较慢，可能留下子进程。

### 建议

- 给调度器一个“启动代次”/`startCtx`：`Start` 开始时派生可取消的 context；`Stop` 取消它并等待启动 goroutines 退出；
- `Start` 每启动完一个实例，检查 `s.stopped`/代次，若已停止则立即停掉刚启动的实例；
- `Stop` 应该等待 in-flight `Start`（用 `sync.WaitGroup` 或 `startDone` channel），不能只改标志；
- 明确状态机：`pending → starting → running → stopping → stopped`，不要用 `started/stopped` 两个 bool 表达全部状态；
- 测试：阻塞 `Start` 中调用 `Stop`，断言最终状态不是 running；再补 `StopOne` 版本。

---

## CR-030 stage penalty 没有进入前瞻和最优解对照

- **Severity**：P1（预算 / 论文口径）
- **Status**：已用临时测试确认
- **Where**：[internal/repair/repair.go](../../internal/repair/repair.go#L190-L243)、[internal/repair/repair.go](../../internal/repair/repair.go#L263-L295)、[internal/repair/search.go](../../internal/repair/search.go#L99-L108)、[internal/repair/plan.go](../../internal/repair/plan.go#L242-L255)

### 现象

单步 `pickBest` 已经加了 stage penalty：

```go
cost := cfg.Cost.Cost(op.Kind) + stagePenalty(ms, op)
```

但 `pickLookahead` 仍然：

```go
first.Cost = cfg.Cost.Cost(first.Kind)
second.Cost = cfg.Cost.Cost(second.Kind)
```

`Optimal` 也只使用 `cfg.Cost.Cost(op.Kind)`。`NewPlan` 同样不计算 stage penalty。

临时测试 `TestReviewStageLookahead`（已删除）：

```text
total=7 ops=[add-edge a→c cost=1, add-edge b→c cost=1, drop-hard c→b cost=5]
release 插件的删边惩罚没有计入前瞻计划: total=7
```

正确结果应为 `1 + 1 + (5+3) = 10`。因此：

- 前瞻路径的系统预算校验（`total+pairCost > budget`）会低估代价；
- `Plan.Total` 与 `ops[].cost` 不一致（单步有惩罚、前瞻没有）；
- `Optimal` 与 `Improve/Repair` 的对照不再同一代价函数，论文的 approx ratio 失真；
- `NewPlan` 若被 API/测试使用，也会漏算。

### 建议

- 抽一个统一的 `effectiveCost(ms, op, cfg)`，所有路径（`pickBest`、`pickLookahead`、`Optimal`、`NewPlan`）都调用；
- `stagePenalty` 需要清单集合，`NewPlan` 没有 ms，可以改为 `NewPlan(ms, ops, budget, model)` 或把 penalty 预先写入 Op.Cost；
- 把“预算/代价”测试扩展到：两步骤 + release/beta、Optimal 与 Repair 同代价、`Plan.Total == sum(ops.cost)`；
- `Compare` 的 greedy/improved/optimal 必须在同一代价函数下运行。

---

## CR-033 HTTP 崩溃现场实际不会被写

- **Severity**：P2（可观测性）
- **Status**：代码阅读
- **Where**：[internal/app/app.go](../../internal/app/app.go#L298-L321)、[internal/httpapi/router.go](../../internal/httpapi/router.go#L139-L155)

### 现象

`app` 的 `withLogging` 是最外层：

```go
Handler: withLogging(lg, newHandler(...))
```

它在 defer 里 recover，并调用 `l.Crash(v, debug.Stack())`。

但 `httpapi.NewRouter` 返回的 handler 已经包了 `recoverMiddleware`（内层）。handler panic 会先被内层 recover 捕获、写 JSON 500、然后正常返回；外层 `withLogging` 永远看不到 panic，`Crash` 不会执行。

结果是：`crash-*.json` 只在 `withLogging` 自身 panic（比如 logger 为 nil）时产生；真正的业务 handler panic 只留下普通 `http.request` 日志和 slog 一行。

### 建议

- 只保留一个 recover 层：要么让 `httpapi` 不 recover、由 `app` 统一写 crash；要么在 `httpapi` recover 后把 panic 重新抛出给外层（但注意响应已写）；
- 推荐：`httpapi` 只负责写 500 响应，`app` 在最外层用 `defer recover` 写 crash；两者职责分开；
- 增加一个测试 handler 主动 panic，断言 `crash-*.json` 存在。

---

## CR-038 同名不同 publisher 的映射会互相覆盖

- **Severity**：P2（身份 / 数据隔离）
- **Status**：代码阅读
- **Where**：[internal/app/app.go](../../internal/app/app.go#L107-L121)、[internal/app/app.go](../../internal/app/app.go#L234-L251)、[internal/capability/capability.go](../../internal/capability/capability.go#L39-L57)、[internal/gate/gate.go](../../internal/gate/gate.go#L100-L123)

### 现象

`app.loadInstalled` 用**插件名**建 map：

```go
dirs[rec.Name] = reg.DataDir(rec)
pluginDirs[rec.Name] = filepath.Join(reg.Root(), ".plugin", rec.Dir)
```

`capability.NewPolicy` 也用 `Declared.Name` 建 map：

```go
p.declared[m.Declared.Name] = set
```

但 Gate 的批次规则 M-016 只拒绝 `name@version` 重复，**不拒绝同名不同 publisher**。`registry.installOne` 的升级逻辑只在同一 publisher 下复用 ID；同名不同 publisher 的两个版本可以同时存在。

于是：

- `dirs[name]`/`pluginDirs[name]` 后者覆盖前者：两个插件共用同一个数据/产物目录映射；
- `Policy` 同样覆盖：能力声明取最后一份；
- capability 请求按 `plugin` 名查策略，无法区分 publisher/version；
- `app` 注释说“安装前会校验”，实际没有这条校验。

### 建议

- 内部身份统一用 `name@version`（或安装 ID），不要只用 `name`；
- `capability.Policy` 以 `manifest.NodeID` 为 key；请求必须带能解析到 NodeID 的身份（配合 CR-027 的 per-plugin token）；
- 安装时拒绝同名不同 publisher 的共存（新增 M-023 或 registry 检查），或明确 data dir 必须按 publisher 隔离且 map 不能覆盖；
- 测试：两个同名不同 publisher 的 manifest 同时安装 → 明确拒绝，或两个数据目录/能力策略互不覆盖。

---

## 小结

这一组问题有共同点：**状态和身份用“单点布尔/单点名字”表达，缺少生命周期/身份维度**。

- 调度器需要“启动代次 + 取消”；
- 修复代价需要在所有搜索路径统一；
- 日志 recover 只能有一个真正的外层；
- 插件身份不能只用 name。

建议先修 CR-029/CR-030（影响行为与论文数据），CR-038 与 CR-027 一起解决（身份/权限）。
