# 0021 · B6 · 进程树终止

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0021",
  "title": "B6 · 进程树终止",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（已实现于 `v1.0.9-rc.4`）
> 来源：`.codereview/audit-2026-12-17.md` B6（P1，Windows-first 下优先级上调为高）

## 问题

`Exec.killLocked` 之前只调用 `e.cmd.Process.Kill()`，即 `TerminateProcess` 只结束**直接子进程**。
插件如果自己派生子进程（例如执行外部工具、起辅助进程），这些孙进程会成为孤儿：

- 在 Windows 上，孤儿进程继续占着产物 `plugin.exe` 的句柄 → **卸载 / 升级删不掉插件目录**；
- 任何平台上都可能残留后台进程占着端口 / 资源；
- 交付形态是"安装 → 运行 → 卸载 / 升级"的闭环，孤儿进程会把这个闭环打断，而 Windows 是主平台。

## 决定

### Windows

1. **首选 Job Object**：`cmd.Start()` 后立刻用 `CreateJobObjectW` 创建 Job，
   设置 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`，并用 `AssignProcessToJobObject` 挂上子进程；
   `kill` 时 `TerminateJobObject` 一次性结束整棵树，最后关闭 Job 句柄。
2. **兜底**：挂 Job 失败（例如宿主被不允许嵌套的 Job 限制）时，用
   `taskkill.exe /PID <pid> /T /F`（绝对路径优先 `%SystemRoot%\System32\taskkill.exe`，`HideWindow`）。
3. 终止成功后**不再对根进程调 `Process.Kill`**：Job 已经结束它，
   再 `TerminateProcess` 可能返回 `Access is denied`，会误报 Stop 失败。

### Unix（非 Windows）

`Start` 前设置 `SysProcAttr{Setpgid: true}`，子进程成为进程组组长；
`kill` 时向 `-pgid` 发 `SIGKILL`，结束整个进程组。Unix 文件删除不依赖句柄释放，
但孤儿进程同样占端口与资源。

## 已知限制（明确记录）

- **挂载竞态窗口**：`os/exec` 不提供 `CREATE_SUSPENDED`，Job 在 `Start` 之后才挂上；
  子进程在这极短窗口内派生的孙进程可能逃出 Job。发生概率低，且兜底 `Process.Kill` 仍可用；
  彻底消除需要自实现 CreateProcess（暂不做）。
- **Unix 路径未在本机运行验证**（本机 Windows）；已通过 `GOOS=linux go build ./...` 编译检查。
- Job Object 只结束进程树，不负责清理文件锁本身；如果外部工具持有别的句柄仍需另行处理。

## 测试

`internal/runtime/tree_windows_test.go` 的 `TestExecStopKillsProcessTree`：

```text
宿主 → 父假插件（测试二进制自身）→ 派生一个永久阻塞的孙进程
Stop 后断言孙进程已退出（OpenProcess 查不到）
```

旧实现只杀父进程，孙进程会活着，测试失败；新实现通过。
`exec_test.go` 的 `TestMain` 增加 `TRUSS_TEST_IDLE_CHILD` 分支供孙进程使用。

## 影响

- `internal/runtime/tree_windows.go`（Job + taskkill 兜底）、`tree_other.go`（进程组）
- `internal/runtime/exec.go`：`Exec.tree`、`prepare/attach/kill/close`、`killLocked` 改写
- 技术债表删除 B6 行；审计 devnote 0020 的 B6 状态改为已修
- 版本：`v1.0.9-rc.4`

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
