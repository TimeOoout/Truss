# 本轮 findings（一）：wasm / Python / SDK

## CR-111（P2）Wasm.Call 超时后读 goroutine 泄漏，后续调用可能与旧读并发

- **位置**：`internal/runtime/wasm.go:370-380`（`Call` 内每个循环都 `go reader.ReadBytes('\n')`）。
- **现象**：一次 `Call` 超时（`case <-timer.C: return ErrTimeout`）后，为读取应答而启动的 goroutine 仍阻塞在
  `reader.ReadBytes`；runtime 没有失败标记/重启。下一次 `Call` 又启动第二个 goroutine 读同一个
  `bufio.Reader` → 两个 reader 并发、旧应答被新调用误消费/错配 id，`bufio.Reader` 本身也不并发安全。
- **原因**：超时直接 return，无取消读循环的机制；`Wasm` 的 `started/stopped/failed` 未在超时后置失败。
- **建议**：超时后标记 runtime 失败并 `Stop`（或把读循环改成单个长期 reader goroutine + 每 id channel）；
  同时覆盖 Start ready 超时的同类泄漏（`wasm.go:207`）。

## CR-112（P2）PATH 中的 Microsoft Store python alias 会挡住自动下载

- **位置**：`internal/runtime/python.go:39`（`PythonOnPath` 只做 `exec.LookPath`）、`internal/app/python.go:28`。
- **现象**：Windows 常见的 `%LOCALAPPDATA%\Microsoft\WindowsApps\python.exe` alias 会被 `LookPath("python")`
  命中并返回；宿主因此不会走 toolchain 下载，真正启动时该 alias 报 “Python was not found; run without
  arguments to install from the Microsoft Store…”。我在本地不设 `TRUSS_PYTHON` 跑 `TestPythonRuntimeCall`
  时复现了这句话；项目路径默认下载 E2E（0058）必须临时把 WindowsApps 从 PATH 去掉才能验证下载。
- **建议**：PATH 候选需要试跑 `python -c ...` 验证可用；失败后继续下一个候选/自动下载；
  或优先 managed toolchain 再 PATH。

## CR-113（P2）托管 embeddable Python 无 venv/pip：声明 dependencies 的插件默认不可启动

- **位置**：`internal/toolchain/python.go` 固定下载 Windows embeddable zip；`internal/app/python_venv.go`。
- **现象**：`requiresPython` 版本检查可过，但 `dependencies` 非空时 `python -m venv` 失败（embeddable 无 venv/ensurepip）；
  devnote 0059 把它记录为限制，但对用户而言“自动下载 + venv 自检”两个已交付能力组合起来默认不可用。
- **建议**：在默认 toolchain 里补完整 Python 分发（或自动下载 venv-capable 发行版），或者提供清晰的
  `truss toolchain python` 安装路径/文档提示；至少这是 M11 未闭合项，不应在验收摘要里只写“已落地”。

（另：Python 的 `call`/事件总线尚无真宿主 E2E，`TRUSS_UV` 的 uv 安装路径未实测；见 CR-114。）
