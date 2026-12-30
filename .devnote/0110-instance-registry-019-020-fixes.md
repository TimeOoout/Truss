# 0110 实例注册表 019/020 修复：可观测注册失败、实时核对与写入回退

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0110",
  "title": "实例注册表 019/020 修复：可观测注册失败、实时核对与写入回退",
  "date": "2026-12-30",
  "status": "accepted",
  "milestones": [],
  "roundId": "20261230T072149-8fde4390",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

`v2.7.8-alpha` 发布后，Bot-Lienis 会话反馈了两个实例注册表问题：

- **019**：把 Bot-Lienis 的 `truss.exe` 换成新版并在受限 cmd 窗口启动宿主时，写注册表失败，只在窗口 stderr 打一行警告，`framework.log` / `events.jsonl` 没有记录；`truss instance list` 只看注册项 `addr` 是否有 `/healthz` 应答，于是把旧记录显示为 `alive=yes version=v2.7.6-alpha pid=12608`，看起来正常而版本/pid 已过期（实际宿主已是 `v2.7.8-alpha`、新 pid）。另外同一实例的旧记录 pid 已不在，但 7788 由别的进程监听仍显示 alive=yes。
- **020**：`truss instance register` 报 `open C:\Users\TimeOut\.truss\instances\instance-*.tmp: Access is denied`，但同一 shell 里用 `icacls` 看目录继承权限是 `(I)(OI)(CI)(F)`，且能成功 `Set-Content` 创建 `_probe.tmp`。最后是手工重写注册 JSON 才更新（还因 PowerShell 5 的 `Set-Content -Encoding UTF8` 写了 BOM 导致 `instance list` 解析失败）。

## 备选方案

- **019 只把 stderr 警告同步到 `truss logs`**：无法解决 `instance list` 把过期记录显示为正常的问题。采用“日志 + 实时核对”两者。
- **`instance list` 总是读 `<dataDir>/truss.addr`**：`dataDir` 来自注册记录，若记录本身过期（pid/版本旧）但 addr 仍能应答，仍无法判定是哪个进程。改为直接向注册项 `addr/healthz` 取实时 `version` 与 `pid`，并与记录比对。
- **`/healthz` 保持只返回 status/version，由 `instance list` 额外查 `truss.pid` 文件**：pid 文件与 healthz 可能不是同一进程/目录；让 `/healthz` 直接报告自身 `os.Getpid()` 更可靠且向后兼容。
- **020 只在错误信息里提示 `-instance-dir`**：用户已经知道目录可写但创建临时文件被拒，仅提示换目录没有解决。采用“临时文件创建失败时回退直接覆盖目标 JSON”，并保留可操作的错误提示。
- **注册失败让宿主启动失败**：会因受限环境无法写用户级注册表而阻断整个宿主，代价过大；保持“宿主继续运行 + stderr 警告 + 宿主日志记录”。

## 决策

1. **宿主日志可观测（019）**：
   - `app.Config.OnReady` 从 `func(addr string)` 改为 `func(addr string) error`，同步移动到宿主日志 `logging.Open` 之后调用；返回的 error 记入宿主日志 `host.ready.failed`（fields 含 error 文本），不再只打 stderr。
   - `cmd/truss/host.go` 的 `onReady` 在写 PID/addr 与 `registerHostInstance` 后返回注册错误；stderr 警告保留。宿主启动/停止流程不变。
2. **`/healthz` 增加 `pid`**：`GET /healthz` 在原有 `status`/`version` 基础上返回当前进程 `pid`（`os.Getpid()`），向后兼容。
3. **`instance list` 实时核对（019）**：
   - `hostHealthAt(addr)` 解析 `version` 与 `pid`（替代只用 `hostVersionAt` 判断 alive）。
   - `instanceView` 新增 `liveVersion`、`livePID`、`pidAlive`（记录 pid 是否存在，`processAlive`）、`stale`、`staleReason`。
   - stale 判定：healthz 的 pid 与记录不同；或 version 不同；或记录 pid 已不在且 addr 无应答；或 addr 无应答；或 pid 已不在但 addr 仍有宿主应答。文本输出 `alive=... pidAlive=... liveVersion=... livePID=...` 并在 stale 时附 `STALE(原因)`。
   - 新增平台函数 `processAlive(pid)`：Windows 用 `OpenProcess` + `GetExitCodeProcess == STILL_ACTIVE`；Unix 用 `signal 0`。
4. **注册写入回退（020）**：
   - `writeInstanceRegistration` 在 `os.CreateTemp` 失败时回退 `os.WriteFile(path, raw, 0o644)` 直接覆盖目标文件；`os.Rename` 失败时也回退直接写目标文件。
   - 目录创建失败、临时文件与直接写入都失败时，错误信息包含具体原因，并提示 `-instance-dir` / `TRUSS_INSTANCE_DIR` 指向可写目录。
   - 直接写仍是无 BOM UTF-8（`json.MarshalIndent` + `\n`）；手工编辑注册 JSON 的 BOM 风险在文档中提醒。
5. **测试与文档**：
   - 新增/更新测试：`TestInstanceViewsDetectStaleRecordAgainstLiveHealthz`（httptest healthz，验证 live 字段、pid/version 不一致 stale、记录一致不 stale、addr 无应答 + pid 不在 stale）、`TestProcessAliveSelfAndBogusPID`、`TestWriteInstanceRegistrationFallbackWhenTargetWritableButTempDenied`（无 BOM、可读回）、`TestHealthzReportsPIDAndVersion`、`TestRunHostWritesInstanceRegistrationFailureIntoHostLog`（真实 `app.Run` + OnReady 返回 error，断言 `host.ready.failed` 写入 `events.jsonl`）。
   - 更新 `host_pid_test.go` 的 OnReady 调用以适配返回 error。
   - `docs/agent-hooks.md`、`docs/cli.md` 补充：注册失败看宿主日志 `host.ready.failed`、`instance list` 的实时核对/stale 字段、`register` 回退与 `-instance-dir` 提示、不要用 PowerShell 5 写 BOM JSON。
6. **版本**：`v2.7.8-alpha → v2.7.9-alpha`（PATCH +1），新增 `.github/release-notes/v2.7.9-alpha.md`；`v2.7.8-alpha` 发布成功（CI/Release 均 success，3 个资产），本次为后续补丁。

## CI 收尾修复

- **scheduler Stop 竞态**：`internal/platform/scheduler/scheduler.go` 的 `Stop` 原先先 cancel 启动中的 `Start`、之后才置 `s.stopped=true`，被取消的 Start 在检查 `s.stopped` 时可能还是 false，返回 `context canceled` 而非 `ErrStopped`；`TestStopCancelsInFlightStartWithoutRelease` 在 Linux `-race` 下失败（Windows 通过）。现改为先在锁内置 `stopped=true` 再取消；`startOne` 的 Health 失败路径也检查 `stopped` 返回 `ErrStopped`。
- **`TestServeHTTPGracefulShutdown`（Release 构建 CI 偶发）**：测试等待 3s 短于 ServeHTTP 内部 5s 的优雅关闭预算，且 keep-alive 连接可能尚未被服务器视为 idle。测试改为客户端 `DisableKeepAlives: true` 并把等待上限调到 10s；production 关闭逻辑不变，`internal/host` 包与 `-run TestServeHTTPGracefulShutdown -count=20` 本地通过。
- **`Sync Release Notes`**：脚本跳过尚未发布版本时 `gh release view` 的 `$LASTEXITCODE=1` 会让 GitHub Actions pwsh 包装判步骤失败（"Release notes sync complete: 3 updated" 后仍 exit 1）。现在跳过时复位 `$LASTEXITCODE` 并在末尾 `exit 0`。

## 后果

- 宿主写注册失败时，`truss logs` / `events.jsonl` / `framework.log` 能查到 `host.ready.failed`，不再只存在于启动窗口。
- `instance list` 能直接看出记录是否过期：`liveVersion`/`livePID` 来自当前 addr 的真实宿主，`stale:true` 明确标记需要重新注册；旧记录不会再被 `alive=yes` 误导。
- 受限环境中“目录可写但临时文件创建被拒”时，`instance register` 仍能更新目标 JSON；彻底不可写时错误给出 `-instance-dir` / `TRUSS_INSTANCE_DIR` 指引。
- 兼容性：`/healthz` 增量返回 `pid`；`instance list -json` 增量返回 live/stale 字段；`OnReady` 改为返回 error（仅内部接口，调用方已更新）。旧宿主没有 healthz pid 时 `livePID=0`，无法仅凭 pid 判 stale。
- 验证：`default` workflow run `20261230-082128-1ccd` 通过（版本 `v2.7.9-alpha`）；`devnote` workflow run `20261230-082157-d19c` 通过（devnotes 110 / journals 121 / index-build changed 2）；`cr_ledger.py check` 通过；随后创建并推送 tag `v2.7.9-alpha` 触发 prerelease。CI 修复：stale 判定在 healthz 报出的 pid 与记录一致时信任健康检查（此前虚构 pid 在 CI 上本地探活失败导致 `matching record should not be stale` 失败），仅当 healthz 无 pid（旧宿主）且记录 pid 已不在时按 pid 判 stale；测试补充旧宿主场景；复验 `default` workflow run `20261230-083106-f128` 通过。
- CI 收尾复验：`TestStopCancelsInFlightStartWithoutRelease` 连续 20 次通过；`truss run -workflow default .` run `20261230-083745-6628` 通过（版本 `v2.7.9-alpha`）。
