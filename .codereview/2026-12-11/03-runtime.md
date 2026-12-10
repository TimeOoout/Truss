# 03 · Runtime（External / Exec）

本文件只覆盖 `internal/runtime` 的 External 子进程实现。
Native/WASM 尚未实现，不在本次代码评审范围内。

---

## CR-002 `Exec` 重启会 panic：`close of closed channel`

- **Severity**：P0（崩溃）
- **Status**：已复现
- **Where**：[internal/runtime/exec.go](../../internal/runtime/exec.go#L59-L60)、[internal/runtime/exec.go](../../internal/runtime/exec.go#L137-L203)、[internal/runtime/exec.go](../../internal/runtime/exec.go#L168-L172)

### 现象

`Exec` 在构造时创建一个 `exited` channel：

```go
exited: make(chan struct{}),
```

每次 `Start` 都启动一个 goroutine 等待进程退出并关闭它：

```go
go func() {
    _ = cmd.Wait()
    close(e.exited)
}()
```

但 `exited` 没有在每次 `Start` 时重新创建。第一次 `Start` 失败（例如启动超时）后，`started` 仍为 false、`stopped` 仍为 false，调用方很自然地会重试 `Start`；第二次 `Wait` goroutine 会再次 `close` 同一个 channel，直接 panic。

### 证据

临时测试（未提交，已删除）：

```go
e, _ := NewExec(os.Args[0], []string{"-test.run=^$"},
    WithEnv("TRUSS_TEST_PLUGIN=1", "TRUSS_TEST_PLUGIN_DELAY_MS=1500"),
    WithTimeouts(100*time.Millisecond, 0, 0),
)
err := e.Start(context.Background()) // 期望 ErrTimeout
e.startupTimeout = 5 * time.Second
err = e.Start(context.Background())  // 重试
_ = e.Stop(context.Background())
```

输出：

```text
panic: close of closed channel

goroutine ... [running]:
github.com/TimeOoout/truss/internal/runtime.(*Exec).Start.func1()
    internal/runtime/exec.go:171
```

### 建议

- 每次 `Start` 新建 `exited`（在 `Start` 成功/失败路径上正确重置）；
- 或者把 `Exec` 定义成**一次性对象**：Stop/Start 失败后返回 `ErrStopped`/`ErrNotRestartable`，由上层重新 `NewExec`；
- 不要用 `sync.Once` 掩盖状态问题——真正的问题是“一个对象是否允许重启”没有定义；
- 如果允许重启，`cmd`、`addr`、`started`、`stopped`、`exited`、`stderr` 都要有清晰的生命周期。

### 测试

- 第一次 `Start` 超时 → 第二次 `Start` 不 panic，且行为符合定义（成功或返回明确错误）；
- `Stop` 后 `Start` 返回 `ErrStopped`；
- 两次成功 `Start` 返回 `ErrAlreadyStarted`（已有测试覆盖，但只覆盖了成功启动后的重复启动）。

---

## CR-007 `Health` 的 `healthTimeout` 不是真正的请求超时

- **Severity**：P1（挂起 / 资源占用）
- **Status**：代码阅读
- **Where**：[internal/runtime/exec.go](../../internal/runtime/exec.go#L210-L251)

### 现象

`Health` 先算 `deadline := time.Now().Add(e.healthTimeout)`，但 HTTP 请求用的是调用方 `ctx`：

```go
req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+PathHealth, nil)
...
resp, err := e.client.Do(req)
```

`healthTimeout` 只在请求返回后、检查 `time.Now().After(deadline)` 时才生效。如果插件接受 TCP 连接但永不返回响应，`Do` 会一直阻塞——除非调用方恰好传了带 deadline 的 ctx。

现有测试 `TestExecLifecycle` 传的是 `context.Background()`，只覆盖了正常响应，没有覆盖“只 accept 不响应”。

### 建议

- 每次尝试从剩余时间派生一个 `context.WithTimeout`：

```go
remaining := time.Until(deadline)
attemptCtx, cancel := context.WithTimeout(ctx, remaining)
defer cancel()
req, err := http.NewRequestWithContext(attemptCtx, ...)
```

- 给 `http.Client` 设置 `Timeout`（作为兜底），或者为 `Transport` 设置 `ResponseHeaderTimeout`；
- `Health` 循环里同时检查 `e.exited`，进程已退出时快速失败，而不是重试到 deadline；
- 加“accept 后不响应”的测试：服务端只 `net.Listen`，不读/不写，断言 `Health` 在约 `healthTimeout` 内返回 `ErrUnhealthy`/`ErrTimeout`。

### 注意

`Health` 当前固定请求 `GET /health`，完全忽略 manifest 的 `health.type` / `health.tool`，见 CR-015。

---

## CR-008 响应体和 stdout 没有上限

- **Severity**：P1（内存 / 阻塞）
- **Status**：代码阅读
- **Where**：[internal/runtime/exec.go](../../internal/runtime/exec.go#L177-L188)、[internal/runtime/exec.go](../../internal/runtime/exec.go#L228)、[internal/runtime/exec.go](../../internal/runtime/exec.go#L297-L300)

### 现象

三个无界读取点：

1. **Health 响应**：

```go
_, _ = io.Copy(io.Discard, resp.Body)
```

一个健康检查响应可以无限大，宿主会全部读进内存/丢弃。

2. **Call 响应**：

```go
var out CallResponse
if err := json.NewDecoder(resp.Body).Decode(&out); err != nil { ... }
```

`CallResponse.Data` 是 `json.RawMessage`，解码器会把整个响应读进内存；没有大小上限。

3. **stdout scanner**：

```go
sc := bufio.NewScanner(stdout)
```

`bufio.Scanner` 默认单行 token 上限 64 KiB。插件如果打印一行超过 64 KiB：

- `Scan()` 返回 false，scanner 停止；
- `addrCh` 被关闭，`Start` 可能误判“插件在启动阶段退出”；
- 如果发生在地址上报之后，scanner 不再排空 stdout，管道写满后插件会阻塞。

### 建议

- 给 Health/Call 响应设置明确上限（例如 1 MiB / 8 MiB），用 `io.LimitReader` + 超限错误；
- 对 `CallResponse` 增加最大嵌套/最大字节校验；
- stdout 使用 `bufio.Reader` 或 `Scanner.Buffer(make([]byte, 64*1024), maxLine)`，并显式处理超长行：记录错误、杀进程、返回结构化诊断；
- 所有上限做成常量/可配置，写进文档，不要靠“插件应该不会这样”。

### 测试

- Health 返回超大 body → 宿主在限制内失败；
- Call 返回超大 body → 宿主在限制内失败；
- 子进程打印超长 stdout 行 → 宿主不会卡死，返回明确错误。

---

## CR-011 External 插件的信任边界没有闭合

- **Severity**：P1（安全 / 产品边界）
- **Status**：代码阅读 + 设计判断
- **Where**：[internal/runtime/exec.go](../../internal/runtime/exec.go#L151-L153)、[internal/runtime/runtime.go](../../internal/runtime/runtime.go#L19-L36)、[docs/manifest.md](../../docs/manifest.md#L187-L198)

### 现象

`Start` 里：

```go
cmd := exec.Command(e.command, e.args...)
cmd.Env = append(os.Environ(), e.env...)
```

这会把宿主完整的环境变量传给插件，包括可能的 API token、代理凭据、云厂商密钥、`PATH` 等。External 插件本身是任意可执行文件，运行在用户权限下：

- 它能直接读写用户文件、访问网络，不经过未来的 Bus/能力网关；
- manifest 里的 `capabilities.requires` 只是声明，进程边界没有强制；
- `observed` / `pluginRefs` 等是自述的，插件行为不受宿主约束。

对一个“执行 LLM 生成代码”的产品，这是最大的产品风险。Native WASM 沙箱尚未实现，所以当前实际可运行路径只有 External。

### 建议（按阶段）

1. **短期**：明确 External 只适用于开发者/实验环境；README/文档写清“不是安全沙箱”；
2. **最小加固**：只传白名单环境变量（`PATH`、必要的 locale），不要把 `os.Environ()` 全量传入；给插件独立临时目录/工作目录；限制参数/可执行文件来源；
3. **产品化前**：Windows 上评估 AppContainer、Job Object、受限 token、文件系统/网络限制；Linux/macOS 对应 sandbox（namespace/seccomp 或 sandbox profile）；
4. **能力网关**：Bus 鉴权只能约束“经宿主的调用”，不能约束子进程自己的系统调用；文档不要把两者混为一谈；
5. 如果短期做不到沙箱，至少不要把 External 默认暴露给普通用户安装的插件。

### 测试/评审清单

- 插件进程能看到哪些环境变量？是否有敏感值？
- 插件能否访问用户主目录/网络？这是设计接受的吗？
- 是否有最小权限的启动配置（工作目录、env、stdio）？
- 文档是否明确“External = 任意代码，不是沙箱”？

---

## CR-015 `health.type`/`tool` 被忽略

- **Severity**：P2（规格/实现）
- **Status**：代码阅读
- **Where**：[internal/runtime/exec.go](../../internal/runtime/exec.go#L110-L134)、[internal/manifest/manifest.go](../../internal/manifest/manifest.go#L178-L188)、[internal/manifest/manifest.go](../../internal/manifest/manifest.go#L327-L337)

### 现象

Manifest 的 `Runtime.Health` 有：

```go
Type      string // call / tcp / none
Tool      string
TimeoutMs int
```

但：

- `NewExecFromManifest` 只用了 `TimeoutMs`；
- `Exec.Health` 固定 `GET /health`；
- `manifest.Validate` 的 M-005 只检查 `entry`/`command`，不校验 `health.type` 是否合法、`health.tool` 是否存在；
- docs 的示例用 `health.type: "call"` + `tool`，但 Runtime 不会调用该工具。

### 建议

- 二选一：
  - v1 明确只支持 HTTP `/health`，把 `Type/Tool` 从 spec 删除或标“未实现”；
  - 或实现 `call`（调用 `Call(ctx, tool, nil)`）、`tcp`（连接 host:port）、`none`；
- 无论如何，M-005 应校验 `health.type` 枚举；`type=call` 时校验 `tool` 存在；
- 加对应结构规则测试。

---

## 其他低优先级运行时观察

- **`cmd.Wait` 与 stdout 读取的时序**：`Start` 在 stdout scanner 还在读的时候就启动了 `cmd.Wait()`。`os/exec` 文档明确说在 `StdoutPipe` 读完前调用 `Wait` 是不正确的；当前依赖“地址行通常先到”才能工作。更稳的做法是用 `cmd.Stdout` 注入自己的 writer，或先排空 stdout 再 `Wait`。这与 CR-008 一起修。
- **`Stop` 阻塞在 `Start` 的互斥锁后面**：`Start` 持有 `e.mu` 直到拿到地址或超时（默认 10s）；此时 `Stop` 无法取消启动。调度器关闭时可能卡住。建议 `Start` 只锁状态读写，等待启动结果时释放锁，或支持 `Stop` 取消启动。
- **`normalizeAddr` 接受任意 host/scheme**：插件可以把地址报成任意主机；宿主随后把调用数据 POST 过去。External 插件本来就有网络权限，所以不是新增边界，但宿主不应盲目信任非 loopback 地址；至少校验 host 是 `127.0.0.1`/`::1`。
- **`lineBuffer.Write` 按每次 Write 切行**：一次 Write 可能是半行，`strings.Split` 会把半行当独立行；stderr 诊断可能被拼接错。建议保留 buffer，按 `\n` 分行，`Flush`/`Close` 时处理残余。
- **`Stop` 没有关闭 `http.Client` 的空闲连接**：子进程退出后 transport 可能保留 idle conn；对当前一次性对象影响很小，但如果允许重启，建议 `CloseIdleConnections`。
- **`cmd.Dir` 未设置**：插件的工作目录是宿主当前目录，不是插件目录；对相对路径/临时文件的行为不明确。安装器实现时要定义。
- **`TRUSS_ADDR` 协议没有认证**：任何本机进程都能直接访问插件的 `/call`；这不是宿主与插件之间的认证边界，但产品化时值得记录。
