# 04 · 运行时与调度

> 对应评审：[2026-12-13-02/README.md](README.md) · 版本：`v1.0.9-beta.2`

本文件先给 `WithToken` + `WithWorkDir` 的复核结论（**通过**），再记两个问题：
调度器 `Stop`/`Start` 的窗口（CR-047）和 wasm 包导致的启动失败（CR-049）。

---

## 复核：`WithToken` + `WithWorkDir` 组合下，调用头是否总能带上

**结论：在 `app` 的装配下是成立的。** 复核分三层：

1. **选项实现**（[exec.go:113-127](../../internal/runtime/exec.go#L113-L127)）：
   `WithToken` 只设置 `e.token`，`WithWorkDir` 只设置 `e.workDir/e.dataDir`，
   互不覆盖，选项顺序不影响结果。
2. **调用路径**（[exec.go:422-430](../../internal/runtime/exec.go#L422-L430)）：
   `Call` 在构造请求后 `if e.token != "" { req.Header.Set("X-Truss-Token", e.token) }`，
   `Health` 的 `type=call` 走的是同一个 `Call`，`http`/`tcp` 探活不需要令牌。
3. **装配**（[app.go:132-146](../../internal/app/app.go#L132-L146)）：
   `factory` 同时传 `WithWorkDir(pluginDirs[name], dirs[name])`、
   `WithToken(pt)`、`WithEnv("TRUSS_HOST_TOKEN="+pt)`。
   `factory` 由 `scheduler.New` **同步**调用（[scheduler.go:154-172](../../internal/scheduler/scheduler.go#L154-L172)），
   发生在 HTTP `Serve` 之前，所以 `pluginTokens`/`tokenToPlugin` 两个 map 在服务开始接收请求时
   已经完全建好，**没有并发写 map 的风险**。

实测（假插件校验 `X-Truss-Token`）：

```text
带 token       : data="ok" err=<nil>
无 token 选项   : data= err="runtime: 插件返回状态码 403: {\"error\":\"bad token\"}"
```

即：传了 `WithToken` 就一定带；**没传就静默不带**，且 SDK/插件端在
`TRUSS_HOST_TOKEN` 为空时也会跳过校验（[sdk/serve.go:89-95](../../sdk/serve.go#L89-L95)）。
这条 fail-open 归入 [CR-046](01-install-and-http-auth.md#cr-046)，不重复计。

一个相关的确认：`app` 给插件注入的 `TRUSS_HOST_TOKEN` 是 per-plugin 的 `pt`，
宿主的全局 `token`（安装鉴权用）不再下发给插件——这是 CR-027 修复的预期结果，
插件因此无法自己调用 install/uninstall，这是对的。

---

<a id="cr-047"></a>
## CR-047 调度器 `Stop` 与进行中的 `Start` 仍有 check-then-act 窗口

- **Severity**：P2（生命周期 / 并发）
- **Status**：未复现（20,000 次并发压测 0 次命中；窗口为几条指令），**逻辑窗口可构造**
- **Where**：[internal/scheduler/scheduler.go](../../internal/scheduler/scheduler.go#L225-L255)、[stopLayer](../../internal/scheduler/scheduler.go#L277-L305)、[StopOne](../../internal/scheduler/scheduler.go#L307-L332)

### 现象

第二轮 CR-029 的修法是在置为 running 之前再查一次 `s.stopped`：

```go
s.mu.Lock()
stopped := s.stopped
s.mu.Unlock()
if stopped {
    _ = inst.Runtime.Stop(...)
    inst.set(StateStopped, nil)
    return ErrStopped
}
inst.set(StateRunning, nil)   // <- 检查与置位之间仍然不是原子的
```

交错顺序：

```text
T1 (startOne)                 T2 (Stop)
-------------------------------------------------------------
lock s.mu; stopped=false
unlock
                              lock s.mu; s.stopped=true
                              unlock
                              stopLayer: inst.state == pending -> 跳过
inst.set(StateRunning)
```

结果：`Stop` 已经返回，实例状态是 `running`，运行时**没有被 Stop**。
在 Windows 上父进程退出不会自动带走子进程，这等于留下一个孤儿插件进程。

`StopOne`（卸载路径）同样有窗口：读 `inst.state` 与 `Runtime.Stop` 之间，
`startOne` 可以把状态置成 running。

### 为什么没测出来

`internal/scheduler/race_test.go` 构造的是"`Start` 卡在 `Runtime.Start` 里，
`Stop` 先完成，然后放行 `Start`"——`startOne` 随后会看到 `stopped=true` 并自行清理。
这覆盖了一个交错，但没有覆盖"`Stop` 的扫描发生在检查之后、置位之前"。

20k 次压测（每次 `Start`/`Stop` 两个 goroutine 同时起跑）没有命中，
符合"窗口只有几条指令"的预期，所以判为**未复现但成立**，而不是"已修复"。

### 建议

把"检查 + 置 running"放进同一个 `s.mu` 临界区：

```go
s.mu.Lock()
if s.stopped {
    s.mu.Unlock()
    _ = inst.Runtime.Stop(context.WithoutCancel(ctx))
    inst.set(StateStopped, nil)
    return ErrStopped
}
inst.set(StateRunning, nil)
s.mu.Unlock()
```

`Stop` 已经在持 `s.mu` 时设置 `stopped` 并复制 layers，`stopLayer` 的读取发生在
`Stop` 释放锁之后，两种先后顺序都能得到正确结果。
`StopOne` 则需要与 `startOne` 共用同一把实例锁，或引入 `starting` 状态。

另外：并发调用两次 `Stop` 时，第二次会在第一次还没停完时直接返回 nil
（`s.stopped` 已经是 true）。如果"`Stop` 返回 = 全部停好"是契约，这里也需要等
第一次完成（`sync.Once` + done channel）。

---

<a id="cr-049"></a>
## CR-049 装一个合法的 wasm 插件后，框架下次启动直接退出（存量）

- **Severity**：P2（可用性；当前触发路径有限）
- **Status**：已复现（真机启动）
- **Where**：[internal/app/app.go `factory`](../../internal/app/app.go#L132-L146)、[internal/runtime/exec.go `NewExecFromManifest`](../../internal/runtime/exec.go#L153-L156)、[registry.Install](../../internal/registry/registry.go#L190-L253)

### 现象

`registry.Install` 完全接受 `mode: "wasm"` 的清单（`base()` 测试样本就是 wasm），
`truss build --target=wasm` 虽然暂时拒绝，但手工打一个 zip 或直接调用 registry API 都能装进去。
下次启动时 `app.Run` 会：

```go
sched, err := scheduler.New(manifests, factory)   // 对每个 manifest 调 factory
...
factory := func(m *manifest.Manifest) (runtime.Runtime, error) {
    return runtime.NewExecFromManifest(m, ...)     // wasm -> 返回错误
}
```

`NewExecFromManifest` 明确拒绝非 exec 模式，于是 `scheduler.New` 失败、`app.Run` 返回、
**整个框架起不来**。实测：

```text
$ truss -addr 127.0.0.1:18081 -data <tmp-with-wasm-record>
INFO registry opened root=<tmp> installed=1
truss: 构造调度器失败: scheduler: 为 wasmplug@1.0.0 创建运行时失败: runtime: 清单模式是 "wasm"，不是 exec
exit=1
```

### 影响

- 一个包就能让框架无法启动，而且没有 UI / HTTP 可以卸载它（服务根本没起来），
  只能手工删数据目录。
- 当前触发路径有限：install 端点需要 CR-041 的令牌，手工改 `index.json` 或未来 UI 才会踩到。
  但 M10 之前任何"先装好、以后再跑"的 wasm 包都会变成定时炸弹。
- 这不是"要求实现 wasm"——设计如此（wasm 留 M10）本轮不报；报的是
  **"装得进去、起不来"** 的不一致。

### 建议

三选一，成本都很低：

1. `registry.Install` / `gate.Check` 在 M10 之前显式拒绝 `mode == wasm`
   （返回 400 + 一条结构化诊断"wasm 运行时尚未实现"）；
2. `app.factory` 对 wasm 返回一个"未实现"的 runtime 占位，由 scheduler 记为
   `failed` 但不阻塞其他插件启动；
3. `scheduler.New` 对单插件 factory 失败降级为 `StateFailed`，而不是让整个 `New` 失败。

推荐 1（最早失败、诊断最清楚），并在 ROADMAP M4/M10 里写一句"wasm 包在 M10 前拒绝安装"。
