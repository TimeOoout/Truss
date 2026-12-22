# 0080 · 交互 REPL 与后台宿主（`truss serve -daemon` / `truss stop`）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0080",
  "title": "交互 REPL 与后台宿主（`truss serve -daemon` / `truss stop`）",
  "date": "2026-12-21",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-21
- 状态：已落地（2026-12-21：REPL + daemon/PID/log/stop；Windows 手动 smoke 通过）
- 对应里程碑：M33（release 收口）

## 背景

单 exe release 后桌面/演示用户希望启动宿主后直接在同一个终端输入 `run` / `status` / `plugin install` / `quit` 等命令，而不是切两个终端；开发者则更希望宿主脱离终端、全程只用 CLI。两种用法不能各自复制一套参数解析。

## 决策

- **REPL**：无子命令启动宿主时，若 stdin 是交互终端（GetConsoleMode / ioctl TTY 检测；NUL/管道不算；或显式 `-repl`），宿主就绪后在**同一进程**里启动 REPL 循环；提示符 `truss> `。支持 `run`、`status`、`logs`、`plugin ...`、`workflow ...`、`approval ...`、`check`/`repair`、`api`、`twc plan|answer`、`docs`/`explain`、`help`、`quit`/`exit` 等。每条命令直接调用对应的 CLI 函数（同一套 flag/参数解析）；REPL 把启动时的 `-addr` / `-data` 注入需要宿主的命令，避免默认地址/数据目录与当前宿主不一致。`quit`/`exit` 取消宿主 context 并优雅退出；EOF 只退出 REPL 循环，不取消宿主。
- **后台宿主**：新增 `truss serve`（等同于默认宿主入口），加 `-daemon` 用当前 exe 重新执行自身并脱离父进程；子进程日志写入 `<data>/truss.log`，PID 写入 `<data>/truss.pid`。`truss serve -daemon` 打印 addr / pid / log 并退出父进程；`truss stop` 读取 PID 并终止（跨平台；Windows 用 detached process flags，Unix 用 setsid）。
- **保护**：daemon 启动前若 PID 存活/healthz 已响应则拒绝重复启动；PID 文件是运行时信息不提交（`.truss/` 已忽略）；stop 清理 PID 文件。后台模式不启动 REPL（`-repl=false`），前台 `serve` 与默认宿主行为一致；日志父进程只重定向 stdout/stderr，不依赖终端。
- **不做**：Windows 服务注册、systemd unit、自动重启/守护监控；这些留给 platform packaging。完整日志轮转不在本切片。

## 后果

- 单终端演示体验：启动宿主后可以直接 `truss> plugin install --builtin ...`、`truss> run -workflow default .`、`truss> quit`。
- CLI-only 开发者：`truss serve -daemon` 后直接用现有 CLI，`truss stop` 停止；PID/log 路径可预期。
- 复用 CLI 函数保证 REPL 与命令行行为一致；不会在 REPL 里重新实现一套业务逻辑。

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
