# 第十三轮 CR 修复验收（第四次）

> 对应：[01-acceptance-1.md](01-acceptance-1.md) · [02-acceptance-2.md](02-acceptance-2.md) · [03-acceptance-3.md](03-acceptance-3.md)（均不通过）· [RESULT.md](RESULT.md) · [README.md](README.md)
> 被验收提交：`19a1b40` → **`2c503e3`**（第三次验收后的 P2/P3 修复）
> 评审版本：`v2.5.6-beta.1`（版本保持，未去 `.1`）
> 验收基线：`2c503e3`（开始时工作区干净）
> 方法：核对 `2c503e3` diff + gofmt / go vet / `go test ./...` + ledger/project/workspace check + `truss run -workflow default .`（runId `20261221-104810-b3a6`，全部节点 ok）+ 源码锁序与 CLI 路径复核
> TWC round：`20261221T104727-985486fb`（workflow `default`，node `check`）

## 结论

**不通过（暂缓闭合）。** CR-293、295、296、297 已修并通过复核；但 **CR-294 只修了同地址重复启动，原问题在 fallback / port 0 / 不同 `-addr` 时仍存在**，属于同一 P2 未闭合。

### CR-294 仍阻断 [P2]

- **Where**：[cmd/truss/serve.go:97-111](../../cmd/truss/serve.go#L97-L111)
- **已有修复**：`startDaemon` 不再在健康检查前无条件删除 `truss.addr`；当重复启动且**请求的 `addr` 正好等于运行中 daemon 的地址**时，`hostHealthy(addr)` 为 true，直接返回“已有宿主运行”，保留 addr 文件。对应的 HTTP 假服务器测试通过。
- **仍存在的触发**：
  1. daemon 以 `-addr 127.0.0.1:0` 启动（或原端口被占用而实际 fallback 到 `port+1/+2`），成功后在 `truss.addr` 写入真实地址（如 `127.0.0.1:58579`），PID 文件为子进程 PID。
  2. 再次执行同样的 `truss serve -daemon -addr 127.0.0.1:0 -data D`（或使用请求的 fallback 前地址 / 不同的 `-addr`）。
  3. `hostHealthy("127.0.0.1:0")`（或原端口上的非 Truss 服务）为 false；代码读到 `pidPath` 后仍只检查请求的 `addr`，于是 `os.Remove(pidPath)` 把健康 daemon 的 PID 文件删掉；下一处 `hostHealthy(addr)` 仍 false；才删除 `addrPath`，并启动一个必然被 data 目录锁拒绝的子进程，8 秒后返回失败。
  4. 原 daemon 仍在运行（监听真实地址），但 `truss.pid` 和 `truss.addr` 都已丢失；`truss stop` 报“没有找到 PID 文件/缺少 truss.addr”，CLI 无法停止它。
- **Impact**：一次无害的重复 `truss serve -daemon` 就能让一个健康 daemon 失去 PID/地址索引，`truss stop` 永久失败，只能手工终止；与第三次验收 CR-294 是同一根因（用请求 `addr` 而不是 `truss.addr`/进程身份判断已有 daemon）。
- **Fix direction**：判断“是否已有 daemon”应先读 PID 与 `truss.addr`，验证该地址的健康/实例身份（PID 或带 admin 的实例校验），或在任何删除 PID/addr 前确认旧 PID 不存在/不匹配；不要用当前请求的 `-addr` 作为唯一存活判据。补齐 `-addr 127.0.0.1:0`、端口 fallback、不同 `-addr` 三种重复启动后 `truss stop` 仍成功的测试。

## 已复核通过

| CR | 结果 | 证据 |
|---|---|---|
| CR-293 | 通过 | `isLinkLike` 在 Windows 检查 ReparsePoint（FILE_ATTRIBUTE_REPARSE_POINT），Unix 检查 symlink；`writeNewFiles`、三个 safe helper、模板遍历都检查 root 本身；新增 `TestCR293RootLinkWriteRejected`（Windows junction / Unix symlink）。内部与根目录 junction 拒绝均覆盖。 |
| CR-294 主路径 | 部分（见上） | 同地址重复启动保留 `truss.addr` 的回归测试通过；fallback/port 0/不同 `-addr` 仍会删掉运行中 daemon 的 PID/addr。 |
| CR-295 | 通过 | `parameterizeLeadingName` 只替换以空白/括号/标点结束的开头名称；`a workspace` → `{{name}} workspace`，`workspace` 不再被误伤；新增回归测试。 |
| CR-296 | 通过 | REPL `workflow list/add` 在 `replCurrentProject` 非空时注入 `-dir replCurrentProject`；其余 cwd 行为不再误改。 |
| CR-297 | 通过 | 新增 CR-293 root junction、CR-294 同地址重复 daemon、CR-295 短名描述回归测试；全量测试 442 pass（说明称 360 顶层 + 82 子测试，3 skip）。剩余旁路见下。 |

## 验证基线（2c503e3）

```text
go test ./...                                      全包 ok，0 fail（说明称 442 pass）
go vet ./...                                       clean
gofmt -l cmd internal twc sdk truss-plugins        无输出
truss project check .                              OK（4 个文件）
truss workspace check .                            OK（5 个文件）
truss run -workflow default .                      全部 ok（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate；runId 20261221-104810-b3a6）
cr_ledger.py check                                 OK（审计前 289 findings）
```

- 本机 CGO 关闭，`go test -race` 未运行；并发/路径结论来自源码与临时探针，探针已清理。
- 本轮复核没有新增独立 CR ID：剩余项是 **CR-294 未完全修复**；修复它并补 fallback/port0/不同 addr 测试后再发起第五次验收。

## 阻塞项与验收后动作

**B1（P2）**：CR-294 仍会删运行中 daemon 的 PID/addr（`-addr 127.0.0.1:0`、端口 fallback、不同 `-addr` 的重复启动路径）；按上面 fix direction 修复。

**验收后动作**：仍 **不通过、不闭合**；版本保持 `v2.5.6-beta.1`。修复 B1 后发起第五次验收；不改写之前验收/RESULT 的既有结论。
