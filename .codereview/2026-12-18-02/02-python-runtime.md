# 02 · Python 运行时、venv 与 build

> 对应评审：[README.md](README.md) · 版本 `v2.1.1-beta.1` · 基线 `4201645`
> 来源：cr-python 分片（含真实 Python 3.12.14 + 本地 wheel 的 venv 实测）+ 主审复核。

---

## CR-127

**Python 依赖准备是 eager 的：`stack.load` 的 factory 在插件未打开、旧栈未停时同步建 venv / pip 安装**

- **严重度**：P2
- **位置**：[internal/app/stack.go:190-198](../../internal/app/stack.go#L190-L198)、[internal/app/python_venv.go:235-311](../../internal/app/python_venv.go#L235-L311)、[:284-308](../../internal/app/python_venv.go#L284-L308)

### 现象

`stack.load` 里 `scheduler.New(manifests, factory, …)` 会对每个插件调用 factory；factory 的 python 分支：

```go
py, perr := s.pythonInterpreter(context.Background())
if perr == nil { py, perr = s.preparePythonRuntime(context.Background(), name, m, py) }
```

`preparePythonRuntime` 在 `dependencies` 非空时同步 `python -m venv`、`pip install`（2 分钟 + 10 分钟超时）、`pip check`——用的是 `context.Background()`，与请求/调度 ctx 无关。M21 的模型是「按需 Open」，插件可能永远不被打开；但**每次 `stack.load`（安装、卸载、升级都重建）都会先为所有带依赖的 Python 插件准备 venv**，发生在旧调度器 `Stop`（stack.go:262-264）之前。

### 影响

- 安装/卸载一个无关插件会卡在别人的 pip 安装上；离线或缺 venv 的机器上 `load` 直接失败（旧栈还没被停）。
- 与 M21「按需打开」的语义冲突：从未 Open 的 Python 插件也付依赖代价。
- 上次预审记录的「eager 准备未改」实锤（devnote 0065 自己也写了）。

### 建议

- `load` 只解析解释器和做 `requiresPython` 版本检查（廉价、无网络）；把 venv 准备移到 `scheduler.Open` 的路径（首次 Open 时执行，带请求 ctx 与超时）；
- 或至少：factory 里只检查 venv/stamp 是否就绪，未就绪标记插件为「需要准备」，等 Open 时再安装。

---

## CR-128

**`pythonEnvWithTemp` 把 `os.Environ()` 原样交给 venv/pip/uv：依赖的 setup.py 能读到宿主敏感变量**

- **严重度**：P2
- **位置**：[internal/app/python_venv.go:162-178](../../internal/app/python_venv.go#L162-L178)（对照 [internal/runtime/exec.go:132-149](../../internal/runtime/exec.go#L132-L149) 的 `filteredEnv`）

### 现象

`pythonEnvWithTemp` 只替换 `TEMP/TMP/TMPDIR`、追加 `UV_CACHE_DIR`，其余全部 `os.Environ()` 透传。pip 安装依赖时会执行依赖的构建后端代码（`setup.py` / PEP 517 backend），这些进程与宿主同权限，且能读到 `TRUSS_INSECURE`、`TRUSS_HOST_TOKEN`、`TRUSS_HOST_ADDR` 等变量。

插件本体经 exec 运行时已用 `filteredEnv` 过滤（CR-053/076），但**依赖安装这条链路没有过滤**。

### 建议

复用 `filteredEnv`（按大小写不敏感过滤 TRUSS_* 敏感键）或构造最小环境（PATH/SYSTEMROOT/TEMP/用户目录等）；补「pip 构建后端看不到 TRUSS_HOST_TOKEN」的测试。

---

## CR-129

**Python 解释器解析：`TRUSS_PYTHON` 相对命令会被拼进插件目录；不试 `py -3`；PATH 每个名字只取首个命中**

- **严重度**：P2
- **位置**：[internal/app/python.go:20-44](../../internal/app/python.go#L20-L44)、[internal/runtime/python.go:43-53](../../internal/runtime/python.go#L43-L53)、[internal/runtime/exec.go:240-243](../../internal/runtime/exec.go#L240-L243)

### 现象

1. `pythonInterpreter` 对 `TRUSS_PYTHON` 直接 `return v, nil`。用户按常见做法写 `TRUSS_PYTHON=python` 或相对路径时，`python` 解释器被当作 `NewExec(py, …)` 的 command；`Exec.Start` 对非绝对路径一律 `filepath.Join(workDir, cmdPath)`（exec.go:241-243）→ 到 `<pluginDir>\python` 去找，必然失败（`WithExternalCommand()` 只跳过「必须位于插件目录」的检查，没有跳过拼接）。
2. `pythonInterpreter` 的 PATH 分支只调 `runtime.PythonOnPath()`（python3、python 各取 `LookPath` 第一个命中的名字）；不试 Windows 的 `py -3`（`runtime.PythonCommand()` 有 `py` 回退，但 app 没走它）。只有 py launcher 的机器会落到自动下载的 embeddable Python（无 venv/pip）。
3. `PythonOnPath` 对每个名字只试 `LookPath` 返回的第一个：若 `python3` 指向坏 exe 而 `python` 是好的，会直接失败（探针复现）。

### 建议

- 解析阶段把解释器统一成绝对路径（`exec.LookPath` / `filepath.Abs`），或让 `Exec` 对 `allowExternalCommand` 跳过 workDir 拼接；
- 复用 `runtime.PythonCommand()` 的候选顺序（python3 → python → py -3）；遍历 PATH 上所有同名候选，逐个试跑，坏的跳过。

---

## CR-130

**venv 原子切换的崩溃窗口：`.old` 不恢复、回滚错误被忽略、切换发生在旧调度器 Stop 之前**

- **严重度**：P2
- **位置**：[internal/app/python_venv.go:269-276](../../internal/app/python_venv.go#L269-L276)、[:316-331](../../internal/app/python_venv.go#L316-L331)、[internal/app/stack.go:258-264](../../internal/app/stack.go#L258-L264)

### 现象

```go
os.Rename(venvDir, oldDir)       // 320：旧环境挪走
os.Rename(newDir, venvDir)       // 323：新环境换上
...
_ = os.RemoveAll(oldDir)         // 327：旧环境删除
```

- **崩溃窗口**：320 之后 323 之前进程退出 → `venvDir` 不存在、旧的在 `.old`、新的在 `.new`。下次启动 `os.Stat(venvPy)` 失败 → 直接进入重建：`os.RemoveAll(newDir)`（273）**删掉已建好的合法新环境**，并且**从不尝试恢复 `.old`**。如果重建又失败（离线），旧可用环境就没了。
- **回滚错误被丢弃**：323 失败后的 `_ = os.Rename(oldDir, venvDir)` 错误被忽略，但仍返回「已恢复旧环境」。
- **切换时机**：切换发生在 `load` 的 factory 阶段、旧调度器 `Stop`（stack.go:262-264）之前 —— 旧版插件进程还在跑，其 venv 目录被 rename/替换。Windows 上运行中的 `python.exe` 通常让 rename 失败（进入错误路径）；即使成功也是把运行中环境移走。

### 建议

- 入口先自愈：`venvDir` 缺失而 `.old` 存在时先恢复 `.old`；不要无条件删 `.new`；
- 检查 rename 回滚的错误；用「写 ready 标记 → 校验 → 切换」的状态机；
- 切换放到旧调度器 `Stop` 之后（或只对确实不用的旧环境做，先停旧实例）。

---

## CR-134

**`dependencies` 原样逐行写 requirements.txt：可注入 pip 选项（`--no-index` 等）**

- **严重度**：P3
- **位置**：[internal/app/python_venv.go:292-308](../../internal/app/python_venv.go#L292-L308)

### 现象

`strings.Join(spec.Dependencies, "\n")` 直接写成 requirements.txt（293-295），pip 以 `-r reqPath` 读取。requirements 文件允许选项行（`--no-index`、`--extra-index-url`、`--trusted-host`、`-r`、`-e`…）。`manifest.Validate` 对 `declared.python.dependencies` 没有逐项校验（`requiresPython` 的语法错误也要到启动才报）。

### 证据

cr-python 分片探针：pip 26.2.1 接受 `--no-index` 行；`preparePythonRuntime` 对 `["wheel", "--no-index"]` 的成功重建。`--target` 被 pip 拒绝。

### 建议

- `Validate` 里对每条 dependency 做 PEP 508 形状校验：拒绝首字符为 `-`、空行、换行/控制字符、`-r`/`-e` 前缀；也可以把每个依赖作为独立 argv 传给 pip（不经 `-r` 文件）；
- 文档写明依赖只能来自索引的包名/版本约束。

---

## CR-142

**`buildPython` 只收源码目录已有 `.py`，不自动注入 `sdk/python/truss_sdk.py`**

- **严重度**：P3
- **位置**：[internal/build/build.go:168-189](../../internal/build/build.go#L168-L189)

### 现象

`buildPython` 读 `plugin.py`，再把源码目录里已有的其它 `.py` 当附件；SDK 的 `truss_sdk.py` 不在仓库模板/默认注入里。作者必须自己把 `sdk/python/truss_sdk.py` 复制到插件目录，否则装完运行 `import truss_sdk` 失败。文档（docs/sdk-capabilities.md）容易被读成「SDK 随构建/分发包提供」；`dist` 也不带 sdk 文件。

### 建议

`buildPython` 自动把仓库内 `sdk/python/truss_sdk.py` 作为默认附件（已存在同名时以作者的为准并校验版本）；或让安装器在检测到缺文件时报错提示；补一条 `build --target=python` 的自动化单测（当前 build 的 python 路径无单测）。

---

## 已核实无问题（本分片）

- SDK 协议与 exec 宿主一致：TRUSS_ADDR flush、/health、/call 令牌、`200+{data,error}`、depth+1、capability/bus/plugin.call 形状；capability 无 plugin 字段无碍，身份按 token。
- Python 插件 env 经 `filteredEnv` 过滤（exec 路径）；zip 附件名只接受 flat `.py`，`checkZipName` 拒 `/`、`\`、`..` 段；name/version 严格校验，venv 目录无穿越。
- 托管 Python 仅 windows/amd64、内置 SHA、旧归档重新校验；`PythonOnPath` 的 3s 试跑验证成立（本机 Store alias 被跳过 → `TestPythonRuntimeCall` skip）。
- venv 正常路径实测：首次创建 17.0s、stamp 复用 2.15s、改 deps 重建成功、`.old` 清理 — 正常路径成立；崩溃/回滚窗口见 CR-130。
