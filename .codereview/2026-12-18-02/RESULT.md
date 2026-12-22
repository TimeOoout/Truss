# v2 第二轮 CR 修复记录（2026-12-18-02）

> 评审版本 `v2.1.1-beta.1` → 修复版本 `v2.1.1-beta.2`
> 基线 `4201645`；修复后已重新跑 `gofmt` / `go vet` / `go test -count=1 ./...`（349 pass = 274 顶层 + 75 子测试，1 skip，TRUSS_PYTHON=完整 Python）。
> 本轮按严重度先修 P1；下列状态如实标记（部分/未处理留给后续轮次）。

## P1

| ID | 状态 | 说明 |
|---|---|---|
| CR-119 | **已修** | `Wasm.Call` 改用 `TryLock`：同一实例重入（wasm 工具内 Publish 到自订阅 topic → bus 同步投递回同实例）立即返回错误而非永久等锁；避免 `callMu` 重入死锁。 |
| CR-120 | **已修** | `wazero.NewRuntimeWithConfig(ctx, NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(1024))`；`_start` 用可取消的 `runCtx`；`shutdown` 先 cancel；Call 超时分支用 500ms 上限 shutdown，不再无条件等 5s。 |
| CR-121 | **已修** | 新增 `writePipe(ctx, ...)`：io.Pipe 写放 goroutine + ctx 上界；Call 创建 `callCtx`（CallTimeout）覆盖写请求/能力应答/读应答；Start 用 `startCtx`（StartupTimeout）覆盖 Startup 能力应答。写入不再在 timer 之前无超时阻塞。 |

## P2

| ID | 状态 | 说明 |
|---|---|---|
| CR-122 | 未修 | wasm 桥接 plugin.call/bus.* 仍无独立审计事件（HTTP 有）。 |
| CR-123 | **已修** | `Scheduler.CallDependency` 现在只允许目标清单 `declared.tools` 中声明的工具，并拒绝 `__truss_event`；总线内部仍走 `CallByName`（不受影响）。 |
| CR-124 | **已修** | `app.busPublish` 投递前逐个 `h.Allow(sub, capability.BusSubscribe)`，升级撤权/白名单后不再投递给旧订阅。 |
| CR-125 | **已修** | wasm 桥 `plugin.call` 的 depth 改为 `runtime.CallDepth(ctx)+1`（忽略插件自报 args["depth"]）；`__truss_event` 分支也设置 `wasmCurrentDepth = req.Depth`。 |
| CR-126 | 部分 | 已加 wazero 64MiB 内存上限（1024 pages）+ stderr `lockedBuffer` 64KiB 截断；**stdout 行读取仍用 ReadBytes 无上限**，留后续。 |
| CR-127 | 未修 | venv 仍在 stack.load factory eager 准备，未改按 Open 惰性。 |
| CR-128 | **已修** | `pythonEnvWithTemp` 过滤 TRUSS_INSECURE/TRUSS_HOST_TOKEN/TRUSS_HOST_ADDR/TRUSS_PLUGIN_CONFIG，不传给 venv/pip/uv 子进程。 |
| CR-129 | 部分 | `NewPythonFromManifestWithInterpreter` 对裸命令名 `TRUSS_PYTHON=python` 做 LookPath 解析（不再拼到插件目录）；PATH 每名字多命中遍历 / app 直接 py -3 仍未改。 |
| CR-130 | 部分 | 上一轮已加 `.new`→成功后替换旧 venv；本轮保持；**崩溃窗口/回滚错误忽略/与旧调度器 Stop 顺序仍未改**。 |
| CR-131 | 部分 | `runGoFmtFix` 跳过非普通文件（symlink/设备）；**硬链接仍可指向项目外**（未检测 link count）。 |
| CR-132 | **已修** | `templateProjectName` 只保留 ASCII a-z/0-9/-/_/.，`café` 等不再生成非法 P-002 项目名。 |
| CR-133 | **已修** | `tools/build_template_dist.py` 现在复制 `LICENSES/`；重新生成 dist（含 wazero/x-sys 许可正文），zip 4,934,967 B。 |

## P3

| ID | 状态 | 说明 |
|---|---|---|
| CR-134 | **已修** | Python dependencies 拒绝空项、换行、以 `-` 开头的 pip 选项（`--no-index`、`-r`、`-e` 等）。 |
| CR-135 | 部分 | 外部模板名不再允许 `/`、`\`、`.`、`..`；`-list` 只列含 project.json 的目录；仍未对列表去重。 |
| CR-136 | **已修** | `fix` builtin 的 `gofmt -l` 改用 CombinedOutput，出错带 stderr/文件名。 |
| CR-137 | 部分 | `sdk/capability_wasip1.go` 头注释已更新；docs/architecture/README/ROADMAP 其他过期处与部分文件头版本未全改。 |
| CR-138 | **已修** | `git rm --cached` 移除 6 个 `.pyc`（sdk/python、tests/e2e 的 __pycache__）；`.gitignore` 加 `__pycache__/`、`*.py[cod]`。 |
| CR-139 | 未修 | busPublish 部分失败仍回 403 + denied；未区分状态码。 |
| CR-140 | 未修 | twc_apply 仍用 os.WriteFile 固定路径，未加 Lstat/symlink 防护与 dir 限制。 |
| CR-141 | 未修 | cmd/truss 无单测、workflow_fix_test 跳过错误、e2e 模板断言恒假仍在。 |
| CR-142 | 未修 | buildPython 不自动注入 truss_sdk.py。 |

## 验证

- `gofmt -l cmd internal twc sdk` clean；`go vet ./...` exit 0。
- `go test -count=1 ./...`（TRUSS_PYTHON 完整 Python 3.12.14）：**349 pass（274 顶层 + 75 子测试）+ 1 skip**。
- release 构建：12,219,392 B（`-X main.version=v2.1.1-beta.2`）；dist/v2.1.1-alpha 沿用目录名刷新 zip 4,934,967 B（含 LICENSES；dist 被 gitignore，不进 git）。
- 已有 `TestWasmRuntimeEcho`、`TestRunGoFmtFix`、`TestPythonVersionSatisfies` 等全通过；P1 修复未新增专门回归测试（后续轮次补）。

补充一致性（迁移）：
- CR-143
- CR-144
- CR-145
- CR-146
