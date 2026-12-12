# 01 · 运行期安装、管理员令牌与 `TRUSS_INSECURE`

本文件覆盖第四轮新增的 P1/P2：安装端点与运行期状态的脱节、admin token 的可发现性/权限，以及测试用环境变量进入生产插件进程的问题。

---

<a id="cr-051"></a>
## CR-051 运行期安装/升级不更新调度器与能力身份

- **Severity**：P1（功能 / 生命周期）
- **Status**：代码阅读（scheduler 无 Add/Remove；app 安装路径只调 registry）
- **Where**：[internal/app/app.go](../../internal/app/app.go#L258-L321)、[internal/app/app.go](../../internal/app/app.go#L136-L171)、[internal/scheduler/scheduler.go](../../internal/scheduler/scheduler.go#L166-L203)

### 现象

`POST /v1/plugins/install` → `loggedStore.InstallZip` 只做两件事：

```go
func (s *loggedStore) InstallZip(raw []byte) ([]registry.Record, error) {
    recs, err := s.reg.InstallZip(raw)
    ...
    return recs, nil
}
```

它没有通知 `sched`，而 scheduler 的实例、layers、`capability.Policy`、`tokenToPlugin` 都是在 `app.Run` 启动时用 `manifests` 一次性构建的：

- `scheduler.New(manifests, factory, ...)` 在启动时固定了 layers/instances；
- `capability.NewPolicy(manifests)` 在启动时固定了能力策略；
- `tokenToPlugin`/`pluginTokens` 在 factory 里按启动时的清单生成；
- `scheduler` 没有 `Add`/`Replace`/`Remove` 方法。

结果：

1. 安装成功后 `/v1/plugins` 能看到新插件，但它**不会启动**（直到进程重启）；
2. 新插件的 `requires` 不在 capability policy 里，**能力调用会被拒绝**；
3. 升级时旧实例仍在运行（`installOne` 只是换目录/记录，`loggedStore.InstallZip` 不调 `StopOne`），旧 token 仍有效；
4. 卸载会 `StopOne`（`loggedStore.Uninstall`），但 `tokenToPlugin`/policy 不撤销；旧 token 在进程重启前仍能调用旧能力，旧数据目录也还在。

这是一个**集成缺口**，不是 scheduler 单点 bug：安装、调度、能力、令牌四张表没有同一个生命周期。

### 建议

二选一，不要保持隐式：

**A. 支持运行期生效**
- `scheduler` 增加 `Add/Replace/Remove`（或 `Reload(manifests)`），在锁内更新 layers/instances；
- `capability.Policy` 支持增量更新（按 `NodeID`，不是 name）；
- `tokenToPlugin`/`pluginTokens` 同步增删；
- `loggedStore.InstallZip` 安装成功后调用 scheduler 启动新/替换旧；失败时回滚 registry 或标记；
- `Uninstall` 停实例 + 撤销 token/policy。

**B. 明确“重启生效”**
- 安装响应里写 `restartRequired: true`；
- README/docs 写明安装/卸载/升级在下一次启动才生效；
- `Uninstall` 至少撤销 token/policy，避免卸载后仍可调用。

### 测试

- 运行期安装 → 插件出现在 scheduler 状态并成功启动；或响应明确 restartRequired；
- 升级 → 旧实例停止、新实例启动、旧 token 失效；
- 卸载 → 该插件 token 调用 capability 返回 403，数据/策略不可用。

---

<a id="cr-052"></a>
## CR-052 `admin.token` 的权限与可发现性仍有缺口

- **Severity**：P2（安全 / UX）
- **Status**：代码阅读
- **Where**：[internal/app/app.go](../../internal/app/app.go#L107-L116)、[internal/httpapi/install.go](../../internal/httpapi/install.go#L29-L41)

### 现象

第三轮 CR-041 的修法是把管理员令牌写到：

```go
adminTokenPath := filepath.Join(dataDir, "admin.token")
if err := os.WriteFile(adminTokenPath, []byte(token), 0o600); err != nil { ... }
lg.Info("admin.token", map[string]any{"path": adminTokenPath})
```

有三个问题：

1. **`os.WriteFile` 不会修改已存在文件的权限**。如果上一版本/用户手工创建过 `admin.token`（例如 0644），本版本继续用旧权限；Unix 上其他用户可读，进而调用 install/uninstall。
2. **没有文档/命令告诉用户令牌在哪里**。`README`/`ROADMAP` 都没有 `admin.token`、`X-Truss-Token` 的说明；M4 说“安装 HTTP 接口已完成”，但普通用户/演示脚本只能猜文件位置。
3. **令牌长期有效**：每次启动覆盖同一个文件，旧值失效是好事，但没有显式撤销/轮换语义；如果文件被复制，旧副本在新进程里无效，但当前进程内没有额外保护。

> exec 插件本来就有用户权限、能读同用户文件，所以这条对 exec 不是“提权”；它影响的是**安装入口的边界**和 wasm/未来受限运行时的信任模型。

### 建议

- 写文件后显式 `os.Chmod(adminTokenPath, 0o600)`；或 `os.OpenFile(..., O_CREATE|O_TRUNC, 0o600)` + chmod；
- README/docs 增加一节“本地管理员令牌”：路径、权限、如何在演示/脚本中使用；
- 不要把 token 放进 `/healthz` 或页面；如果要给 UI，使用单独的本地 token 下发机制（M16）；
- 考虑启动日志只记录目录，不记录完整路径（当前 info 日志会写路径，尚可）。

### 测试

- 预置一个 0644 的 `admin.token`，启动后权限必须变成 0600（Unix）；
- 无 token/错 token install → 403；
- README 的说明能让人从零完成一次带 token 的 install。

---

<a id="cr-053"></a>
## CR-053 `TRUSS_INSECURE` 通过宿主环境透传

- **Severity**：P2（安全 / 测试开关泄漏）
- **Status**：代码阅读
- **Where**：[sdk/serve.go](../../sdk/serve.go#L89-L98)、[internal/runtime/exec.go](../../internal/runtime/exec.go#L212-L225)、[sdk/main_test.go](../../sdk/main_test.go#L11)

### 现象

SDK 的 `/call` 鉴权：

```go
if os.Getenv("TRUSS_INSECURE") != "1" {
    want := os.Getenv("TRUSS_HOST_TOKEN")
    if want == "" || r.Header.Get("X-Truss-Token") != want { ... }
}
```

`TRUSS_INSECURE` 是测试逃生口，但 `Exec.Start` 把宿主完整环境透传给插件：

```go
cmd.Env = append(os.Environ(), e.env...)
```

因此如果启动 Truss 的 shell/服务环境里有 `TRUSS_INSECURE=1`（测试脚本、CI、用户误设），**所有 SDK 插件的 `/call` 鉴权都会被静默关闭**。本机任意进程都可以调用插件工具，而插件工具可能走宿主能力。

`TRUSS_INSECURE` 还可以被插件自己设置（它是插件进程自己的环境），所以它不能作为宿主可依赖的安全边界；问题在于宿主环境把它带进了生产路径。

### 建议

- 从生产 SDK 移除 `TRUSS_INSECURE` 环境变量分支；测试改用 `ServeWithOptions{Insecure:true}` 或 build tag；
- 如果必须保留，宿主 `Exec.Start` 应显式从子进程 env 中剔除 `TRUSS_INSECURE`（以及类似测试变量），而不是全量 `os.Environ()`；
- 更彻底：`runtime.WithEnv` 只传白名单（`PATH`、`TRUSS_HOST_ADDR/TOKEN`、`TRUSS_PLUGIN_*`），不要继承全部宿主环境（同时解决敏感环境变量泄漏）；
- 测试：宿主设置 `TRUSS_INSECURE=1` 时，插件仍必须拒绝无 token 的 `/call`（或明确报“测试模式”）。

### 备注

这与第二轮的“exec 插件相同权限”是两件事：这里讨论的是**宿主主动把测试开关传给插件**，不是 exec 能不能直接读文件。

---

## 小结

第四轮把第三轮的 P1 全部复核通过，但运行期生命周期仍有一个真实缺口：**安装端点只改了 registry，没有改运行中的系统**。在 M9 演示脚本里，如果“安装 → 调用”是连续动作，CR-051 会直接暴露；如果设计上要求重启，就必须在 API/文档里写清楚，而不是让 200 响应暗示“已生效”。

CR-052/053 是两个令牌边界问题：一个在磁盘上，一个在环境变量里；都不难修，但都需要明确测试开关不进入生产路径。
