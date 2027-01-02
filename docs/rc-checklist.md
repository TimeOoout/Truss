# Truss v2.7.11-alpha · 跨机验证清单

> 对应版本：v2.7.11-alpha（最后核对 2027-01-02）

> 目标：在**另一台干净的 Windows x64** 上确认发布 exe 能独立启动，并完成工作台、校验/修复、插件安装、调用、卸载流程。
> 环境要求：Windows 10/11 x64、有写权限的目录、7777 端口空闲。
> **不需要安装 Go**。宿主/工作台/`check`/`repair` 与 `truss build --target=python` 都不调用 Go 编译器；
> 但启动/调用 Python 插件（内置 `dev-workflow`、`cr-ledger` 与下面的 `reader`）需要本机有 Python 3
> （`TRUSS_PYTHON` 或 PATH 中的 `python3` / `python` / `py`）。没有 Python 时，插件安装后可以停在 `pending`，但无法启动或调用。
> 发布不再附带 `rc/` 目录或预编译插件 zip：内置插件通过内嵌 bundle 安装，其他插件从源码构建或使用外部 zip。

## 0. 准备

从 Releases 取得 `Still_Here-v2.7.11-alpha-truss.exe`（或本地构建后取自 `dist\`），放到一个干净目录，例如 `D:\truss-test\`：

```
D:\truss-test\
└── truss.exe
```

在该目录打开 PowerShell：

```powershell
.\truss.exe version
# 预期：truss version v2.7.11-alpha
```

> 数据目录默认是 exe 同级的 `.truss`（即 `D:\truss-test\.truss`），可用 `-data` 或 `TRUSS_DATA` 覆盖。

## 1. 启动与工作台

```powershell
.\truss.exe
```

看到类似日志即启动成功（`root` 应为 `D:\truss-test\.truss`）：

```text
INFO registry opened root=...\truss-test\.truss installed=0
INFO truss started addr=127.0.0.1:7777 version=v2.7.11-alpha
```

另开一个 PowerShell，登录工作台（也可以直接打开 `http://127.0.0.1:7777/workbench/`，用 `<data>\admin.token` 手动换会话）：

```powershell
.\truss.exe workbench
```

- [ ] 工作台打开；页脚显示 `Truss v2.7.11-alpha`
- [ ] 「概览」显示版本、数据目录 `D:\truss-test\.truss`，已安装 0 / 运行中 0
- [ ] 旧地址 `http://127.0.0.1:7777/demo/` 会跳到 `/workbench/`（旧的「校验与修复」页面已移除）

## 2. 校验与修复（CLI）

把 [demo.md](demo.md) 第 1–3 步的 `struct.json`、`ring.json`、`g6.json` 放到 `D:\truss-test\`，然后在**宿主运行中**执行：

```powershell
.\truss.exe check struct.json             # 预期退出码 1；出现 M-002 / M-013 / M-021 / M-022
.\truss.exe repair -budget 10 ring.json   # 预期退出码 0；feasible=true，drop-hard 代价 5
.\truss.exe check g6.json                 # 预期退出码 1；出现 G-006 代码使用了未在 requires 中声明的能力 "fs.write"
```

- [ ] 结构错误被 M-002 / M-013 / M-021 / M-022 拦住
- [ ] 环被修掉，计划为 `drop-hard`、`feasible=true`（样例无 `observed`，`status` 为 `structural_only`）
- [ ] G-006 命中 `fs.write`；`unverified=false`

## 3. 构建、安装、启动插件

源码见 [demo.md](demo.md) 第 4 步（`reader/plugin.json` + `reader/plugin.py`）。在 `D:\truss-test\`：

```powershell
.\truss.exe build --target=python reader
# 预期输出：.truss\.temp\reader-python.zip（python 目标不需要 Go）
```

- [ ] 构建成功，生成 `D:\truss-test\.truss\.temp\reader-python.zip` 与 `reader-manifest.json`
- [ ] 工作台「插件管理」→「安装本地 zip」选该 zip（或 `.\truss.exe plugin install .truss\.temp\reader-python.zip`）
- [ ] 响应 `activated: true`（只表示运行时栈 reload，不是插件进程已启动）
- [ ] 列表出现 `reader 1.0.0`，状态 `pending`
- [ ] 点「启动」（或 `.\truss.exe plugin open reader`）后状态 `running`

## 4. 调用与审计

```powershell
.\truss.exe plugin call reader WriteNote   # → {"ok": true}
.\truss.exe plugin call reader ReadNote    # → {"text": "hello from note"}
```

- [ ] 两次调用成功；工作台「日志查看」能看到 `capability.call`（`fs.write` / `fs.read`，`path` 为 `plugin:note.txt`），或 `.\truss.exe logs -lines 20` 里能看到
- [ ] `capability.call` 的 `plugin` 为 `github.com/me/reader`；`plugin.standalone_call` 记录 `plugin=reader`、`tool=ReadNote`、`status=ok`

## 5. 卸载

- [ ] 按默认方式卸载 `reader`（工作台「插件管理」→「卸载」，或 `.\truss.exe plugin uninstall reader`）→ 插件消失，但 `D:\truss-test\.truss\.data\github.com\me\reader\` **还在**
- [ ] 从 `.\truss.exe plugin list` 取 `id`，执行 `.\truss.exe api DELETE "/v1/plugins/<id>?purge=1"` → 数据目录被删除

## 6. 异常路径（可选，但建议试）

- [ ] 另开一个终端，在**同一目录**再启动一次 `.\truss.exe` → 报「数据目录已被另一个 truss 进程占用（…，PID=…）；请用 truss status 查看或 truss stop 停止该实例，不要删除活锁」
- [ ] 关掉第一个进程（或 `.\truss.exe stop`），再启动 → 能正常起来
- [ ] 把 7777 占用后再启动 → 日志出现「端口被占用，已自动顺延」，实际端口在 `actual=` 字段，最多顺延 2 个端口

## 7. 收尾

- [ ] 停止宿主后删除 `D:\truss-test\.truss` 整个目录
- [ ] 再次启动，确认重新初始化（`installed=0`）

## 8. 托管 Go 工具链（可选）

- 仅 `--target=exec` / `--target=wasm` 需要 Go。首次使用会按内置 SHA-256 下载 `go1.27.5`（约 100 MB）到 `<data>\.toolchain`；PATH 有 Go 时，托管工具链取不到会退回 PATH 的 `go`。
- `TRUSS_TOOLCHAIN_DIR` 或 `truss build -data` 可改工具链位置（`TRUSS_TOOLCHAIN_DIR` 优先）。
- 离线且没有 Go 时，exec / wasm 构建失败并说明取不到工具链；`python` 目标不受影响。
- 工作台「构建插件」页只读；实际构建走 CLI `truss build`。默认输出到当前目录 `.truss\.temp\`；HTTP `POST /v1/build` 的产物在 `<data>\.temp\<publisher>\<name>\`（安装成功后清理本次构建目录，源码保留在 `<data>\src\`）。

## 9. DSH 原生 hook 插件（可选，需 DSH Desktop 0.4.0-rc.2+）

- [ ] 运行 `.\truss.exe hook install --host dsh`：生成 `<data>\dsh-hooks\truss-claude-hooks-bundle`（`@local/dsh-truss-hooks-bundle`，无 npm 依赖）、`truss-session-router-bundle`（仍需按其 `package.json` 装 `@deepseek-ai/dsh-mcp-client`）与 `truss-dsh-setup.md`；旧 `truss-claude-settings.json` 被删除
- [ ] 按 `truss-dsh-setup.md` 安装/更新两个 bundle；若旧 profile 行仍指向 `@deepseek-ai/dsh-hooks-claude-code`，按文档执行 `remove_bundle` → `install_bundle`（只重装 hook bundle），并确认 `plugin_manager list_plugins` 中 `include:truss-dsh-hooks` 为 `@local/dsh-truss-hooks-bundle`、`enabled=true`、`fiberPhase=active`
- [ ] 重启/重载 DSH 后新开会话能看到 `[Truss hook]`；父会话开 write round 后编辑放行，DSH 子会话（`origin=subagent`）继承父会话的编辑权限；父会话 finish 后子会话编辑被拒
- [ ] `truss hook install --host claude-code -dir .` 仍走项目 `.claude/settings.json`（不生成 DSH bundle），两套宿主互不影响

## 结果记录

请回填：

| 项 | 结果 | 备注 |
|---|---|---|
| 启动 / 版本 | ✅ / ❌ | |
| 工作台 | | |
| 校验 / 修复 | | |
| 插件构建 / 安装 / 启动 | | |
| 能力调用与审计 | | |
| 卸载（保留 / purge） | | |
| 单实例 / 端口顺延 | | |
| DSH 原生 hook（可选） | | |

如果失败，请附上：

1. 终端里最后 20 行输出；
2. `<data>\.log\<会话>\events.jsonl`（轮转后为 `events-<seq>.jsonl`）的最后几行；
3. 出错时的页面截图。

## 已知限制

- 本清单只覆盖 **Windows x64** 发布 exe；Linux 由 CI 覆盖，macOS 尚未验证（其他平台需从源码构建）。
- 工作台「构建插件」页只读；exec / wasm 构建需要 Go（或联网下载托管工具链）。只做安装演示时用不到 Go；Python 插件需要本机 Python。
- 第 9 节需要本机安装 DSH Desktop 0.4.0-rc.2+；没有 DSH 时可跳过，其余项目不依赖 DSH。
- 程序未签名，首次运行可能被 SmartScreen 拦一次，选「仍要运行」。
