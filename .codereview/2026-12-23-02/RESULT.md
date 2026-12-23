# 第十七轮结果：Truss 全仓独立 CR（未修记录）

- 轮次：`2026-12-23-02`
- 被评审基线：`7cafdfd`（全仓快照；相对根提交 `493fd9d` 全量 702 个文件，约 4.5 万行 Go 及 Go/Python SDK、插件与模板脚本）
- 状态：**未修记录**。本轮只做 CR 与双验证器复核，没有修改任何生产代码；10 条 finding **全部未修**，尚未做修复与修复后独立复验。
- 结论：确认 10 条 finding（**P1 ×4、P2 ×5、P3 ×1**）：CR-361～CR-370。
- 行号口径：下文所有 `文件:行号` 与代码摘录均来自固定提交 `7cafdfd`（等价于 `git show 7cafdfd:<path>`）。

## 验证方式与总体结论

- 每条候选均由**两个独立验证器**（验证器 A、验证器 B）在互不可见对方结论的前提下，直接用 Read/Grep 重读源码核对：是否存在、`file:line` 是否准确、触发路径是否成立、级别是否合理、是否为既有设计/台账已覆盖的预期行为。
- 结果：10 条**全部存在性 2/2 确认、行号均判定准确、无纯误报**；同时核查 `.codereview/ledger.json` 既有 360 条台账，未发现重复条目。
- 级别分歧与仲裁：
  - **CR-362**：验证器 A 记 major（守卫核心目的被绕过），验证器 B 记 minor（hook 定位为 opt-in 的 best-effort 软约束）；本台账取中记 **P2**，分歧保留在 CR-362「验证」小节。
  - **CR-365**：验证器 B 指出 `twc/round/recovery.go` 文件头注释称有意把非法 journal“left for the normal error path”，可议降级；但该“普通错误路径”并无恢复出口（finish 与过期接管 start 都会永久失败），本台账仍记 **P1**，理由保留在 CR-365「验证」小节。
  - 其余 8 条两验证器级别判断一致。
- 本轮未运行 `go test` / `go vet` / `go build`，未启动宿主复现；所有触发路径为静态分析结论。修复轮应先补对应回归测试，再做运行态验证与独立复验。

## 逐条 finding（全部未修）

- **CR-361 [P1] 未修：`/v1/build` 粘贴源码用未校验的 publisher 拼目录并先删后写**
  - **位置**：`internal/adapters/httpapi/build.go:84-118`（第 91 行拼 `srcDir`、第 92 行 `os.RemoveAll`、第 96 行 `writeSourceFiles`、第 115 行才 `checkPublisherPath`）；`internal/adapters/httpapi/build.go:173-183`（`checkPublisherPath` 规则）；`internal/adapters/httpapi/build.go:223-238`（`parseIdentity` 只校验 `name`）。
  - **代码证据**：
    ```go
    // internal/adapters/httpapi/build.go
     84    n, p, err := identityFromFiles(req.Files)
     ...
     91    srcDir = filepath.Join(dataDir, "src", filepath.FromSlash(publisher), name)
     92    if err := os.RemoveAll(srcDir); err != nil {
     ...
     96    if err := writeSourceFiles(srcDir, req.Files); err != nil {
     ...
    115    if err := checkPublisherPath(publisher); err != nil {
    ...
    173 func checkPublisherPath(p string) error {
    174    if strings.Contains(p, "..") || strings.ContainsAny(p, `\\`) || strings.HasPrefix(p, "/") {
    175        return fmt.Errorf("publisher 含非法字符: %q", p)
    ...
    237    return meta.Name, strings.ToLower(strings.TrimSpace(meta.Publisher)), nil
    ```
  - **根因**：`parseIdentity` 只拒绝 `name` 含 `/`、`\`、`..`（第 234 行），`publisher` 仅做 `ToLower/TrimSpace` 就返回；调用方拿到 `publisher` 后直接拼 `srcDir` 并执行 `RemoveAll` 与写文件，`checkPublisherPath` 被放在这之后。`filepath.Join` 会对结果做 `Clean`，`..` 段会被折叠，`publisher="../../../../tmp/victim"` 可让 `srcDir` 落到 `dataDir/src` 之外；`filepath.FromSlash` 在 Windows 上还会把 `/` 转成 `\`。
  - **触发路径**：携带 admin 令牌 `POST /v1/build`，请求体 `files` 中的 `plugin.json` 写 `{"name":"x","publisher":"../../../../tmp/victim"}`（`name` 保持合法）。服务端先 `os.RemoveAll` 目标目录，再写入 `files` 中的相对文件，之后才 `checkPublisherPath` 返回 400。
  - **影响**：可删除 `data/src` 之外的任意可由该 publisher+name 拼出的目录，并向其写入攻击者命名的文件（文件名仍受 `writeSourceFiles` 的相对路径校验约束）；破坏发生后才报 400。该端点需要 admin 令牌，但校验顺序违反端点自身承诺的不变量（第 114 行注释“publisher 会进目录名：…不允许 `..` 或绝对路径”）。
  - **验证**：2/2 确认；两验证器行号准确；均认为需 admin 令牌前提下属 major、可记 P1。
  - **修复建议**：在 `identityFromFiles`/`identityFromDir` 之后、构造 `srcDir` 之前调用 `checkPublisherPath`；对 `filepath.Join(dataDir, "src", ...)` 结果再做一次 `Clean` 后必须位于 `filepath.Join(dataDir, "src")+sep` 前缀内的断言；确保 `RemoveAll` 与写文件只发生在校验通过之后。
  - **回归测试建议**：为 `files` 模式补 publisher 含 `..`、绝对路径、反斜杠、`github.com/foo` 合法反向域名的用例，断言非法 publisher 不会创建、也不会删除目标路径（可在临时 dataDir 中预置哨兵目录验证未被删除）。

- **CR-362 [P2] 未修：Bash 只读前缀未过滤 shell 元字符，链式命令绕过 pre-tool 守卫**
  - **位置**：`cmd/truss/hook.go:65-80`（`guardedToolEvent`，只读前缀分支 `75-79`）；`cmd/truss/hook.go:289-301`（pre-tool 分支）。
  - **代码证据**：
    ```go
    // cmd/truss/hook.go
     68    if strings.ContainsAny(cmd, ">\n") {
     69        return true
     70    }
     71    lower := strings.ToLower(cmd)
     72    if strings.HasPrefix(lower, "truss plugin call ") && !strings.ContainsAny(lower, "&|;<>`$()") {
     73        return false
     74    }
     75    for _, prefix := range []string{"ls", "dir", "pwd", "cat ", "type ", "echo ", "rg ", "grep ", "git status", "git diff", "git log", "git show", "git branch", "git rev-parse"} {
     76        if lower == prefix || strings.HasPrefix(lower, prefix+" ") || strings.HasPrefix(lower, prefix) && strings.HasSuffix(prefix, " ") {
     77            return false
     78        }
     79    }
    ...
    290    if guardedToolEvent(event) {
    291        round := activeRoundIn(pjDir)
    292        if round == nil {
    293            res.Decision = "block"
    ```
  - **根因**：`guardedToolEvent` 对写操作类命令返回 true，pre-tool 才会要求存在活动 round。函数在第 68 行只拦 `>` 与换行；第 72 行对 `truss plugin call ` 显式检查了 `&|;<>`$()` 元字符；但第 75-79 行的只读前缀循环只做 `HasPrefix`/`HasSuffix`，完全没有元字符过滤。因此 `cat x; rm -rf y`、`echo ok && del x`、`ls | ...` 等以只读词开头、后用控制符追加写操作的命令返回 false（不守卫）。
  - **触发路径**：agent 的 Bash/Shell 命令以只读前缀开头（如 `cat `、`echo `、`ls` 后跟空格或命令结束）但用 `;`、`&&`、`||`、管道追加了写操作；`hookDecision` 的 `pre-tool` 分支因 `guardedToolEvent` 为 false 直接跳过活动 round 检查。
  - **影响**：opt-in 的“防绕过 hook”被绕过：agent 可在没有 `truss round` 的情况下修改文件，round 与 journal 审计缺失，`goal` 对 round 归属的校验也不再触发拦截。现有 `cmd/truss/hook_test.go` 只覆盖了 `>` 重定向与 `truss plugin call` 的元字符用例，没有只读前缀链式命令用例。
  - **验证**：2/2 确认存在、行号准确；**级别分歧**：验证器 A 记 major（守卫核心目的被绕过），验证器 B 记 minor（hook 定位 best-effort 软约束，且依赖客户端遵守 hook 决策）——本台账取中记 **P2**。
  - **修复建议**：把第 72 行的元字符检查同样应用到只读前缀分支：仅当命令不含 `& | ; < >` 反引号 `$` `(` `)` 且满足只读前缀判定时才返回 false；或先对命令做一次 shell 控制符切分，只对单条简单命令做前缀白名单判定。
  - **回归测试建议**：为 `guardedToolEvent` 补 `cat x; rm -rf y`、`echo hi && del x`、`ls | tee out`、`git status; touch x` 等必须返回 true 的用例，同时保留 `cat README.md`、`git status`、`truss plugin call x T` 返回 false 的用例。

- **CR-363 [P1] 未修：Python SDK `__truss_event` 分支不写调用深度，发布环检测失效**
  - **位置**：`sdk/python/truss_sdk.py:199-222`（`__truss_event` 分支 `200-213`，设置 `_call_ctx.depth` 只在工具分支 `219-222`）；`sdk/python/truss_sdk.py:139`（`call` 用 `depth+1`）、`147-150`（`publish` 用 `depth`）。
  - **代码证据**：
    ```python
    # sdk/python/truss_sdk.py
    139    depth = getattr(_call_ctx, "depth", 0) + 1
    ...
    149    depth = getattr(_call_ctx, "depth", 0)
    150    _host_request("/v1/bus/publish", {"topic": topic, "data": data}, {"X-Truss-Call-Depth": str(depth)})
    ...
    200    if method == "__truss_event":
    ...
    207        for handler in handlers:
    208            handler(data)
    ...
    212        self._reply(200, body)
    213        return
    214    tool = tools.get(method)
    ...
    219        try:
    220            _call_ctx.depth = int(self.headers.get("X-Truss-Call-Depth", "0") or "0")
    221        except ValueError:
    222            _call_ctx.depth = 0
    ```
  - **根因**：Python SDK 使用 `ThreadingHTTPServer`，每个请求在新线程处理，`_call_ctx = threading.local()` 在新线程中没有任何属性。`do_POST` 只在工具分支把 `X-Truss-Call-Depth` 写入 `_call_ctx.depth`；`__truss_event` 分支直接分发 `handler(data)` 返回，未设置深度。于是事件 handler 内 `publish()` 的 `getattr(..., 0)` 恒为 0、`call()` 恒为 1。对比 Go SDK（`sdk/serve.go:117-127`）在事件/工具分流之前就解析 `X-Truss-Call-Depth` 并注入 ctx 的 `deliverEvent`。宿主侧 `internal/adapters/httpapi/bus.go:54-58` 从该头恢复 depth 放入 capability ctx；`internal/app/bus.go:40-46` 以 `capability.MaxPluginCallDepth`（3）封顶拒绝可能的发布环，第 74 行以 `depth+1` 生成 `childCtx` 投递。
  - **触发路径**：Python 插件 `subscribe(topic, handler)` 后在 `handler` 内再次 `publish(topic, ...)`（自订阅）。宿主投递事件带 `X-Truss-Call-Depth: 1`，但事件线程丢弃该头；handler 再发布时深度报 0，宿主认为是一次未嵌套的新发布并以深度 1 再次投递，环检测永不触顶；独立事件循环中每次被调度触发都会再次排队下一次投递。事件 handler 内发起的 `call` 也固定以深度 1 上报，绕过插件嵌套调用深度上限。
  - **影响**：Python 插件的自订阅可形成持续事件投递循环，长期占用宿主与插件线程与 CPU；事件 handler 的 `call` 嵌套深度上限失效。Go SDK 与 WASM SDK 不受影响。
  - **验证**：2/2 确认；两验证器均记 major（与既有 CR-200 同类：Go SDK 缺深度头导致发布环 → P1，本项同记 P1）。
  - **修复建议**：在 `do_POST` 分流 `__truss_event` 与工具之前统一解析 `X-Truss-Call-Depth` 并写入 `_call_ctx.depth`（`try/except ValueError` 落 0），删除工具分支里重复的设置；事件线程内 `publish/call` 复用该深度。
  - **回归测试建议**：补 Python SDK 事件自订阅测试：宿主/桩服务投递 `__truss_event`（带深度头）→ handler 内 publish → 断言下一次 `/v1/bus/publish` 携带的 `X-Truss-Call-Depth` 为投递深度（+1 后的值），并断言深度达到上限时宿主拒绝。

- **CR-364 [P1] 未修：WASM 自订阅的延迟投递带着重入标记，被 wasm 重入守卫拒绝**
  - **位置**：`internal/platform/runtime/wasm.go:403-414`（第 404 行重入守卫、第 414 行写入 `wasmCallKey`）；`internal/platform/runtime/wasm.go:436`、`500-512`（`callCtx` 传入 `replyCapability`）；`internal/app/bus.go:74-98`（自订阅延迟投递 `81-93`，第 85 行 `context.WithoutCancel(childCtx)`）。
  - **代码证据**：
    ```go
    // internal/platform/runtime/wasm.go
    403 func (w *Wasm) Call(ctx context.Context, method string, in json.RawMessage) (json.RawMessage, error) {
    404    if ctx.Value(wasmCallKey{}) == w {
    405        // 同一调用栈里的重入（如 wasm 工具内 Publish 给自订阅 topic → bus 同步投递回本实例）不能等信号量。
    406        return nil, fmt.Errorf("runtime: wasm 重入调用被拒")
    407    }
    ...
    414    ctx = context.WithValue(ctx, wasmCallKey{}, w) // 能力回调的 ctx 带此标记 → 可识别重入
    ...
    436    callCtx, cancelCall := context.WithTimeout(ctx, timeout)
    ...
    506        if err := w.replyCapability(callCtx, env.HostID, env.Capability, env.Args, stdinW); err != nil {
    ```
    ```go
    // internal/app/bus.go
     74    childCtx := runtime.WithCallDepth(ctx, depth+1)
     ...
     81    if sub == caller {
     82        // 自订阅：排队到本次调用返回后、workflow 下一节点启动前 drain（AfterCallByName），
     83        // 避免当前工具同步重入同一实例。独立超时 + 失败审计。
     84        if !sched.AfterCallByName(sub, func() {
     85            dctx, cancel := context.WithTimeout(context.WithoutCancel(childCtx), 30*time.Second)
     86            defer cancel()
     87            if _, derr := sched.CallByName(dctx, sub, bus.EventToolName, payload); derr != nil && s.logf != nil {
     88                s.logf("bus.publish.delivery.failed", map[string]any{"subscriber": sub, "topic": topic, "error": derr.Error()})
     89            }
     90        }) {
    ```
  - **根因**：`Wasm.Call` 用 context value `wasmCallKey{}` 标记“当前 ctx 属于对实例 `w` 的一次调用”，以防止能力回调同步重入。该标记随 `callCtx` 进入能力回调（`wasm.go:506 → replyCapability → execCapability → internal/host/pluginruntime.go:203` 的 `deps.BusPublish(ctx, ...)`）。自订阅改为 `AfterCallByName` 延迟投递后，`bus.go:85` 用 `context.WithoutCancel(childCtx)` 派生 `dctx`——它**保留父 ctx 的所有 value**，包括 `wasmCallKey{w}`；drain 时 `Scheduler.Call` → `Wasm.Call(dctx)` 命中第 404 行守卫直接返回“wasm 重入调用被拒”。第 405 行注释本身仍描述“bus 同步投递回本实例”的旧模型，与实际延迟投递路径已不一致。
  - **触发路径**：wasm 插件订阅某 topic，并在工具执行中 `Publish` 同一 topic（自订阅）。宿主 `busPublish` 走 `AfterCallByName` 排队并在本次调用 `endCall` 后 drain（`internal/platform/scheduler/scheduler.go:583-590`），延迟调用带着标记进入 `Wasm.Call` 被拒。
  - **影响**：M22 事件总线为 wasm 插件提供的自订阅回调永远不触发，事件被静默丢弃，只在宿主日志留下 `bus.publish.delivery.failed`（`subscriber/topic/error="runtime: wasm 重入调用被拒"`）；其它类型插件不受影响。
  - **验证**：2/2 确认、行号准确；均记 major（功能协议断裂、既有修复引入的回归）。
  - **修复建议**：不要把重入判定放在会被 `WithoutCancel` 跨延迟边界保留的 context value 上：可提供 `runtime.WithoutCallMarker(ctx)` 供 `busPublish` 的自订阅延迟 ctx 使用，或改用仅在**同步能力回调作用域**内有效的 per-Call 标记（例如在 `replyCapability` 前后加/去标记，或使用单独的非继承 key 并在延迟投递闭包中显式剥离）。
  - **回归测试建议**：在 `internal/app` 或调度器集成测试中用 wasm 假 runtime/桩插件覆盖“工具内 Publish 到自订阅 topic → AfterCallByName drain → 收到 `__truss_event`”路径，断言投递成功而非 `delivery.failed`；保留 wasm 同步重入仍被拒的测试。

- **CR-365 [P1] 未修：活动 round 的 journal 损坏后无法自愈，round 协议永久卡死**
  - **位置**：`twc/round/recovery.go:30-37`（校验失败只 `seen=true` 不入 `journals`）、`39-75`（两个修复分支）、`76-80`（清理跳过无 `journals` 条目）；`twc/round/round.go:200-207`（lease 过期接管调用 `buildFinishJournal`）；`twc/round/round.go:319-322`（finish 调用 `buildFinishJournal`）；`twc/round/journal.go:528-533`（`buildFinishJournal` 第一步 `s.Journal` 失败即返回）。
  - **代码证据**：
    ```go
    // twc/round/recovery.go
     32    for _, id := range ids {
     33        seen[id] = true
     34        if j, jerr := s.Journal(id); jerr == nil {
     35            journals[id] = j
     36        }
     37    }
     38    changed := false
     39    if st.Round != nil && st.Round.Status == "started" {
     40        id := st.Round.ID
     41        if !seen[id] {
     ...
     54        } else if j, ok := journals[id]; ok && j.Outcome != "" {
     ...
     76    for _, id := range ids {
     77        j, ok := journals[id]
     78        if !ok || j.Outcome != "" {
     79            continue
     80        }
    ```
    ```go
    // twc/round/round.go
    204        jOld, jerr := s.buildFinishJournal(old, Handoff{}, true, FinishOptions{})
    205        if jerr != nil {
    206            return StartResult{}, fmt.Errorf("旧 round journal 过期落定失败: %w", jerr)
    207        }
    ...
    319    j, err := s.buildFinishJournal(done, handoff, false, opts)
    320    if err != nil {
    321        return FinishResult{}, fmt.Errorf("finish journal 校验失败: %w", err)
    322    }
    ```
    ```go
    // twc/round/journal.go
    529 func (s *Store) buildFinishJournal(done Round, handoff Handoff, expired bool, opts FinishOptions) (Journal, error) {
    530    j, err := s.Journal(done.ID)
    531    if err != nil {
    532        return Journal{}, fmt.Errorf("读取 journal 失败（不会覆盖已有记录）: %w", err)
    533    }
    ```
  - **根因**：`recoverCrashState` 用 `seen[id]=true` 标记“文件存在”，但仅当 `Journal(id)` 校验成功才放进 `journals`。当活动 `st.Round`（status=started）对应的 journal 文件存在但内容非法时：第 41 行 `!seen[id]` 为假、第 54 行 `journals[id]` 不存在，两个修复分支都不命中；第 76-80 行清理循环因 `!ok` 直接 `continue`。state 保持原样，而之后所有需要读取该 journal 的操作都失败：`FinishWithOptions`（319-322）与 lease 过期接管的 `StartWithOptions`（204-207）都调用 `buildFinishJournal`，第一步 `s.Journal` 即返回错误。`Renew` 只能续租不能修复；`recovery.go` 文件头注释虽称“Invalid journal files are left for the normal error path”，但该“普通错误路径”没有任何恢复出口。
  - **触发路径**：当前 started round 的 journal 文件（`<stateDir>/rounds/<id>.json`）变成非法内容（0 字节、截断、字段损坏或外部改写）。注意 `writeJournal` 先写临时文件再 rename 但未对临时文件 `Sync`（`twc/round/journal.go:123-136`），掉电/崩溃后存在 journal 未持久化或损坏的窗口。
  - **影响**：项目既不能 `finish` 也不能通过 lease 过期被新 round 接管，所有 `round start`/`finish` 永久报“读取 journal 失败/旧 round journal 过期落定失败”，只能人工删除或修复 `rounds/<id>.json`（同时清理 state）。
  - **验证**：2/2 确认、行号准确；两验证器均记 major。验证器 B 备注：恢复代码注释表明“有意保留非法 journal 给错误路径”，可议降级；但静态推演显示 finish 与接管 start 都无可用出口，且现有测试未覆盖该分支，本台账维持 P1。
  - **修复建议**：恢复时把“属于当前 started round、文件存在但 `Journal()` 校验失败”视为损坏：备份原文件并终态化该 round（outcome 记 failed/expired，写入明确 summary，推进 `StateVersion`），或提供显式 repair 入口；至少让 `StartWithOptions` 在旧 journal 不可读时可按“损坏”路径接管。另为 `writeJournal` 补临时文件 `Sync`（及目录同步），缩小 journal 作为提交点的持久化窗口。
  - **回归测试建议**：在 `twc/round` 补“活动 round journal 写坏为 `{bad` / 0 字节 → `OpenStore` → `FinishWithOptions` 与过期 `StartWithOptions` 均可继续”的用例；若选择保留人工修复语义，则至少让错误信息给出可执行的修复步骤并在 `Recovery` 计入损坏标记。

- **CR-366 [P2] 未修：一次性审批 grant 的检查与消费非原子，并发请求可重复放行**
  - **位置**：`internal/platform/capability/capability.go:144-158`（`checkOnly` 与 `consumeApproved`）、`internal/platform/capability/capability.go:440-461`（`prepare`，第 447 行 `checkOnly`、第 459 行 `consumeApproved`）；`internal/platform/capability/approvals.go:271-276`（`Allow`）、`278-302`（`Check`）、`303+`（`Consume` 返回 `bool`）。
  - **代码证据**：
    ```go
    // internal/platform/capability/capability.go
    138    if p.allowlist != nil && !p.allowlist[c] && !(p.approvals != nil && p.approvals.Allow(plugin, string(c), runID)) {
    ...
    144 func (p *Policy) checkOnly(plugin string, c Name, runID string) error {
    148    if p.allowlist != nil && !p.allowlist[c] && !(p.approvals != nil && p.approvals.Check(plugin, string(c), runID)) {
    ...
    154 func (p *Policy) consumeApproved(plugin string, c Name, runID string) {
    155    if p.allowlist != nil && !p.allowlist[c] && p.approvals != nil {
    156        p.approvals.Consume(plugin, string(c), runID)
    157    }
    158 }
    ...
    447    if err := h.policy.checkOnly(plugin, req, h.currentRunID()); err != nil {
    ...
    458    // CR-307：根与路径校验通过后才消费一次性 grant，非法路径不再吃掉授权。
    459    h.policy.consumeApproved(plugin, req, h.currentRunID())
    ```
    ```go
    // internal/platform/capability/approvals.go
    271 func (m *ApprovalManager) Allow(plugin, capabilityName, runID string) bool {
    272    if !m.Check(plugin, capabilityName, runID) {
    273        return false
    274    }
    275    return m.Consume(plugin, capabilityName, runID)
    276 }
    ```
  - **根因**：文件类能力路径在 `prepare` 中先 `checkOnly`（走 `ApprovalManager.Check`，只查 `approved` 不消费），做根/路径解析后再 `consumeApproved`（走 `Consume`，**丢弃其 `bool` 返回值**）。两次调用分属不同的锁临界区，中间还有 `rootFor`/`resolveIn`。并发两个能力请求可以同时通过 `checkOnly`，之后第一个 `Consume` 把 `once` grant 置为 `consumed` 并返回 true，第二个 `Consume` 返回 false 却被忽略，操作照常执行。另 `prepare` 两次调用 `h.currentRunID()`（第 447、459 行），两次之间 run 切换也会造成检查与消费使用不同 runID。对比非文件能力路径 `Policy.allow`（第 138 行）用 `approvals.Allow` 并返回 `Consume` 结果，第二个并发请求会被拒——两条路径行为不一致。
  - **触发路径**：插件声明了能力但白名单未包含，存在一条 `scope=once` 的 `approved` grant；插件并发发出两个使用该能力的能力请求（exec/python 插件可并发处理请求，或并发工具调用同一能力）。
  - **影响**：一次性审批边界被并发放大为多次操作，审批台账中只记录一次消费，其余操作没有对应授权记录。
  - **验证**：2/2 确认、行号准确；两验证器均记 minor/P2（窄并发窗口，但属授权边界）。
  - **修复建议**：在 `ApprovalManager` 提供单锁原子操作（如 `CheckAndConsume(plugin, capabilityName, runID) bool`），在路径解析完成后调用一次；`Consume` 返回 false 时返回 `ErrDenied`；`runID` 只取一次传入。
  - **回归测试建议**：补并发测试：一次 `scope=once` 的 approved grant，N 个 goroutine 同时调用受控能力（或直接并发 `prepare`），断言恰好一个成功、其余 `ErrDenied`；另补 allowlist 命中时不消费 grant 的断言。

- **CR-367 [P2] 未修：只读 GET 鉴权中间件只判 GET，HEAD 请求绕过鉴权**
  - **位置**：`internal/adapters/httpapi/router.go:309-330`（第 311 行方法条件）；只读路由注册 `router.go:244-287`；未自校验令牌的 GET handler：`internal/adapters/httpapi/plugin_detail.go:26-49`（`handlePluginManifest`）、`internal/adapters/httpapi/logs.go:22`（`handleLogs`）、`internal/adapters/httpapi/status.go:22`（`handlePluginStatus`）、`internal/adapters/httpapi/runs.go:15-50`（`handleRunList`/`handleRunGet` 无令牌时 `dir` 为空继续走全局分支）。
  - **代码证据**：
    ```go
    // internal/adapters/httpapi/router.go
    309 func requireAdminV1GET(next http.Handler, deps CapabilityDeps) http.Handler {
    310    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    311        if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/") {
    312            projectScope := strings.HasPrefix(r.URL.Path, "/v1/approvals") || strings.HasPrefix(r.URL.Path, "/v1/runs")
    313            if projectScope {
    314                // 0082 token 方案 B：项目端点只认 project token，admin 不再借 X-Truss-Project 进入。
    315                if deps.ProjectTokenDir == nil {
    316                    writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
    317                    return
    318                }
    319                if _, ok := deps.ProjectTokenDir(r.Header.Get("X-Truss-Token")); !ok {
    320                    writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效（项目端点需要 project token）"})
    321                    return
    322                }
    323            } else if !authorized(r, deps.Token, deps.Insecure) {
    324                writeJSON(w, http.StatusForbidden, map[string]any{"error": "令牌无效"})
    325                return
    326            }
    327        }
    328        next.ServeHTTP(w, r)
    329    })
    330 }
    ```
  - **根因**：所有只读 `/v1/` 路由依赖该中间件鉴权，但第 311 行只在 `r.Method == http.MethodGet` 时检查。Go 1.22+ `ServeMux` 的 `"GET /v1/..."` 路由模式**同时匹配 HEAD 请求**，因此未带令牌的 HEAD 请求绕过整个鉴权块，直接进入 GET handler。多数只读 handler（插件清单、日志、状态、插件列表）自身不做令牌校验；runs handler 虽然内部尝试解析项目令牌，但无令牌时 `dir` 为空，继续落入全局 `list()`/`get()` 分支。`/v1/approvals` 的 handler 内部仍自行校验 project token，不受影响。
  - **触发路径**：未携带任何令牌发送 `HEAD /v1/plugins/{id}/manifest`、`HEAD /v1/plugins/status`、`HEAD /v1/logs`、`HEAD /v1/runs/{id}` 等。
  - **影响**：未授权执行只读 handler 并得到 200/404 等状态码，可探测插件 ID、run ID 是否存在以及宿主是否处于 insecure 模式；`net/http` 会丢弃 HEAD 响应体，不泄露正文内容。
  - **验证**：2/2 确认、行号准确；两验证器均记 minor/P2。验证器 B 备注：approvals 端点内部仍校验令牌，故实际绕过面为 plugins/logs/status/runs（写作与测试时应以这些为准）。
  - **修复建议**：中间件条件改为 `r.Method == http.MethodGet || r.Method == http.MethodHead`；或在路由注册处用统一包装器包裹只读路由而不依赖 `r.Method` 字符串比较。
  - **回归测试建议**：补 `HEAD /v1/plugins`、`HEAD /v1/plugins/{id}/manifest`、`HEAD /v1/runs/{id}`、`HEAD /v1/logs` 无令牌必须 403 的用例，并确认带正确令牌的 HEAD 仍返回 200。

- **CR-368 [P3] 未修：激活结果存在共享字段，并发安装或卸载会串读导致 activated 误报**
  - **位置**：`internal/host/plugin_store.go:34-44`（`LastActivation`/`setActivation` 共享字段 `actErr`）、`73-96`（`InstallZip` 写激活结果）、`98-116`（`Uninstall` 写激活结果）；`internal/adapters/httpapi/install.go:100-110`（响应阶段读取 `LastActivation`）。
  - **代码证据**：
    ```go
    // internal/host/plugin_store.go
     33 // LastActivation 返回最近一次安装/卸载后的激活结果。
     34 func (s *LoggedStore) LastActivation() error {
     35    s.actMu.Lock()
     36    defer s.actMu.Unlock()
     37    return s.actErr
     38 }
     40 func (s *LoggedStore) setActivation(err error) {
     41    s.actMu.Lock()
     42    s.actErr = err
     43    s.actMu.Unlock()
     44 }
     ...
     89    if err := s.reload(); err != nil {
     90        s.Log.Error("plugin.activate.failed", map[string]any{"error": err.Error()})
     91        s.setActivation(err)
     92    } else {
     93        s.setActivation(nil)
     94    }
    ```
    ```go
    // internal/adapters/httpapi/install.go
    100    resp := map[string]any{"installed": toEntries(recs)}
    101    // 安装成功不等于插件起来了：激活失败要随响应返回（CR-071）。
    102    if rp, ok := store.(interface{ LastActivation() error }); ok {
    103        if aerr := rp.LastActivation(); aerr != nil {
    104            resp["activated"] = false
    105            resp["activationError"] = aerr.Error()
    106        } else {
    107            resp["activated"] = true
    108        }
    109    }
    ```
  - **根因**：激活结果保存在 `LoggedStore` 实例级共享字段 `actErr` 中，`actMu` 只保证单次读写原子，不覆盖 `InstallZip → reload → LastActivation` 的完整过程。两个并发请求交错时，A 的 reload 失败写入的 `err` 会被 B 的成功 reload 写入的 `nil` 覆盖（或反之），`handleInstall` 在 `InstallZip` 返回后读到的可能是另一个请求的结果。`Uninstall` 同样写 `actErr`。
  - **触发路径**：两个并发 `POST /v1/plugins/install`（或 install 与 uninstall 并发），其中一个的 `reload()` 失败（例如新插件激活失败）。
  - **影响**：安装响应中的 `activated` 与 `activationError` 可能属于另一次操作，调用方据此判断插件是否生效、是否撤销旧令牌/重启流程时会误判。
  - **验证**：2/2 确认、行号准确；两验证器均记 minor/P3（误报而非状态损坏，触发依赖并发与 reload 失败）。
  - **修复建议**：不要把每次调用的激活结果放在共享字段：让 `InstallZip`/`Uninstall` 返回携带本次激活结果的结果类型（或在 handler 层对“安装到读取激活结果”串行化并把结果绑定到本次调用）。若保留 `LoggedStore` 接口兼容，可加 `LastInstallActivation(token)` 之类的请求级句柄。
  - **回归测试建议**：补并发安装测试：控制 `Reload` 钩子让 A 失败、B 成功并按交错顺序完成，断言两个响应各自 `activated` 正确；补 uninstall 不污染后续 install 响应的断言。

- **CR-369 [P2] 未修：`AnswerRun` 不校验 run 状态，已终止 run 仍接受回答并成功返回**
  - **位置**：`internal/services/runhost/decision.go:107-121`（`AnswerRun` 只检查 `PendingDecision` 与 `NodeID`）；`internal/services/runhost/decision.go:63-72`（`Ask` 持久化 `waiting` + `PendingDecision`，并在 defer 清理）；`internal/storage/runstore/recovery.go:39-49`（`RecoverInterruptedRuns` 改 `failed` 但保留 `PendingDecision`）。
  - **代码证据**：
    ```go
    // internal/services/runhost/decision.go
     63    a.Record.Status = "waiting"
     64    a.Record.PendingDecision = &req
     65    if err := a.Store.Save(*a.Record); err != nil {
     66        return nil, err
     67    }
     68    defer func() {
     69        a.Record.PendingDecision = nil
     70        a.Record.Status = "running"
     71        _ = a.Store.Save(*a.Record)
     72    }()
    ...
    107 func AnswerRun(store runstore.Store, runID, node, answer string) error {
    112    rec, err := store.Get(runID)
    113    if err != nil {
    114        return err
    115    }
    116    if rec.PendingDecision == nil {
    117        return fmt.Errorf("run %s 当前没有等待中的 decision", runID)
    118    }
    119    if rec.PendingDecision.NodeID != name {
    120        return fmt.Errorf("run %s 等待的是节点 %q，不是 %q", runID, rec.PendingDecision.NodeID, name)
    121    }
    ```
    ```go
    // internal/storage/runstore/recovery.go
     39    if rec.Status != "running" && rec.Status != "waiting" {
     40        continue
     41    }
     42    now := time.Now().UTC()
     43    rec.RunID = re.Name()
     44    rec.Status = "failed"
     45    rec.FinishedAt = &now
     46    rec.Error = "宿主重启，运行已中断（aborted on host restart）"
     47    if err := store.Save(rec); err == nil {
    ```
  - **根因**：run 进入 decision 节点时 `Ask` 把 `run.json` 写成 `status:"waiting"` 且带 `pendingDecision`；进程被杀时 defer 未执行，记录保留这两项。宿主重启后 `RecoverInterruptedRuns` 把记录改为 `status:"failed"`，但不清空 `PendingDecision`。`AnswerRun` 只检查 `PendingDecision != nil` 和节点名匹配，不检查 `rec.Status == "waiting"` / `rec.FinishedAt`，于是对已失败 run 也能写入 `.claim` 与 `answer.json` 并返回成功。
  - **触发路径**：run 停在 decision 节点等待时宿主被终止；重启后经 `POST /v1/runs/{id}/answer`、CLI（`truss twc answer`）或 MCP `run_answer` 回答。
  - **影响**：调用方收到成功响应，但已终止的 workflow 无人读取回答，答案被静默丢弃；遗留的 `.claim` 文件还会让后续重试报“decision 已有人回答”。
  - **验证**：2/2 确认、行号准确；两验证器均记 minor/P2。
  - **修复建议**：`AnswerRun` 在读取 `rec` 后先校验 `rec.Status == "waiting"`（且 `rec.FinishedAt == nil`），否则返回“该 run 已终止或不在等待 decision”；`RecoverInterruptedRuns` 将 `running`/`waiting` 记录置 `failed` 时同时清空 `PendingDecision`。
  - **回归测试建议**：构造 `status=failed` 且带 `pendingDecision` 的 run，断言 `AnswerRun` 返回错误且不写 `.claim`/answer 文件；补“等待中 → 宿主重启恢复 → 清理 `pendingDecision`”断言；保留正常 waiting 回答成功用例。

- **CR-370 [P2] 未修：run 登记失败被容忍，后续 journal 校验把成功的 run 改判失败**
  - **位置**：`internal/services/runhost/run.go:121-133`（`RegisterRun` 失败仅写 `rec.Error` 后继续）、`184-198`（`RecordWorkflowChecks` 失败改写终态）；`twc/round/journal.go:268-271`（decision-node 的 `runId` 必须在 `RunIDs`）、`292-294`（check 的 `runId` 必须已登记）；`internal/services/runhost/decision.go:89-91`（`AppendDecision` 错误上抛）。
  - **代码证据**：
    ```go
    // internal/services/runhost/run.go
    121    regErr := error(nil)
    122    if s.RegisterRun != nil {
    123        regErr = s.RegisterRun(runID, root, runDir)
    124    }
    ...
    130    rec := runstore.Record{... Status: "running", ...}
    131    if regErr != nil {
    132        rec.Error = fmt.Sprintf("RoundJournal 登记 run 失败: %v", regErr)
    133    }
    ...
    186    if serr := s.Store.Save(rec); serr != nil && err == nil && s.StrictFinalSave {
    187        return res, fmt.Errorf("保存运行记录失败: %w", serr)
    188    }
    189    if jerr := RecordWorkflowChecks(s.DataDir, root, runID, dag, res); jerr != nil && err == nil {
    190        err = fmt.Errorf("记录 journal checks 失败: %w", jerr)
    191        rec.Status = "failed"
    192        rec.Error = err.Error()
    193        _ = s.Store.Save(rec)
    194    }
    195    if err != nil {
    196        return res, err
    197    }
    ```
    ```go
    // twc/round/journal.go
    268    if d.Source == "decision-node" {
    269        if d.Node == "" || d.RunID == "" || !runSet[d.RunID] {
    270            return fmt.Errorf("journal decision-node %s 缺少 node/合法 runId", d.ID)
    271        }
    272    }
    ...
    292    if c.RunID != "" && !runSet[c.RunID] {
    293        return fmt.Errorf("journal check %s runId %q 未登记", c.ID, c.RunID)
    294    }
    ```
  - **根因**：run 开始时 `RegisterRun`（登记 runId 到活动 round 的 journal）失败，代码只把错误写入 `rec.Error` 并继续执行，runId 未进入 `journal.RunIDs`。但 `ValidateJournal` 要求 decision-node 的 `RunID`（268-271）与 check 的 `RunID`（292-294）都必须已登记：含 decision 节点的 run 在人工回答后 `Ask` → `AppendDecision` → 校验失败 → `Ask` 返回错误导致节点/run 失败；含 check 类节点的 run 在成功保存 `rec` 之后，`RecordWorkflowChecks` → `AppendChecks` → 校验失败，`run.go:189-194` 把已成功的 run 改写为 `failed` 并返回错误。无 check 节点且成功时 `rec.Error` 仍残留“RoundJournal 登记 run 失败”但 `status:"succeeded"`。
  - **触发路径**：活动 round 下 `RegisterRun` 返回错误（例如 round 锁获取超时或 journal 写入失败），而 run 本身正常执行完成。
  - **影响**：已成功的 run 被记录为 `failed` 并返回错误；或已人工回答的 decision 被报为“写 RoundJournal decision 失败”；无 check 节点时 `run.json` 出现 `succeeded` 同时携带 RoundJournal 登记错误，记录自相矛盾。
  - **验证**：2/2 确认、行号准确；两验证器均记 minor/P2（触发需 `RegisterRun` 失败，条件偏窄）。
  - **修复建议**：`regErr != nil` 时中止 run 并清理，或让 `AppendDecision`/`AppendChecks` 在写 journal 前幂等补登记 `runId`（把“未登记”视作需补登记而非校验失败）；成功终态保存前清空启动阶段写入的 `rec.Error`。
  - **回归测试建议**：用可控 `RegisterRun` 桩返回错误，覆盖三种 run：无 check 节点（应成功且 `Error` 为空或明确降级）、含 check 节点（不应改判 failed）、含 decision 节点（回答后不应因 runId 未登记失败）；同时断言 journal 最终包含该 runId。

## 复核排除项

- **workspace 权限 / pluginDefaults 未接入**：`internal/host/pluginruntime.go:69` 的 `EffectiveAllowlist(nil, spec)` 与 `:103` 的 `pluginconfig.Resolve(m, nil, deps.ProjectSpec)` 确实固定传 nil workspace，但属既有 **CR-360**（P3 backlog，`ownerRound=workspace-permissions-followup`）记录的历史遗留，不重复报。
- **过期 lease 下 `AppendDecision` / `AppendChecks` 静默返回 nil**：`twc/round/journal.go` 中“有 active round 但已过期/非 started 视为不绑定”的行为来自 **CR-337** 的显式修复与验证记录（“过期 lease 不再视为可绑定 active round；run 准入与 AppendRunEvent/AppendDecision 仅绑定有效 started round”），属有意设计，不报。
- **`Policy.declared` / token 映射按插件名索引**：`Policy` 按 manifest 名称建立声明表与 token 映射；但注册表一次只允许同名插件存在一个版本（升级即替换），当前不可被利用，且与 CR-038/059/074 同源，不报。
- **`handleBusSubscribe` 任何错误都回 403**：与既有 P3 **CR-139**（`busPublish` 错误分类）同类，不重复报。
- **`Scheduler.Call` 与 `ReapIdle` 在 `beginCall` 前的窄窗口**：`Call` 先检查状态再 `beginCall`，`ReapIdle` 可能在两者之间停止实例；最坏结果是该次调用返回 runtime 已停止错误，无状态破坏，未达候选门槛。
- **`Scheduler.CallDependency` / `CallByName` 候选选择未过滤 `StateFailed && Runtime==nil`**：`Open` 内部有 `inst.Runtime == nil` 保护并报清晰错误；当前注册表不允许同名多版本共存，无法构造“高版本被阻塞、低版本可用”的组合，不报。

## 验证记录

- 本轮为**静态审查**：未执行 `go test`、`go vet`、`go build`、`cr_ledger.py` 以外的构建/测试命令，未启动宿主或插件做运行态复现。
- 已完成：
  1. 两个独立验证器（A/B）在不共享结论的前提下逐条读码复核全部 10 条候选：存在性 2/2、行号准确、无纯误报；
  2. 与 `.codereview/ledger.json`（CR-001～CR-360）逐条标题/主题去重，无重复；
  3. 记录落地：`.codereview/2026-12-23-02/{README.md,RESULT.md,round.json}` + `ledger.json` 增补 CR-361～CR-370 + `cr_ledger.py render` 重建根 README/ROADMAP/`.codereview/README.md`/`STATUS.md`/`BACKLOG.md` 的生成块，`cr_ledger.py check` 通过。
- 修复轮建议门禁：`gofmt`、`go vet ./...`、`go test ./...`（涉及并发/竞态项补 `-race`）、`records-validate`、`cr_ledger.py check`，并在修复后由独立验证器复验本文档列出的每一条。

## 未修状态与后续

- 本目录为**未修记录**：`round.json` 的 `round.status = "open"`，10 条 finding 的 `status` 统一记为 `deferred`（表示未修待处理），台账 `.codereview/ledger.json` 中为 `status = "open"`、`fixed = false`、`statusText = "未修"`。
- 后续修复完成并独立验收后，应新增 acceptance 文档、把 `round.json` 与 `ledger.json` 对应条目更新为 `fixed`/`deferred`（P3 可带 `ownerRound` 入 backlog），并把本轮 `status` 收口为 `accepted`/`closed` 后重新 `cr_ledger.py render && check`。
