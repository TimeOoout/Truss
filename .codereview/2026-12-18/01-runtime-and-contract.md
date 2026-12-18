# 01 · 运行时与契约（逻辑根 / 能力派发 / 调度）

> 对应评审：[2026-12-18/README.md](README.md) · 评审版本：`v2.0.3-beta.1` · 基线 `fc78c04`

本文件覆盖 M20 的能力网关逻辑根（`plugin:` / `workspace:` / `project:` / `run:`）、SDK 与宿主的能力派发契约、
M21 的按需开关（`Open` / `Close` / `ReapIdle`）以及 `plugin.call` 的深度与依赖边检查。

**这是 v2 第一轮 CR，唯一一条 P1 在这里：v2 的 `workspace:` / `project:` / `run:` 逻辑根从 SDK 侧完全不可用。**

---

<a id="cr-097"></a>
## CR-097 [P1] SDK 与宿主的能力名对不上：`workspace:` / `project:` / `run:` 经 SDK 一律 403

- **Severity**：P1（v2 新能力不可用 / 契约）
- **Status**：已复现（HTTP 请求形状与 SDK 发出的完全一致）
- **Where**：[sdk/capability.go](../../sdk/capability.go#L120-L153)、[internal/httpapi/capability.go](../../internal/httpapi/capability.go#L109-L139)、[internal/capability/capability.go](../../internal/capability/capability.go#L186-L213)

### 现象

v2 的契约（`.devnote/0031-project-run-roots.md`）说：

> SDK 的 `ReadFile`/`WriteFile` 按逻辑根选能力：`workspace:*` / `project:*` / `run:*` 分别用对应能力，其余 `fs.*`。

SDK 照做了：

```go
// sdk/capability.go:121
func capabilityForPath(path, fsCap, workspaceCap, projectCap, runCap string) string {
	switch {
	case strings.HasPrefix(path, "workspace:"): return workspaceCap   // "workspace.read"
	case strings.HasPrefix(path, "project:"):   return projectCap     // "project.read"
	case strings.HasPrefix(path, "run:"):       return runCap         // "run.read"
	}
	return fsCap
}
// ReadFile -> callHost(ctx, capabilityForPath(path, "fs.read", "workspace.read", "project.read", "run.read"), ...)
```

但宿主侧的 `exec` 只认四个 `fs.*` 名字，其余全部落到 `default`：

```go
// internal/httpapi/capability.go:109
func (d CapabilityDeps) exec(req capabilityRequest) (any, error) {
	switch capability.Name(req.Capability) {
	case capability.Read:  ...
	case capability.Write: ...
	case capability.Stat:  ...
	case capability.List:  ...
	default:
		return nil, capability.ErrDenied
	}
}
```

而 `capability.Host` 的逻辑根映射是挂在 `fs.*` 这个 **op** 上的：

```go
// internal/capability/capability.go:186
func capForRoot(root string, op Name) (Name, error) {
	case "workspace": ... return WorkspaceRead  // 由 path 前缀决定，而不是 capability 字段
	...
}
```

也就是说——宿主认的是 **`capability=fs.read` + `path=workspace:x.txt`**；
SDK 发的是 **`capability=workspace.read` + `path=workspace:x.txt`**。名字对不上。

### 证据（临时探针，已删除）

用 `handleCapability` 同款依赖（`Host` + `Plugins` token map）分别发两种请求：

```text
sdk 形状:  capability=workspace.read  path=workspace:x.txt -> 403 {"error":"capability: 能力未声明"}
宿主形状:  capability=fs.read         path=workspace:x.txt -> 200 {"data":"WS-DATA"}
sdk 形状写: capability=workspace.write path=workspace:y.txt -> 403 {"error":"capability: 能力未声明"}
宿主形状写: capability=fs.write        path=workspace:y.txt -> 200 {"data":null}
```

插件已声明 `workspace.read` / `workspace.write`，白名单也通过；403 来自 `exec` 的 `default`。
`project.read/write`、`run.read/write` 同理（同一条 `capabilityForPath` / 同一个 switch）。

### 影响

- M20/M21 的 `workspace:` / `project:` / `run:` 逻辑根，**通过 SDK 读/写全部失败**；
  插件只能绕开 SDK 直发 `fs.read` + 前缀（与文档说法不一致）。
- `sdk.ReadFile(ctx, "workspace:shared/x")` 返回 `sdk: capability: 能力未声明`，看起来像"没声明能力"，
  实际声明了——排查会走错方向。
- 这正是文档 §6 说"尚未覆盖"的盲区：`internal/capability` 的单测直接调 `Host.Read(op=fs.read)`（宿主形状），
  `sdk` 单测用假 host；**没有一条测试走 SDK → HTTP → exec → Host 的链路**（见 [CR-108](04-docs-tests.md#cr-108)）。

### 建议

两种修法，选一个并统一契约：

1. **推荐：SDK 统一发 `fs.read/fs.write/fs.stat/fs.list`，能力名由宿主的 `capForRoot` 按 path 前缀决定。**
   删掉 `capabilityForPath` 的多能力分支（`ReadFile` 固定 `fs.read`、`WriteFile` 固定 `fs.write`），
   Host 已经按逻辑根要求 `workspace.read` / `project.read` / `run.read` 等声明与白名单，
   这样能力名也只有一个事实来源。
2. `exec` 增加 `WorkspaceRead` / `WorkspaceWrite` / `ProjectRead` / `ProjectWrite` / `RunRead` / `RunWrite`
   的 case，转调 `Host.Read/Write/Stat/List`（Host 会再按根检查一次，重复但不冲突）。
   ——要同时保证两种形状都可用，避免旧 SDK 与新 SDK 打架。

测试（必须补）：

- SDK 层：`ReadFile(ctx, "workspace:...")` 打到一个真实 `httpapi` 路由 + `capability.Host` 上断言 200；
- 反向：未声明 `workspace.read` 的插件请求 `workspace:` 必须 403；
- 三条逻辑根（workspace/project/run）各一条读写用例。

---

<a id="cr-098"></a>
## CR-098 [P2] ReapIdle 会停掉**正在执行工具调用**的插件

- **Severity**：P2（生命周期 / 长调用被中途杀掉）
- **Status**：已复现（假 runtime 阻塞 Call）
- **Where**：[internal/scheduler/scheduler.go](../../internal/scheduler/scheduler.go#L506-L518)、[ReapIdle](../../internal/scheduler/scheduler.go#L562-L611)、[Instance 字段](../../internal/scheduler/scheduler.go#L50-L74)

### 现象

`Call` 只在**开始前**刷新 `lastUsed`：

```go
inst.touch(time.Now())
return inst.Runtime.Call(ctx, method, in)   // 可能跑很久
```

`ReapIdle` 只看空闲时长：

```go
if inst.Status().State == StateRunning && now.Sub(inst.usedAt()) > s.idleTimeout {
	cand[inst.ID] = true
}
...
inst.Runtime.Stop(ctx)    // 真实 Exec 会直接杀进程
```

没有任何 in-flight 计数：插件正在执行一个耗时超过 `idleTimeout` 的工具调用时，会被当成"空闲"停掉。
默认 `-idle-timeout 30m`，可配置；一次长任务（或等待中的 workflow 节点）超过就会中枪。
`Close` 同理（它是管理员操作，可接受）。

### 证据（临时探针，已删除）

假 runtime 的 `Call` 阻塞；`WithIdleTimeout(50ms)`；`Open` 后起一个 goroutine 调 `Call`，
等它进入 Call 后睡 120ms，再调 `ReapIdle`：

```text
调用进行中…
ReapIdle 返回: [slow@1.0.0]；Runtime.Stop 次数=1
  状态: slow@1.0.0=stopped
进行中的 Call 随后返回 err=<nil>
```

`ReapIdle` 在调用还没结束时就 `Stop` 了实例；真实 `Exec.Stop` 会杀子进程，调用返回连接错误。

### 建议

- `Instance` 增加 `inFlight int`（`Call` / `startOne` 期间加减，`touch` 之外单独计数）；
  `ReapIdle` 跳过 `inFlight > 0` 的实例（同时保留现有"非空闲依赖方保护"）。
- 或在 `Call` 返回时再 `touch` 一次并让 `ReapIdle` 只回收"连续两次观测都空闲"的实例——前者更直接。
- 测试：阻塞中的 `Call` + `ReapIdle` 不得停止该实例；调用结束后下一次 `ReapIdle` 才回收。

---

<a id="cr-110"></a>
## CR-110 [P3] `Open` 持 `openMu` 跨 `Runtime.Start`+`Health`；启动钩子里的 `sdk.Call` 会自阻塞到健康检查超时

- **Severity**：P3（边界行为 / 可用性）
- **Status**：代码阅读（未真机复现；由 SDK 的 Serve 顺序可推导）
- **Where**：[scheduler.go `Open`](../../internal/scheduler/scheduler.go#L301-L397)、[sdk/serve.go:37-63](../../sdk/serve.go#L37-L63)

`Open` 全程持有 `openMu`，循环里对每个需要的插件调用 `startOne` → `Runtime.Start` + `Runtime.Health`。
SDK 的 `Serve` 顺序是：打印 `TRUSS_ADDR` → 执行 `p.Startup` 钩子 → 才 `srv.Serve(ln)`。

如果某个插件的 **Startup 钩子**里调用了 `sdk.Call`（文档说启动钩子"允许使用能力"）：

1. 宿主 `Open(A)` 持 `openMu` → `Health(A)` 等插件 HTTP 就绪；
2. A 的 Startup 钩子 `sdk.Call(B)` → `/v1/plugin/call` → `CallDependency` → `Open(B)` → 卡在 `s.openMu.Lock()`；
3. A 的 HTTP 服务要等 Startup 返回才启动 → 健康检查循环到 `startTimeout`（默认 10s）失败 → `Open(A)` 失败并 Stop A；
4. 只有此时 `openMu` 才释放。

结果：启动钩子里的插件调用必然失败（约 10s 后超时），而不是正常完成。
**建议**：把 `openMu` 的持有范围缩到"只做选择/状态转换"，或在 `startOne` 等待期间不持锁（用 per-instance starting 状态防重复）；
至少在 `sdk.Call` 与文档里明确"Startup 钩子内不可调用 plugin.call"。加一条带 Startup 钩子的集成测试。

---

## 已核对通过（本轮未发现问题）

- `capability.Host` 本身的逻辑根映射（`prepare`/`capForRoot`/`resolveIn`）：`workspace:`/`project:`/`run:` 路径、
  `..` 穿越、绝对路径拒绝、符号链接/junction 检查（CR-042/055 的修复仍在），`Host` 层单测覆盖 O。
- `Policy.Allow`：声明 + 白名单两道闸；`plugin.call` 的 `Allow(caller, PluginCall)` 挂在 app 层。
- `plugin.call` 链路：`handlePluginCall`（令牌→caller；body ≤1MiB；depth 解析）→ `app.callPlugin`
  （`h.Allow(caller, PluginCall)`）→ `scheduler.CallDependency`（依赖边、目标 != 自己、版本范围取最高、`Open` 目标、`Call`）。
  深度从 `Exec.Call` 的 `X-Truss-Call-Depth` 传到 SDK ctx、`sdk.Call` 再 +1；超过 3 拒绝。深度可被恶意插件伪造是已知设计（README 已登记）。
- `Open`：依赖闭包（硬依赖、按版本范围选最高、跳过 `Runtime==nil` 的被阻塞候选）、失败回滚已启动实例、已运行实例复用并 touch。
- `Close`：`dependentClosure` 逆层停止依赖方；`ReapIdle` 对"仍有非空闲依赖方"的实例保留。
- `Start` 的分层、`Stop` 反序、`WithContinueOnError`/`WithDeferredDependencyCheck` 的 blocked 标记：
  与 v1 的修复（CR-047/049）一致，`go test ./internal/scheduler` 全绿。
