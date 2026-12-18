# Truss Code Review · 2026-12-18-02（v2 第二轮 / 第七轮 CR）

> 返回评审索引：[.codereview/README.md](../README.md)

- **评审日期**：2026-12-18
- **评审版本**：`v2.1.1-beta.1`（进入 v2 第二轮 CR；原 `v2.1.1-alpha`）
- **基线**：`main` @ `4201645`（评审开始时工作区干净；上一轮验收 `553f6a6` / `v2.0.3-beta` 之后 122 文件、+6293 −70）
- **测试基线**：本机实测 **348 pass（273 顶层 + 75 子测试）+ 2 skip**；`go vet ./...` exit 0；`gofmt -l` 无输出；release 构建 12,212,224 B；`internal/repocheck` 6/6 通过
  - 2 个 skip：`TestSymlinkEscapeRejected`（无符号链接权限）、`TestPythonRuntimeCall`（本机 PATH 的 python 是 Microsoft Store alias）。ROADMAP 写的 349 pass / 1 skip 是「有可用 Python」的口径，差的就是这条。
- **范围**：自上一轮验收（`v2.0.3-beta`）以来的全部改动：M22 收尾（planner HTTP/CLI/apply/provider/激活检查、SDK 事件总线）、M10 wasm 运行时与 wasip1 SDK 能力桥、M11 Python 运行时/SDK/自动下载/build 目标/每插件 venv、M25 fix builtin / `project init` 模板 / 可选模板接口 / dist、Apache-2.0 + DCO、以及 `4201645` 预审 findings 修复。
- **方法**：五路并行专题评审（wasm、Python、plugin.call/总线/planner、模板/workflow、预审复核+仓库卫生）+ 主审自读关键路径 + `go vet` / `gofmt` / `go test -v` / release 构建 + 临时探针（全部删除，见 04）。**评审阶段不改源码**。
- **未做**：`-race`（Windows + `CGO_ENABLED=0` 无 gcc）；真实 venv/pip 联网安装全链路（本机无完整 Python）；Linux/macOS 实机；真实浏览器交互。

---

## 结论摘要

**P0 无；P1 3 条；P2 12 条；P3 9 条。**

新增的 v2 能力（wasm、Python、事件总线、模板）**单元测试与手工 E2E 都绿，但问题集中在「不可信插件能怎样卡住/绕过宿主」**：
wasm 运行时的**超时、阻塞写、重入**三条路径都还没有真正闭合（3 条 P1，两个独立分片分别用探针复现）；
其余 P2 集中在 wasm 桥接缺审计/可被伪造深度、Python venv 的 eager 准备与环境继承、模板 init 的链接跟随/非 ASCII 名称、dist 缺第三方许可。

1. **CR-119（P1）wasm 工具内 `Publish` 到自己订阅的 topic 会永久死锁**：`Wasm.Call` 全程持 `callMu`，`replyCapability → busPublish → CallByName → 同实例 Call` 再次锁 `callMu`，ctx 取消也解不开（探针等 5s 未返回）；
2. **CR-120（P1）wasm 超时只标记失败、不能终止执行**：`wazero.NewRuntime(ctx)` 未开 `WithCloseOnContextDone`、`_start.Call(context.Background())`；死循环插件超时后实例仍在烧 CPU，且 timeout 分支 `shutdown` 要等 `done` 5s，150ms 超时实测 5.15s 才返回；
3. **CR-121（P1）wasm 的 stdin 写入无超时、且写在 timer 之前**：ready 后不读 stdin 的插件会让 `stdinW.Write(req)` 永久阻塞（150ms 超时实测 >700ms 不返回，Stop 也卡 >120s）。

---

## P1

| ID | 问题 | 位置 |
|---|---|---|
| [CR-119](01-wasm-and-bridge.md#cr-119) | `Wasm.Call` 持 `callMu` 同步处理能力；工具内 `Publish` 到自身订阅 → `busPublish` 同步 `CallByName` 同实例 → 重锁 `callMu` 死锁 | [internal/runtime/wasm.go](../../internal/runtime/wasm.go#L323)、[wasm.go:406-410](../../internal/runtime/wasm.go#L406-L410)、[internal/app/bus.go:66-67](../../internal/app/bus.go#L66-L67)、[internal/app/stack.go:209-233](../../internal/app/stack.go#L209-L233) |
| [CR-120](01-wasm-and-bridge.md#cr-120) | wasm 超时不终止模块（wazero 未开 CloseOnContextDone，`_start` 用 Background）；无限循环实例超时后仍占 CPU；timeout 分支 `shutdown` 等 `done` 5s | [internal/runtime/wasm.go:148](../../internal/runtime/wasm.go#L148)、[:196](../../internal/runtime/wasm.go#L196)、[:381-385](../../internal/runtime/wasm.go#L381-L385)、[:441-453](../../internal/runtime/wasm.go#L441-L453) |
| [CR-121](01-wasm-and-bridge.md#cr-121) | `stdinW.Write(req)` 在 `time.NewTimer` 之前同步写 io.Pipe；插件不读 stdin 则 Call/Stop 永久阻塞（`replyCapability` 同样无超时） | [internal/runtime/wasm.go:364-367](../../internal/runtime/wasm.go#L364-L367)、[:281](../../internal/runtime/wasm.go#L281) |

## P2

| ID | 问题 | 位置 |
|---|---|---|
| [CR-122](01-wasm-and-bridge.md#cr-122) | wasm 桥接的 `plugin.call` / `bus.subscribe` / `bus.publish` 无成功/拒绝审计，与 HTTP 路径不一致 | [internal/app/stack.go:211-233](../../internal/app/stack.go#L211-L233) |
| [CR-123](01-wasm-and-bridge.md#cr-123) | `CallDependency` 不限 tool：有 `plugin.call` 的插件可调用依赖的保留工具 `__truss_event`，绕过 `bus.publish` 能力与审计 | [internal/scheduler/scheduler.go:524](../../internal/scheduler/scheduler.go#L524)、[sdk/serve.go](../../sdk/serve.go) |
| [CR-124](01-wasm-and-bridge.md#cr-124) | `bus.Retain` 只按短名保留订阅；插件升级后不再声明 `bus.subscribe` 仍会收到事件投递（订阅不随能力撤销） | [internal/bus/bus.go:86-98](../../internal/bus/bus.go#L86-L98)、[internal/app/bus.go:53-75](../../internal/app/bus.go#L53-L75) |
| [CR-125](01-wasm-and-bridge.md#cr-125) | wasm `plugin.call` 的 depth 直接取自插件可伪造的 `args["depth"]`；`__truss_event` 处理不设 depth，`sdk.Call` 用残留值 | [internal/app/stack.go:216-220](../../internal/app/stack.go#L216-L220)、[sdk/capability_wasip1.go:141](../../sdk/capability_wasip1.go#L141)、[sdk/serve_wasip1.go:76-86](../../sdk/serve_wasip1.go#L76-L86) |
| [CR-126](01-wasm-and-bridge.md#cr-126) | wasm 的 stdout 用 `ReadBytes('\n')` 无行长上限、stderr 的 `lockedBuffer` 无上限 → 超长行/无限 stderr 可耗尽宿主内存 | [internal/runtime/wasm.go:71-86](../../internal/runtime/wasm.go#L71-L86)、[:209](../../internal/runtime/wasm.go#L209)、[:372](../../internal/runtime/wasm.go#L372) |
| [CR-127](02-python-runtime.md#cr-127) | Python venv 依赖准备是 eager 的：`stack.load` 的 factory 在插件未打开、旧栈未停时同步建 venv / pip 安装（`context.Background()`，单插件最长 10 分钟） | [internal/app/python_venv.go:235-311](../../internal/app/python_venv.go#L235-L311)、[internal/app/stack.go:190-198](../../internal/app/stack.go#L190-L198) |
| [CR-128](02-python-runtime.md#cr-128) | `pythonEnvWithTemp` 把 `os.Environ()` 原样传给 venv/pip/uv，未用 `filteredEnv` → 依赖的 setup.py 可读 `TRUSS_INSECURE`/`TRUSS_HOST_TOKEN` | [internal/app/python_venv.go:162-178](../../internal/app/python_venv.go#L162-L178) |
| [CR-129](02-python-runtime.md#cr-129) | `TRUSS_PYTHON=python`/相对路径被 `Start` 拼到插件目录（`<pluginDir>\python`）；app 不试 `py -3`，PATH 每个名字只取首个命中 | [internal/runtime/exec.go:240-243](../../internal/runtime/exec.go#L240-L243)、[internal/app/python.go:20-44](../../internal/app/python.go#L20-L44)、[internal/runtime/python.go:43-53](../../internal/runtime/python.go#L43-L53) |
| [CR-130](02-python-runtime.md#cr-130) | venv 原子切换窗口：rename old 后崩溃 → 下次删 `.new` 且不恢复 `.old`；回滚 rename 错误被 `_` 忽略；切换在旧调度器 Stop 之前 | [internal/app/python_venv.go:269-276](../../internal/app/python_venv.go#L269-L276)、[:316-330](../../internal/app/python_venv.go#L316-L330)、[internal/app/stack.go:239-264](../../internal/app/stack.go#L239-L264) |
| [CR-131](03-templates-and-repo.md#cr-131) | `fix` builtin 只按 `.go` 后缀收文件、不检普通文件/链接：硬链接/符号链接会把项目外文件交给 `gofmt -w`（硬链探针复现外部文件被改）；`init -force` 同样跟随 | [internal/app/workflow.go:189-201](../../internal/app/workflow.go#L189-L201)、[:236](../../internal/app/workflow.go#L236)、[cmd/truss/project_init.go:70-78](../../cmd/truss/project_init.go#L70-L78) |
| [CR-132](03-templates-and-repo.md#cr-132) | 项目名清洗保留非 ASCII 小写/数字，但 P-002 只收 ASCII → `café` 目录 init 写完文件后校验失败，残留半成品且无法重试 | [cmd/truss/project_init.go:105-119](../../cmd/truss/project_init.go#L105-L119)、[twc/project/project.go:142](../../twc/project/project.go#L142) |
| [CR-133](03-templates-and-repo.md#cr-133) | dist zip 不含 `LICENSES/`（包内 THIRD_PARTY_NOTICES 却引用它）→ wazero/x-sys 许可正文缺失 | [tools/build_template_dist.py:18-20](../../tools/build_template_dist.py#L18-L20) |

## P3

| ID | 问题 | 位置 |
|---|---|---|
| [CR-134](02-python-runtime.md#cr-134) | `dependencies` 原样逐行写 requirements.txt，不拒 `--no-index` 等 pip 选项 / `-r` / `-e`；`requiresPython` 只在运行时校验 | [internal/app/python_venv.go:292-308](../../internal/app/python_venv.go#L292-L308) |
| [CR-135](03-templates-and-repo.md#cr-135) | 外部模板根 `filepath.Join(root, spec)` 无校验（`../outside` 可加载）；`-list` 不去重、把非模板目录也列出 | [cmd/truss/project_templates.go:83-108](../../cmd/truss/project_templates.go#L83-L108) |
| [CR-136](03-templates-and-repo.md#cr-136) | `gofmt -l` 用 `Output()` 丢 stderr：语法错只报 `exit status 2`，无文件名/原因 | [internal/app/workflow.go:220-224](../../internal/app/workflow.go#L220-L224) |
| [CR-137](03-templates-and-repo.md#cr-137) | 过期文档/文件头：`sdk/capability_wasip1.go:10` 仍称 Call/事件/DataDir 不支持；`docs/architecture.md:258,262`；`README.md:3,54` 仍是 v2.0.0-alpha；`ROADMAP:261` 仍写「SDK 无跨插件调用」；`python_venv.go:10`/`python_test.go:3` 本轮有实质编辑仍是 v2.1.0-alpha | 见 03 |
| [CR-138](03-templates-and-repo.md#cr-138) | 6 个 `.pyc` 被 git 跟踪（`sdk/python/__pycache__/`、`tests/e2e/__pycache__/`），`.gitignore` 无 `__pycache__/`/`*.pyc` | [.gitignore](../../.gitignore) |
| [CR-139](03-templates-and-repo.md#cr-139) | `busPublish` 的任何错误（含部分订阅者投递失败）都回 403 并记 `bus.publish.denied`，且仍继续投给其他订阅者 | [internal/httpapi/bus.go:50-53](../../internal/httpapi/bus.go#L50-L53)、[internal/app/bus.go:66-74](../../internal/app/bus.go#L66-L74) |
| [CR-140](03-templates-and-repo.md#cr-140) | `twc_apply` 用 `os.WriteFile` 写固定文件名、跟随 symlink/junction；`dir` 不限启动项目 | [internal/app/twc_apply.go:27-38](../../internal/app/twc_apply.go#L27-L38)、[:101-116](../../internal/app/twc_apply.go#L101-L116) |
| [CR-141](03-templates-and-repo.md#cr-141) | 测试缺口：`cmd/truss` 无任何 `*_test.go`（模板接口零自动化单测）；`workflow_fix_test.go` 对任何 gofmt 错误 `t.Skipf`；`e2e_template_workflow` 的 `'"builtin": "fix"'` 断言永不命中 | 见 03 |
| [CR-142](02-python-runtime.md#cr-142) | `buildPython` 只收源码目录已有的 `.py`，不自动注入 `sdk/python/truss_sdk.py`；文档易被读成 SDK 随构建/分发提供 | [internal/build/build.go:168-189](../../internal/build/build.go#L168-L189) |

---

## 预审修复（`4201645`）复核

上一会话在 `4201645` 中处理了预审 findings（见 `.devnote/0065`）。本轮复核：

| 预审项 | 复核 |
|---|---|
| wasm 超时后读 goroutine 泄漏 | **部分**——`setFailed`+关闭管道让后续调用显式失败、旧读回合并发问题不再发生；但实例本身没被终止、超时返回被拖 5s、写阶段无超时 → 本轮 [CR-120](01-wasm-and-bridge.md#cr-120)/[CR-121](01-wasm-and-bridge.md#cr-121) |
| Windows Store python alias | **成立**（`PythonOnPath` 实跑 3s 校验）；但只取每名首个、不用 `py -3` → [CR-129](02-python-runtime.md#cr-129) |
| 6 个 E2E 脚本移到 `tests/e2e/` | **成立**（脚本不再引用 `.scripts`，动态 ROOT）；仍为手工脚本，不随 `go test` 自动跑；有弱断言 → [CR-141](03-templates-and-repo.md#cr-141) |
| 默认 dev-workflow 移除 doc-sync | **成立**（模板 DAG = check→fix→test，README/docs/project-templates 同步；`ROADMAP:218` 旧描述未改 → [CR-137](03-templates-and-repo.md#cr-137)） |
| 注释/版本 | **部分**——`wasm.go`、`serve_wasip1.go` 已更新；其余见 [CR-137](03-templates-and-repo.md#cr-137) |
| dist 脚本入库 | **部分**——`tools/build_template_dist.py` 存在、可产出 bundle；缺 `LICENSES/` → [CR-133](03-templates-and-repo.md#cr-133)，仅 Windows 路径 |
| venv 原子替换 | **成立但不完整**——`.new` → pip check → rename，失败保留旧环境；崩溃窗口/回滚错误/停旧栈顺序 → [CR-130](02-python-runtime.md#cr-130) |

---

## 已核实无问题（节选）

- wasm 能力桥的身份取自定义闭包里的插件名（`stack.go:162,234`），不是插件自述；`ExecForPlugin` 走同一策略/白名单；`Host` 路径穿越/链接检查有效；没有 WASI preopen。
- `/v1/twc/plan` 需 admin token、1 MiB `MaxBytesReader` + `DisallowUnknownFields`；provider 优先级 显式 > project > workspace > env；重试默认 2 次、上限 3 次；apply 前全量校验 → 备份 → 写 → `CheckProjectDir` → 失败回滚。
- Bus/plugin.call 的身份都按 token 解析；`CallDependency` 校验依赖边、版本范围、禁止自调用；`Open` 闭包与 `inFlight` 保护有效。
- 模板名替换 `{{name}}` 经 ASCII 化清洗（引号/反斜杠/换行/`{{` 不会注入）；读模板侧只收普通文件并做 Rel 检查；已有 `truss.project` 无 `-force` 拒绝。
- `go.mod`/`go.sum` 与 `THIRD_PARTY_NOTICES.md`/`LICENSES/` 一致（wazero v1.12.0、x/sys v0.44.0）；LICENSE/NOTICE/DCO 齐；`dist/`、`runs/`、`shared/`、`truss.exe` 等未跟踪。
- 上一轮 CR-097～CR-110 记录有最终状态（102/108/110 部分，其余已修）；`internal/repocheck` 6/6 通过。

## 已知限制（不重复报）

- 上一轮已接受的部分项（CR-102 retry/slots、CR-108 测试缺口、CR-110 Open 持锁自阻塞）不重复开 ID；本轮 [CR-119](01-wasm-and-bridge.md#cr-119) 的 wasm 重入与 CR-110 的 exec 自阻塞是同一类问题的 **wasm 新实例**，且会永久死锁而不仅是超时。
- `plugin.call` 的深度 header 靠客户端配合（恶意插件可伪造）——上一轮 README 已列为「不是权限边界」；本轮 [CR-125](01-wasm-and-bridge.md#cr-125) 补的是 wasm 桥里的同型问题（args["depth"]），与这条口径一致。
- M10 的资源配额/句柄式 FS、M11 的 Python Call/总线真 E2E、utf-8/多平台验证仍是 ROADMAP 里登记的在办项。
- `docs/review-status.md` 等历史快照不检查。

---

## 建议处理顺序

1. **CR-119 / CR-120 / CR-121**（P1，wasm 运行时）：重入（异步/队列或释放锁）、`WithCloseOnContextDone` + 可取消的 `_start` 上下文、stdin 写入限时 + timer 前移；三条都补回归测试。
2. **CR-122 / CR-123 / CR-124 / CR-125**（wasm 桥接的安全语义）：审计入口统一、拒保留工具名、订阅随能力/版本撤销、depth 用宿主上下文而不是插件自报。
3. **CR-127 / CR-128 / CR-129 / CR-130**（Python）：venv 改 Open 时按需、环境过滤、解释器解析、切换窗口。
4. **CR-131 / CR-132 / CR-133**：fix/init 的链接跟随、非 ASCII 名字、dist 许可。
5. **P3**：CR-134～142 可与上面同批或并入文档/收尾提交。

---

## CR 编号作用域

本轮从 **CR-119** 起（全局递增）。**CR-111～CR-118 留空不复用**：它们被已撤销的预审轮次占用（`.devnote/0065-pre-review-fixes.md` 仍引用这些编号，见 `.codereview/bugs/2026-12-18.md` 顶部说明）。跨评审引用请写 `2026-12-18-02/CR-119`。

## 文档索引

| 文件 | 内容 |
|---|---|
| [01-wasm-and-bridge.md](01-wasm-and-bridge.md) | CR-119～126：wasm 重入死锁、超时/阻塞写、桥接审计/保留工具/订阅撤销/深度/内存上限 |
| [02-python-runtime.md](02-python-runtime.md) | CR-127～130、134、142：venv eager、环境继承、解释器解析、切换窗口、requirements 注入、buildPython |
| [03-templates-and-repo.md](03-templates-and-repo.md) | CR-131～133、135～141：fix/init 链接、非 ASCII 名、dist 许可、模板根、gofmt 报错、过期文档/版本头、pyc、bus 错误码、twc_apply、测试缺口 |
| [04-evidence.md](04-evidence.md) | 基线、命令、探针输出、清理与未做 |
| [RESULT.md](RESULT.md) · [05-acceptance.md](05-acceptance.md) | 修复记录（v2.1.1-beta.2）与第一次验收（通过，有条件）：P1 实测通过；新增 CR-143～146 |
| [RESULT-2.md](RESULT-2.md) · [06-acceptance-2.md](06-acceptance-2.md) | 修复轮 2（v2.1.1-beta.3）与第二次验收（**通过 / CR 闭合**）：CR-143～146 复核 |

---

## 修订记录

| 日期 | 变更 |
|---|---|
| 2026-12-18 | 开第七轮 CR（v2 第二轮）：归档本目录；版本 `v2.1.1-alpha → v2.1.1-beta.1`；新增 README + 01–04；台账追加 CR-119～142 占号说明。 |
| 2026-12-18 | 修复轮 `fadd885`（`v2.1.1-beta.2`）：RESULT.md；追加 [05-acceptance.md](05-acceptance.md)：P1 ×3 实测通过，**通过（有条件）**；新增 CR-143（TryLock 并发回归）/CR-144（无回归测试）/CR-145（台账未同步）/CR-146（replyCapability 失败路径）。 |
| 2026-12-18 | 修复轮 2 `97d8209`（`v2.1.1-beta.3`）：RESULT-2.md；追加 [06-acceptance-2.md](06-acceptance-2.md)：CR-143～146 复核通过，**通过；CR 闭合**，版本落 `v2.1.1-beta` |
