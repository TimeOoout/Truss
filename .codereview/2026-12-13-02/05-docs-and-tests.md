# 05 · 文档、实现细节与测试缺口

> 对应评审：[2026-12-13-02/README.md](README.md) · 版本：`v1.0.9-beta.2`

本文件收口几件小事：注释/文档与实现不一致、鉴权实现细节、以及本轮暴露出的测试缺口。
它们单条都不阻塞验收，但加在一起会让下一轮评审继续在同一批位置来回问。

---

<a id="cr-050"></a>
## CR-050 注释与实现漂移、实现细节

- **Severity**：P3
- **Status**：代码阅读
- **Where**：见下逐条

### 1. 能力请求的 `Plugin` 注释还停留在旧实现（会误导评审）

[httpapi/capability.go:30-36](../../internal/httpapi/capability.go#L30-L36)：

```go
// Plugin 是插件名。令牌是全局的，所以这个名字目前只是"自述"，
// 真正的身份绑定要等每个插件独立的令牌（M8 后续）。
Plugin string `json:"plugin"`
```

而同一文件 46/60 行已经是"令牌解析身份并覆盖 self-report"，`CapabilityDeps.Plugins`
也是 per-plugin 映射。这条注释正好说反了——读代码的人会以为 CR-027 没修。

**建议**：改成"该字段仅为兼容旧 SDK 保留；身份以 `X-Truss-Token` 解析结果为准，
请求体值会被覆盖"。

### 2. `CapabilityDeps.Token` 没有文档，且实际只用于安装鉴权

```go
type CapabilityDeps struct {
    Host  *capability.Host
    Token string          // 名字看起来像"能力鉴权令牌"，实际只被 router 拿去保护 install/uninstall
    Plugins map[string]string
    Log func(...)
}
```

能力端点已经不再使用 `Token`；它现在是"安装鉴权令牌"，却住在能力依赖结构里。
这直接导致了 [CR-046](01-install-and-http-auth.md#cr-046) 的 fail-open：
不传 `CapabilityDeps` → 安装无鉴权。

**建议**：拆成独立的 `WithInstallAuth(token)` / `routerDeps.installToken`，
并在结构体注释里写清用途。

### 3. `Result.Unverified` 的注释过期

[gate.go:59-63](../../internal/gate/gate.go#L59-L63) 仍写"导致 G-004/G-005/G-006 无法执行"。
现在的实现是：refs 缺失只影响 G-004/G-005，G-006 仍会跑（只是 `CapabilitiesUsed`
可能没数据，见 [CR-048](03-gate-observed-semantics.md#cr-048)）。

**建议**：改成"缺少引用证据时 G-004/G-005 跳过；缺少能力证据时 G-006 跳过"，
或者按 CR-048 的方案引入 `UnverifiedRules` 后统一重写。

### 4. SDK 的插件服务仍只有 `ReadHeaderTimeout`

[sdk/serve.go:53-56](../../sdk/serve.go#L53-L56)：

```go
srv := &http.Server{
    Handler:           newHandler(p),
    ReadHeaderTimeout: 5 * time.Second,
}
```

第二轮 CR-031 的附注建议"顺手补 Read/Write/Idle 超时"，本轮只加了 `/call` 令牌校验，
超时没补。插件服务只监听 `127.0.0.1`，风险低，但一个卡住的工具调用会永久占用连接。

**建议**：补 `ReadTimeout` / `WriteTimeout`（工具可能长跑，`WriteTimeout` 要留足）/
`IdleTimeout`，并在文档里写清"长任务用异步工具，不靠无限超时"。

### 5. `checkReal` 的前缀比较与 TOCTOU（细节）

- `strings.HasPrefix` 大小写敏感：Windows 上 `EvalSymlinks` 返回的盘符/目录大小写
  可能与 `root` 不同，会**误拒**合法路径（方向是 fail-closed，不危险，但会出怪 bug）。
- 检查与 `os.ReadFile` / `os.WriteFile` 之间是 TOCTOU 窗口：被检查的路径可以在
  两步之间被替换成链接。exec 插件本来就能直接读文件，所以现实风险低；
  但 M10 wasm 上线前应改成"先打开、再校验句柄"的方式。

### 6. `authorized` 用 `==` 比较令牌

[install.go:36](../../internal/httpapi/install.go#L36) 直接字符串比较，不是常量时间。
本机场景下时序攻击基本不可行，记为 nit；如果要修，`crypto/subtle.ConstantTimeCompare` 一行。

### 7. `newToken` 的降级路径（已文档化，无需改）

[app.go:237-245](../../internal/app/app.go#L237-L245) 在 `crypto/rand` 失败时退回纳秒时间戳，
注释写明了"宁可令牌可预测，也不让框架起不来"。这个取舍可以接受，但可以顺手在
`README`/威胁模型里提一句"极端情况下令牌强度降级"。

---

## 测试缺口

本轮 200 个用例全绿，但仍有一批"修复没有被测试固定住"的地方：

| 缺口 | 现状 | 建议 |
|---|---|---|
| 安装鉴权正向路径 | `auth_test.go` 只有"无 token → 403"两条；没有"合法 token + 合法 zip → 200" | 补正向用例（需要先解决 CR-041 的令牌下发） |
| 安装鉴权空配置 | 没有用例断言"未配置 token 时应拒绝" | 补一条，防止 CR-046 回归 |
| `Origin` / `Content-Type` | 第二轮 CR-026 要求，代码与测试都没有 | 与 CR-041 一起决定是否采用该模型 |
| 符号链接 | 只测 `Read`，Windows 上 skip | 用 junction（`mklink /J`）覆盖 Read/Write/Stat/List |
| Gate `nil`/`[]` | 只在内存对象上测 | 补 `marshal→unmarshal→Check` 与 `install→reopen→Check` |
| `CapabilitiesUsed` 缺失 | 无用例 | 见 [CR-048](03-gate-observed-semantics.md#cr-048) 的测试清单 |
| 能力请求体上限 | 无用例 | `MaxBytesReader` 触发 413 的用例 |
| `RejectedError` HTTP 映射 | 只有 registry 层测试 | 补 router 级：400 + violations + error 摘要取 error 级 |
| `app` 组装 | 覆盖率 0%，无测试 | 至少给 token 下发、wasm 降级、`Crash` 路径补集成测试 |
| 调度 `Stop`/`Start` | 只覆盖一种交错（见 CR-047） | 用可控 fake 在 check 与 set 之间挂起，或把状态机改成可测的形式 |

### 覆盖率（`go test -count=1 -cover ./...`，200 用例）

```text
internal/build       29.0%    internal/httpapi     75.3%    internal/runtime     70.0%
internal/capability  67.1%    internal/logging     76.3%    internal/scheduler   80.0%
internal/gate        89.4%    internal/manifest    63.6%    internal/toolchain   51.4%
internal/graph       81.4%    internal/registry    57.7%    sdk                  30.1%
internal/repair      84.5%    internal/app          0.0%    cmd/truss             0.0%
```

与第二轮相比：httpapi 62.4% → 75.3%，sdk 27.8% → 30.1%，其余基本持平。
`app` 仍为 0%——本轮几个最严重的问题（CR-041/046/049）都发生在这个"没有测试的组装层"。
