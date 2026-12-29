# Truss

[![CI](https://github.com/TimeOoout/Truss/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/TimeOoout/Truss/actions/workflows/ci.yml)
[![GitHub Pages](https://img.shields.io/badge/GitHub%20Pages-online-blue?style=flat)](https://timeooout.github.io/Truss/)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue?style=flat)](LICENSE)
<!-- BEGIN CR-LEDGER:README-VERSION -->
[![Version](https://img.shields.io/badge/version-v2.7.3--alpha-orange?style=flat)](ROADMAP.md)
<!-- END CR-LEDGER:README-VERSION -->
[![Go](https://img.shields.io/badge/go-1.27%2B-00ADD8?style=flat)](go.mod)

<!-- BEGIN CR-LEDGER:README-HEADER -->
> 对应版本：v2.7.3-alpha（最后核对 2026-12-28）
>
> 进度、里程碑、验收基线的唯一事实来源是 [ROADMAP.md](ROADMAP.md)；本 README 只做入口。
<!-- END CR-LEDGER:README-HEADER -->

**Truss 是一个本地运行的项目治理和工作流工具，给使用 coding agent 的项目加一层可验证的工程约束。**

它把项目规则写进 `truss.project/`，把开发步骤写成可执行的 workflow。coding agent 按同一套流程工作：先开 round，再改代码，用 `truss run` 执行约定好的检查，并留下可查的 round / run 记录。ROADMAP、devnote、评审记录也不再只是口头约定，而是能被校验的真实文件。

Truss 不是代码生成器，也不是聊天机器人或通用的 agent 平台。

## 它解决什么问题

- **规则只写在提示词里**：`AGENTS.md` 给 agent 一个简短入口，详细规则由 `truss project check` 检查。
- **agent 忘了跑检查**：把测试、vet、构建等步骤写成 workflow 节点，由 `truss run` 执行并记录结果。
- **多个会话互相覆盖**：round 是项目级的编辑检查点，能看出谁正在改、进行到哪一步。
- **出了问题不好查**：run 历史、round journal、插件调用记录都保存在本地，也可以用浏览器工作台查看。

## 快速开始：把 Truss 交给 agent

Truss 的默认用法是**把 exe 和项目交给 coding agent，让它自己读文档、自己走流程**。你不需要先背命令，只要别忘了让它装 Hook。

1. **拿到 exe**：从 [Releases](https://github.com/TimeOoout/Truss/releases) 下载单个 `truss` / `truss.exe`（Release 资产里的 `Still_Here-<version>-truss.exe`，重命名为 `truss.exe`），放进项目目录或 `PATH`；还没有项目时给 agent 一个空目录即可。也可以[从源码构建](#从源码构建)。
2. **把项目交给 agent**：在项目目录打开 coding agent，把这段话发给它：

   > 这个项目要用 Truss。请先读 `truss help`、`truss docs quickstart` 和项目里的 `AGENTS.md`，把项目接入 Truss（必要时用 `truss quickstart` 初始化），并**先安装 Truss Hook**（Claude Code / DSH 的安装方式按 `truss hook install --help` 或 `truss docs agent-hooks`）。装好 Hook 后再开始改代码，之后按 `AGENTS.md` 和 `ROADMAP.md` 工作。

3. **确认 Hook 生效**：没开 round 时，agent 修改文件应该被 Hook 拦住；能拦住就说明 Hook 生效了。其余建项目、开 round、跑 `truss run`、启动本地服务都交给 agent——细节见[进阶使用](#进阶使用)。

DSH 的桥接插件需要装进 DSH profile；如果 agent 不能自己完成，它会生成 `truss-dsh-setup.md` 告诉你点哪里。

## 进阶使用

下面这些内容通常由 agent 自己执行；只有你想手动接管、排查 Hook，或先自己搭骨架时再看。

### 手动创建项目

```bash
truss version
truss quickstart my-app
cd my-app
truss project check .
```

`truss quickstart` 会生成 `truss.project/`、`ROADMAP.md`、`AGENTS.md`、`.devnote/` 和 `.codereview/` 骨架；不需要先 clone Truss 仓库，也不会替你生成业务代码。

### 安装 Hook：把约定变成强制拦截

只把 `AGENTS.md` 交给 agent 时，它仍然只是提示词约定。安装 Hook 后，agent 的写文件工具在没有有效 write round 时会被拒绝，其他会话持有写 round 时也不能抢写。**建议在让 agent 第一次改代码前就装好。**

**Claude Code：**

```bash
truss hook install --host claude-code -dir .
```

这条命令会写入或合并项目的 `.claude/settings.json`，保留已有设置和其他 Hook；安装后重新打开或重载该项目的 Claude Code 会话，让宿主读取新的 Hook 配置。

**DSH（DeepSeek Harness）：**

DSH 不读取 `.claude/settings.json`，默认也不带把 Hook 事件转给 Truss 的桥接插件。**必须再安装 DSH 插件，Hook 才会生效：**

```bash
truss hook install --host dsh
```

这条命令在默认数据目录（安装版 exe 同级的 `.truss`）的 `dsh-hooks/` 下生成一份全局 Hook 配置、一个 DSH 桥接插件包（bundle），以及安装提示 `truss-dsh-setup.md`。**Truss 不会自动修改 DSH profile**：把 `truss-dsh-setup.md` 交给 DSH agent，或者按提示到 **Plugins → Add plugin** 选择生成的插件包目录安装，然后重启或重新加载 DSH。安装后对整个 DSH profile 生效，新项目不需要重复安装。

**其他 agent：** 需要宿主支持 Hook，并把会话事件接到 `truss hook --event ...`。接入方式见 [docs/agent-hooks.md](docs/agent-hooks.md)。

### 启动本地服务，打开 agent

```bash
truss serve -daemon
truss status
```

在 `my-app/` 目录里打开你的 coding agent：Claude Code 直接使用该目录，DSH 新会话把工作目录设为 `my-app`。把项目根的 `AGENTS.md` 和 `ROADMAP.md` 交给它——前者说明工作规则，后者是进度和验收依据。

需要浏览器控制台时，在本地服务运行后执行 `truss workbench`。

也可以直接运行 exe（不带子命令）在前台启动本地服务并进入 `truss>` 交互模式。交互模式里直接输入 `status`、`run -workflow default .`、`workflow list`、`goal status`、`workbench -no-open`、`hook install ...` 或 `version`（**不要加 `truss` 前缀**）；输入 `help` 只会显示 REPL 实际支持的命令，`serve` / `stop` / `mcp` 及 hook 事件模式需要在 REPL 外运行。`pwd`、`project use <目录>` 和 `quit` / `exit` 仅在 REPL 内使用。

### 确认 Hook 真的生效

- 新 agent 会话启动时，应该能看到 `[Truss hook]` 的工作约定。
- 不先开 round，让 agent 修改一个无关文件：编辑工具应该被拒绝，并提示先运行 `truss twc context` 和 `truss twc round start ...`。如果直接改成功，说明 Hook 没有加载。
- 按提示开好 write round 后再试，编辑应该被放行。改完要运行 `truss run -workflow default .`，再 finish round。
- 工作台的 **Hooks** 页可以确认 Claude Code settings 文件或 DSH 生成文件已被检测到。但它只能证明文件存在，**不能证明 DSH 插件已经安装并被加载**；最终以“未开 round 的写操作被拦住”为准。

如果 Claude Code 没有拦截，检查是否重新加载了项目会话；如果 DSH 没有拦截，检查桥接插件（`@local/dsh-truss-hooks-bundle`）是否已安装、DSH 是否已重启。

### Agent 开发循环

纯问答或只读排查不需要 round。准备修改文件时，agent 按 `AGENTS.md` 执行这个循环：

1. `truss twc context -workflow default -node check`：读取本次任务的检查点上下文
2. `truss twc round start -workflow default -node check --access write`：取得 round id 和 fencing token，开始写 round
3. 修改代码
4. `truss run -workflow default .`：运行约定的 workflow；失败时只读失败节点的错误并修复，再重跑
5. `truss twc round finish -round <round-id> -fencing <token> -outcome ok -summary "<完成摘要>"`：确认验收并结束 round

你不需要手动替 agent 跑这些命令；agent 读完 `AGENTS.md` 后会自己执行。你主要确认两件事：**没有 round 的编辑会被 Hook 拦住，以及每轮修改最终有通过的 run 记录。**

同一项目同一时间只允许一个 write round；只读会话可以继续工作，写操作需要等待当前 round 结束或 lease 过期。当前 stop hook 也会阻止带着未完成 round 提前结束会话。

## 常用 workflow 与命令

新项目的 `quickstart` 初始只启用 `default`，它包含 `project-check`。本仓库自己的 `default` 则配置了 `check → test → vet → cross-build → doc-sync → cr → cr-fix → consolidate`。workflow 的定义放在项目的 `truss.project/workflows/` 里，可以按项目需要调整。

```bash
truss workflow list
truss workflow list --available
truss workflow add devnote
truss run -workflow devnote .
```

内置可选 workflow：

| workflow | 用途 |
|---|---|
| `default` | 新项目的默认检查流程；初始只有 `project-check`，可按项目扩展 |
| `devnote` | 写一份决策记录，校验格式，再重建 `.devnote/README.md` 索引 |
| `cr` | 记录审查发现，经过人工确认后生成评审台账 |
| `release` | 更新版本说明和变更记录，人工确认后复核 |

`devnote`、`cr`、`release` 已经内嵌在 exe 中，不默认加入每个项目，也不需要额外插件。运行 `truss workflow add <id>` 就会把内置模板复制到当前项目。

常用定位命令：

| 我想…… | 命令 |
|---|---|
| 看本地服务状态 | `truss status` |
| 看最近的运行记录 | `truss run list`、`truss run get <run-id>` |
| 查一条规则 | `truss explain P-018` |
| 查一个主题的内置文档 | `truss docs quickstart` |
| 看最近事件 | `truss logs -lines 50` |

## 本地工作台

本地服务运行时执行 `truss workbench`，会申请一次性登录并打开浏览器控制台。它只监听本机，不会把 admin token 放进页面。

工作台可以查看项目的 round、run 步骤详情、日志和待审批请求；也可以在页面上批准或拒绝权限申请、停止运行、安装/卸载/启停插件、管理 Hook 提示词模板和全局/项目配置，以及启动、推进、完成或中止 Goal。详细说明见 [docs/workbench.md](docs/workbench.md)。

## 核心概念

| 概念 | 简单解释 |
|---|---|
| 项目规则（`truss.project/`） | 项目声明、权限和 workflow 定义；用 `truss project check` 检查 |
| workflow | 一组按顺序执行的工作步骤，节点可以是内置检查或插件工具；用 `truss run -workflow <id> .` 执行 |
| round | 一次编辑回合的检查点；write round 表示当前正在修改项目，用 `truss twc round start` / `finish` 管理 |
| run | 一次 workflow 执行的历史记录，包含每个步骤的状态、输出和错误 |
| host（本地服务） | `truss serve` 启动的本机后台进程，负责执行 workflow、加载插件和提供工作台 |
| plugin | 可选扩展，给项目增加工具、检查或界面；用 `truss plugin` 管理 |

`twc` 是管理 workflow 上下文和 round 的 CLI 子命令。更完整的数据格式和规则见 [docs/twc-schemas.md](docs/twc-schemas.md)。

## 插件与扩展

第一方插件可以直接从 exe 内嵌源码离线安装（需要本地服务运行）：

```bash
truss plugin install --builtin dev-workflow
truss plugin list
truss plugin status
```

内置插件包括：

- `dev-workflow`：Truss 仓库的 Go 检查工具（`project-check`、`go-test`、`go-vet`、`cross-build`、`doc-sync`）
- `site-workflow`：Truss 仓库文档站的生成和校验工具
- `cr-ledger`：评审台账的生成和检查工具

第三方插件可以声明工具、所需权限和运行方式（Go 可执行文件、Wasm 或 Python）。写插件所需的清单格式、SDK 和能力说明见 [docs/manifest.md](docs/manifest.md)、[docs/sdk-capabilities.md](docs/sdk-capabilities.md)。插件能力需要项目允许并经过审计，详见下方安全说明。

插件身份是 `publisher/name`：不同发布者可以安装同名插件，产物和数据按发布者隔离；同一发布者同名仍是升级（同版本算重复）。需要精确指定时写 `publisher/name`，例如 `truss plugin ui github.com/acme/dup`。

## 从源码构建

需要 **Go 1.27+**（macOS 尚未验证，不在当前支持矩阵）。

Linux：

```bash
go build -trimpath -ldflags "-s -w" -o bin/truss ./cmd/truss
./bin/truss version
```

Windows PowerShell：

```powershell
go build -trimpath -ldflags "-s -w" -o bin\truss.exe .\cmd\truss
.\bin\truss.exe version
```

## 参与开发

```bash
gofmt -l cmd internal twc sdk truss-plugins   # 应为空
go vet ./...
go test ./...
go run ./cmd/truss project check .
go run ./cmd/truss workspace check .
```

完整贡献流程见 [CONTRIBUTING.md](CONTRIBUTING.md)，开发约定见 [CONVENTIONS.md](CONVENTIONS.md)，仓库结构和依赖方向见 [docs/architecture.md](docs/architecture.md)。提交必须带 DCO 签名，用 `git commit -s` 自动追加。

## 安全与信任边界

- 本地服务只应监听 `127.0.0.1`；内置 Host 校验只允许 `127.0.0.1`、`localhost` 和 `[::1]`。
- `admin.token` 是本机全权凭证，持有它可以安装插件、运行 workflow、修改项目状态；不要泄露或把服务暴露到公网。
- Go 可执行文件和 Python 插件拥有当前用户权限，不要运行不可信插件。Wasm 插件没有预开放文件系统或网络访问，具体限制见 [docs/sdk-capabilities.md](docs/sdk-capabilities.md)。
- 插件调用能力前需要先声明、通过项目允许并写入审计日志。

## 文档地图

| 文档 | 内容 |
|---|---|
| [ROADMAP.md](ROADMAP.md) | 版本、里程碑、验收基线（唯一进度来源） |
| [docs/quickstart.md](docs/quickstart.md) | 更详细的安装、项目、agent 和模板说明 |
| [docs/agent-hooks.md](docs/agent-hooks.md) | Claude Code / DSH Hook 安装、事件格式、模板配置 |
| [docs/workbench.md](docs/workbench.md) | 本地工作台的页面和操作 |
| [docs/cli.md](docs/cli.md) | CLI 命令与参数 |
| [docs/architecture.md](docs/architecture.md) | 代码结构、数据布局、请求生命周期 |
| [docs/twc-schemas.md](docs/twc-schemas.md) | 项目、工作区和 workflow 的格式与规则 |
| [docs/manifest.md](docs/manifest.md) | 插件清单字段与规则 |
| [docs/sdk-capabilities.md](docs/sdk-capabilities.md) | 插件 SDK 与运行方式 |
| [docs/project-templates.md](docs/project-templates.md) | 项目模板与自定义模板 |
| [docs/mcp.md](docs/mcp.md) | MCP 工具接入 |
| [CONTRIBUTING.md](CONTRIBUTING.md) / [AGENTS.md](AGENTS.md) | 贡献流程、DCO 与 agent 工作约定 |

## 版本与路线图

<!-- BEGIN CR-LEDGER:README-CURRENT -->
当前 **v2.7.3-alpha**。版本规则：`alpha` / `beta.N` / `beta` / `rc.N` / `rc` / `release`，
只有满足 ROADMAP §0.2.2 的**新阶段边界**才按 MINOR+1 开始；阶段内的小更新/修复按 PATCH+1，不确定时按 PATCH。详细规则、当前里程碑与验收计数只看 [ROADMAP.md](ROADMAP.md)。
<!-- END CR-LEDGER:README-CURRENT -->
<!-- BEGIN CR-LEDGER:README-SUMMARY -->
当前为 **v2.7.3-alpha**：v2.7 插件 Web UI / 工作台与受控控制台已交付，第十九轮 CR 已验收闭合；工作台概览/日志可读性与使用反馈 001–008 已修复并归档；新增 tag 自动 Release 构建；v2 阶段继续 v2-19～v2-22 后续增强。
<!-- END CR-LEDGER:README-SUMMARY -->

## 结构

<details>
<summary>点击展开包结构（开发参考）</summary>

```text
cmd/truss/                          程序入口（serve / build / run / project / workspace / mcp / twc）
internal/app/                       唯一组合根：启动顺序、生命周期与 stack 装配

# adapters — 外部协议边界
internal/adapters/httpapi/          HTTP 路由、Host 白名单与内嵌演示页
internal/adapters/mcp/              MCP 治理面（stdio JSON-RPC；含 round_start/round_finish/twc_context）

# host — 宿主进程与多项目运行时
internal/host/                      Host 基础：项目路径/ID、ProjectContext/ProjectRegistry、RuntimeManager、PluginRuntimeState、RunState、LoggedStore、能力/调度 host 构建、审批、activity、HTTP server 等

# services — 领域用例与 workflow builtin 服务
internal/services/devbuiltins/      开发 workflow builtin（project-check / go-test / go-vet / cross-build / doc-sync / fix / consolidate）
internal/services/goalservice/      Goal 状态机：预算/重试/验收、goal 持久化与阶段推进服务
internal/services/hookconfig/       Hook 提示词模板配置（默认模板、校验、global/project 合并、渲染、原子存取）
internal/services/pluginconfig/     插件有效配置合并（默认 < 工作区 < 项目）
internal/services/recordsbuiltins/  标准记录 builtin（records-validate / index-build / CR record）
internal/services/roundhost/         Host round action、活动 run 互斥与 run 准入适配
internal/services/runhost/          workflow 单次 run 执行、异步入口、decision 等待与 journal 采集
internal/services/twcplan/          TWC planner 调用、候选校验、有限重试、apply/回滚

# storage — 磁盘布局与持久化
internal/storage/registry/          安装记录、哈希、zip 解析、Python 附加脚本
internal/storage/runstore/          workflow run.json 持久化、列表/查找、缓存淘汰与启动恢复

# platform — 运行时、调度与平台能力
internal/platform/build/            编译、AST 能力扫描、打包（exec/wasm/python）
internal/platform/capability/       能力网关（策略、路径约束）
internal/platform/pythonenv/        Python 解释器解析、版本约束、每插件 venv/pip/uv 与懒启动 runtime
internal/platform/runtime/          运行时接口与 exec / wasm / python 实现
internal/platform/scheduler/        按拓扑分层启停插件（同层并发、失败回滚）
internal/platform/toolchain/        Go / Python 工具链下载与解压

# contract — 数据契约与诊断
internal/contract/manifest/         清单结构、身份字段与校验
internal/contract/graph/            依赖图算法
internal/contract/gate/             图规则与批次规则
internal/contract/repair/           代价模型、贪心 / 前瞻 / 局部搜索
internal/contract/records/          标准记录契约与内嵌模板（ROADMAP / devnote / CR round）

# support — 低耦合工具
internal/support/bus/               事件总线注册表（topic → 订阅插件）
internal/support/contractdocs/      内嵌 docs 专题 / 规则查询（truss docs / explain、MCP resources）
internal/support/logging/           会话日志与崩溃现场
internal/support/repocheck/         仓库自检门禁：文件头、文档事实、依赖/分层规则（go test）

# twc — TWC 领域内核（保持原位）
twc/project/                        TWC 内核：项目规格 / WorkflowDAG 契约 + project check / 激活检查
twc/workspace/                      TWC 内核：WorkspaceSpec + workspace check + 默认工作区 / runs
twc/workflow/                       TWC 内核：WorkflowDAG 执行引擎
twc/planner/                        TWC 规划层契约：TwcPlan 请求/响应与 Planner 接口
twc/round/                          v2-09：stateVersion + round start/finish + lease/fencing/context/handoff（dataDir RoundJournal）

sdk/                                Go SDK（exec/wasm）与 sdk/python/truss_sdk.py
templates/                          内嵌演示模板（demo-web）与模板源码
tests/e2e/                          手工端到端冒烟脚本
truss-plugins/timeooout-site-workflow/  文档站构建/校验 Python 插件（含 MkDocs hook）
truss-plugins/timeooout-cr-ledger/      CR 台账 render/check/show Python 插件（cr 流）
truss-plugins/timeooout-dev-workflow/   仓库开发工作流 Python 插件；scripts/ 放自检与分发辅助脚本
docs/                               规格与专题文档
.devnote/                           决策与理由（为什么这么选）
.codereview/                        评审与验收归档（历史记录，不是当前进度）
```

</details>

## 许可与社区

[Apache License 2.0](LICENSE)；第三方组件见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 与 `LICENSES/`。
Python 工具链（PSF License）与 Go 工具链（BSD-3-Clause）按需由 runtime 下载、不随 Truss 二进制分发。
贡献即表示同意按 Apache-2.0 授权并遵守 DCO 1.1（见 [CONTRIBUTING.md](CONTRIBUTING.md)）。
