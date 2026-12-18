# 05 · 第六轮证据

> 对应评审：[2026-12-18/README.md](README.md) · 评审版本：`v2.0.3-beta.1` · 代码基线 `fc78c04`

本文件记录第六轮（v2 第一轮）CR 的基线、命令与临时探针输出。探针已删除，未修改源码。

---

## 1. 基线

```powershell
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass -Force
. .\env.ps1
git rev-parse --short HEAD
git status --porcelain
go version
```

```text
899f547   # 评审归档时 HEAD（只含 2026-12-18/README.md、.codereview/README.md、ROADMAP 版本/阶段/变更记录）
fc78c04   # 代码基线（评审开始时的代码提交）
# 工作区干净
go version go1.27.5 windows/amd64
```

- 评审日期：2026-12-18（Asia/Shanghai）
- 评审版本：`v2.0.3-beta.1`（`v2.0.3-alpha → v2.0.3-beta.1`，见 ROADMAP §5）
- 范围：`b5e96ea^..fc78c04`（进入 v2 起的全部改动，123 个文件 / +7393 −350 行）
- 环境：Windows amd64 / `CGO_ENABLED=0` / Go 1.27.5 / 零第三方依赖

---

## 2. 静态检查与测试

```powershell
go vet ./...
gofmt -l cmd internal sdk twc
go test ./...
go test -json ./... | ...   # 统计 pass / skip
```

- `go vet ./...`：无输出；
- `gofmt -l cmd internal sdk twc`：无输出；
- `go test ./...`：全部 ok（含 `internal/app`、`internal/mcp`、`internal/pluginconfig`、
  `twc/project`、`twc/workspace`、`twc/workflow`、`twc/planner` 等 v2 新包）。

```text
pass = 315（顶层 240 + 子测试 75）；skip = 1（capability.TestSymlinkEscapeRejected）
```

ROADMAP 顶部写 "315 个用例（241 顶层 + 74 子测试，1 个环境 skip）"：总数与 skip 一致，
顶层/子测试的拆分差 1（口径差，不影响结论）。

覆盖率（`go test -count=1 -cover ./...`）见 [04-docs-tests.md](04-docs-tests.md) 末尾。

---

## 3. 探针 A：SDK 逻辑根能力名与宿主派发不一致（CR-097）

复刻 `sdk.ReadFile("workspace:x.txt")` 经由 `httpapi.CapabilityDeps{Host, Plugins}` 发出的请求
（`capability` 字段取 `capabilityForPath` 的返回值），与宿主实际认的形状对比：

```text
sdk 形状:  capability=workspace.read  path=workspace:x.txt -> 403 {"error":"capability: 能力未声明"}
宿主形状:  capability=fs.read         path=workspace:x.txt -> 200 {"data":"WS-DATA"}
sdk 形状写: capability=workspace.write path=workspace:y.txt -> 403 {"error":"capability: 能力未声明"}
宿主形状写: capability=fs.write        path=workspace:y.txt -> 200 {"data":null}
```

- 插件声明了 `fs.read`、`workspace.read`、`workspace.write`；Host 配了 `WithWorkspaceRoot`；
- SDK 形状的请求在 `handleCapability.exec` 的 `default` 被拒（`ErrDenied`）；
- 宿主形状（`fs.*` + 路径前缀）能读到共享区文件 `WS-DATA`、能写。
- `project.read/write`、`run.read/write` 走同一条 `capabilityForPath` / 同一个 `switch`，同病。

## 4. 探针 B：ReapIdle 停掉进行中的调用（CR-098）

假 runtime 的 `Call` 阻塞；`scheduler.New(..., WithIdleTimeout(50ms))`；`Open` 后起 goroutine 调 `Call`，
等它进入 Call 后睡 120ms，再 `ReapIdle`：

```text
调用进行中…
ReapIdle 返回: [slow@1.0.0]；Runtime.Stop 次数=1
  状态: slow@1.0.0=stopped
进行中的 Call 随后返回 err=<nil>
```

`ReapIdle` 只看 `lastUsed`、没有 in-flight 计数，所以在调用未结束时 `Stop` 了实例（真实 `Exec` 即杀进程）。

## 5. 探针 C：内置任务耗时（CR-100 的量级参考）

```text
go test ./...       2.0s
go vet ./...        0.5s
GOOS=linux go build ./...  1.4s
→ 合计约 4s（暖缓存）
```

仓库自己的 workflow.dag.json 给节点留了 `timeoutSeconds: 600` / `900`，而 `http.Server.WriteTimeout` 是 60s。
暖缓存下 4s 看不出问题；冷缓存/慢机/更大的项目超过 60s 时响应写不出去（详见 CR-100）。

## 6. 清理

- 临时探针 `zzprobe/` 已删除；`git status --porcelain` 无输出（仅本评审目录新增）。
- 未修改任何源码、`ROADMAP.md`、`CONVENTIONS.md`、`docs/`；`RESULT.md` 待修复阶段补。
- 证据中的临时路径用 `<tmp>` 等占位；未写本机绝对路径或用户名。
