# 01 · wasm 运行时与能力桥

> 对应评审：[README.md](README.md) · 版本 `v2.1.1-beta.1` · 基线 `4201645`
> 本分为两个独立分片（wasm 运行时 / 桥接安全语义）+ 主审复核；探针均临时、已删。

---

## CR-119

**wasm 工具内 `Publish` 到自己订阅的 topic 会永久死锁**

- **严重度**：P1
- **位置**：[internal/runtime/wasm.go:323-324](../../internal/runtime/wasm.go#L323-L324)、[:406-410](../../internal/runtime/wasm.go#L406-L410)、[internal/app/bus.go:66-67](../../internal/app/bus.go#L66-L67)、[internal/app/stack.go:209-233](../../internal/app/stack.go#L209-L233)

### 现象

`Wasm.Call` 在入口 `w.callMu.Lock(); defer Unlock()`，**整次调用（含处理宿主能力请求）都持锁**。工具内 `sdk.Publish(topic, data)` 写 stdout 一行 `{"host_id":…,"capability":"bus.publish",…}`；宿主在同一调用循环里 `replyCapability` → `stack` 的 wasm 能力闭包 → `s.busPublish(ctx, name, …)` → 对 topic 的每个订阅者 `sched.CallByName(ctx, sub, "__truss_event", payload)`。如果发布者自己订阅了这个 topic（`Subscribe(caller, topic)` 是允许的），`CallByName` 选中同一个 `*Wasm` 实例 → `Wasm.Call` → **再次 `w.callMu.Lock()`** —— `sync.Mutex` 不可重入。

订阅→发布的顺序在同一个工具函数里即可完成，不需要外部协助。ctx 超时也无济于事：死锁不在 select 上，`callMu.Lock()` 不接受 context。

### 证据

- cr-wasm 分片探针：wasm 工具 `Subscribe("t")` 后 `Publish("t")` → 该 `Call` 在 150ms CallTimeout 下仍 >700ms 不返回；模拟同一链路的 pc-bus 分片探针：`sched.Call` 等 5s 仍未返回。
- 代码路径：`wasm.go:323`（持锁）→ `wasm.go:406-410`（处理 host_id）→ `stack.go:225-232`（case `bus.publish`）→ `app/bus.go:66-67`（`CallByName`）→ `scheduler.go:528-544` → 同实例 `Wasm.Call`。

### 建议

- **不要**在持 `callMu` 的调用栈里同步回调宿主能力。可选：
  1. `busPublish` 对订阅者投递改为异步队列/独立 goroutine（并限制并发/超时）；或宿主侧显式跳过发布者自己；
  2. 能力处理不在 `Call` 持锁时执行：`Call` 只负责读/写协议，把 `host_id` 请求交给单独的 dispatcher，锁只包住一次写-读往返且允许重入检测（对同一实例的重入直接返回错误而不是阻塞）。
- 无论哪种，给重入加一条「检测到同一实例在途调用立即返回错误」的兜底，并补回归测试（Subscribe+Publish 同一 topic）。

---

## CR-120

**wasm 超时只标记失败、不能终止正在执行的模块；timeout 分支还固定等 `done` 5 秒**

- **严重度**：P1
- **位置**：[internal/runtime/wasm.go:148](../../internal/runtime/wasm.go#L148)、[:195-201](../../internal/runtime/wasm.go#L195-L201)、[:381-385](../../internal/runtime/wasm.go#L381-L385)、[:441-453](../../internal/runtime/wasm.go#L441-L453)

### 现象

- `wazero.NewRuntime(ctx)` 使用默认 `RuntimeConfig` —— **没有** `WithCloseOnContextDone(true)`；`_start` 用 `start.Call(context.Background())` 启动。
- `Call` 的超时分支：`w.setFailed(); _ = w.shutdown(context.Background()); return ErrTimeout`。`shutdown` 先关 stdin，然后 `select { <-done; <-ctx.Done(); <-time.After(5*time.Second) }` —— 对死循环插件 `done` 永远不关，于是**每次超时都先阻塞 5 秒**；5 秒后继续 `mod.Close(ctx)` / `rt.Close(ctx)`，而 wazero 没有上下文取消/关闭回调来抢占正在执行的 `_start`，实例的 CPU 不会被停。
- 结果是「超时后标记 failed、后续调用被拒」成立，但**跑飞的模块还在烧 CPU**，并且这次调用 5 秒后才返回。

### 证据

- cr-wasm 分片探针：`CallTimeout=150ms`、wasm 内死循环 → `Call` **5.151s** 才返回 `ErrTimeout`，`done` 仍开、`failed=true`。
- cr-hygiene 独立探针：`CallTimeout=300ms`、忙等 `1<<35` → **5.30s** 返回，后续调用立刻 `ErrNotRestartable`。
- 对照 exec 运行时：`Process.Kill` + 3s 等待是真正的终止；wasm 这条没有对应物。

### 建议

- `wazero.NewRuntimeConfig().WithCloseOnContextDone(true)`（或等价的强制终止机制），`_start` 用可取消的派生 context，超时/Stop 时 cancel；
- timeout 分支不要再用 `context.Background()` 的 `shutdown` 等 5 秒：先 cancel 再在很短的上界内等 `done`，然后关 stdout/rt；
- 补一条「死循环 wasm 超时后不再消耗 CPU 且 Call 在超时附近返回」的回归测试（现有 wasm 测试对超时路径没有覆盖）。

---

## CR-121

**wasm 的 stdin 写入无超时且写在 timer 之前：不读 stdin 的插件会让 Call/Stop 永久阻塞**

- **严重度**：P1
- **位置**：[internal/runtime/wasm.go:363-367](../../internal/runtime/wasm.go#L363-L367)、[:281](../../internal/runtime/wasm.go#L281)

### 现象

```go
req = append(req, '\n')
if _, err := stdinW.Write(req); err != nil { ... }   // 363-366：io.Pipe 写，阻塞到有读方
timer := time.NewTimer(timeout)                       // 367：timer 在写之后才创建
```

`io.PipeWriter.Write` 是同步的：没有读方就永远阻塞，`CallTimeout`/ctx 都还没进入 `select`。一个打印 `ready` 之后就不再读 stdin 的 wasm 模块（不读就不动，完全合法地不配合）会让：

- `Call` 卡在 Write，超时、ctx 取消均无效；
- `Stop` 也救不了：`shutdown` 关 stdinW 能让 Write 返回，但随后 `mod.Close`/`rt.Close` 等 `_start` 结束 —— 探针里 **Stop >120s 超时**。

`replyCapability` 的 `stdinW.Write(encoded)`（281）同样没有超时，在 ready 循环/调用循环里直接写。

### 证据

- cr-wasm 分片探针：wasm ready 后不读 stdin → `CallTimeout=150ms` 的 Call **>700ms 不返回**；再加 `Stop` 的变体 **>120s** 超时。
- 与 CR-120 的区别：那条是「执行体死循环」；这条是「执行体什么都不做、只是不读」。两条都让超时失效，但代码点与修法不同。

### 建议

- 写 stdin 必须授时：把 `timer` 放到写之前；写操作放到 goroutine + `select`（ctx / timer / done），超时后关闭管道并标记失败；
- `replyCapability` 同样要可取消（用调用方的 ctx/超时，而不是直写）；
- 让 `shutdown`/`Stop` 在阻塞时仍有界：不要用 `context.Background()` 去等一个不响应 cancel 的模块（配合 CR-120 的强制终止）。

---

## CR-122

**wasm 桥接的 `plugin.call` / `bus.subscribe` / `bus.publish` 没有审计**

- **严重度**：P2
- **位置**：[internal/app/stack.go:209-235](../../internal/app/stack.go#L209-L235)（对照 HTTP 路径 [internal/httpapi/plugin_call.go:63-67](../../internal/httpapi/plugin_call.go#L63-L67)、[internal/httpapi/bus.go:51-55,83-87](../../internal/httpapi/bus.go#L51-L55)）

### 现象

wasm 的 `Capability` 闭包对 `plugin.call` / `bus.subscribe` / `bus.publish` 直接调用 `s.callPlugin` / `s.busSubscribe` / `s.busPublish`（stack.go:211-232），**这些 app 层函数不写任何审计事件**；审计日志只在 HTTP handler 层（`deps.log("plugin.call", …)`、`"bus.publish.denied"` 等）。因此经 wasm 桥的调用**成功没有记录、拒绝也没有记录**。`.devnote/0052` 里「审计与 HTTP 一致」的说法不成立（HTTP 路径的 `plugin.call`/`bus.*` 本身就是本轮新增的）。

### 影响

- 审计事件缺失：无法回答「哪个 wasm 插件调用了谁/发布了什么」；被拒的越权尝试也无迹可寻。
- 与 exec 路径（SDK 走 `/v1/plugin/call`、`/v1/capability` 才有日志）行为不一致。

### 建议

把审计下沉到 app 层统一入口（`callPlugin`/`busSubscribe`/`busPublish` 里写事件，HTTP handler 不再重复），wasm 桥与 HTTP 都走同一带审计的入口；补一条 wasm 桥审计的测试。

---

## CR-123

**`CallDependency` 不限 tool：持有 `plugin.call` 可把依赖的保留工具 `__truss_event` 当普通工具调**

- **严重度**：P2
- **位置**：[internal/scheduler/scheduler.go:455-524](../../internal/scheduler/scheduler.go#L455-L524)（524 行直接 `s.Call(ctx, target.ID, tool, in)`）、[sdk/serve.go:125](../../sdk/serve.go#L125)、[sdk/serve_wasip1.go:76-86](../../sdk/serve_wasip1.go#L76-L86)

### 现象

`CallDependency` 校验了 caller、依赖边、版本范围、禁止自调用、按需 `Open`，但**不校验 `tool` 是否在目标的 `declared.tools` 里**，也不拒绝保留名。SDK（exec 与 wasm 都是）在 `/call` / NDJSON 请求入口对 `req.Method == "__truss_event"` 有保留分支：直接 `deliverEvent` 调本进程已订阅的 handler。

于是持有 `plugin.call` 且与目标有依赖边的插件可以 `sdk.Call(ctx, target, "__truss_event", payload)`，让目标插件执行其事件订阅 handler —— **不需要 `bus.publish` 能力、没有 bus 的审计**，绕过事件总线的授权模型。

### 证据

- pc-bus 分片探针：`CallDependency(ctx, "b", "a", "__truss_event", …)` 成功，且 `a` 收到该方法。
- 代码：`scheduler.go:524` 无 tool 检查；`sdk/serve.go:125`、`sdk/serve_wasip1.go:76` 的保留分支。

### 建议

- 在 `CallDependency`（以及 `CallByName` 的宿主侧路径）拒绝保留工具名；更严格地：只允许清单 `declared.tools` 里声明的工具名（未知工具让 SDK 报「未知工具」也没有代价）；
- 把 `__truss_event` 的投递改成只能由宿主 bus 内部走（例如 `scheduler.Call` 的内部方法与 `CallDependency` 分离，后者永不接受保留名）。

---

## CR-124

**`bus.Retain` 只按短名保留订阅：升级后不再声明 `bus.subscribe` 的插件仍会收到投递**

- **严重度**：P2
- **位置**：[internal/bus/bus.go:86-98](../../internal/bus/bus.go#L86-L98)、[internal/app/bus.go:53-75](../../internal/app/bus.go#L53-L75)、[internal/app/stack.go:145-156](../../internal/app/stack.go#L145-L156)

### 现象

`Broker` 的订阅键是 `topic → 插件短名`。`Retain(installed)` 在 `stack.load` 时按「名字还在不在安装集合」清理；升级到新版本（同名）时旧订阅保留。新版本清单如果不声明 `bus.subscribe`：

- 它**不能再次 `Subscribe`**（`busSubscribe` 先 `h.Allow(caller, BusSubscribe)`）；
- 但 `busPublish` 投递时**不再检查订阅者能力**（只看发布者的 `bus.publish`），仍对 `Subscribers(topic)` 里的名字 `CallByName("__truss_event")` → 旧订阅生效，撤权无效。

### 证据

- pc-bus 分片探针：订阅 → reload 到不声明 `bus.subscribe` 的版本 → 发布仍投给该插件（复现）。
- 代码：`bus.go:86-98` Retain 只看 `installed[p]`；`app/bus.go:53-75` 无 `Allow(sub, BusSubscribe)`。

### 建议

- 订阅绑定到清单/版本（如 `name@version` 或清单哈希），`Retain` 只保留与当前清单匹配的订阅；或投递前逐个 `h.Allow(sub, BusSubscribe)`，不通过则清掉该订阅；
- 补「升级去掉 bus.subscribe 后不再收到事件」的测试。

---

## CR-125

**wasm `plugin.call` 的 depth 取自插件可伪造的 `args["depth"]`；事件处理不设 depth**

- **严重度**：P2
- **位置**：[internal/app/stack.go:216-220](../../internal/app/stack.go#L216-L220)、[sdk/capability_wasip1.go:141](../../sdk/capability_wasip1.go#L141)、[sdk/serve_wasip1.go:76-86](../../sdk/serve_wasip1.go#L76-L86)

### 现象

- wasm 桥 `plugin.call` 分支：`depth, derr := strconv.Atoi(args["depth"]); if derr != nil || depth < 1 { depth = 1 }`，然后 `s.callPlugin(ctx, name, …, depth, input)` —— **depth 完全由插件的 stdout 行决定**。恶意 wasm 模块恒定发 `"depth":"1"` 即可绕过 `MaxPluginCallDepth=3` 的嵌套上限（宿主给 wasm 的请求里虽然有 `Depth` 字段，但没被用来校验）。
- `__truss_event` 事件投递（sdk/serve_wasip1.go:76，`deliverWasmEvent`）**不设置 `wasmCurrentDepth`**；handler 里的 `sdk.Call` 会用上一个工具调用残留的 `wasmCurrentDepth+1` 作为 depth。
- 对照 exec 路径：depth 来自 HTTP header（客户端配合，上一轮 README 已把它列为「不是权限边界」）；wasm 桥现在同样是自报，但至少应和 exec 同口径地按宿主上下文派生。

### 建议

- 忽略 `args["depth"]`：由宿主按 `runtime.CallDepth(ctx)+1` 计算并校验（`callPlugin` 收到的 depth 从 ctx 取）；`replyCapability` 的 ctx 是本次调用的 ctx，可携带当前深度。
- `__truss_event` 分支也设置当前深度（或独立的初始值）再调 handler，避免残留值。
- 补一条「wasm 自报 depth=1 仍被宿主判超限」的测试。

---

## CR-126

**wasm 的 stdout 行读取与 stderr 缓冲都没有上限（内存耗尽面）**

- **严重度**：P2
- **位置**：[internal/runtime/wasm.go:71-86](../../internal/runtime/wasm.go#L71-L86)（`lockedBuffer`）、[:207-211](../../internal/runtime/wasm.go#L207-L211)、[:370-374](../../internal/runtime/wasm.go#L370-L374)

### 现象

- `w.reader.ReadBytes('\n')` 没有长度限制：插件打印一条永不含换行的超长行（或巨量 stderr），`bufio.Reader` 内部缓冲会一直增长直到宿主内存耗尽。
- `lockedBuffer.Write` 直接 `bytes.Buffer.Write` 无上限，`stderr.String()` 只在错误消息里拼接。
- 未设 wazero 内存上限（默认上限 4GiB）；插件 `malloc` 也可把宿主拖到 OOM。
- 对照 exec 侧：`maxAddrLineBytes` 1 MiB、`maxCallResponse` 8 MiB、`maxHealthBody` 64 KiB、`lineBuffer` 最多 40 行/64 KiB partial —— wasm 运行时全没有。

### 建议

- 用 `io.LimitReader`/自写有界读行（上限与 exec 对齐，如 8 MiB，超限即判失败并 shutdown）；
- `lockedBuffer` 加环形/截尾容量（如 64 KiB）；wazero `WithMemoryLimitPages` 设置合理上限；
- 补「超长行/超量 stderr 不导致宿主持久增长」的测试。

---

## 已核实无问题（本分片）

- 能力桥身份由宿主闭包里的 `name`（清单名）决定（`stack.go:162,234`）；`ExecForPlugin` 走同一策略/白名单；Host 的路径穿越/链接检查照旧有效；无 WASI preopen、无网络。
- `NewWasmFromManifest` 对 `runtime.entry` 做 `filepath.Rel` 越界检查（118 行）；env 只注入 4 个 `TRUSS_*`（stack.go:203-208），无宿主敏感变量。
- `Health` 在 failed/done 时返回 unhealthy；`Stop` 幂等；`setFailed` 后后续 `Call` 返回 `ErrNotRestartable`。
- wasm 构建（`--target=wasm`）魔数校验通过；`wasm_test.go` 中 Echo/能力桥测试通过。
