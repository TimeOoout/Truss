# 02 · 工作流、插件配置与 HTTP / CLI 入口

> 对应评审：[2026-12-18/README.md](README.md) · 评审版本：`v2.0.3-beta.1` · 基线 `fc78c04`

本文件覆盖 M21 的 `runProject` / WorkflowDAG / 激活检查 / 运行目录与历史、M23 的插件配置合并，
以及 `/v1/project/run`、`/v1/build`、`truss run` 等入口。

---

<a id="cr-099"></a>
## CR-099 [P2] 没有 publisher 的插件在 `runProject` 里永远解析不到（与 `pluginconfig` / `CheckActivation` 口径不一致）

- **Severity**：P2（功能 / 契约不一致）
- **Status**：代码阅读（三处口径可直接对比）
- **Where**：[internal/app/workflow.go:86-97](../../internal/app/workflow.go#L86-L97)、[internal/pluginconfig/pluginconfig.go:26-36](../../internal/pluginconfig/pluginconfig.go#L26-L36)、[twc/project/activate.go:52-64](../../twc/project/activate.go#L52-L64)、[twc/project/project.go:217-231](../../twc/project/project.go#L217-L231)

### 现象

manifest 的 `publisher` 是**可选**的（M-013 只在非空时校验）。三处对"插件 id"的处理不一致：

| 位置 | 无 publisher 的插件 id |
|---|---|
| `pluginconfig.PluginID(m)`（明确写了 fallback） | `m.Declared.Name`（裸名） |
| `project.CheckActivation`（P-018） | 没有 `/` → `pub=""`，`find("", name, ver)` 对 `Publisher==""` 的已安装插件**匹配成功** |
| `app.runProject` 的 `ids` 映射 | `strings.ToLower(id) == pub+"/"+m.Declared.Name`，`pub==""` 时右边是 `"/name"` → **永不匹配** |

而 `project.json` 的 `P-005` 只拒绝空 id、含 `..`、以 `/` 开头，**不要求必须有 `/`**。

于是：项目 `plugins: {"foo": {"version":"1.0.0"}}`、已安装 `foo`（`publisher=""`）时，
`project check` 通过、`project activate`（P-018）通过，`runProject` 的 `ids["foo"] = ""`；
执行到插件节点时 `stackCaller.Call` 返回 **"项目引用的插件 \"foo\" 未安装或版本不匹配"**。

顺带一个同类小口径：`pluginconfig.Resolve` 用 `proj.Plugins[id]` 精确查表，`id` 是
`publisher` 小写化后的 `publisher/name`；如果 `project.json` 的键写了混合大小写
（`P-005` 不拦），`CheckActivation`（`EqualFold`）与 `runProject`（`ToLower`）都能过，
**只有配置合并查不到**——插件的项目配置被静默忽略。

### 建议

- 抽一个统一函数（例如 `manifest/pluginref` 或复用 `pluginconfig.PluginID`）生成
  "项目引用 id"：`publisher` 为空 → `name`，否则 `lower(publisher)+"/"+name`；
  `runProject`、`CheckActivation`、`pluginconfig.Resolve` 都用它（或都按它归一化项目键）。
- 要么在 `P-005` 里规定"插件 id 必须是 `publisher/name`，并且 publisher 不可为空"，
  要么把三处都改成支持裸名。不能三层各说各话。
- 测试：publisher 为空的插件走一遍 `runProject` 插件节点；大小写混合 publisher 的配置合并。

---

<a id="cr-100"></a>
## CR-100 [P2] `/v1/project/run` 同步等待整个 workflow，但 HTTP `WriteTimeout` 只有 60 秒

- **Severity**：P2（长任务 / 超时）
- **Status**：代码阅读 + 实测（本仓库 builtin 暖缓存合计约 4 秒）
- **Where**：[internal/httpapi/project_run.go:27](../../internal/httpapi/project_run.go#L27)、[internal/app/app.go:213-224](../../internal/app/app.go#L213-L224)、[cmd/truss/run.go:62](../../cmd/truss/run.go#L62)、[truss.project/workflow.dag.json](../../truss.project/workflow.dag.json)

### 现象

- `handleProjectRun` 在 handler 里**同步**等 `run(...)` 返回——期间不写响应；
- `app.Run` 给 `http.Server` 设了 `WriteTimeout: 60s`（注释说"给 /v1/repair 留足时间"）；
- 工作流节点允许的预算是 `timeoutSeconds: 600` / `900`（仓库自己的 DAG 就这么写）；
- `cmd/truss/run.go` 用 `http.Client{Timeout: 0}`，客户端肯等，但**服务端 60 秒后写响应会失败**。

实测（暖缓存、本机）：

```text
go test ./...         2.0s
go vet ./...          0.5s
GOOS=linux go build   1.4s
→ 合计约 4s（< 60s，所以现在“看起来正常”）
```

冷缓存（首次构建）、较慢的机器、更大的项目，或任何含 `timeoutSeconds > 60` 的节点，
执行时间超过 60s 时：`go test ./...` 还在跑，`net/http` 的写 deadline 已到，客户端收到的是
空响应 / `write: broken pipe`；工作流本身仍会继续跑完并把 run.json 写成 succeeded——
**客户端与运行记录互相矛盾**。

### 建议

- 对该路由用 `http.NewResponseController(w).SetWriteDeadline(time.Time{})` 清掉写 deadline
  （只在鉴权通过之后），或把 `WriteTimeout` 调到覆盖 workflow 预算；
- 更稳的形态：`/v1/project/run` 立即返回 `runId`，执行放后台，客户端用已有的
  `GET /v1/runs/{id}` 轮询（运行历史已经做了）；
- 测试：一个 sleep 超过短 WriteTimeout 的 fake runner + 短超时 server，断言响应能返回。

---

<a id="cr-101"></a>
## CR-101 [P3] 运行中出现安装/卸载（`stack.load`）会丢掉活动 run 的 `run:` / `project:` 根

- **Severity**：P3（边界 / 生命周期）
- **Status**：代码阅读
- **Where**：[internal/app/stack.go:181-198](../../internal/app/stack.go#L181-L198)、[internal/app/workflow_runs.go:125-144](../../internal/app/workflow_runs.go#L125-L144)

`registerRun` / `unregisterRun` 调 `syncRunRootsLocked`，把当前活动 run 的
`projectRoot` / `runDir` 写到 `hostNow()` 指着的那个 Host 上。

但 `stack.load()`（安装/卸载会触发）会 `capability.NewHost(... WithProjectRoot(s.projectRoot))`
**新建一个 Host**，没有 `WithRunRoot`，也没有重新执行 `syncRunRootsLocked`；
`s.activeRuns` 里那条记录还在，但新 Host 的 `runRoot` 为空、`projectRoot` 是启动项目根。

所以一次正在运行的 workflow，中途只要有人 install/uninstall：
`run:` 立即变成"未配置"，`project:` 回退到启动项目根（而不是当前 run 的项目根），
直到这次 run 结束（unregister 时才会在新 Host 上重新同步）。
属于"并发维护操作"边界；不构成越权（方向是 fail-closed / 回退到启动项目），但运行中的节点会失败。

**建议**：`load` 在构造新 Host 后、替换前，按 `activeRuns` 的当前状态给新 Host 设好
`projectRoot`/`runRoot`（复用 `syncRunRootsLocked` 的逻辑，注意锁顺序）；或给 Host 一个
"同步根"的注入函数。补一条"run 进行中调用 `reload` 后 `run:` 仍可用"的测试。

---

<a id="cr-102"></a>
## CR-102 [P3] `failurePolicy: retry`、`nodes[].slots`、`project.json workspace` 槽位：schema 收、校验过，但运行时不消费

- **Severity**：P3（契约 / 文档）
- **Status**：代码阅读（全仓 grep 只有校验处）
- **Where**：[twc/project/project.go:203-208](../../twc/project/project.go#L203-L208)、[project.go:376](../../twc/project/project.go#L376)、[twc/workflow/workflow.go:106-155](../../twc/workflow/workflow.go#L106-L155)

- `failurePolicy` 允许 `"" | abort | skip | retry`（P-007）；但 `workflow.Run` 只看每个节点的
  `onFailure`（`abort` / `skip`），**`FailurePolicy` 全仓无消费点**，`retry` 从未被实现，也不报错。
- 节点的 `slots`（`read`/`write`）和项目级 `workspace` 槽位（P-008 校验）**只在校验里出现**；
  运行期没有任何代码按槽位限制插件可读写的 `run:` 子目录。
- 文档 `docs/twc-schemas.md` 把它们列成合法字段，没有标"未生效"。

设置 `retry` 的项目会得到 `abort` 的实际行为；声明了 `slots.write: ["output"]` 的节点
仍能写 `run:input/...`（只要它有 `run.write`）。建议：
在 `docs/twc-schemas.md` 明确标"仅 schema，运行时未消费"（或 `project check` 对 `retry` 出 warning），
排期到 M21/M25；不要让它看起来已经生效。

---

<a id="cr-103"></a>
## CR-103 [P3] `permissions: []` 无法表达"全拒绝"；`project.json` 的 permissions 元素没有校验

- **Severity**：P3（语义边界）
- **Status**：代码阅读 + 单测对照
- **Where**：[internal/app/stack.go:71-80](../../internal/app/stack.go#L71-L80)、[internal/capability/capability.go:68-83](../../internal/capability/capability.go#L68-L83)、[twc/project/project.go:180-232](../../twc/project/project.go#L180-L232)

`effectiveAllowlist` 用 `len(proj.Permissions) > 0` 判断"项目配置了白名单"：

```go
if proj != nil && len(proj.Permissions) > 0 { return proj.Permissions }
if ws != nil && len(ws.Permissions) > 0 { return ws.Permissions }
return nil // 无白名单 = 不额外限制
```

- 项目显式写 `"permissions": []`（本意"什么都不允许"）会被当成"未配置"，
  **回退到工作区白名单**（或 `nil` = 不限）。`[]` 与缺省不可区分。
- `workspace.json` 对 permissions 有 W-008（元素非空）；**`project.json` 的 permissions
  没有任何逐元素校验**（空字符串会被 `WithAllowlist` 跳过，全空则得到非 nil 空 map = 全拒绝）。
- 建议：用 `*[]string`（或 presence 标志）区分"未写"与"写了空数组"，并明确 `[]` = deny all；
  给 project permissions 加与 W-008 对称的校验；`docs/twc-schemas.md` 写清语义。

---

<a id="cr-109"></a>
## CR-109 [P3] `/v1/project/run` 忽略 JSON 解码错误；`/v1/build` 请求体无上限

- **Severity**：P3（入口边界）
- **Status**：代码阅读
- **Where**：[internal/httpapi/project_run.go:23-27](../../internal/httpapi/project_run.go#L23-L27)、[internal/httpapi/build.go:69-73](../../internal/httpapi/build.go#L69-L73)

- `handleProjectRun`：`_ = json.NewDecoder(r.Body).Decode(&req)` —— 非法 JSON 被静默当成
  `{dir:""}`，于是**从当前目录找项目并真的开始跑**（请求错误变成一次真实执行）。
  应返回 400；顺手加 `MaxBytesReader`。
- `handleBuild`：`json.NewDecoder(r.Body).Decode(&req)` 没有 `MaxBytesReader`
  （有令牌，但管理员令牌也会出现在页面里）；粘贴源码的 `Files[].Content` 可以任意大。
  与 `/v1/check`、`/v1/capability` 的限长口径不一致。

---

## 已核对通过（本轮未发现问题）

- **激活检查 P-018**：`CheckActivation` 对 `spec.Plugins` 的安装/版本/硬依赖闭包做检查；
  P-017（节点引用未声明的插件）在 `CheckProjectDir` 里；`runProject` 先 `CheckProjectDir` 再 `CheckActivation`。
- **运行目录与历史**：`NewRunDir` 的 `runID` 校验（`^[a-z0-9][a-z0-9._-]*$`，拒绝 `..`/路径分隔符）、
  `getRun` 的 id 校验、`listRuns` 的排序与过滤、`run.json` 的 running→succeeded/failed 状态流转；
  并发 run 各自 runId/目录/记录（`TestRunProjectConcurrentRuns`）。
- **并发 run 的 roots fail closed**：`activeRuns` 数量为 0/1/>1 时 `project:`/`run:` 的设置符合 devnote 0035，
  这条是已记录的已知限制（非启动项目的 permissions 仍按启动项目算，devnote 0035 已写明；见 `04-docs-tests.md` 的备注）。
- **pluginconfig.Resolve**：默认 → 工作区 `pluginDefaults` → 项目 `plugins.<id>.config` 的浅合并优先级
  （`TestResolvePriorityAndDefaults`）；非对象配置拒绝；疑似密钥字段（secret/password/token/apikey/privatekey，
  大小写与 `_`/`-` 不敏感、递归）在 `ValidatePluginConfig` 拦截。
- **builtin 任务**：`project-check` / `go-test` / `go-vet` / `cross-build` / `doc-sync` 注册齐全，
  `doc-sync` 走 `go test ./internal/repocheck`；`goBin` 的 PATH → GOROOT 回退。
- **`truss project check|activate` / `truss workspace check` / `truss mcp` / `truss run` 的 CLI 分发**与退出码。
