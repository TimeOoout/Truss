# 第十八轮结果：Truss 全仓独立 CR（未修记录）

- 轮次：`2026-12-24`
- 被评审基线：`b3bb903`（`v2.7.0-alpha`；全仓快照 764 个跟踪文件，其中 387 个 Go 文件约 5.3 万行、175 个 `*_test.go`、18 个 Python 文件，另有 Go/Python SDK、第一方插件与模板）
- 状态：**未修记录**。本轮只做 CR 与双验证器复核，没有修改任何生产代码；4 条 finding **全部未修**，尚未做修复与修复后独立复验。
- 结论：确认 4 条 finding（**P1 ×1、P2 ×2、P3 ×1**）：CR-371～CR-374。
- 行号口径：下文所有 `文件:行号` 与代码摘录均来自固定提交 `b3bb903`（等价于 `git show b3bb903:<path>`）。

## 验证方式与总体结论

- 每条候选均由**两个独立验证器**（验证器 A、验证器 B）在互不可见对方结论的前提下，直接用 Read/Grep 重读源码核对：是否存在、`file:line` 是否准确、触发路径是否成立、级别是否合理、是否为既有设计/台账已覆盖的预期行为。
- 结果：4 条**全部存在性 2/2 确认、行号均判定准确、无纯误报**；同时核查 `.codereview/ledger.json` 既有台账（CR-001～CR-370，共 362 条）与 `.codereview/BACKLOG.md`，未发现重复条目。
- 级别映射与边界备注：
  - 交互报告中的 `major` 对应本台账 **P1**，`minor` 按影响面记 **P2/P3**。本轮 CR-371 为 major → P1；CR-372/CR-374 为 minor 但涉及已承诺设计或授权边界 → P2；CR-373 为 minor 性能问题 → P3。
  - **CR-371**：验证器 B 备注，若 worker 已在 3 秒内进入 `runhost.Run` 并写出 running 记录，超时分支的 `Store.Get` 可通过 `Roots()` 扫描项目 runs 目录读到并返回 `status=running`（正常路径）；缺陷集中在 worker 尚未进入 `Run` 的窗口。
  - **CR-373**：验证器 B 备注，工作台前端并不自动轮询（`workbench.js:257-258,274,278-288` 仅在进入、登录与手动 Refresh 时拉取快照）；本项只主张“每个已认证请求一次同步落盘”，不主张持续轮询写放大。
  - 其余条目两验证器判断一致。
- 本轮未运行 `go test` / `go vet` / `go build`，未启动宿主复现；所有触发路径为静态分析结论。修复轮应先补对应回归测试，再做运行态验证与独立复验。

## 逐条 finding（全部未修）

- **CR-371 [P1] 未修：异步启动的 starting 占位记录在主栈写不进去，3 秒等待超时后必然报错**
  - **位置**：`internal/services/runhost/async.go:38-47`（预写 initial 记录并调用 `s.Store.Save(initial)`）、`72-87`（等待超时后 `s.Store.Get(runID)` 失败即返回错误）、`103-113`（`markAsyncStartFailed` 同样依赖 `Store.Get`）；`internal/storage/runstore/runstore.go:72-78`（`Root()` 在 `RunsDir` 为空时返回空串）、`108-113`（`Save` 在 `Root()==""` 时直接 `return nil`）、`81-106` 与 `217-241`（`Roots()` 只扫 `RunsDir` 与 `dataDir/projects/*/runs/workflows`，`Get` 遍历 `Roots()`）；`internal/app/stack.go:44-47`、`104-115`（`runsDir` 字段；`newStack` 不赋值）；`internal/app/workflow_runs.go:21-23`（`runStore()` 把 `s.runsDir` 传给 `Store`）；`internal/app/runhost_adapter.go:22-25`（`runHost()` 的 `Store` 来自 `runStore()`）；`internal/app/workflow_async.go:12-14`（异步入口调用 `s.runHost(false).StartAsync`）；`internal/app/app.go:162-163`（主栈只设置 `dataDir`）、`232-234`（`WithProjectAsyncRunner(st.startProjectWorkflowAsync)`）；`internal/app/workflow_concurrent.go:23-25`（只有 `forkForProject` 给 `rt.runsDir` 赋值）；`internal/app/workflow.go:90-106`（主栈分支先拿 `projectCtx.RunMu`，再构建项目 runtime/委派）；`internal/services/runhost/run.go:112-144`（worker 进入 `Run` 后才 `EnsureRunDir` 并首次 `Store.Save`）。
  - **代码证据**：
    ```go
    // internal/services/runhost/async.go
     38    initial := runstore.Record{
     39        RunID:       runID,
     40        ProjectRoot: asyncProjectRoot(dir),
     41        Status:      "starting",
     42        StartedAt:   s.now().UTC(),
     43        Inputs:      s.inputs(runCtx),
     44    }
     45    if err := s.Store.Save(initial); err != nil {
     46        return nil, fmt.Errorf("预写异步 run 初始记录失败（runId=%s）: %w", runID, err)
     47    }
    ...
     72    case <-timer.C:
     ...
     80        rec, err := s.Store.Get(runID)
     81        if err != nil {
     82            return nil, fmt.Errorf("启动 workflow 超时且无法读取初始 run 记录（runId=%s）: %w", runID, err)
     83        }
     84        // status=starting is a success with the preallocated runId; pollers
     85        // can call GET /v1/runs/{id} instead of submitting a duplicate run.
     86        return asyncRunResult(rec), nil
     87    }
    ```
    ```go
    // internal/storage/runstore/runstore.go
     72 // Root 返回当前 stack/runtime 自己的 runs 目录；未配置时为空。
     73 func (s Store) Root() string {
     74    if s.RunsDir != "" {
     75        return s.RunsDir
     76    }
     77    return ""
     78 }
    ...
    108 // Save 原子写入 rec.RunID 对应的 run.json；没有 runs 目录时保持旧行为无操作。
    109 func (s Store) Save(rec Record) error {
    110    root := s.Root()
    111    if root == "" {
    112        return nil
    113    }
    ```
    ```go
    // internal/app/stack.go
     44    ownContext *projectContext
     45    // runsDir 是新所有权模型下项目 runs/workflows 的持久目录（<dataDir>/projects/<id>/runs/workflows）。
     46    runsDir string
    ...
    104 func newStack(reg *registry.Registry, hostAddr string,
    105    logf func(string, map[string]any)) *stack {
    106    return &stack{
    107        reg:         reg,
    108        hostAddr:    hostAddr,
    109        logf:        logf,
    110        pluginState: host.NewPluginRuntimeState(),
    111        projects:    host.NewProjectRegistry[*stack](),
    112        runState:    host.NewRunState(),
    113        events:      bus.New(),
    114    }
    115 }
    ```
    ```go
    // internal/app/workflow_runs.go
     21 func (s *stack) runStore() runstore.Store {
     22    return runstore.Store{DataDir: s.dataDir, RunsDir: s.runsDir}
     23 }
    ```
    ```go
    // internal/app/workflow_async.go
     12 func (s *stack) startProjectWorkflowAsync(ctx context.Context, dir, workflowID string) (any, error) {
     13    return s.runHost(false).StartAsync(ctx, dir, workflowID)
     14 }
    ```
    ```go
    // internal/app/workflow_concurrent.go
     21    rt.dataDir = s.dataDir
     22    rt.ownContext = ctx
     23    if s.dataDir != "" {
     24        rt.runsDir = runstore.ProjectRunsDir(s.dataDir, ctx.ID)
     25    }
    ```
    ```go
    // internal/app/workflow.go
     90    projectCtx := s.ownContext
     91    if projectCtx == nil {
     92        projectCtx = admissionPC
     93        // CR-238：所有路径（含 builtin-only）都按项目串行；跨项目由独立 runtime 并发。
     94        projectCtx.RunMu.Lock()
     95        defer projectCtx.RunMu.Unlock()
     96        s.refreshProjectSpecIfChanged(projectCtx, spec)
     97        // 无插件依赖的 workflow 用 fork runtime 并发。
     98        if !runhost.WorkflowUsesPlugins(spec, dag) {
     99            return s.runBuiltinOnlyWorkflow(ctx, pjDir, spec, dag, projectCtx)
    100        }
    101        // 有插件依赖：进入项目级 runtime（每个项目一个 scheduler/host/tokens/runMu），跨项目可并发。
    102        rt, rerr := s.projectRuntime(ctx, projectCtx)
    103        if rerr != nil {
    104            return nil, rerr
    105        }
    106        return rt.runProjectWorkflow(ctx, dir, workflowID)
    107    }
    ```
    ```go
    // internal/services/runhost/run.go
    112    root := filepath.Dir(pjDir)
    113    runID := ForcedRunIDFromContext(ctx)
    114    if runID == "" {
    115        runID = s.newRunID()
    116    }
    117    runDir, err := runstore.EnsureRunDir(s.Store.RunsDir, runID)
    118    if err != nil {
    119        return workflow.Result{}, err
    120    }
    ...
    130    rec := runstore.Record{RunID: runID, RoundID: ActiveRoundID(s.DataDir, root), ProjectRoot: root, Status: "running", StartedAt: s.now().UTC(), Inputs: s.inputs(ctx)}
    ...
    144    _ = s.Store.Save(rec)
    ```
  - **根因**：`StartAsync` 先“预写”一条 `status=starting` 的 run 记录，再在后台执行 `RunWorkflow`，并最多等待 `asyncStartWait`（3 秒）；超时分支依赖这条占位记录返回可查询快照。异步入口绑定在主 stack：`app.go:233` 注册 `st.startProjectWorkflowAsync`，`workflow_async.go:13` 调 `s.runHost(false).StartAsync`，而 `runHost()` 的 `Store` 来自主 stack 的 `runStore()`。主 stack 在 `app.go:163` 只设置了 `st.dataDir`，`st.runsDir` 始终为零值；全仓只有 `forkForProject`（`workflow_concurrent.go:24`）为 fork/项目 runtime 赋值，主 stack 没有任何赋值路径。于是 `Store.Root()` 为空，`Store.Save(initial)` 命中 `root == ""` 直接返回 `nil`（静默 no-op），占位记录从未落盘。worker 侧在 `runhost.Run`（`internal/services/runhost/run.go:117-144`）之前不会写任何 `run.json`：主 stack 分支还要先过 `projectCtx.RunMu.Lock()`（`internal/app/workflow.go:94`）、构建/加载项目 runtime，进入 fork/项目 runtime 的 `Run` 后才 `EnsureRunDir` 并首次 `Save`。超时分支的 `s.Store.Get(runID)` 通过 `Roots()` 扫描 `dataDir/projects/*/runs/workflows`（`runstore.go:94-104`），但此刻目标 `run.json` 尚未写出，因此返回错误；`markAsyncStartFailed` 同样 `Get` 不到占位记录，早失败原因也不会落盘。现有测试都构造了带 `RunsDir` 的 `Store`（`async_test.go:22,62,112`）或用 app 测试手工设置 `st.runsDir`（如 `round_finish_reconcile_test.go:33`），未覆盖生产接线。
  - **触发路径**：项目已有活动 run（另一个 `runProjectWorkflow` 持有 `pc.RunMu`，worker 阻塞在 `internal/app/workflow.go:94`）或项目 runtime 首次构建/加载超过 3 秒时，通过 MCP `workflow_run` 或 `POST /v1/project/run/async` 启动工作流；3 秒计时器触发且 `errCh` 尚无结果，`s.Store.Get(runID)` 因占位记录未落盘而失败，`StartAsync` 返回 `启动 workflow 超时且无法读取初始 run 记录（runId=...）`。
  - **影响**：调用方收到错误而拿不到 `runId`，但后台 goroutine 仍在继续执行，重试会产生重复 run；早失败路径的失败占位记录（异步启动失败原因）也不会落盘，只能从返回错误中看到；`markAsyncStartFailed` 在占位不存在时直接返回。若 worker 已在 3 秒内进入 `Run` 并写出 running 记录，超时分支可通过 `Roots()` 读到并返回 `status=running`，这属于正常路径；缺陷集中在 worker 尚未进入 `Run` 的窗口。
  - **验证**：2/2 确认；两验证器行号准确；均认为需满足“项目忙/慢启动超过 3 秒”前提，按 major 记 P1。验证器 B 备注上述“已进入 Run 可读到 running”的边界，已在影响与触发路径中限定。
  - **修复建议**：让异步入口使用指向目标项目 `runs/workflows` 目录的 `Store`（或让主 stack 的 `Store` 能按目标项目解析出 runs 目录），使 starting 占位预写、超时快照读取与 `markAsyncStartFailed` 落在同一目录；或在 `StartAsync` 中显式接收/解析目标项目 Store，而不是复用主 stack 的空 `RunsDir`。确保超时分支能读到刚预写的占位并返回 `status=starting`，且 `GET /v1/runs/{id}` 可查询。
  - **回归测试建议**：按生产接线构造（主 stack 仅设 `dataDir`，不手工设 `runsDir`），让项目 run 先占住 `RunMu` 或在 `RunWorkflow` 内阻塞于进入 `Run` 之前，调用异步入口，断言返回 `status=starting` 与 `runId`，且项目 token `GET /v1/runs/{id}` 能查到 `starting` 记录；释放后断言记录变为 `running`/终态；另补早失败用例，断言失败占位写入目标项目 runs 目录而非静默丢失。

- **CR-372 [P2] 未修：工作台会话跨重启持久化实际永不生效：admin token 每次启动重新生成**
  - **位置**：`internal/adapters/httpapi/workbench.go:84-88`（`newWorkbench` 用 `tokenFingerprint(adminToken)` 计算 `adminFp` 并 `loadLocked`）、`95-110`（`loadLocked` 在 `f.AdminFingerprint != w.adminFp` 时直接 `return`，不加载任何 session）、`112-140`（`saveLocked` 仍持续写入带当前指纹的会话文件）；`internal/app/app.go:133-145`（每次启动 `host.NewToken()` 并 `os.WriteFile` 覆盖 `admin.token`）；`.devnote/0099-workbench-and-workb.md:126-147`（设计声明“重启后仍可保持登录”“宿主重启后读取持久化 session”）。
  - **代码证据**：
    ```go
    // internal/app/app.go
    133    token, err := host.NewToken()
    134    if err != nil {
    135        return fmt.Errorf("生成管理员令牌失败: %w", err)
    136    }
    137    adminTokenPath := filepath.Join(dataDir, "admin.token")
    138    if err := os.WriteFile(adminTokenPath, []byte(token), 0o600); err != nil {
    139        return fmt.Errorf("写管理员令牌失败: %w", err)
    140    }
    141    // WriteFile 不会收紧已存在文件的权限，旧文件可能是 0644（CR-052）。
    142    if err := os.Chmod(adminTokenPath, 0o600); err != nil {
    143        return fmt.Errorf("设置管理员令牌权限失败: %w", err)
    144    }
    ```
    ```go
    // internal/adapters/httpapi/workbench.go
     84 func newWorkbench(deps WorkbenchDeps, adminToken string) *workbenchManager {
     85    w := &workbenchManager{deps: deps, adminFp: tokenFingerprint(adminToken), tickets: map[string]wbTicket{}, sessions: map[string]*wbSession{}}
     86    w.loadLocked()
     87    return w
     88 }
     ...
     95 func (w *workbenchManager) loadLocked() {
     96    raw, err := os.ReadFile(wbSessionPath(w.deps.DataDir))
     97    if err != nil {
     98        return
     99    }
    100    var f wbStoreFile
    101    if json.Unmarshal(raw, &f) != nil || f.AdminFingerprint != w.adminFp {
    102        return
    103    }
    104    now := time.Now()
    105    for hash, s := range f.Sessions {
    106        if now.Before(s.IdleExpires) && now.Before(s.AbsExpires) {
    107            w.sessions[hash] = &wbSession{idHash: hash, csrf: s.CSRF, createdAt: s.CreatedAt, lastSeen: s.LastSeen, idleExpires: s.IdleExpires, absoluteExp: s.AbsExpires, renewedAt: s.LastSeen}
    108        }
    109    }
    110 }
    ```
    ```markdown
    <!-- .devnote/0099-workbench-and-workb.md -->
    126 会话保存在宿主 dataDir 内，重启后仍可保持登录：
    138 - `adminTokenFingerprint`（可选：admin.token 轮换后自动失效旧会话）。
    147 - 宿主重启后读取持久化 session；若读取失败或文件损坏，全部拒绝并记录日志，不影响宿主启动。
    ```
  - **根因**：工作台把登录会话（仅存 `sessionID` 哈希与 CSRF/过期时间）写到 `dataDir/workbench_sessions.json`，并在文件头保存签发时 admin token 的 sha256 指纹，用于在 token 轮换后让旧会话失效。但宿主启动流程 `app.Run` 无条件调用 `host.NewToken()`（32 字节随机数，`internal/host/token.go:13-21`）并覆盖 `<dataDir>/admin.token`，没有任何“已存在则复用”的分支。每次启动得到不同的 `caps.Token`，`newWorkbench` 计算出的 `adminFp` 也随之变化；`loadLocked` 发现 `f.AdminFingerprint != w.adminFp` 就直接返回，整份会话文件被放弃。用户重新登录后 `saveLocked` 会以新指纹重写文件，旧会话彻底丢失；因此跨重启持久化在当前实现下等价于内存会话，从未生效。
  - **触发路径**：重启 truss 宿主后，继续使用浏览器里未过期的 `truss_workbench` cookie 访问 `/workbench/`、`/v1/workbench/me` 或任意 `/v1/*`。
  - **影响**：每次宿主重启后工作台一律回到登录页（或 API 返回 401），用户必须重新运行 `truss workbench` 或手动粘贴 `admin.token`；`workbench_sessions.json` 变成跨重启只写不读的死数据；与 0099 明确承诺的“重启后仍可保持登录 / 宿主重启后读取持久化 session”不一致。会话的 30 天滑动 / 90 天绝对过期上限在重启场景下实际失效。
  - **验证**：2/2 确认；两验证器行号准确；均认为属功能承诺未兑现、非安全漏洞，记 P2。补充：即使 `workbench_sessions.json` 里已有旧会话，`loadLocked` 的 `json.Unmarshal` 失败或指纹不一致都静默返回，无日志提示。
  - **修复建议**：明确二选一并在实现与文档中保持一致：（1）在 `<dataDir>/admin.token` 已存在时复用它（仅在缺失或显式轮换时重新生成），让会话指纹跨重启匹配，同时把“token 轮换使旧会话失效”保留为显式操作；（2）若坚持每次启动轮换 admin token，则删除“重启保持登录”的持久化承诺（不落盘会话，或把文档改为“重启即失效”）。若选（1），需同时评估 token 长期不变带来的安全边界并写入文档。
  - **回归测试建议**：在 `internal/adapters/httpapi` 用同一 `DataDir`、相同 `adminToken` 连续构造两次 `newWorkbench`/`NewRouter`，断言第一次签发的 cookie 在“重启”后仍能通过 `/v1/workbench/me` 与 `/v1/workbench/snapshot`；换用不同 `adminToken` 构造时断言旧 cookie 被拒。若选（1），在 app 层补“已有 admin.token 不被覆盖”的测试；若选（2），删除或改写依赖重启保持的断言并在文档注明。

- **CR-373 [P3] 未修：每个已认证工作台请求在持锁状态下同步重写 workbench_sessions.json**
  - **位置**：`internal/adapters/httpapi/workbench.go:227-244`（`withAuth` 锁内更新 `lastSeen`/`idleExpires` 后无条件调用 `w.saveLocked()`）、`112-140`（`saveLocked` 在 `w.mu` 内 `json.MarshalIndent` 全部会话并 `MkdirAll`/`CreateTemp`/`Write`/`Close`/`Rename`/`Remove`）；对照 `238-241`（`Set-Cookie` 按 `now.Sub(cur.renewedAt) > time.Hour` 限频）；`internal/adapters/httpapi/router.go:315-316`（`wb.withAuth(requireAdminV1GET(...))` 包裹 `/v1/*`）。
  - **代码证据**：
    ```go
    // internal/adapters/httpapi/workbench.go
    227    now := time.Now()
    228    w.mu.Lock()
    229    if cur := w.sessions[s.idHash]; cur != nil {
    230        cur.lastSeen = now
    231        cur.idleExpires = now.Add(wbIdleTTL)
    232        if now.After(cur.absoluteExp) {
    233            delete(w.sessions, s.idHash)
    234            w.mu.Unlock()
    235            next.ServeHTTP(rw, r)
    236            return
    237        }
    238        if now.Sub(cur.renewedAt) > time.Hour {
    239            cur.renewedAt = now
    240            http.SetCookie(rw, &http.Cookie{Name: "truss_workbench", Value: raw, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(wbIdleTTL.Seconds())})
    241        }
    242        w.saveLocked()
    243    }
    244    w.mu.Unlock()
    ```
    ```go
    // internal/adapters/httpapi/workbench.go
    112 func (w *workbenchManager) saveLocked() {
    113    if w.deps.DataDir == "" {
    114        return
    115    }
    116    f := wbStoreFile{AdminFingerprint: w.adminFp, Sessions: map[string]wbStored{}}
    117    now := time.Now()
    118    for hash, s := range w.sessions {
    119        if now.Before(s.idleExpires) && now.Before(s.absoluteExp) {
    120            f.Sessions[hash] = wbStored{CSRF: s.csrf, CreatedAt: s.createdAt, LastSeen: s.lastSeen, IdleExpires: s.idleExpires, AbsExpires: s.absoluteExp}
    121        }
    122    }
    123    raw, err := json.MarshalIndent(f, "", "  ")
    124    if err != nil {
    125        return
    126    }
    127    _ = os.MkdirAll(w.deps.DataDir, 0o700)
    128    tmp, err := os.CreateTemp(w.deps.DataDir, "workbench-sessions-*.tmp")
    ...
    133    if _, err := tmp.Write(append(raw, '\n')); err == nil {
    134        _ = tmp.Close()
    135        _ = os.Rename(name, wbSessionPath(w.deps.DataDir))
    136    } else {
    137        _ = tmp.Close()
    138    }
    139    _ = os.Remove(name)
    140 }
    ```
  - **根因**：`withAuth` 对任何携带合法 `truss_workbench` cookie 的 `/v1/*` 请求（仅跳过 `/v1/workbench/session` 与 `/v1/workbench/session/token`，见 `internal/adapters/httpapi/workbench.go:206`）先 `lookupSession`，再重新加锁更新 `lastSeen`/`idleExpires`。代码只对 `Set-Cookie` 做了 1 小时限频，但 `w.saveLocked()` 在 `if cur != nil` 块内无条件执行：每次请求都在持有全局 `w.mu` 时序列化全部会话、创建临时文件、写入、关闭、重命名并清理临时文件。落盘动作没有节流，锁内同步磁盘 IO 会阻塞其他请求的会话查找、签发、续期与退出。
  - **触发路径**：任何携带有效 `truss_workbench` cookie 的 `/v1/*` 请求（`/v1/workbench/me`、`/v1/workbench/snapshot`、`/v1/runs`、`/v1/plugins` 等；排除两个 session 兑换路径）。一次页面进入会连续触发 `/me` 与 `/snapshot`，每次请求各完整重写一次会话文件；手动 Refresh 同样如此。
  - **影响**：每个已认证工作台请求一次同步磁盘写，增加请求延迟并放大 SSD 写入；并发请求在 `w.mu` 上排队（包括登录 ticket 兑换、logout、会话清理）。不影响功能正确性；前端并不自动轮询，因此不是持续高频写放大，但页面加载/操作产生的请求数与落盘次数一一对应。
  - **验证**：2/2 确认；两验证器行号准确；均记 minor/P3。验证器 B 备注前端无自动轮询，已在影响中限定，不主张持续轮询。
  - **修复建议**：把会话落盘从“每请求”改为节流/合并：锁内只更新内存状态，距上次落盘超过若干秒才写盘，或把序列化与写文件移到锁外（通过快照 + 合并写入）；ticket 兑换、手动 token 登录、logout 等关键变更再立即落盘，避免丢失撤销/新会话。
  - **回归测试建议**：对同一有效 cookie 快速连续发起多个 `/v1/*` 请求，断言节流窗口内 `workbench_sessions.json` 只写入一次（可通过注入保存钩子或比较 mtime/写入计数）；断言 logout 与 session 兑换仍立即落盘；同一 DataDir 下“重启”后仍能读到最新会话状态。

- **CR-374 [P2] 未修：会话在请求处理中途被删除（如并发 logout）时仍按管理员放行**
  - **位置**：`internal/adapters/httpapi/workbench.go:215-219`（`lookupSession` 在短锁内校验并复制会话后释放锁）、`228-249`（重新加锁后 `cur := w.sessions[s.idHash]` 为 nil 时跳过更新块，解锁后仍注入 `X-Truss-Token` 与 `wbCtxKey=true` 并调用 `next.ServeHTTP`）；对照 `232-237`（绝对过期分支会删除会话并走未认证路径）。
  - **代码证据**：
    ```go
    // internal/adapters/httpapi/workbench.go
    215    s := w.lookupSession(raw)
    216    if s == nil {
    217        next.ServeHTTP(rw, r)
    218        return
    219    }
    ...
    227    now := time.Now()
    228    w.mu.Lock()
    229    if cur := w.sessions[s.idHash]; cur != nil {
    230        cur.lastSeen = now
    231        cur.idleExpires = now.Add(wbIdleTTL)
    232        if now.After(cur.absoluteExp) {
    233            delete(w.sessions, s.idHash)
    234            w.mu.Unlock()
    235            next.ServeHTTP(rw, r)
    236            return
    237        }
    238        if now.Sub(cur.renewedAt) > time.Hour {
    239            cur.renewedAt = now
    240            http.SetCookie(rw, &http.Cookie{Name: "truss_workbench", Value: raw, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(wbIdleTTL.Seconds())})
    241        }
    242        w.saveLocked()
    243    }
    244    w.mu.Unlock()
    245    // Reuse the existing admin checks without ever exposing the token to page JS.
    246    rr := r.Clone(context.WithValue(r.Context(), wbCtxKey{}, true))
    247    rr.Header = r.Header.Clone()
    248    rr.Header.Set("X-Truss-Token", caps.Token)
    249    next.ServeHTTP(rw, rr)
    ```
  - **根因**：`withAuth` 采用两阶段鉴权：先在 `lookupSession` 的短锁内校验 cookie、CSRF 所需字段并返回会话副本，随后释放锁；做完 CSRF 校验后再重新加锁更新会话。若两步之间会话被删除（最典型是并发的 `POST /v1/workbench/logout` 删除 `w.sessions[hash]`），重新加锁后 `if cur := w.sessions[s.idHash]; cur != nil` 为假，整个更新块被跳过；但代码没有像绝对过期分支（232-237）那样中止认证，而是在解锁后无条件克隆请求、注入 `X-Truss-Token: caps.Token` 和 `wbCtxKey=true` 并调用 `next.ServeHTTP`。因此被撤销的会话仍能完成这一个在途请求。对比过期分支会删除会话且不注入管理员凭据，可见 `cur == nil` 的直落是遗漏。
  - **触发路径**：某请求（如 `/v1/workbench/snapshot` 或其他 `/v1/*`）通过 `lookupSession` 后、`withAuth` 重新加锁前，同一会话被并发的 `POST /v1/workbench/logout` 删除。
  - **影响**：注销后在途请求仍以管理员身份执行一次（`wbCtxKey=true` 且携带 admin token），会话撤销的严格性被削弱；窗口极窄，仅在两阶段之间发生并发删除时触发。注：logout 本身无法取消已经进入处理器的请求，但本项中请求是在重新加锁发现会话已不存在后仍被主动放行，属于可避免的鉴权分支遗漏。
  - **验证**：2/2 确认；两验证器行号准确；均记 minor/P2（窄并发窗口，但属授权边界）。
  - **修复建议**：重新加锁后发现 `cur == nil` 时直接按未认证处理（返回 401，或不注入 admin token 地调用 `next.ServeHTTP` 让 `requireAdminV1GET` 拒绝），不要执行第 246-249 行的凭据注入；仅在 `cur != nil` 且未过期时走认证路径。
  - **回归测试建议**：为两阶段之间删除会话提供确定性测试钩子（或抽出可注入的 lookup/relock 步骤），断言会话在 `lookupSession` 后被删除时，该请求不会获得管理员身份（返回 401/403，且下游 handler 未收到 `X-Truss-Token`）；保留正常有效会话与并发 logout 后后续请求 401 的用例。

## 复核排除项

- **`.codereview/BACKLOG.md` 既有 P3 backlog**：CR-062/082/085/094/110/135/139/140/191 等已登记项不重复报。
- **过期 lease 下 `AppendDecision` / `AppendChecks` 静默返回 nil**：来自 CR-337 的显式修复与验证记录（“过期 lease 不再视为可绑定 active round；run 准入与 AppendRunEvent/AppendDecision 仅绑定有效 started round”），属有意设计，不报。
- **`ResetUsage` 在项目 runtime 分支不重置**：`internal/app/workflow.go:134-136` 在 `ownContext` 分支同样调用 `h.ResetUsage("")`，且项目 runtime 的 run 走自身分支，排除。
- **`/v1/build` 目录模式 `..` 导致 `RemoveAll(.temp)`**：`build` 需合法 `plugin.json` 才成功，`name` 受 `parseIdentity` 校验（拒绝 `/`、`\`、`..`），排除。
- **`twc/project/activate.go` 取首个而非最高版本候选**：registry 同名校验使每个插件名最多只有一个已安装版本，当前不可构造多版本并存，排除。
- **`handleBusSubscribe` 任何错误都回 403**：与既有 P3 **CR-139** 同类，不重复报。
- **`Policy.declared` / token 映射按插件名索引**：与 CR-038/059/074 同源，且注册表一次只允许同名插件一个版本，不报。
- **0096 插件 UI 桥、0098 read round、0099 工作台其余只读快照路径**：按语义链路核对（ticket 一次性/版本校验/cookie Path 隔离、资产白名单、CSRF/Origin、快照不直读任意路径），未发现达到报告标准的额外缺陷。

## 验证记录

- 本轮为**静态审查**：未执行 `go test`、`go vet`、`go build`，未启动宿主或插件做运行态复现；结论基于固定提交 `b3bb903` 的控制流与数据流分析。
- 已完成：
  1. 两个独立验证器（A/B）在不共享结论的前提下逐条读码复核全部 4 条候选：存在性 2/2、行号准确、无纯误报；
  2. 与 `.codereview/ledger.json`（CR-001～CR-370）与 `.codereview/BACKLOG.md` 逐条标题/主题去重，无重复；
  3. 记录落地：新增 `.codereview/2026-12-24/{README.md,RESULT.md,round.json}` + `.codereview/ledger.json` 增补 round `2026-12-24` 与 CR-371～CR-374 + `cr_ledger.py render` 重建生成块（实际变更 `.codereview/README.md`、`STATUS.md`、`BACKLOG.md`；根 README / ROADMAP 生成块无变化），`cr_ledger.py check` 通过。
- 修复轮建议门禁：`gofmt`、`go vet ./...`、`go test ./...`（涉及并发/竞态的 CR-374 与落盘/性能项补 `-race`）、`records-validate`、`cr_ledger.py check`，并在修复后由独立验证器复验本文档列出的每一条。
- 台账登记口径：`.codereview/ledger.json` 中 round `2026-12-24` 为未闭合（`closed=false`），CR-371～CR-374 记 `status=open`、`fixed=false`、`statusText=未修（待修复与独立复验）`；`round.json` 中 round 为 `status=open`，finding 记 `status=deferred`（schema 枚举不含 `open`，表示未修待处理）。

## 未修状态与后续

- 本目录为**未修记录**：4 条 finding 全部未修，无修复提交、无验收文档；`round.json` 与台账已登记，round 状态为 `open`（未闭合）。
- 后续修复完成并独立验收后，应新增 acceptance 文档，把 `round.json` 与 `ledger.json` 对应条目更新为 `fixed`/`deferred`（未修 P3 需带 `ownerRound` 入 backlog），并把本轮 `status` 收口为 `accepted`/`closed` 后重新 `cr_ledger.py render && check`。
- 修复优先级建议：CR-371（P1，异步启动契约断裂）→ CR-372（P2，功能承诺未兑现，需先定 admin token 生命周期策略）→ CR-374（P2，授权边界竞态）→ CR-373（P3，落盘性能）。
