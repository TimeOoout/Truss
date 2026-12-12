# 01 · 安装与 HTTP 鉴权

> 对应评审：[2026-12-13-02/README.md](README.md) · 版本：`v1.0.9-beta.2`

本文件覆盖第三轮新增/修改的安装链路鉴权、`RejectedError` 的对外语义，
以及三处"默认放行"的鉴权实现。

---

<a id="cr-041"></a>
## CR-041 安装/卸载令牌没有任何下发渠道，合法调用不可达

- **Severity**：P1（功能 / 契约）
- **Status**：已复现（真机启动 + HTTP 探测）
- **Where**：[internal/app/app.go](../../internal/app/app.go#L107)、[app.go 工厂](../../internal/app/app.go#L129-L146)、[app.go 依赖注入](../../internal/app/app.go#L157-L162)、[internal/httpapi/router.go](../../internal/httpapi/router.go#L125-L128)、[internal/httpapi/install.go](../../internal/httpapi/install.go#L32-L37)

### 现象

第二轮 CR-026 的修复给安装/卸载加上了 `X-Truss-Token` 校验，令牌来自 `app.Run` 里的：

```go
token := newToken() // app.go:107
...
capDeps := httpapi.CapabilityDeps{Token: token, ...} // app.go:157
...
mux.HandleFunc("POST /v1/plugins/install", handleInstall(deps.store, deps.capability.Token))
mux.HandleFunc("DELETE /v1/plugins/{id}", handleUninstall(deps.store, deps.capability.Token))
```

但 `token` **没有任何输出渠道**：

- 不打印到控制台 / stderr，也不写日志（`app.started` 只记 `addr` 与 `version`）；
- 不在 `/healthz`、`/v1/plugins`、演示页里返回；
- 不写入数据目录（`index.json`、`.log/` 里都没有）；
- 插件环境变量拿到的是**另一个** per-plugin token（`TRUSS_HOST_TOKEN=pt`，app.go:141-144），
  不是这个全局 token。

因此能提供正确 `X-Truss-Token` 的调用方**不存在**。

### 证据

真机启动（空数据目录）：

```text
$ truss -addr 127.0.0.1:18080 -data <tmp>
INFO registry opened root=<tmp> installed=0
INFO truss started addr=127.0.0.1:18080 version=dev

POST /v1/plugins/install  (无 token)        -> 403
POST /v1/plugins/install  (X-Truss-Token: guess) -> 403
GET  /v1/plugins                            -> {"plugins":[]}
```

源码里 `newToken()` 有两处调用：`app.go:107`（全局 token，只被安装端点校验）和
`app.go:134`（每个插件的 per-plugin token）。前者没有任何输出渠道，后者只注入给对应插件。

### 影响

1. **M4 的验收项不成立**：ROADMAP §1.1 写着"安装/卸载 HTTP 接口 已完成"，实际合法路径不可达。
2. **M9 演示脚本走不通**：演示"从插件包到跑起来"必须先安装，而现在只能手工改 `index.json`。
3. **第二轮的测试要求无法满足**：`02-install-and-http.md` 的测试清单第 3 条是
   "合法 token + 合法 zip → 200"，本轮 `auth_test.go` 只写了 403 两条。
4. 这是"安全修复过度收敛"的典型：把门锁死了，但钥匙没配。

### 建议

按优先级三选一：

1. **下发令牌（推荐）**：启动时把 token 写到 `<data>/.token`（`0600`），或打印到 stderr
   （只在本机终端可见）。官方 UI / CLI 从这里读。要同时注意不要在日志里重复打印。
2. **暂时不路由**：M16 官方 UI 之前不注册 install/uninstall 路由，并把 ROADMAP §1.1 的
   "已完成"改成"接口实现，鉴权下发待 M16"。这比"路由存在但谁都调不通"诚实。
3. **换鉴权模型**：不要求客户端持有秘密，改为强 `Origin`/`Sec-Fetch-Site` +
   `Content-Type: application/zip` 校验，并只允许 `127.0.0.1` 的官方页面。
   这种模型下"本机任意进程"仍可调用，需要明确写进威胁模型。

无论选哪种，都补一条正向用例：**合法 token + 合法 zip → 200 且 `registry.List()` 增加一条**。

---

<a id="cr-045"></a>
## CR-045 `RejectedError.Error()` 可能把 warning 当成拒绝原因

- **Severity**：P2（诊断质量 / HTTP 契约）
- **Status**：已复现（构造 warning + error 两条 violation）
- **Where**：[internal/registry/registry.go](../../internal/registry/registry.go#L60-L76)、[registry.go 拒绝分支](../../internal/registry/registry.go#L225-L227)、[internal/httpapi/install.go](../../internal/httpapi/install.go#L66-L73)

### 现象

```go
func (e *RejectedError) Error() string {
	if len(e.Violations) == 0 {
		return "registry: 安装被拒绝"
	}
	return fmt.Sprintf("registry: 安装被拒绝: [%s] %s",
		e.Violations[0].RuleID, e.Violations[0].Message)
}
```

`Violations` 是 `gate.Check` 的**全量**结果（含 warning），而排序规则是
"先按 RuleID、再按 Path"。因此 `Violations[0]` 完全可能是 warning：

```text
Violations = [
  {G-005, warning, "声明了依赖 b，但代码中未见引用"},
  {G-006, error,   "代码使用了未声明的能力 fs.write"},
]
```

实测输出：

```text
Error() = registry: 安装被拒绝: [G-005] 声明了依赖 b，但代码中未见引用

HTTP 400 body:
{"error":"registry: 安装被拒绝: [G-005] 声明了依赖 b，但代码中未见引用",
 "violations":[ ... G-005 warning ..., ... G-006 error ... ]}
```

真正阻塞安装的 G-006 error 只出现在数组里，`error` 摘要反而是 warning。

### 已确认正确的部分

- `Unwrap() error { return ErrRejected }` 语义正确：`errors.Is(err, ErrRejected)` 实测为 true，
  `errors.As(err, *RejectedError)` 也可用；HTTP 层用 `errors.As` 分类，未被包装破坏。
- HTTP 映射本身正确：Gate 拒绝 → 400，`violations` 走 `nonNil`，不会返回 `null`。
  （第二轮 CR-028 可以判为通过。）

### 建议

- `Error()` 取**第一条 `Severity == SeverityError`**；只有找不到 error 时才退回第一条。
- 或者让 `RejectedError` 只携带阻塞项（`SeverityError`），warning 另走字段；
  但注意 `/v1/check` 与 `/v1/install` 的诊断格式应保持一致，前一种改法更小。
- 加一条单测：warning + error 混合时，`Error()` 必须包含 error 级规则 ID。

---

<a id="cr-046"></a>
## CR-046 三处鉴权 fail-open 默认

- **Severity**：P2（安全默认值）
- **Status**：已复现（空配置下安装成功、能力读取成功）
- **Where**：[install.go `authorized`](../../internal/httpapi/install.go#L32-L37)、[httpapi/capability.go](../../internal/httpapi/capability.go#L46-L51)、[runtime/exec.go](../../internal/runtime/exec.go#L428-L430)、[sdk/serve.go](../../sdk/serve.go#L89-L95)

### 现象

三处"没配置就不校验"的写法：

```go
// install.go:32
func authorized(r *http.Request, token string) bool {
	if token == "" { return true }          // 零值 = 放行
	return r.Header.Get("X-Truss-Token") == token
}

// httpapi/capability.go:47
plugin, ok := deps.Plugins[r.Header.Get("X-Truss-Token")]
if len(deps.Plugins) > 0 && !ok { ... }      // 空映射 = 信任 body 里的 plugin

// runtime/exec.go:429 / sdk/serve.go:91
if e.token != "" { req.Header.Set("X-Truss-Token", e.token) }
if want := os.Getenv("TRUSS_HOST_TOKEN"); want != "" && header != want { ... }
```

这些默认值在 `app.Run` 的装配下是安全的（三处都注入了值），但 `NewRouter` /
`CapabilityDeps` / `runtime.NewExec` 都是公开 API，**默认不设防**。

### 证据

```text
# 只注入 store、不注入 CapabilityDeps（token 为空）
NewRouter("test", WithStore(store))
POST /v1/plugins/install  (无 token)  -> 200, store.installed = true

# 能力端点：Plugins 为空，身份退回请求体
POST /v1/capability {"plugin":"a","capability":"fs.read","args":{"path":"x.txt"}}
-> 200 {"data":"hello"}
```

### 影响

- 任何未来的调用方（测试、嵌入式用法、M16 之前的临时页面）只要漏配一处，
  安装端点或能力端点就是"无鉴权"的，而且不会有任何日志提示。
- 与 CR-041 组合起来很讽刺：生产环境"谁都进不来"，空配置"谁都能进"。

### 建议

- 把零值语义改成**默认拒绝**：`token == ""` → 503（"安装鉴权未配置"），
  测试要放行必须显式传 `AllowAnonymous` 之类的标记。
- 把安装鉴权从 `CapabilityDeps.Token` 里拆出去（它现在只是"顺带"被 router 借用），
  改为 `WithInstallAuth(token)` 之类的独立选项；未配置时直接不注册或返回 503。
- 能力端点：`Plugins` 为空时不要退回 body 身份，直接 403；如果确实需要"无身份测试模式"，
  用显式开关。
- `Exec`：没有 `WithToken` 时至少 `log` 一条 warning，或让 `Start` 返回错误——
  "插件可以被本机任意进程调用"不该是静默默认值。

---

## 存量：第二轮 CR-036 / CR-037 / CR-038（仍未处理）

这三条不是本轮新发现，但与本文件主题相邻，且没有出现在第二轮的修复记录里：

### CR-036 安装不是原子的，升级也不停旧实例

`installOne` 在持锁后**直接修改 `r.records`**（`r.records = append(...)`、升级时
`append(r.records[:i], r.records[i+1:]...)`）。一批多个包时，如果第二个失败：

- 第一个已经写进了内存 `r.records`，但 `saveLocked` 没执行 → 内存与磁盘不一致；
- 同一进程内 `List()` 会看到"装了但磁盘没有"的记录，重启后又消失。

另外升级只在 `Uninstall` 路径停插件（`loggedStore.Uninstall`），升级会直接覆盖产物目录，
运行中的旧进程在 Windows 上可能让 `RemoveAll` 失败。

**建议**：先把所有 `installOne` 的落盘结果放进临时切片，全部成功后再一次性
`saveLocked` + 替换 `r.records`；升级前调用 `sched.StopOne`。

### CR-037 默认数据目录的注释与实现不一致

- [app.go:76](../../internal/app/app.go#L76)：`dataDir = filepath.Join(".", ".truss")`
- [cmd/truss/main.go:47-49](../../cmd/truss/main.go#L47-L49)：注释与 flag 帮助都写"系统配置目录（%AppData%\truss）"
- ROADMAP §1.1：默认 `%AppData%\truss`

三处说法不一致，实际行为是"当前工作目录下的 `.truss`"。

**建议**：二选一并同步三处；如果选 AppData，注意首次运行要能创建目录、以及
`-data` 显式覆盖仍然是最高优先级。

### CR-038 同名不同 publisher 的映射互相覆盖（现已影响能力身份）

`app.loadInstalled` 用 `dirs[rec.Name]` / `pluginDirs[rec.Name]` 建映射；
`capability.Policy` 也用 `m.Declared.Name` 做 key；本轮新增的 `tokenToPlugin` 仍然映射到
**name**。注册表允许"同名 + 不同 publisher"共存（升级判定才比较 publisher），
于是两个插件会共享同一份能力策略、同一个数据目录、同一个身份。

第二轮建议用 `NodeID`（name@version）或 `id` 做 key；本轮没有改，且新代码继续沿用 name，
建议在 M9 之前至少把 capability 的 key 改成 `publisher/name`。
