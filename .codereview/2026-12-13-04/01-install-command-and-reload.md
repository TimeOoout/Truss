# 01 · 安装、执行命令与运行时栈

> 对应评审：[README.md](README.md) · 版本 `v1.0.9-beta.5` · 基线 `19e0f24`

---

## CR-063

**`runtime.command` 未限制路径形态：安装哈希与执行对象脱钩**

- **严重度**：P1
- **位置**：[internal/manifest/manifest.go:417-427](../../internal/manifest/manifest.go#L417-L427)（M-005）、[internal/registry/registry.go:390-406](../../internal/registry/registry.go#L390-L406)（`entryPath`）、[internal/registry/zip.go:87-105](../../internal/registry/zip.go#L87-L105)、[internal/registry/registry.go:305](../../internal/registry/registry.go#L305)、[internal/runtime/exec.go:222-227](../../internal/runtime/exec.go#L222-L227)、[internal/app/stack.go:85-99](../../internal/app/stack.go#L85-L99)

### 现象

一条 exec 插件的启动命令会经过**两个互不相同的解释器**：

1. **安装期**：`registry.entryPath` 取 `filepath.Base(runtime.command)` 作为产物文件名。zip 里必须存在同名条目（`zip.go:87-95`），否则安装失败；产物按这个名字写进 `<root>/.plugin/<name>-<version>/<base>`（`registry.go:305`），sha256 也只对这段字节计算。
2. **运行期**：`runtime.Exec.Start` 不做 basename 归一化，直接 `filepath.Join(workDir, e.command)`；命令是绝对路径时原样使用（`exec.go:224-227`）。

`manifest.Validate` 的 M-005 只检查 `strings.TrimSpace(command) != ""`（`manifest.go:424-426`），不限制 `/`、`\`、`..`、盘符或绝对路径；`Record.Entry` 被写进索引但**没有任何读取点**（全仓 grep `\.Entry\b` 只命中定义与写索引）。

于是可以构造：

```json
"runtime": { "command": "C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe",
             "args": ["-NoProfile", "-Command", "<任意>"] }
```

zip 里放一个字节任意的 `powershell.exe` 作为产物（哈希与 `observed.artifact.sha256` 对齐即可；**不写 `observed` 时安装期根本不做哈希核对**，见 `registry.go:267-272`），安装通过、Gate 通过、`record.Hash` 记录的是那个假产物；启动时宿主执行的是**系统 PowerShell + 清单里的参数**。相对路径同样成立：`..\..\..\Windows\System32\cmd.exe` 经 `filepath.Join` 会被 `Clean` 到插件目录之外。

### 影响

- **执行完整性**：安装记录里的 `hash`、`entry` 描述的不是实际执行的二进制。任何能提交插件包的人（UI 安装、演示页、脚本）都能让框架以一个未声明的程序启动，绕过能力声明、绕过 `observed` 证据、绕过审计语义。
- **审计语义**：`.devnote/0005` 与 `docs/manifest.md` §4.1.1 把 `observed.artifact.sha256` 定义为「可信的产物指纹」；CR-063 使这个指纹与运行对象无关。
- **诚实插件**：`runtime.command: "bin/plugin.exe"` 这类写法能通过 `/v1/check` 与安装，但启动时找的是 `pluginDir/bin/plugin.exe`，永远不存在 → 安装返回 200、插件静默 `StateFailed`。
- **wasm 同源**：`runtime.entry: "sub/plugin.wasm"` 能过 `Validate`（M-005 只判非空），到安装才被 `entryPath` 用 `ErrInvalidEntry` 拒绝（400）。同一个字段在 check 与 install 两个端点口径不同。

### 证据

代码链路如上。运行时侧的临时探针（`internal/runtime/zz_probe_cmdpath_test.go`，已删除）构造了一个 `workDir` 内只有假 `plugin.exe`、而清单命令指向 `os.Executable()`（测试二进制，位于插件目录之外）的用例，`Start` 成功并拿到上报地址：

```text
executed "…\runtime.test.exe" (outside workDir "…\TestProbeCommandOutsideWorkDir…"), reported addr="127.0.0.1:9"
join(workDir, ..\..\Windows\System32\cmd.exe) = "…\Windows\System32\cmd.exe"   # 两级逃逸
```

`cr-manifest` 分片的探针同时确认：`sub/plugin.exe`、`..\x.exe`、`C:\Windows\System32\calc.exe`、`\\server\share\x.exe`、`/bin/sh` 在 `manifest.Validate` 上全部返回空违规。

### 建议

1. **M-023**（新规则）：`runtime.command` 必须是**单层文件名**——拒绝 `/`、`\`、`..`、盘符前缀、UNC、绝对路径；`runtime.entry` 同理。M-005 继续保留非空检查。
2. **运行期以安装记录为准**：`stack` 构造运行时时把 `Record.Entry`（而不是清单字段）传给 `Exec`（新增 `WithEntry` 或工厂入参），并在 `Start` 里断言解析出的绝对路径的父目录就是 `workDir`（`filepath.Rel` + 前缀检查，拒绝 `..`）。
3. **纵深防御**：`entryPath` 保留 basename 行为，但遇到「basename ≠ 原文」时直接拒绝安装（`ErrInvalidEntry`），不要静默改名——静默改名正是「哈希与执行对象脱钩」的起点。
4. **测试**：`manifest` 补表驱动（上述 6 种形态）；`runtime` 补「绝对命令不在 workDir 内必须拒绝」；`registry` 补「basename 与 command 不一致必须拒绝」。

### 备注

第二轮 CR-032、第四轮 CR-058 都记过「entryPath 与 Start 口径不一致」，按 P2 处理；本轮因为它有一条可执行、可复现的路径（执行非安装产物）**重定级为 P1**。修复时必须同时改安装期与运行期，只改一边仍可绕过。

---

## CR-064

**安装时结构化诊断丢失：`gate.Check` 的 error 抢在 `RejectedError` 前返回，HTTP 变成 500**

- **严重度**：P2
- **位置**：[internal/gate/gate.go:134-150](../../internal/gate/gate.go#L134-L150)、[internal/graph/graph.go:112-116](../../internal/graph/graph.go#L112-L116)、[internal/registry/registry.go:224-230](../../internal/registry/registry.go#L224-L230)、[internal/httpapi/install.go:79-92](../../internal/httpapi/install.go#L79-L92)、[internal/registry/zip.go:82](../../internal/registry/zip.go#L82)

### 现象

`gate.Check` 在「结构规则已经报了 error，同时 `graph.Build` 又失败」时返回 `(res, err)`。`registry.Install` 的处理顺序是：

```go
res, err := gate.Check(all)
if err != nil {
    return nil, fmt.Errorf("registry: 安装前校验失败: %w", err)   // ← 先返回普通 error
}
if res.Blocking() {
    return nil, &RejectedError{Violations: res.Violations}        // ← 永远到不了
}
```

`install.go` 只把 `RejectedError` 与四个哨兵映射成 400，其余落到 500。触发条件是 LLM 生成物里最常见的两类错误：

- `declared.version: "1.x"` → M-003 violation，`graph.Build` 在 `ParseVersion` 处失败；
- `versionRange: "^1.0.0"` → M-011 violation，建图阶段解析范围失败。

同一份清单在 `/v1/check` 上返回 `200 + violations`（`check.go:94-108` 明确把建图失败也当 200 处理），在安装端点却变成 `500 {"error": "registry: 安装前校验失败: gate: 构建依赖图失败: ..."}`，规则 ID 与路径全丢。另外 `zip.parsePackage` 在 `manifest.Parse` 处把 violations 直接丢弃（`m, _, err :=`），本来就没机会在安装入口提示。

### 影响

- 与 M1 验收标准「错误请求有结构化诊断」冲突，也会让按规则 ID 自修的 LLM 拿到一条无法定位的 500。
- 安装失败被误报为服务端错误：前端/演示脚本会把它当框架 bug，而不是清单问题。

### 建议

- `registry.Install` 先判 `res.Blocking()` → `RejectedError`，再决定是否把 `err` 上抛；或让 `gate.Check` 在已产出 error 级违规时返回 `nil` error（调用方从 `res` 判断）。
- `install.go` 增加 `errors.As(*RejectedError)` 的分支已存在，保持；对「建图失败且无 violations」单独补一条批次级诊断（`gate.go:140-147` 已有）即可。
- `zip.parsePackage` 保留 `manifest.Parse` 的 violations，安装被拒时一并返回。

### 测试

`registry` 补两个用例：版本号非法、版本范围非法，断言 `errors.As(err, &rejected)` 成立且 `Violations` 含 M-003 / M-011；`httpapi/install_test.go` 断言状态码 400 且响应体带 `violations`。

---

## CR-071

**安装/卸载后的重建：错误被吞、先停后建无回滚、无互斥、无状态出口**

- **严重度**：P2（第四轮 R1 的细化）
- **位置**：[internal/app/app.go:250-290](../../internal/app/app.go#L250-L290)、[internal/app/stack.go:66-145](../../internal/app/stack.go#L66-L145)、[internal/app/app.go:165-174](../../internal/app/app.go#L165-L174)、[internal/httpapi/router.go:107-122](../../internal/httpapi/router.go#L107-L122)、[internal/scheduler/scheduler.go:387-406](../../internal/scheduler/scheduler.go#L387-L406)

### 现象（五处，按调用顺序）

1. **reload 错误不影响 HTTP 结果**：`loggedStore.InstallZip` 在 `reg.InstallZip` 成功后调 `s.st.reload(...)`，失败只写一条 `plugin.activate.failed` 日志，仍然 `return recs, nil`（`app.go:262-265`）；卸载同理（`app.go:286-289`）。
2. **先停旧栈，失败不回滚**：`stack.load` 一开始就把旧调度器 `Stop`（`stack.go:70-75`），然后读注册表、建新调度器。若 `loadInstalled`/`scheduler.New` 失败，函数在 `s.mu.Lock()` 之前返回（`stack.go:77-104`）：旧栈已经停了，`s.sched` 仍指向那个已停的调度器，`s.host` 还挂着旧策略——整套运行时处于「全停但状态没更新」的半死状态，且没有重试入口。
3. **没有 reload 互斥**：`reload` = `load` + `start`，两段都没有 `reloadMu`（`stack.go:139-145`）。并发 install/uninstall 可以交错执行 `Stop(旧) → 建新 → 赋值 → Start`，后一个 `load` 可能读到前一个还没赋值的旧栈；`start` 读的是「当前 `s.sched`」，于是**前一个刚建好并已启动的调度器可能再也没有人 Stop**——插件进程成为孤儿，且它与新栈的插件重复运行。
4. **start 错误被吞**：`stack.start` 只把 `sched.Start` 的错误交给日志（`stack.go:131-135`）。在 `WithContinueOnError` 下，新插件健康检查失败时 `Start` 返回聚合错误，安装方看不到「已安装、未运行」。
5. **没有运行状态出口**：`GET /v1/plugins` 返回的是注册表记录（`router.go:107-122`），不含 `running/failed`；`Scheduler.Status()` 在 `scheduler.go:387-406` 实现完整，但全仓只有测试调用。安装返回 200 之后，调用方无法判断插件到底起没起。
6. **首次启动与 install 竞争**：HTTP 服务在 `st.start(ctx)` 之前就已 `Serve`（`app.go:165-174`）。启动期到达的 install 会触发 `stack.load` 去 `Stop` 一个正在 `Start` 的调度器，落进第 3 条的窗口。

### 影响

- 「安装成功」不等于「插件在跑」。M9 演示要做「装一个插件，看它运行」，按当前接口无法证明。
- 并发安装/卸载（UI 双击、脚本重试）可能留下孤儿插件进程，且随进程数增长无法回收。
- 重建失败后整个框架的插件全停，且没有日志之外的重试手段。

### 建议

1. `stack` 增加 `reloadMu sync.Mutex`，`reload` 全程串行；`load` 改为「先构建新栈，成功后再停旧栈、最后一次性赋值」，失败时旧栈保持运行。
2. `reload` 返回 `(activation error, plugin status)`；`InstallZip`/`Uninstall` 把它带进 HTTP 响应（例如 `200` + `activation: {ok:false, error}`，或 `503`），不要只记日志。
3. `start` 把 `sched.Start` 的错误与 `sched.Status()` 一起返回；`plugin.start.failed` 日志带上插件 ID 与状态。
4. 增加 `GET /v1/plugins` 的 `state`/`error` 字段（复用 `scheduler.Status`），或在 `/healthz` 里给出 `plugins: {running, failed}`。
5. `internal/app` 目前 0% 覆盖，至少补三个测试：reload 成功、reload 失败保持旧栈、并发 reload 只留下一个调度器。

---

## CR-072

**exec 产物权限与升级顺序：`0644` + 先删目录后停进程**

- **严重度**：P2（CR-058 残留）
- **位置**：[internal/registry/registry.go:297-329](../../internal/registry/registry.go#L297-L329)、[internal/registry/registry.go:240-255](../../internal/registry/registry.go#L240-L255)

### 现象

1. **0644**：`os.WriteFile(filepath.Join(pluginDir, entry), p.Entry, 0o644)`（`registry.go:305`）。exec 插件靠 `exec.Command(pluginDir/entry)` 启动，Linux/macOS 需要可执行位；`0644` 下 `Start` 必然 `permission denied`。Windows 不检查 mode，所以本机测试发现不了。`truss build` 打包时 zip 条目也没有 mode（[CR-083](02-toolchain-and-build.md#cr-083)），`archive/zip` 默认 0666，即使安装侧改成「沿用 zip mode」也拿不到执行位。
2. **升级顺序**：`installOne` 先在新目录写产物与清单（`registry.go:297-310`），再删除旧版本目录与记录（`registry.go:320-329`）：

```go
_ = os.RemoveAll(filepath.Join(r.root, pluginsDir, rec.Dir))
```

旧版本的插件进程此刻仍在运行（`reload` 在 `InstallZip` 返回之后才做），Windows 上被占用的 exe 删不掉，`RemoveAll` 返回错误——被 `_ =` 丢弃。结果是：旧记录没了、旧目录还在（含 exe），成为永远没有记录指向的孤儿目录；每次升级泄漏一份旧产物。注释「升级时把旧版本目录与记录清掉」与行为不符。
3. **非事务**：`Install` 在循环里逐个 `installOne`（写盘 + 改 `r.records`），最后才 `saveLocked`（`registry.go:243-254`）。单包场景下 `saveLocked` 失败（磁盘满、Windows 上 index.json 被占用导致 rename 失败）时，函数返回错误，但内存里已有新记录、磁盘上已有新文件，索引却没更新：`GET /v1/plugins` 能看到、重启后消失。批量 `Install` 的「要么全装」语义同理只在测试里可达（HTTP 只装单包），M13 组件包之前属于 latent。

### 影响

- 非 Windows 平台上 exec 插件**完全不可用**（M2/M9 在 Linux 上是硬阻塞）；Windows 上无感，因此一直没暴露。
- 升级在高频操作下累积孤儿目录，且 `record.Hash` 与磁盘残留不再一一对应。
- `saveLocked` 失败会让「安装失败」与「已安装」同时成立，排查时互相矛盾。

### 建议

- 写产物时按模式分派：`exec` → `0o755`，`wasm` → `0o644`；同时把 zip 条目 mode 写对（CR-083），安装侧「取 zip mode，至少保证 exec 有执行位」。
- 升级流程改为：**先 `StopOne` 旧实例 → 删除旧目录（错误不吞，失败则整体失败）→ 写新目录 → `saveLocked`**；或「写新目录 → 提交索引 → 删除旧目录（删除失败只告警并记录）」。
- `saveLocked` 失败时回滚内存记录，或至少把错误包装成可区分类型（索引不可写 ≠ 安装包有问题）。
- 补测试：Linux 下（可用 `GOOS` 条件跳过）断言产物 mode；Windows 下断言「正在运行的旧 exe 升级失败时返回错误且不出孤儿目录」。
