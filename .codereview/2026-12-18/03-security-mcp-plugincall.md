# 03 · 安全边界：plugin.call、能力白名单与 MCP

> 对应评审：[2026-12-18/README.md](README.md) · 评审版本：`v2.0.3-beta.1` · 基线 `fc78c04`

本文件只做**边界核对**：v2 新增的跨插件调用（M22）、`permissions` 白名单、`project:`/`run:` 根与
MCP 只读面（M24）。本轮这些边界里没有发现 P0/P1；记一条 P3（MCP「只读」工具会建目录）。
CR-097（SDK 逻辑根不可用）与 CR-098（ReapIdle 杀在途调用）分别在 01 篇。

---

## 逐条核对结论

### plugin.call（M22）

| 检查点 | 结论 |
|---|---|
| 调用方身份 | `handlePluginCall` 用 `X-Truss-Token` 在 `PluginsFn()` 里解析（app 注入 `st.pluginsNow`，每次取当前栈的 `ctl`），不信任 body |
| 鉴权默认 | 未配置 / 未知 token → 403；`Insecure` 才放行（测试显式开） |
| 能力 | `app.callPlugin` 先 `h.Allow(caller, capability.PluginCall)`；**白名单也参与**（见下） |
| 依赖边 | `scheduler.CallDependency` 只在 `caller.Manifest.Declared.Dependencies.Hard/Soft` 里找 `targetName`；没有就拒；`targetName == callerName` 拒 |
| 版本 | 按依赖的 `VersionRange` 选满足范围的最高版本；找不到拒 |
| 目标生命周期 | `Open(target.ID)` 启动硬依赖闭包；未运行则启动；`Call` 前还查 `StateRunning` |
| 深度 | `X-Truss-Call-Depth` 缺省 1，`>3` 拒；`Exec.Call` 只在 `CallDepth(ctx)>0` 时写 header；SDK 读 header 放进 ctx，`sdk.Call` 发 `depth+1` |
| 请求体 | `http.MaxBytesReader(w, r.Body, 1<<20)` |
| 审计 | 成功 `plugin.call`（caller/target/tool/depth），失败 `plugin.call.denied` |
| 错误码 | 所有业务错误统一 403，带 message（诊断粒度一般，但不是安全问题） |

**已知限制复核**：深度 header 由插件自己填，恶意插件可永远填 1 绕过深度上限——README 已写明
"深度 header 依赖客户端配合……仅约定，不是权限边界"，插件已有任意执行能力时也无意义。不作为 finding。
`plugin.call` 的 HTTP 端到端测试仍然缺（README 已登记），本轮在 04 篇测试缺口里并记。

### permissions 白名单（M20/M23）

- `Policy.Allow` = 插件已声明 **且**（无白名单 或 能力在名单内）；白名单是第二道闸，不放宽声明。
- `stack.load` 用 `effectiveAllowlist(s.ws, s.proj)`：项目非空优先，否则工作区，否则 nil。
- 白名单是"全插件共用一个能力名单"，按设计；`plugin.call` 也在名单校验范围内
  （仓库自举 `truss.project/project.json` 的 `permissions` 只有 `fs.read/fs.write`，
   所以在本仓库跑带插件节点的 workflow 时 `plugin.call`/`workspace.*` 会被白名单拒绝——
   是配置结果，不是代码错；但写项目配置的人未必意识到）。
- 语义缺口（`[]` 不能表达全拒绝、project permissions 无逐元素校验）见 [CR-103](02-workflow-config-and-entrypoints.md#cr-103)。

**已知限制复核**：白名单/配置按启动时的活跃项目/工作区算，`POST /v1/project/run` 跑非启动项目时
目标项目的 permissions 不生效（devnote 0035 写了"逐 run 权限路由未做"）。这是已登记限制，
但**方向是放宽**：目标项目若要收紧权限，跑它的宿主不会执行它的 `permissions`。建议在 M30 的
per-run 路由前，至少文档把"用哪个项目启动就以哪个项目为准"写成醒目约束。

### 逻辑根

- `splitRoot` 只认 `plugin:`/`workspace:`/`project:`/`run:` 前缀；`resolveIn` 拒绝绝对路径、
  `/`/`\\` 开头、`..` 逃逸（`filepath.Join` + 前缀双保险）；`checkReal` 逐段 `Lstat`+重解析点检查（含 junction）。
- `project:`/`run:` 在 `rootsMu` 下可切换；多活动 run 时 `syncRunRootsLocked` 把两者设空（fail closed）。
- 未配置 workspace / 无活动 run 时 `rootFor` 返回明确错误（不退回 plugin 根）。
- 前述 SDK 能力名问题让这些根**从 SDK 走不通**（CR-097）；`Host` 直接调用是好的。

### MCP（M24）

- 传输：只走 stdio（`truss mcp`），不监听端口；`stdout` 只写 JSON-RPC。
- 工具：`project_check` / `check` / `repair`（dry-run，只算不写）/ `status` / `logs`。
- `repair` 只调 `repair.Repair` 返回结果，不写项目文件；`check` 只调 `gate.Check`；
  `project_check` 只读文件。
- `tools/call` 的未知工具返回 JSON-RPC -32602；工具错误放在 `isError:true` 的 text 里。
- 通知（无 id）不回复；支持协议版本列表并回显。
- 读 `logs` 只读最近一个 session 的 `events.jsonl` 末尾 N 条（≤500），不读别的文件。

---

<a id="cr-104"></a>
## CR-104 [P3] MCP 的 `status` 工具不是纯只读：`registry.Open` 会 `MkdirAll` 建 `.plugin` 目录

- **Severity**：P3（"只读"承诺 / 写副作用）
- **Status**：代码阅读
- **Where**：[internal/mcp/tools.go:189-213](../../internal/mcp/tools.go#L189-L213)、[internal/registry/registry.go `Open`](../../internal/registry/registry.go#L129-L156)

`statusTool` 先 `os.Stat(index.json)`，存在就 `registry.Open(base)` 取列表。
`registry.Open` 第一件事是 `os.MkdirAll(filepath.Join(root, pluginsDir), 0o755)`
（`pluginsDir = ".plugin"`）——所以数据目录里 `index.json` 在、`.plugin` 被删掉的情况下，
调一次 MCP `status` 会把它建回来。`truss mcp` 的声明是"工具全部只读（不修改项目、清单、安装状态）"。

**建议**：MCP 的 `status` 用只读的索引读取（或给 registry 一个 `OpenReadOnly`/`ListRecords`）；
至少在 tools.go 注释里说明这个目录副作用。同类：`mcp logs`、`project_check` 无写。

### 其他 MCP 小项（并入本条，不单独编号）

- `Serve` 用 `json.NewDecoder(in).Decode(&raw)`，**单条 JSON-RPC 消息无大小上限**；
  stdio 客户端通常是本机受信方，风险低，但一个失控的 client 可以塞一个超大 `manifests` 数组
  （`mcpMaxManifests=512` 只限条数、不限单条大小）。可加 `io.LimitReader`/decoder 字节上限。
- `project_check` 接受任意 `dir`（读任意目录的 `truss.project/`）；只读、且调用者本来就是本机用户，不作为问题。

---

## 其他安全面（存量，未在本轮重报）

- 演示页 `GET /` 会把管理员令牌注入 HTML（`internal/httpapi/web.go`，commit `d116498`，v1 时期引入）。
  "能访问 127.0.0.1 的进程本来就能读 admin.token"这一论证在 Unix 上只对**同用户**成立
  （0600），对其它本地用户不成立；Windows 上 0600 不是 ACL（CONVENTIONS 已注明）。
  这是 v1 已接受的设计，本轮只提示：v2 之后同一令牌还保护 `/v1/build`（可编译任意目录）与
  `/v1/project/run`（可跑 builtin 的 `go test/build`），令牌能做的事变多了。
- 鉴权默认拒绝（CR-046）在 v2 所有新端点上沿用：`open`/`close`/`project/run`/`build` 都走 `authorized`，
  `capability`/`plugin/call` 都用 per-plugin token + `PluginsFn`。
- `provider`/planner（`stack.planTWC`）没有 HTTP/CLI 入口（README 已登记），本轮无外部可达面。
- `capability` 的 16 MiB 读写上限、1 MiB body 上限仍在；`/v1/project/run`、`/v1/build` 的 body 缺少上限见 CR-109。
