# 03 · REPL、CLI 与 daemon（M33/M34）

> 对应评审：[README.md](README.md) · 评审版本：`v2.5.6-beta.1` · 代码基线 `0a626c7`

本组关注 REPL 复用 CLI、daemon 生命周期与多项目上下文。未修复项如下。

<a id="cr-245"></a>
## CR-245 [P2] 审批 CLI 文档化的参数顺序不可用；REPL 注入 flags 的位置让所有 `approval` 子命令必败

- **Where**：[cmd/truss/approval.go:20-37](../../cmd/truss/approval.go#L20-L37)、[cmd/truss/approval.go:101-115](../../cmd/truss/approval.go#L101-L115)、[cmd/truss/repl.go:56-79](../../cmd/truss/repl.go#L56-L79)、[cmd/truss/repl.go:101-102](../../cmd/truss/repl.go#L101-L102)、[cmd/truss/help.go:60-63](../../cmd/truss/help.go#L60-L63)
- **Trigger / impact**：
  - `truss approval approve <id> -scope run -by agent` / `truss approval show <id> -project <dir>` 是帮助、usage 和 devnote 展示的调用方式；但 Go `flag.FlagSet.Parse` 遇到第一个非 flag (`<id>`) 即停止，后续 flags 留在 `Args`，随后 `fs.NArg() != 1` → exit 2。`truss run get <id> -json`、`truss plugin open <id> -data ...` 等同类帮助也有相同问题（需要把 flag 放在位置参数前才可用）。
  - REPL `dispatchREPL` 对 `approval` 走 default `prepend(args)`，把 `-addr ... -data ...` 放在 `approval` 子命令之前；`runApproval` 用 `args[0]` 做 switch，立刻报 `未知子命令 "-addr"`。所以 REPL 的 `approval list/show/approve/deny` 全部不可用，不只是参数顺序偏僻。
- **Evidence**：实跑 `truss approval approve apr-1 -scope run -by agent -reason test -data ...` 返回 exit 2 与 usage；静态推演 `hostFlagsForREPL("approval", ["list"], ...)` 得 `-addr ... -data ... list`，`runApproval` 无法识别。
- **Fix direction**：统一 CLI 参数解析（允许 flags 在位置参数后，或修正所有 usage/示例并显式说明 flags 必须在前）；REPL 对 `approval` 采用和 `plugin` 相同的 `subcommand + flags + rest` 注入；加直接调用与 REPL 转发测试。

<a id="cr-246"></a>
## CR-246 [P2] `truss stop` 直接 Kill `truss.pid` 里未经校验的 PID；陈旧文件/PID 复用会终止无关进程

- **Where**：[cmd/truss/serve.go:144-167](../../cmd/truss/serve.go#L144-L167)
- **Trigger / impact**：`stopHost` 只读 pid 文件、`strconv.Atoi`、`os.FindProcess(pid).Kill()`，不校验进程映像、启动时间、data 目录或 health/身份。daemon 崩溃/重启后残留 `truss.pid`，PID 被系统复用时，`truss stop` 会无提示杀掉完全无关的同用户进程（Linux `FindProcess` 甚至不验证存活；Windows 也直接有句柄）。即使 PID 正确，`Kill` 也绕过优雅关闭/子进程清理。
- **Evidence**：独立安全探针把临时 `powershell Start-Sleep` 的 PID 写入临时 `truss.pid`，`bin/truss.exe stop -data <temp>` 返回 0，该无关进程被终止；源码无任何验证分支。
- **Fix direction**：进程记录包含随机启动 token / 创建时间 / 可执行路径，停止前通过只有本宿主知道的本地端点核对身份（如带 PID 的 admin 停止接口）；至少校验 OS 进程身份后发优雅停止信号，PID 已不存在时清理陈旧文件；测试伪造/复用 PID。

<a id="cr-247"></a>
## CR-247 [P2] `listenWithFallback` 的实际端口不回流到 REPL/daemon readiness：连错地址，daemon 假失败并遗留子进程

- **Where**：[internal/app/app.go:89-96](../../internal/app/app.go#L89-L96)、[internal/app/listen.go:70-94](../../internal/app/listen.go#L70-L94)、[cmd/truss/host.go:24-37](../../cmd/truss/host.go#L24-L37)、[cmd/truss/repl.go:39-52](../../cmd/truss/repl.go#L39-L52)、[cmd/truss/serve.go:136-139](../../cmd/truss/serve.go#L136-L139)
- **Trigger / impact**：请求端口被占用时 `app.Run` 绑 `port+1/+2`，只打一条日志；`runHost` 仍把 `opts.Addr` 传给 REPL，REPL 的 `waitHostReady` 和之后注入的命令地址都是原端口——可能连到占位的另一个 Truss 实例并操作错数据。daemon 父进程也只 health-check 原 `addr`：子进程其实已在 fallback 端口运行，父进程 8 秒后报启动失败，返回非零且既不杀子进程也不删 PID 文件。
- **Evidence**：源码返回的 `addr` 只用于日志，没有传回 `runHost`/`startDaemon`；失败分支仅打印日志并 return 1。
- **Fix direction**：让 `app.Run` 通过回调/文件把实际地址暴露给 REPL/daemon 父进程（或 daemon 模式禁用 fallback/把实际 addr 写入状态文件）；daemon 启动失败时终止子进程并清理 PID；加端口占用集成测试。

<a id="cr-248"></a>
## CR-248 [P2] REPL `project use` 用 `os.Chdir` 改整个宿主进程 cwd，并发 HTTP 请求/插件会跟着切项目

- **Where**：[cmd/truss/repl.go:123-139](../../cmd/truss/repl.go#L123-L139)、[internal/app/workflow.go:54-61](../../internal/app/workflow.go#L54-L61)
- **Trigger / impact**：REPL 与宿主在同一进程；`project use` 调 `os.Chdir(root)` 是进程全局的。与此同时另一个 HTTP 客户端调用 `POST /v1/project/run` 时省略 `dir`（或传相对目录），`runProjectWorkflow` 用 `os.Getwd()` 解析，就会执行到 REPL 刚切换的项目；其它依赖 cwd 的代码/插件查找也受影响。文档说“只影响当前终端会话”，实际突破了整个共享宿主。
- **Evidence**：`os.Chdir` 无 per-goroutine 隔离；`runProjectWorkflow` 的起点为 `os.Getwd()`。
- **Fix direction**：把“当前项目”作为 REPL 会话状态传入各子命令（如默认 `dir` 变量），不要改进程 cwd；服务端请求必须显式传绝对项目路径；加并发 REPL project use + HTTP 空 dir 测试。

<a id="cr-260"></a>
## CR-260 [P3] REPL 分词用 `strings.Fields`，不支持引号/转义 → 带空格的 answer/路径/理由被拆散

- **Where**：[cmd/truss/repl.go:163-166](../../cmd/truss/repl.go#L163-L166)
- **Trigger / impact**：`twc answer ... -answer "hello world"`、带空格的 `project use` 路径或 `approval -reason` 会把引号当普通字符、空格当分隔符，参数个数和值都错；没有 shell 执行注入，但无法像正常 CLI 一样表达参数。文档宣称 REPL 复用 CLI 解析，这是用户可见差异。
- **Evidence**：`splitREPLLine` 只 `strings.TrimSpace` + `strings.Fields`，无 quote state。
- **Fix direction**：用支持单/双引号与反斜杠转义的 shlex 风格解析器（或明确只支持无引号并在帮助/提示说明）；为带空格答案、路径和引号写测试。

<a id="cr-262"></a>
## CR-262 [P3] 运行历史 `runRoots` 只枚举内存 projects 与主 workspace；宿主重启后未重新访问项目的历史消失

- **Where**：[internal/app/workflow_runs.go:62-84](../../internal/app/workflow_runs.go#L62-L84)、[internal/app/projects.go:104-120](../../internal/app/projects.go#L104-L120)、[internal/app/project_runtime.go:16-29](../../internal/app/project_runtime.go#L16-L29)
- **Trigger / impact**：`runRoots()` 除 `s.workspaceShared` 外只遍历内存 `s.projects`；重启后 `s.projects` 为空，项目磁盘上的 token/root.txt 从未被加载。之前在某项目独立 workspace 完成的 runs 会在 `truss run list` / `run get` 中消失，直到该项目再次 run/approval 被 touch。`root.txt` 写了却不用于恢复，M34 的“运行历史跨项目”在重启后不成立。
- **Evidence**：无启动时扫描 `dataDir/projects/*/root.txt` 的代码；`runRoots` 只读内存 map。
- **Fix direction**：启动时从项目注册/root.txt 恢复已知项目 root（校验仍存在且 project check 通过）；或将运行索引持久化到 dataDir；加重启后 list/get 其它项目的测试。

