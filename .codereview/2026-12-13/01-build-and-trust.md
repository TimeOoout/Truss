# 01 · Build、observed、SDK 与能力信任

本文件覆盖第二轮 CR 中风险最高的“证据/身份”问题：`truss build` 写出的 `observed` 是否真的可信、能力网关如何识别插件、插件 HTTP 端点是否可被本机其它进程调用。

---

## CR-024 `truss build` 把 `observed` 标成 `build`，却没有写入关键证据

- **Severity**：P0（功能核心 / 证据可信度）
- **Status**：已用临时测试确认
- **Where**：[internal/build/assemble.go](../../internal/build/assemble.go#L77-L82)、[internal/build/build.go](../../internal/build/build.go#L39-L128)、[sdk/sdk.go](../../sdk/sdk.go#L21-L46)、[docs/manifest.md](../../docs/manifest.md#L237-L285)

### 现象

`Assemble` 生成的 `observed` 只有：

```go
Observed: &manifest.Observed{
    Source:    manifest.ObservedBuild,
    Toolchain: toolchain,
    BuiltAt:   ...,
    Artifact:  manifest.Artifact{SHA256: hash, Size: ...},
}
```

`PluginRefs`、`CapabilitiesUsed`、`Imports` 全部为空。构建链里也没有 AST 扫描器：

- `grep 'go/ast|ast\.'` 在 `internal/build`/`sdk` 无命中；
- `sdk` 没有 `Call`、`FS`、`Net` 等跨插件/能力入口，只有 `ReadFile`/`WriteFile`；
- 但 `docs/manifest.md` §7.3 把扫描算法写成 `truss build` 的一部分。

临时探针 `TestReviewObservedEvidence`（已删除）输出：

```text
source="build" refs=[] caps=[] imports=[]
build 标记为可信，却没有写入 pluginRefs；G-004/G-005 会得到错误结论
```

### 后果

`Observed.Trusted()` 只检查 `Source == "build"`（[manifest.go](../../internal/manifest/manifest.go#L301-L307)），因此 Gate 会认为：

- G-004（隐藏依赖）：`refs` 为空 → 永远不会报；
- G-006（能力越权）：`capabilitiesUsed` 为空 → 永远不会报；
- G-005（过度声明）：所有声明依赖都不在空 `refs` 里 → 每个依赖都变成 warning。

也就是说，**build 产出的“最可信”清单，恰好让核心的三条 observed 规则失去作用**，还会制造大量假 warning。`docs/positioning.md` 里“隐藏依赖”这一核心能力在当前构建路径上实际不可用。

### 建议

二选一，不能保持现状：

1. **先实现扫描器**：`truss build` 在编译后扫描源码 AST（或由 SDK 在构建期生成一份 refs/capabilities 清单），写入 `PluginRefs`/`CapabilitiesUsed`/`Imports`，再写 `Source=build`；
2. **在扫描器完成前降级**：把 `Source` 写成 `self-reported`（或省略），让 Gate 标 `unverified`，而不是让空证据看起来可信。

同时补 SDK 的跨插件/能力入口是前提：当前 `sdk` 没有 `Call`/`FS`/`Net`，扫描器即使写了也无形状可扫；应在文档/ROADMAP 里明确“M7 只完成 exec + 文件能力，跨插件调用未实现”。

### 测试

- `Assemble` 带依赖/能力使用时，`observed.pluginRefs`/`capabilitiesUsed` 必须非空且与源码一致；
- 扫描器未实现时，`Source` 不得为 `build`；
- 用一份 build 产物跑 Gate，断言不会出现“每个依赖都 G-005 warning”的假阳性。

---

## CR-027 能力网关的“插件身份”是自述的

- **Severity**：P1（权限隔离）
- **Status**：代码阅读（已有能力测试没有覆盖冒充）
- **Where**：[internal/httpapi/capability.go](../../internal/httpapi/capability.go#L18-L45)、[internal/app/app.go](../../internal/app/app.go#L104-L148)、[internal/capability/capability.go](../../internal/capability/capability.go#L39-L57)

### 现象

能力请求体：

```go
type capabilityRequest struct {
    Plugin     string            `json:"plugin"`
    Capability string            `json:"capability"`
    Args       map[string]string `json:"args"`
}
```

`handleCapability` 只校验一个**全局** token，然后直接把 `req.Plugin` 交给 `Host.Read/Write`：

```go
if deps.Token != "" && r.Header.Get("X-Truss-Token") != deps.Token { ... }
data, err := deps.exec(req) // Host.Read(req.Plugin, path)
```

`app` 给所有 exec 插件的环境变量是同一个 `TRUSS_HOST_TOKEN`（[app.go](../../internal/app/app.go#L128-L131)）。因此任何拿到 token 的插件都可以：

1. 读取自己的 `TRUSS_PLUGIN_NAME`，也可以**直接写任意 plugin 名**；
2. 以另一个插件 B 的身份请求 B 声明的能力；
3. `capability.Policy` 按插件名查表，于是 B 的 `requires` 被 A 借用。

代码注释也承认“真正的身份绑定要等每个插件独立令牌（M8 后续）”，但 [docs/positioning.md](../../docs/positioning.md#L30) 已经把“能力调用可被宿主鉴权与审计”列成“现在能证明的”。这两个表述不能同时成立。

### 建议

- 为每个插件生成独立 token（或 `pluginID + per-plugin secret`），随 `TRUSS_HOST_TOKEN` 注入；
- 宿主维护 `token → plugin identity` 映射；`handleCapability` 用 token 解析插件，**忽略请求体里的 `plugin`**，或要求两者一致；
- 测试必须覆盖“A 用 B 的名字调用”的拒绝路径；
- 在做到之前，把 docs/positioning 的“能力鉴权”改成“能力声明检查 + 调用审计（身份绑定待补）”。

### 测试

- 两个 manifest A/B 有不同能力；用 A 的 token 请求 `plugin:"B"` 必须 403；
- token 缺失/错误 403；
- 日志中记录的 plugin 必须是 token 对应的身份，而不是请求体字段。

---

## CR-031 SDK 的 `/call` 端点没有鉴权

- **Severity**：P1（本机任意进程可调用插件）
- **Status**：代码阅读
- **Where**：[sdk/serve.go](../../sdk/serve.go#L47-L50)、[sdk/serve.go](../../sdk/serve.go#L83-L106)

### 现象

SDK 启动的插件 HTTP 服务只监听 `127.0.0.1:0`，但 `/call` 没有 token 校验：

```go
mux.HandleFunc(pathCall, func(w http.ResponseWriter, r *http.Request) {
    var req struct{ Method string; Data json.RawMessage }
    json.NewDecoder(r.Body).Decode(&req)
    tool := tools[req.Method]
    out, err := tool.Run(withHost(r.Context(), newHost()), req.Data)
    ...
})
```

任何本机进程只要发现端口，就可以直接调用插件工具。工具内部可能通过 `sdk.ReadFile/WriteFile` 走宿主能力网关；宿主看到的是插件自己的 token/名称，于是本地攻击者可以借插件的手执行特权操作（例如写插件数据目录、触发有副作用的工具）。

### 建议

- 宿主为每个插件生成一个**插件服务 token**（与宿主能力 token 分开），通过 `TRUSS_PLUGIN_TOKEN` 注入；
- `sdk.Serve` 对 `/call`（以及可选 `/health`）要求 `X-Truss-Plugin-Token`；
- `runtime.Exec` 调用插件 `/call` 时带上该 token；
- 加“错误 token → 401”的测试。

### 附注

`serve.go` 的 `http.Server` 只有 `ReadHeaderTimeout`；本地 DoS 风险较低，但既然要改鉴权，建议顺手补 Read/Write/Idle 超时。

---

## CR-034 capability 没有读写上限，且 `resolve` 没有真正挡住符号链接

- **Severity**：P1（资源 / 边界）
- **Status**：代码阅读
- **Where**：[internal/capability/capability.go](../../internal/capability/capability.go#L73-L123)、[internal/httpapi/capability.go](../../internal/httpapi/capability.go#L41-L45)

### 现象

1. **无大小上限**：`Host.Read` 直接 `os.ReadFile(full)`，`Host.Write` 直接写 `data`；插件可以让宿主把一个大文件整个读进内存，或一次写很大数据把磁盘占满。
2. **符号链接**：`resolve` 的注释说“拒绝符号链接逃逸”，但代码只做了 `filepath.Clean` + 前缀检查，没有 `Lstat`/`EvalSymlinks`。exec 插件可以在自己的数据目录里创建指向外部的 symlink，随后 `ReadFile` 会跟随它。
3. **HTTP body 无上限**：`handleCapability` 用 `json.NewDecoder(r.Body)`，没有 `http.MaxBytesReader`；虽然有全局 token，但一个正常插件也能给宿主发一个巨大请求造成宿主内存压力。

### 边界说明

对当前 **exec** 插件，这并不构成“从受限到越权”的升级：exec 插件本来就有完整用户权限，`docs/positioning.md` 也明确说 exec 是“约定 + 审计”，不是强制沙箱。但：

- 如果未来 wasm 运行时依赖这套 capability 边界，symlink 和大小上限就是实际漏洞；
- 即使是 exec，宿主也不该因为一次能力调用被 OOM。

### 建议

- `Read`/`Write` 增加最大字节数（例如 read 8 MiB / write 8 MiB），与 `runtime` 的响应上限一致；
- capability HTTP 加 `MaxBytesReader`；
- `resolve` 用 `os.Lstat` 检查 symlink，或用更安全的 openat 风格 API；至少不要在注释里宣称已经拒绝；
- 测试：symlink 指向外部必须拒绝；超大 read/write/body 必须返回明确错误。

---

## 小结

这三条（CR-024/027/031）合起来说明一个事实：**当前“可信证据”和“插件身份”都还是自述的**。在 M9 验收和论文表述前，必须至少做到：

- `observed.source=build` 只在真的写入 refs/caps 时才使用；
- 能力调用按 per-plugin token 解析身份；
- 插件 HTTP 端点也要求 token。

否则“能力网关”和“隐藏依赖检测”只能在实验数据里成立，不能作为产品能力对外声称。
