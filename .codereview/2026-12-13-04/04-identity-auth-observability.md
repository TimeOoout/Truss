# 04 · 身份、鉴权与可观测性

> 对应评审：[README.md](README.md) · 版本 `v1.0.9-beta.5` · 基线 `19e0f24`

---

## CR-073

**崩溃现场永远不会落盘：内层 recover 先把 panic 吃掉**

- **严重度**：P2（第四轮 CR-057 仍成立）
- **位置**：[internal/app/app.go:296-315](../../internal/app/app.go#L296-L315)、[internal/httpapi/router.go:142-163](../../internal/httpapi/router.go#L142-L163)

### 现象

处理链是 `withLogging(lg, newHandler(...))`，而 `newHandler` 返回 `recoverMiddleware(mux)`（`router.go:144`）。任何 handler panic 都被**内层** `recoverMiddleware` 捕获并写 500 JSON；外层 `withLogging` 的 `defer` 里 `recover()` 拿到 `nil`，于是 `l.Crash(v, debug.Stack())`（`app.go:302`）永远不执行。

全仓 `Crash` 只有两个调用点：`withLogging` 与 `logging_test.go`。也就是说 `crash-*.json` 这个产品特性（`internal/logging` 的目录结构说明里明确列出）在生产路径上是死的。

### 影响

- 崩溃现场（panic 值 + 栈 + 最近 200 条事件）不会被写；崩溃后只能靠 `events.jsonl` 猜。
- 更糟的是**没有任何地方**记录 panic 栈：`recoverMiddleware` 只用 `slog` 打一行 `path`/`panic`，没有栈、没有落盘。
- 这与「日志即写即刷、崩溃现场可回看」的 M5 验收目标冲突。

### 证据

```text
app.go:138      Handler: withLogging(lg, newHandler(cfg.Version, store, capDeps))
router.go:144   return recoverMiddleware(mux)
router.go:151   func recoverMiddleware(next http.Handler) http.Handler { defer … recover() … }
app.go:302      _ = l.Crash(v, debug.Stack())
```

全仓 `Crash(` 命中：`app.go:302`、`logging_test.go:60`。

### 建议

panic 恢复只保留**一处**，且能拿到 logger：

- 方案 A（推荐）：删掉 `router.go` 的 `recoverMiddleware`，改由 `NewRouter` 接受一个可选的 panic 回调（`WithPanicReporter(func(v any, stack []byte))`），`app` 注入 `lg.Crash` + 500 响应。`httpapi` 不 import `logging`，分层不变；测试里不注入时退回默认 500。
- 方案 B：内层记录后**重新 panic**（`panic(rec)`），让外层统一处理——简单，但会改变 `httpapi` 单测的 panic 语义（测试里没有外层 recover）。
- 无论哪种，补一个测试：`withLogging` 包一个必 panic 的 handler，断言会话目录出现 `crash-*.json` 且含栈。

---

## CR-074

**同名不同 publisher：两个插件共用产物/数据目录，其中一个运行的是另一个的二进制**

- **严重度**：P2（第四轮 CR-059 仍成立，本轮补上后果）
- **位置**：[internal/app/app.go:217-236](../../internal/app/app.go#L217-L236)、[internal/app/stack.go:85-99](../../internal/app/stack.go#L85-L99)、[internal/capability/capability.go:45-55](../../internal/capability/capability.go#L45-L55)、[internal/registry/registry.go:283-290](../../internal/registry/registry.go#L283-L290)

### 现象

`loadInstalled` 把注册表映射成三张**按插件名**索引的表：

```go
dirs[rec.Name] = reg.DataDir(rec)                                  // 数据目录
pluginDirs[rec.Name] = filepath.Join(reg.Root(), ".plugin", rec.Dir) // 产物目录
```

`scheduler.New` 调工厂时用 `pluginDirs[name]` 与 `dirs[name]`（`stack.go:86-98`）。注册表允许同名不同 publisher 的**不同版本**共存（升级只匹配 `rec.Publisher == d.Publisher && rec.Name == d.Name`；同版本只按 `name@version` 拒绝）。于是两个 `name` 相同的记录会：

- 被映射到**同一条** `pluginDirs[name]`（后写入者胜出）→ 两个实例启动的是**同一个目录下的同一个二进制**，其中一个版本号与实际代码不符；
- 共用同一条 `dirs[name]` → 数据目录越界（A 的文件出现在 B 的根下）；
- `tokens[name]` 被覆盖，但 `ctl[pt]` 两条都在 → 两个进程都通过鉴权，且身份都解析成同一个 name；
- `capability.NewPolicy` 按 name 建表（`capability.go:46-53`）→ 后写入的清单**覆盖**同名插件的 `requires` 集合，能力边界失效。

`devnote/0013` 第 58 行「在 app 里预先建 `map[name]→dir` 闭包」正是这个设计的起点；当时只有单实例假设，M6/M4 引入 `publisher` 与多版本后没有回头改键。

### 影响

- 版本混淆：依赖图按 `a@1.0.0` 解析、实际运行 `a@1.1.0` 的代码。
- 数据隔离失效：两个插件互相读写对方数据目录（`fs.*` 的全部隔离建立在这张表上）。
- 能力策略张冠李戴：能力声明按 name 合并后，可能出现「A 声明了 fs.write，B 因此也能写」。

### 证据

代码路径如上。注册表侧：`installOne` 只在 `rec.Publisher == d.Publisher && rec.Name == d.Name` 时认为是升级（`registry.go:287`），publisher 不同则不设 `existingID`，直接追加新记录（`registry.go:331-342`）——共存是可安装的。

### 建议

- 键改为 **`publisher/name`**（与 `DataDirFor` 的自然键一致）：`dirs`、`pluginDirs`、`Policy`、`tokens`、`ctl` 全部改用它；`capability.Host`/`Policy` 的 `plugin` 参数语义同步修改。改动面比想象中大（能力端点、SDK 的 `TRUSS_PLUGIN_NAME`、审计事件字段），需要一轮专门的验证。
- 或更彻底：用安装时分配的 **ID** 做唯一键（`scheduler.Instance.ID` 已经是 `name@version`，可换成记录 ID）。
- 短期止血：注册表拒绝「同名不同 publisher」的第二次安装（错误信息指向命名空间），把问题挡在安装期；M13 组件包再引入命名空间。
- 补测试：同名不同 publisher 的两个包，断言注册表行为（拒绝或共存）与 `Policy.Allow` 的结果。

---

## CR-075

**`admin.token` 没有文档：M9 演示脚本无法按文档取得令牌**

- **严重度**：P2（第四轮 R2 仍成立）
- **位置**：[internal/app/app.go:104-117](../../internal/app/app.go#L104-L117)、[README.md](../../README.md)、[docs/](../../docs)

### 现象

`app.Run` 在 `<dataDir>/admin.token` 写 32 字节随机 hex（0600），并只写一条 `admin.token path=…` 日志。README、`docs/`、`.devnote/` 里 grep `admin.token`／「管理员令牌」**零命中**；`X-Truss-Token` 只出现在 `.devnote/0013` 的一句话里，且那篇描述的仍是「生成一次、注入所有插件」的旧模型。

`POST /v1/plugins/install` 与 `DELETE /v1/plugins/{id}` 都要求这个令牌（`install.go:33-41`），没有它 M9 的演示脚本无法安装/卸载。

### 影响

- 演示与验收只能「去数据目录翻文件」，且默认数据目录本身也没写清（见 [CR-077](05-manifest-gate-docs.md#cr-077)）。
- 令牌每次启动重新生成、不打印值（这点是对的），所以必须在文档里给出「读取路径 + 请求头」的固定写法。

### 建议

- README 增加「本地管理员令牌」一节：

  ```text
  <dataDir>/admin.token         # 每次启动重新生成，0600
  curl -H "X-Truss-Token: $(cat .truss/admin.token)" ...
  ```

- 可选：`truss token` 子命令只输出路径（或 `--print` 时输出值），供脚本使用。
- `.devnote/0013` 补一条勘误：实现是每插件一令牌 + 独立 admin 令牌，不是共享单令牌。

---

## CR-076

**`filteredEnv` 大小写敏感：Windows 下小写 `truss_insecure` 仍会关闭 SDK 鉴权**

- **严重度**：P2（第四轮 R3 仍成立）
- **位置**：[internal/runtime/exec.go:118-133](../../internal/runtime/exec.go#L118-L133)、[sdk/serve.go:95-104](../../sdk/serve.go#L95-L104)

### 现象

```go
blocked := map[string]bool{"TRUSS_INSECURE": true, "TRUSS_HOST_TOKEN": true, "TRUSS_HOST_ADDR": true}
...
if i := strings.IndexByte(kv, '='); i > 0 && blocked[kv[:i]] { continue }   // 精确匹配
```

Windows 的环境变量名大小写不敏感：父进程里的 `truss_insecure=1` 会被原样继承，而 `os.Getenv("TRUSS_INSECURE")` 在子进程里返回 `"1"`，SDK 于是跳过 `/call` 的令牌校验（`sdk/serve.go:97-104`）。

### 影响

- 宿主环境里任何大小写变体（第三方启动器、脚本、CI 变量）都会让**所有** exec 插件的 `/call` 变成无鉴权；本机任意进程可以直接调插件工具。
- 与 CR-053 的修复目标（插件不继承框架控制变量）相反。

### 证据

第四轮验收已用临时测试复现（`truss_insecure=1` → `filteredEnv` 未过滤 → 子进程 `os.Getenv("TRUSS_INSECURE")=="1"`）；当前代码未变。

### 建议

- 过滤规则改为「大小写不敏感地拒绝所有 `TRUSS_` 前缀的继承变量」，宿主需要的变量在过滤后**追加**（现在的 `extra` 已经是追加，语义不变）。这比逐个维护黑名单更稳，未来新增 `TRUSS_*` 不会再漏。
- 补测试：`truss_insecure` / `Truss_Insecure` 两种写法都被过滤，且 `TRUSS_PLUGIN_NAME` 等宿主注入值仍在。

---

## CR-086

**`/v1/capability` 的请求体上限与错误码**

- **严重度**：P3
- **位置**：[internal/httpapi/capability.go:56-100](../../internal/httpapi/capability.go#L56-L100)、[internal/capability/capability.go:36](../../internal/capability/capability.go#L36)

### 现象

- `http.MaxBytesReader(w, r.Body, maxUpload)` 复用了安装包的 64 MiB 上限；而能力网关的单次读写上限是 `maxIOSize = 16 MiB`，`data` 以 JSON 字符串传输，最坏情况（转义）会比原文更大。一个插件可以发 64 MiB 的 body 让宿主先分配再拒绝。
- `deps.exec` 的所有错误——能力未声明（应当 403）、路径非法/绝对路径（应当 403）、文件不存在/权限不足（应当 404/500）——统一走 `403 {"error": ...}`（`capability.go:86-92`）。审计日志同样只有 `capability.denied`。

### 建议

- 新增 `maxCapabilityBody = 2 * maxIOSize`（32 MiB），与安装包上限解耦。
- 错误映射：`errors.Is(err, capability.ErrDenied)` → 403；其余 → 400/500，并在日志里区分 `capability.denied` 与 `capability.error`。
- 顺带：`capability` 的 `data` 字段用 `[]byte` + base64 会比 JSON 字符串省内存，但会改协议——v1 先不动，记录为 v2 项。

---

## CR-087

**日志轮转失败会永久关闭事件流；崩溃文件名同秒覆盖**

- **严重度**：P3
- **位置**：[internal/logging/logging.go:96-131](../../internal/logging/logging.go#L96-L131)、[internal/logging/logging.go:172](../../internal/logging/logging.go#L172)、[internal/logging/logging.go:181-194](../../internal/logging/logging.go#L181-L194)

### 现象

1. `rotateLocked` 先 `l.events.Close()` 再打开新文件；打开失败时直接 `return`，`l.events` 仍指向**已关闭**的句柄。此后 `Log` 的 `Write` 失败、`Sync` 失败，错误全被忽略；而 `l.bytes` 只在写成功时增长，于是**再也不会触发轮转**——本次会话的事件日志从此静默失效，`recent` 仍在内存里（崩溃现场还能写，但 `events.jsonl` 缺一段）。
2. `Crash` 的文件名是 `crash-20060102-150405.json`，精确到秒；同一秒内两次 panic 会互相覆盖，而 HTTP 场景下「一个坏请求触发 panic、重试再来一次」正好容易落在同一秒。
3. `meta.json` 的写入错误被 `_ =` 忽略（`logging.go:87`），启动参数丢失时没有任何提示。

### 建议

- 轮转：先把新文件打开成功，再关闭旧句柄；失败则保留旧句柄并写 stderr（或降级到不轮转），下一条事件继续尝试。
- `Crash` 文件名加毫秒/序号（`crash-….json` 冲突时 `-2`）。
- `meta.json` 失败至少要写一条 stderr。

---

## CR-088

**`publisher` 的大小写归一化只写在注释里**

- **严重度**：P3
- **位置**：[internal/manifest/manifest.go:370-372](../../internal/manifest/manifest.go#L370-L372)、[internal/manifest/manifest.go:516-528](../../internal/manifest/manifest.go#L516-L528)、[internal/registry/registry.go:283-290](../../internal/registry/registry.go#L283-L290)、[internal/registry/registry.go:415-427](../../internal/registry/registry.go#L415-L427)

### 现象

`publisherPattern` 的注释（以及 `docs/manifest.md` M-013 一行）都写「大小写不敏感，比较时由框架统一转小写」。实现里没有任何 `ToLower`：

- 升级判定 `rec.Publisher == d.Publisher` 是大小写敏感的；
- `DataDirFor` 直接 `filepath.Join(root, ".data", publisher, name)`。

Windows 文件系统大小写不敏感：`GitHub.com/Foo` 与 `github.com/foo` 会落到**同一个**数据目录，但注册表认为是两个不同 publisher 的记录；Linux 上则是两个不同目录。跨平台行为不一致，且与文档承诺不符。

### 建议

- 在安装入口（`registry.installOne`）把 `publisher` 归一化为小写后存储，`DataDirFor` 与升级比较都用归一化值；或按 CR-074 的方案改用 `publisher/name` 键时一并处理。
- `docs/manifest.md` 若暂不实现，就把「比较时统一小写」删掉，改成「按原样保存，大小写敏感」。
- 补测试：大小写变体的两次安装（断言升级还是拒绝）与 `DataDirFor` 结果。
