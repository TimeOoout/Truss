# 06 · 第三轮证据

> 对应评审：[2026-12-13-02/README.md](README.md) · 版本：`v1.0.9-beta.2`

本文件记录第三轮 CR 的基线、命令、探针输出与归档状态。
临时探针均在跑完后删除，生产源码与现有文档未修改。

---

## 1. 基线

```powershell
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass -Force
. .\env.ps1          # 项目内置 go1.27.5，CGO_ENABLED=0
git rev-parse --short HEAD
git status --porcelain
go version
```

```text
037136f
# 工作区干净（无输出）
go version go1.27.5 windows/amd64
```

评审版本：`v1.0.9-beta.2`。
基线提交：`037136f`（2026-12-13 01:15 +08:00）。
环境：Windows 11 / amd64 / `CGO_ENABLED=0` / 零第三方依赖。

---

## 2. 静态检查与测试

```powershell
go vet ./...
gofmt -l cmd internal sdk
go test ./...
go test -json ./... | ... # 统计 pass 事件
```

结果：

- `go vet ./...`：无输出；
- `gofmt -l cmd internal sdk`：无输出；
- `go test ./...`：13 个包全部 ok；
- pass 事件（含子用例）：**200**；顶层用例：**167**。

与项目主会话给的"200 用例"口径一致。

---

## 3. 覆盖率

```powershell
go test -count=1 -cover ./...
```

```text
internal/build       29.0%    internal/httpapi     75.3%    internal/runtime     70.0%
internal/capability  67.1%    internal/logging     76.3%    internal/scheduler   80.0%
internal/gate        89.4%    internal/manifest    63.6%    internal/toolchain   51.4%
internal/graph       81.4%    internal/registry    57.7%    sdk                  30.1%
internal/repair      84.5%    internal/app          0.0%    cmd/truss             0.0%
```

---

## 4. 探针 A：Gate 的 `nil` vs `[]` 过不了 JSON

构造两份 `mode=wasm` 的合法清单：`a` 硬依赖 `b`，两者 `observed.source=build`、
`pluginRefs=[]string{}`。

```text
[内存对象]      rules=[G-005] unverified=false
[序列化 a]      {"apiVersion":"truss/v1","declared":{...},"observed":{"source":"build","artifact":{}}}
[回读后]        a.Observed.PluginRefs == nil ? true
[回读后再校验]  rules=[] unverified=true
[refs=[] caps=nil] rules=[] unverified=false
```

结论：

- `pluginRefs: []` 在序列化时被 `omitempty` 省略，回读后变 `nil`；
- 同一份数据在内存里报 G-005，落盘回读后变成"没扫描过"；
- `refs=[]` + `capacitiesUsed=nil` 时 Gate 仍然说 `unverified=false`。

对应 [CR-043](03-gate-observed-semantics.md#cr-043) 与
[CR-048](03-gate-observed-semantics.md#cr-048)。

---

## 5. 探针 B：`RejectedError` 与 HTTP 映射

```text
Violations = [
  {G-005, warning, "声明了依赖 b，但代码中未见引用"},
  {G-006, error,   "代码使用了未声明的能力 fs.write"},
]

Error()         = registry: 安装被拒绝: [G-005] 声明了依赖 b，但代码中未见引用
Is(ErrRejected) = true
HTTP            = 400
body            = {"error":"registry: 安装被拒绝: [G-005] ...",
                   "violations":[{"ruleId":"G-005","severity":"warning",...},
                                 {"ruleId":"G-006","severity":"error",...}]}
```

结论：

- `Unwrap` 语义正确（`errors.Is` 为 true）；
- HTTP 400 + 结构化 `violations` 正确（第二轮 CR-028 通过）；
- `Error()` 摘要取到 warning，真正的阻塞项只在数组里（[CR-045](01-install-and-http-auth.md#cr-045)）。

---

## 6. 探针 C：鉴权 fail-open 默认

```text
# 只注入 store，不注入 CapabilityDeps（token 为空）
NewRouter("test", WithStore(store))
POST /v1/plugins/install（无 token） -> 200，store.installed = true

# 能力端点：Plugins 为空，身份退回请求体
POST /v1/capability {"plugin":"a","capability":"fs.read","args":{"path":"x.txt"}}
-> 200 {"data":"hello"}
```

对应 [CR-046](01-install-and-http-auth.md#cr-046)。

---

## 7. 探针 D：Windows junction 绕过 `checkReal`

```text
mklink /J <root>\link <outside>            -> 成功（无需管理员）
Lstat(link)                                -> ?rw-rw-rw-  isDir=false
Readlink(link)                             -> \\?\Global\...\<outside>
EvalSymlinks(link)                         -> "<root>\link"  err=<nil>（未解析）
EvalSymlinks(link\secret.txt)              -> ""  err=The system cannot find the path specified.

Host.Read ("a","link/secret.txt")          -> "SECRET"  err=<nil>
Host.Stat ("a","link/secret.txt")          -> name=secret.txt size=6
Host.List ("a","link")                     -> names=[secret.txt]
Host.Write("a","link/newdir/x.txt","pwn")  -> err=<nil>；outside/newdir 已创建 = true
```

结论：`checkReal` 在 `EvalSymlinks` 报错时直接放行，junction 下的 Read/Write/Stat/List
全部逃出数据目录（[CR-042](02-capability-fs-boundary.md#cr-042)）。

最小复现：

```go
root, outside := t.TempDir()+`\root`, t.TempDir()
os.MkdirAll(root, 0o755)
os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("SECRET"), 0o600)
exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "link"), outside).Run()

h := capability.NewHost(policyAllCaps("a"), func(string) (string, error) { return root, nil })
b, err := h.Read("a", "link/secret.txt") // b == "SECRET", err == nil
```

---

## 8. 探针 E：`WithToken` + `WithWorkDir` 的调用头

假插件：监听 `127.0.0.1:0`、打印 `TRUSS_ADDR=`，`/call` 校验 `X-Truss-Token`
是否等于环境变量 `WANT`。

```text
带 token        : data="ok" err=<nil>
无 token 选项    : data="" err="runtime: 插件返回状态码 403: {\"error\":\"bad token\"}"
```

结论：在 `app` 的装配（`WithToken(pt)` + `WithWorkDir(...)` + `TRUSS_HOST_TOKEN=pt`）下，
调用头总会带上；不传 `WithToken` 时静默降级为无鉴权（归入 CR-046）。
`factory` 在 `scheduler.New` 内同步执行，早于 HTTP `Serve`，token map 无并发写。

---

## 9. 探针 F：调度 `Stop`/`Start` 压测

每轮新建一个 scheduler（fake runtime：`Start`/`Health` 立即返回），同时起
`Start` 与 `Stop` 两个 goroutine，结束后检查是否还有 `running` 实例：

```text
循环 20000 次，Stop 返回后仍为 running 的次数: 0
```

未复现（窗口只有几条指令），但代码层面的交错可构造，见 [CR-047](04-runtime-and-scheduler.md#cr-047)。
`-race` 未能运行：`-race requires cgo`，本项目 `CGO_ENABLED=0`。

---

## 10. 探针 G：wasm 包导致启动失败 + 安装端点不可用

先用 registry API 写入一条合法的 wasm 记录，再启动 `truss`：

```text
$ truss -addr 127.0.0.1:18081 -data <tmp-with-wasm-record>
INFO registry opened root=<tmp> installed=1
truss: 构造调度器失败: scheduler: 为 wasmplug@1.0.0 创建运行时失败: runtime: 清单模式是 "wasm"，不是 exec
exit=1
```

空数据目录启动，探测安装端点：

```text
GET  /healthz                             -> 200 {"status":"ok","version":"dev"}
POST /v1/plugins/install（无 token）       -> 403
POST /v1/plugins/install（token=guess）    -> 403
GET  /v1/plugins                          -> 200 {"plugins":[]}
```

启动日志只有 `registry opened` / `truss started`，token 没有出现在任何输出里。
对应 [CR-041](01-install-and-http-auth.md#cr-041) 与 [CR-049](04-runtime-and-scheduler.md#cr-049)。

---

## 11. 归档状态

- 临时探针目录在评审结束后删除；`git status --porcelain` 无输出（只新增本评审目录）。
- 本轮未修改源码、未修改 `ROADMAP.md` / `CONVENTIONS.md` / `docs/`。
- 探针涉及的本机临时路径均已用 `<tmp>` / `<root>` / `<outside>` 代替，未写入绝对路径与用户名。
- `RESULT.md` 由项目负责人按「更新前 → 更新后」补写（本轮评审版本 `v1.0.9-beta.2`，
  修复后按 ROADMAP §0.2 应为 `v1.0.9-beta.3`）。
