# 02 · 安装、Registry 与 HTTP 边界

本文件覆盖 `internal/registry` 和 `internal/httpapi` 的安装/卸载链路：路径安全、鉴权、状态码、原子性，以及 exec 产物的权限。

---

## CR-025 `publisher` 路径穿越可以把数据目录带出 root

- **Severity**：P0（路径穿越 / 写入越界）
- **Status**：已用临时测试确认
- **Where**：[internal/registry/registry.go](../../internal/registry/registry.go#L389-L398)、[internal/registry/registry.go](../../internal/registry/registry.go#L275-L282)、[internal/manifest/manifest.go](../../internal/manifest/manifest.go#L368-L370)

### 现象

`publisher` 的校验正则允许 `.`、`/`、`-`：

```go
publisherPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9./-]*$`)
```

而数据目录是直接拼路径：

```go
func (r *Registry) DataDirFor(publisher, name string) string {
    if strings.TrimSpace(publisher) == "" { publisher = unknownPublisher }
    return filepath.Join(r.root, dataDir, publisher, name)
}
```

因此 `publisher = "a/../../../../escaped"` 会通过 M-013，并把数据目录带到 root 外面。`installOne` 会对着这个路径 `os.MkdirAll`，后续 capability 也把它当作插件数据根。

临时测试 `TestReviewPublisherTraversal`（已删除）输出：

```text
root=...\TestReviewPublisherTraversal...\001
dataDir=...\escaped\x
rel=..\..\escaped\x
publisher 把数据目录带出了 root: rel=..\..\escaped\x
```

### 后果

- 安装阶段可以在注册表根目录之外创建目录；
- capability 的 `dataRoot` 会指向外部目录，路径检查只相对该外部 root 生效；
- 配合 `publisher` 中的 `..`，插件可以把“数据目录”定位到任意可写位置；即使当前 exec 插件本来就有用户权限，这也是安装器自身的完整性漏洞，且未来 wasm 会依赖这条边界。

### 建议

不要把不可信的 `publisher`/`name` 直接当路径段：

1. 最简单：拒绝 `.` / `..` 段，并把 `/` 归一成 `__` 或 `-`；
2. 更稳：数据目录使用安装时分配的 UUID，而不是用户自述字段；
3. 或在 `filepath.Join` 后用 `filepath.IsLocal` + 前缀检查，拒绝任何越界结果；
4. `publisher` 的 M-013 应明确禁止 `.`/`..` 段（即使保留了 `/`）。

### 测试

- `publisher = "a/../../../../escaped"` 安装必须失败；
- `DataDirFor` 的返回值必须始终在 `root` 下；
- 合法的 `github.com/TimeOoout` 仍然可用；
- 空 publisher → `unknown` 仍然可用。

---

## CR-026 安装/卸载端点没有鉴权，且可被跨站触发

- **Severity**：P0（本机 CSRF / 代码落地）
- **Status**：代码阅读（鉴权缺失可直接确认）
- **Where**：[internal/httpapi/router.go](../../internal/httpapi/router.go#L121-L129)、[internal/httpapi/install.go](../../internal/httpapi/install.go#L27-L64)、[internal/app/app.go](../../internal/app/app.go#L104-L151)

### 现象

`POST /v1/plugins/install` 直接读取 raw zip 并交给 registry；`DELETE /v1/plugins/{id}` 直接卸载。两个 handler 都没有：

- token / session 校验；
- `Origin` / `Sec-Fetch-Site` 校验；
- `Content-Type` 校验。

`app` 生成的 `token` 只给了 `/v1/capability`（通过 `CapabilityDeps.Token`），没有保护安装/卸载。

### 为什么这是 P0

服务默认绑 `127.0.0.1`，但本机浏览器页面可以发起跨站请求。`fetch(..., {mode:"no-cors"})` 可以把一个 zip 字节作为 body POST 到 `http://127.0.0.1:7777/v1/plugins/install`，Content-Type 可以是 `text/plain`，而 handler 根本不看 Content-Type。

攻击链：

1. 恶意网页 POST 一个 zip（同名插件、更高版本，或新插件）；
2. registry 接受并落盘；
3. 下次宿主启动时 scheduler 启动该插件；
4. 插件是任意进程，等于用户权限下的代码执行。

即使不重启，安装/升级也可能覆盖已有插件目录。

### 建议

- 所有**修改状态**的端点（install/uninstall，以及未来的 invoke/permission）都必须要求 token；
- token 不能是全局硬编码，建议启动时生成、只交给官方 UI（本地 token/URL 或 header）；
- 至少加 `Origin` / `Sec-Fetch-Site` 校验，拒绝浏览器跨站；
- 强制 `Content-Type: application/zip`（或 `application/octet-stream`）；
- 在 M16 官方 UI 之前，不要把安装接口暴露给浏览器可访问的普通页面；如果演示页不需要安装，可先不路由。

### 测试

- 无 token 的 install/uninstall → 401/403；
- 错误 token → 401/403；
- 合法 token + 合法 zip → 200；
- `Origin: https://evil.example` → 拒绝；
- 非 zip Content-Type → 400。

---

## CR-028 安装被 Gate 拒绝时返回 500，且丢掉结构化诊断

- **Severity**：P1（HTTP 契约 / 可诊断性）
- **Status**：已用临时测试确认
- **Where**：[internal/registry/registry.go](../../internal/registry/registry.go#L198-L208)、[internal/httpapi/install.go](../../internal/httpapi/install.go#L44-L59)

### 现象

`Registry.Install` 在 Gate 拒绝时返回：

```go
return nil, fmt.Errorf("registry: 拒绝安装: [%s] %s", v.RuleID, v.Message)
```

这是一个普通 error，没有包装任何 sentinel。`handleInstall` 的错误分类只识别 `ErrBadPackage` / `ErrInvalidEntry` / `ErrHashMismatch` / `ErrAlreadyInstalled` / `ErrNotFound`，其他都落到 `500`。

临时测试 `TestReviewInstallRejectedStatus`（已删除）：

```text
status=500 body={"error":"registry: 拒绝安装: [G-002] a@1.0.0 依赖的插件 \"ghost\" 不存在"}
```

同样的问题适用于 `ErrUnsupportedEnv`（当前也会 500），以及 `gate.Check` 返回的建图错误。

### 建议

- 新增 `ErrRejected`（或 `RejectedError`），携带 `[]manifest.Violation`；
- `handleInstall` 对 `ErrRejected` 返回 400，并在响应里返回结构化 violations，而不是只给一段字符串；
- `ErrUnsupportedEnv` 也应有明确的状态码（400/409），不要 500；
- 安装/修复/校验共用同一套诊断格式，避免安装路径的 LLM 反馈比 `/v1/check` 更弱。

### 测试

- 幻影依赖安装 → 400 + 至少一条 G-002，字段与 `/v1/check` 一致；
- 环境不匹配 → 400/409；
- 真正内部错误（磁盘写失败）才 500。

---

## CR-032 exec 产物写 0644，且 `entryPath` 与 `Start` 的路径口径不一致

- **Severity**：P2（跨平台 / 路径）
- **Status**：代码阅读
- **Where**：[internal/registry/registry.go](../../internal/registry/registry.go#L275-L288)、[internal/registry/registry.go](../../internal/registry/registry.go#L364-L384)、[internal/runtime/exec.go](../../internal/runtime/exec.go#L191-L205)

### 1. Unix 上 exec 产物不可执行

`installOne` 对产物统一写 `0o644`：

```go
os.WriteFile(filepath.Join(pluginDir, entry), p.Entry, 0o644)
```

在 Linux/macOS 上，exec 插件随后通过 `exec.Command` 启动，文件没有执行位，会直接 permission denied。Windows 不关心这个位，所以当前 Windows 冒烟测试发现不了。

建议：`ModeExec` 写 `0o755`，`ModeWasm` 写 `0o644`；并在 Unix CI 上跑一个最小安装→启动测试。

### 2. `entryPath` 与 `Start` 的路径口径

`entryPath` 对 exec 用 `filepath.Base(command)`：

```go
p = filepath.Base(m.Declared.Runtime.Command)
```

安装包因此只接受根目录下的 `plugin.exe`；但 `Exec.Start` 用的是原始 command：

```go
cmdPath := e.command
if !filepath.IsAbs(cmdPath) && e.workDir != "" {
    cmdPath = filepath.Join(e.workDir, cmdPath)
}
```

如果清单写 `runtime.command = "bin/plugin.exe"`：

- 安装时 `entryPath` 找的是根目录 `plugin.exe`，包里的 `bin/plugin.exe` 不会被安装；
- 即使包里有根 `plugin.exe`，`Start` 会去找 `workDir/bin/plugin.exe`，找不到。

建议：安装记录保存实际 `Entry`，`NewExecFromManifest`/`Start` 使用 `workDir + Entry`；或者明确规定 command 必须是单层文件名，并在 M-005 中校验，不留下两种口径。

### 测试

- Unix：exec 安装后产物有执行位，能被 `Start`；
- command = `bin/plugin.exe` 时，要么明确拒绝，要么安装/启动使用同一路径；
- 绝对路径 command 必须拒绝（否则可能执行宿主已有程序，而不是包内产物）。

---

## CR-036 Registry 批量安装不是原子的，升级也不停旧实例

- **Severity**：P2（一致性 / 生命周期）
- **Status**：代码阅读
- **Where**：[internal/registry/registry.go](../../internal/registry/registry.go#L167-L233)、[internal/registry/registry.go](../../internal/registry/registry.go#L237-L322)、[internal/app/app.go](../../internal/app/app.go#L280-L296)

### 现象

1. **批量安装无回滚**：`Install` 循环调用 `installOne`；第 2 个失败时，第 1 个已经写入磁盘并 append 到 `r.records`，但 `saveLocked` 没执行。当前进程会看到“装了一半”的状态，重启后索引里又没有这些记录。
2. **升级不停旧实例**：`loggedStore.InstallZip` 只调用 registry，不通知 scheduler；`installOne` 升级时直接 `os.RemoveAll` 旧版本目录，忽略错误。Windows 上旧 exe 被占用时删除失败，旧进程继续运行；`/v1/plugins` 已显示新版本，但 scheduler 里还是旧实例。
3. **索引路径未校验**：`Open` 读取 `index.json` 后直接信任 `Record.Dir`；`Uninstall` 用 `filepath.Join(root, pluginsDir, rec.Dir)` 删除。索引被篡改时可能 RemoveAll 任意目录。

### 建议

- 安装先写 staging 目录，全部成功后再 rename/提交；失败删除 staging，并回滚已 append 的记录；
- 升级前调用 `sched.StopOne`（或提供 `Replace` 生命周期）；失败则拒绝升级；
- `Open` 校验 `Record.Dir`/`Entry` 是单层相对路径、不得含 `..`/绝对路径；
- `saveLocked` 失败时回滚内存记录与已写文件，或至少标脏并重建；
- 测试：批量第二个失败后 `List()` 为空；升级运行中的插件不会产生“列表新、进程旧”。

---

## CR-037 默认数据目录的注释和实现不一致

- **Severity**：P2（文档/行为）
- **Status**：代码阅读
- **Where**：[cmd/truss/main.go](../../cmd/truss/main.go#L44-L47)、[internal/app/app.go](../../internal/app/app.go#L69-L75)、[ROADMAP.md](../../ROADMAP.md#L118-L120)

### 现象

`main.go` 的 `-data` 注释和 `ROADMAP` M4 都说默认 `%AppData%\truss`；`app.Run` 实际默认：

```go
dataDir = filepath.Join(".", ".truss")
```

两者不一致。当前实现是“工作目录下可见的 .truss”，这可能是有意的（避免受限环境 AppData 写入失败，`.debug` 里有记录），但文档/注释没有同步。

### 建议

- 如果保留 `./.truss`：改 `main` 注释、ROADMAP、README，说明“默认工作目录下 .truss；可用 -data 覆盖”；
- 如果要用 AppData：改 `app.Run` 的默认值，并补目录创建/权限测试；
- 加一个启动日志打印实际数据目录（当前已有 `registry opened root=...`，可对外文档引用）。

---

## 小结

安装链路目前最大的问题不是 zip 解析（路径穿越、大小限制做得不错），而是**信任边界**：

- `publisher` 是不可信字段，却被当路径；
- 安装/卸载入口没有鉴权；
- Gate 拒绝被当成 500；
- 升级与调度器没有事务关系。

这四条修完，M4 “注册表与安装流程已完成”才站得住。
