# Truss

[![CI](https://github.com/TimeOoout/Truss/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/TimeOoout/Truss/actions/workflows/ci.yml)
[![GitHub Pages](https://img.shields.io/badge/GitHub%20Pages-online-blue?style=flat)](https://timeooout.github.io/Truss/)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue?style=flat)](LICENSE)
<!-- BEGIN CR-LEDGER:README-VERSION -->
[![Version](https://img.shields.io/badge/version-v2.7.12--alpha-orange?style=flat)](ROADMAP.md)
<!-- END CR-LEDGER:README-VERSION -->
[![Go](https://img.shields.io/badge/go-1.27%2B-00ADD8?style=flat)](go.mod)

<!-- BEGIN CR-LEDGER:README-HEADER -->
> 对应版本：v2.7.12-alpha（最后核对 2027-01-02）
>
> 进度、里程碑、验收基线的唯一事实来源是 [ROADMAP.md](ROADMAP.md)；本 README 只做入口。
<!-- END CR-LEDGER:README-HEADER -->

**Truss 是一个本地运行的项目治理与 workflow 工具：给使用 coding agent 的项目加一层可验证的工程约束。**

它把规则写进 `truss.project/`，把开发步骤写成可执行的 workflow。agent 按同一套流程工作：开 round → 改代码 → `truss run` 检查 → 留下可查记录。ROADMAP、devnote、评审记录也不再只是口头约定，而是可校验的文件。

Truss 不是代码生成器、聊天机器人或通用 agent 平台。

## 它解决什么问题

- **规则只写在提示词里**：`AGENTS.md` 指路，`truss project check` 校验。
- **agent 忘了跑检查**：workflow 节点由 `truss run` 执行并留记录。
- **多个会话互相覆盖**：write round 是项目级编辑检查点。
- **出了问题不好查**：run、round journal、插件调用都有本地记录，也能在工作台查看。

## 快速开始：把 Truss 交给 agent

**把 exe 和项目丢给 coding agent，提醒它先装 Hook，其余让它自己读文档。**

1. **拿到 exe**：从 [Releases](https://github.com/TimeOoout/Truss/releases) 下载 `Still_Here-<version>-truss.exe`，放到项目目录或 `PATH`；Linux 可[从源码构建](#源码构建与贡献)。还没有项目时给 agent 一个空目录即可。
2. **把项目交给 agent**：在项目目录打开 coding agent，把这段话发给它：

   > 这个项目要用 Truss。请先读 `truss help` 和 `truss docs quickstart`；如果还没有 Truss 骨架，用 `truss quickstart` 初始化。然后按生成的 `AGENTS.md` 接入项目，并**先安装 Truss Hook**（Claude Code / DSH 的方式见 `truss hook install --help` 或 `truss docs agent-hooks`）。需要新工具或插件时，自己用 Truss 插件机制实现或安装；带 Web UI 的插件装好后，主动告诉我怎么打开。遇到 `Access is denied` 先按数据目录/沙箱权限排查，不要误判成项目损坏。装好 Hook 后再改代码，之后按 `AGENTS.md` 和 `ROADMAP.md` 工作。

3. **确认 Hook 生效**：没开 round 时，agent 修改文件应该被 Hook 拦住；能拦住就说明生效了。其余建项目、开 round、跑 `truss run`、启动本地服务都交给 agent，细节见[进阶开发](#进阶开发)。

4. **要插件 / 新工具**：直接跟 agent 说，例如「用 Truss 插件做一个能检查 X 的工具」或「装一个能做 Y 的插件」。它会自己查文档、构建或安装并接进 workflow；你不用了解插件结构或构建命令。带 Web UI 的插件装好后，agent 应主动告诉你怎么打开（本机可直接访问 `/ui/<插件>/`（默认免登录），也可用 `truss plugin ui <插件>`、`-no-open` 的一次性 URL，或工作台插件页 **Open UI**）。

DSH 的 hook 插件与 MCP router 要装进 profile；如果 agent 不能自己完成，它会生成 `truss-dsh-setup.md` 告诉你点哪里。

## 进阶开发

> 给想手动操作、排查问题或写插件的开发者 / agent；普通用户把上面的提示发给 agent 就够了。

### 安装 Hook：把约定变成强制拦截

| 宿主 | 命令 | 完成后 |
|---|---|---|
| Claude Code | `truss hook install --host claude-code -dir .` | 重开或重载该项目的会话（写入 `.claude/settings.json`，保留已有设置） |
| DSH | `truss hook install --host dsh` | 按生成的 `truss-dsh-setup.md` 安装 Truss 原生 hook 插件与 MCP router 两个 bundle，停用旧全局 `truss-mcp`，重启/重载 DSH |

DSH 的安装是 profile 级的，装一次即可；Truss 不会自动修改 DSH profile。其他宿主见 [docs/agent-hooks.md](docs/agent-hooks.md)。

Hook 与 MCP 的边界：宿主在事件发生时执行配置里的 hook 命令；`truss hook` 只读当前项目的 round / 规则并输出 allow/block 或提示词注入，**不会启动项目源码**。Claude Code 的项目级配置可让每个项目使用自己的 exe/dataDir。DSH 使用一次全局安装的两个 bundle：

- **原生 hook 插件（内含 dispatcher 调用）**：bundle 直接监听 DSH 的 `agent/created`、`tools/pre-execute`、`tools/post-execute`、`agent/turn-stopping`、`subagent/start`，把编辑事件转发给 `truss hook --host generic --route-by-project`；无 npm 依赖。它读取会话的 `parentSession` 与 `origin`，让 `origin=subagent` 的子会话继承父会话 write round 的编辑权限（只继承编辑；按协议不能 finish/renew，由父会话收尾）。dispatcher 用 `--route-by-project` 按实例注册表或项目/工作区 `hook.json` 把事件转发给对应实例的 `truss.exe` 与 dataDir；注册项必须有 `addr` 且通过 `/healthz` 核对（无应答或 pid/version 不一致的 stale 记录不参与路由）。旧 `--route-by-session` 隐式回退已移除，该 flag 现在只做 session 的 active round 校验与继承判定。
- **MCP 会话 router**：按每个 Agent 会话的 cwd 挂载对应实例的 `truss mcp`，Truss 会话与 Bot-Lienis 会话各自用 7777/7788 对应的 dataDir；没有路由的会话不会得到 Truss MCP。

实例注册表默认在 `<用户目录>/.truss/instances`（`TRUSS_INSTANCE_DIR` / `-instance-dir` 可改），宿主就绪时自动登记；旧宿主可用 `truss instance register` 补登记，但补登记时须确保 `<dataDir>/truss.addr` 存在或用 `-addr` 指定（无 `addr` 记录只列出、不参与路由）。显式 `truss.project/hook.json` 或 `<workspace>/.truss/hook.json` 可覆盖自动发现（多项目 workspace、未注册实例或指定 exe/dataDir）。启用 MCP router 前要停用旧的全局 `truss-mcp` row，避免同名工具冲突。旧 `--route-by-session` 隐式路由已移除：升级后需重新运行 `truss hook install --host dsh` 并重载/重启 DSH。见 [docs/agent-hooks.md](docs/agent-hooks.md) 与 devnote 0105/0108/0113/0115。原生 hook bundle 无 npm 依赖；router bundle 的 `@deepseek-ai/dsh-mcp-client` 必须与 DSH 运行版本精确匹配（读不到安装版本时默认回退 `0.4.0-rc.2`，可用 `-dsh-version` 指定）；按 Agent 挂载 MCP 需要 DSH >= 0.4.0-rc.1。

**确认生效**：新会话能看到 `[Truss hook]`；不开 round 改文件被拒，开好 write round 后放行；DSH 子会话继承父会话 write round 后可编辑。若没拦截，先检查会话是否重载；DSH 还要检查原生 hook 插件是否已安装并加载。工作台 **Hooks** 页只证明文件存在，不证明 DSH 插件已加载。

### 数据目录权限与受限环境

- 数据目录默认是 **exe 同级的 `.truss`**，可用 `-data` 或 `TRUSS_DATA` 覆盖；宿主与 CLI 必须使用同一个可写 dataDir。
- 看到 `Access is denied`、`写项目 token 失败`、`打开日志失败`、`创建实例锁失败` 时，先按**数据目录/沙箱权限问题**处理，不要当成项目损坏。Truss 启动时会预检并尽量自保自有 dataDir（可写/可删；Windows 上处理低完整性 / 继承的删除拒绝），只改这个目录树，不碰 exe 安装目录、项目源码或工作区根 ACL。
- 若当前令牌没有 `WRITE_DAC`/`WRITE_OWNER`（低权限/沙箱），Truss 无法自修：用普通终端启动宿主，或把 `-data`/`TRUSS_DATA` 指向可写目录，并让 CLI 用同一个值；Windows 可用 `icacls "<dataDir>"` 检查。DSH hook 的 dataDir 也要可写。

### 命令速查

**项目与宿主**

| 命令 | 作用 |
|---|---|
| `truss quickstart my-app` | 创建项目骨架：`truss.project/`、`ROADMAP.md`、`AGENTS.md`、`.devnote/`、`.codereview/` |
| `truss serve -daemon` | 后台启动本地宿主；`truss status` 查看，`truss stop` 停止 |
| `truss workbench` | 打开浏览器工作台（宿主需运行） |
| `truss` | 前台宿主 + `truss>` REPL（`-repl=false` 关闭） |

**Agent 开发循环**（纯问答 / 只读不需要 round）

```bash
truss twc context -workflow default -node check
truss twc round start -workflow default -node check --access write
truss run -workflow default .
truss twc round finish -round <round-id> -fencing <token> -outcome ok -summary "<摘要>"
```

同一项目同一时间只允许一个 write round；只读会话可以继续。run 失败时只看失败节点输出，修好重跑；不要手工重放已编排的检查。

**查看与扩展**

| 命令 | 作用 |
|---|---|
| `truss run list` / `truss run get <run-id>` | 查看运行记录 |
| `truss workflow list --available` / `truss workflow add devnote` | 内置 workflow：`default`（检查）、`devnote`（决策）、`cr`（评审）、`release`（发布） |
| `truss plugin install --builtin dev-workflow` | 安装内置插件（另有 `cr-ledger`；`site-workflow` 仅用于本站构建，不内嵌） |
| `truss explain P-018` / `truss docs quickstart` / `truss logs -lines 50` | 查规则 / 内置文档 / 日志 |

### 用插件

1. 启动宿主：`truss serve -daemon`。
2. 安装：内置插件用 `truss plugin install --builtin dev-workflow`（另有 `cr-ledger`；`site-workflow` 仅用于本仓库文档站构建，不再内嵌，需从 `truss-plugins/timeooout-site-workflow` 源码构建安装）；自己的或第三方 zip 用 `truss plugin install my-plugin.zip`。`truss plugin list` 查看已装插件。
3. 使用：
   - 直接调用：`truss plugin call <插件名> <工具名>`。
   - 放进 workflow：在 `truss.project/project.json` 的 `plugins` 里声明插件及版本，再在 workflow 加节点 `{"id": "<id>", "plugin": "<publisher>/<name>", "tool": "<Tool>"}`，然后 `truss run -workflow default .`。
4. 打开插件 UI：本机可直接访问 `/ui/<插件>/`（默认免登录，不依赖工作台）；也可用 `truss plugin ui <插件名>`（可写 `publisher/name`）或 `truss workbench` → 插件页 → **Open UI**；沙箱/无浏览器时用 `truss plugin ui <插件名> -no-open` 打印一次性 URL（60 秒内有效，过期重跑）。agent 装好带 UI 的插件后应主动把打开方式告诉你。

Windows 下 Truss 拉起的插件主进程以及 Python 探活 / venv / pip 辅助进程默认隐藏控制台窗口，不会每个插件弹一个黑框。

### 做插件

1. 新建 `hello-plugin/`，放两个文件：

`plugin.json`

```json
{
  "name": "hello-plugin",
  "version": "0.1.0",
  "publisher": "github.com/me",
  "tools": [{"name": "Hello", "description": "say hello", "inputSchema": {"type": "object"}, "outputSchema": {"type": "object"}}]
}
```

`plugin.py`

```python
from truss_sdk import Plugin, Tool, serve

serve(Plugin(name="hello-plugin", tools=[Tool("Hello", lambda data: {"hello": "world"})]))
```

2. 构建、安装、调用：

```bash
truss build --target=python hello-plugin        # 生成 .truss/.temp/hello-plugin-python.zip（自动注入 SDK）
truss plugin install .truss/.temp/hello-plugin-python.zip
truss plugin call hello-plugin Hello            # → {"hello": "world"}
```

放进 workflow 的方法同上：在 `project.json` 的 `plugins` 声明 `github.com/me/hello-plugin`（版本 `0.1.0`），再加节点 `{"id": "hello", "plugin": "github.com/me/hello-plugin", "tool": "Hello"}`，然后 `truss run -workflow default .`。

插件身份是 `publisher/name`，不同发布者可同名；Go / Wasm 目标、清单字段与权限见 [docs/manifest.md](docs/manifest.md) §8、[docs/sdk-capabilities.md](docs/sdk-capabilities.md)。

需要启动参数时，在 `plugin.json` 顶层加 `"args": ["--flag", "value"]`：它会写入成品清单的 `declared.runtime.args`；Python 追加在 `plugin.py` 之后，exec 作为进程参数，wasm 作为 WASI 参数。

## 核心概念

| 概念 | 一句话 |
|---|---|
| `truss.project/` | 项目声明、权限与 workflow 定义；`truss project check` 校验 |
| workflow | 按顺序执行的检查/动作节点；`truss run -workflow <id> .` |
| round | 编辑检查点；改文件前开 write round，改完 finish |
| run | 一次 workflow 执行记录，含每步状态、输出与错误 |
| host | 本机后台进程；执行 workflow、加载插件、提供工作台 |
| plugin | 可选扩展（工具 / 检查 / 界面）；用 `truss plugin` 管理 |

## 工作台

宿主运行时，本机可直接打开 `/workbench/`（默认免登录；`truss serve -require-local-auth` 可强制本机也登录）；也可执行 `truss workbench` 申请一次性 ticket 并打开浏览器控制台（严格模式/兼容方式）：查看 round、run 步骤、日志与审批，管理插件和 Hook。它只监听本机，不把 admin token 放进页面；写操作保留同源 Origin 与 CSRF 防护。详见 [docs/workbench.md](docs/workbench.md)。

## 文档

| 文档 | 内容 |
|---|---|
| [ROADMAP.md](ROADMAP.md) | 版本、里程碑、验收基线（唯一进度来源） |
| [docs/quickstart.md](docs/quickstart.md) | 安装、项目、agent 与模板详解 |
| [docs/agent-hooks.md](docs/agent-hooks.md) | Hook 安装、事件格式、模板配置 |
| [docs/dsh-plugin.md](docs/dsh-plugin.md) | DSH 插件 / bundle 编写、安装与排查（含 Truss 的 hook 与 MCP bundle） |
| [docs/workbench.md](docs/workbench.md) | 工作台页面与操作 |
| [docs/cli.md](docs/cli.md) | CLI 命令与参数 |
| [docs/architecture.md](docs/architecture.md) | 代码结构、数据布局、请求生命周期 |
| [docs/twc-schemas.md](docs/twc-schemas.md) | 项目、工作区与 workflow 规则 |
| [docs/manifest.md](docs/manifest.md) / [docs/sdk-capabilities.md](docs/sdk-capabilities.md) | 插件清单与 SDK |
| [docs/project-templates.md](docs/project-templates.md) / [docs/mcp.md](docs/mcp.md) | 项目模板 / MCP 接入 |
| [CONTRIBUTING.md](CONTRIBUTING.md) / [AGENTS.md](AGENTS.md) | 贡献流程、DCO 与 agent 约定 |

## 源码构建与贡献

需要 **Go 1.27+**；macOS 尚未验证。

```text
# Linux
go build -trimpath -ldflags "-s -w" -o bin/truss ./cmd/truss
./bin/truss version

# Windows PowerShell
go build -trimpath -ldflags "-s -w" -o bin\truss.exe .\cmd\truss
.\bin\truss.exe version
```

提交前检查：

```bash
gofmt -l cmd internal twc sdk truss-plugins   # 应为空
go vet ./...
go test ./...
go run ./cmd/truss project check .
go run ./cmd/truss workspace check .
```

贡献流程见 [CONTRIBUTING.md](CONTRIBUTING.md)，约定见 [CONVENTIONS.md](CONVENTIONS.md)，结构与依赖方向见 [docs/architecture.md](docs/architecture.md)。提交必须带 DCO 签名（`git commit -s`）。

发布由 `v*` tag 触发 GitHub Release（[release.yml](.github/workflows/release.yml)）；带 `-` 的 tag（如 `v2.7.6-alpha`）自动标为 prerelease。**每个版本发布前**在 [`.github/release-notes/<tag>.md`](.github/release-notes/) 写清“新增功能 / 修复的 bug / 兼容性与升级注意 / 验证”；涉及升级步骤或兼容性变化的版本（如 DSH 需重新运行 `truss hook install --host dsh` 并重载/重启 DSH）必须在“兼容性与升级注意”最前重点提示。release workflow 优先读取 tag 内或 `origin/main` 的该文件，缺失时才回退到自上个 tag 以来的提交列表。把说明文件更新推到 `main` 时，[release-notes-sync.yml](.github/workflows/release-notes-sync.yml) 会把内容同步到已存在的 Release，并保留原构建信息/校验和。本地可先跑 [scripts/release.ps1](scripts/release.ps1)；脚本会校验 Go 工具链与 CI 固定的 `1.27.5` 一致，以严格复现 exe 哈希。

## 安全边界

- 本地宿主只监听 `127.0.0.1`；内置校验只允许 `127.0.0.1`、`localhost`、`[::1]`。
- `admin.token` 是本机全权凭证；不要泄露，也不要把服务暴露到公网。
- Go / Python 插件拥有当前用户权限，不要运行不可信插件；Wasm 插件没有预开放文件系统或网络，见 [docs/sdk-capabilities.md](docs/sdk-capabilities.md)。
- 插件调用能力前需声明、项目允许并写入审计日志。

## 版本与路线图

<!-- BEGIN CR-LEDGER:README-CURRENT -->
当前 **v2.7.12-alpha**。版本规则：`alpha` / `beta.N` / `beta` / `rc.N` / `rc` / `release`，
只有满足 ROADMAP §0.2.2 的**新阶段边界**才按 MINOR+1 开始；阶段内的小更新/修复按 PATCH+1，不确定时按 PATCH。详细规则、当前里程碑与验收计数只看 [ROADMAP.md](ROADMAP.md)。
<!-- END CR-LEDGER:README-CURRENT -->
<!-- BEGIN CR-LEDGER:README-SUMMARY -->
当前为 **v2.7.12-alpha**：工作台 0117 体验升级（本机免登录与插件 UI 独立直开、Workflow 用途说明、Logs 双栏与解释、Hooks 编辑区重做）与 Workflow runs 性能修复（轻量摘要、首屏 50 条与按需详情、未变化跳重绘）；v2.7.12-alpha 后完成 0116 开发模式批次（v2-23～v2-27：三种开发模式与 AGENTS 托管块、architecture.json/arch-check、decision-gate/review-gate、plugin-check/plugin new、embedded/governance mode-boundary 与 framework dogfooding），独立 CR 2027-01-02（CR-397～CR-406）已验收通过（修复提交 `b2fad2e`，CR-397 二次加固），default workflow 最终 15 节点全通过；`v2-20`～`v2-22`（共享缓存 / 组件包 / 文件访问审计）保持延后；2027-01-02 follow-up `2027-01-02-02` 修复 Pages 评审版本元数据与 Windows M30 selfcheck 超时（`b447365`），验收通过。
<!-- END CR-LEDGER:README-SUMMARY -->

## 结构

<details>
<summary>点击展开包结构（开发参考）</summary>

```text
cmd/truss/                          程序入口与 CLI 边界（serve / build / run / project / workspace / mcp / twc / hook / workbench）；业务在 services 与 storage
internal/app/                       唯一组合根：启动顺序、生命周期与 stack 装配

# adapters — 外部协议边界
internal/adapters/httpapi/          HTTP 路由、Host 白名单、工作台 / 插件 Web UI 与旧 /demo/ 重定向
internal/adapters/mcp/              MCP 治理面（stdio JSON-RPC；含 round_start/round_finish/twc_context）

# host — 宿主进程与多项目运行时
internal/host/                      Host 基础：项目路径/ID、ProjectContext/ProjectRegistry、RuntimeManager、PluginRuntimeState、RunState、LoggedStore、能力/调度 host 构建、审批、activity、HTTP server 等

# services — 领域用例与 workflow builtin 服务
internal/services/archcheck/        架构规则静态检查与 arch-check builtin（规则在 twc/project）
internal/services/devbuiltins/      开发 workflow builtin（project-check / go-test / go-vet / cross-build / doc-sync / fix / consolidate）
internal/services/dshroute/         DSH 路由配置解析/发现、实例候选匹配与 workspace 歧义校验
internal/services/goalservice/      Goal 状态机：预算/重试/验收、goal 持久化与阶段推进服务
internal/services/hookconfig/       Hook 提示词模板配置（默认模板、校验、global/project 合并、渲染、原子存取）
internal/services/hookinstall/      Claude Code settings 合并、DSH 原生 hook 插件与 router bundle、DSH 项目路由配置生成
internal/services/instanceregistry/ 本机 Truss 实例注册表（读写、健康核对、实例视图、项目根发现与候选排序）
internal/services/modecheck/        embedded/governance 边界检查（EMBED-001/002、GOV-001/002）与 mode-boundary builtin
internal/services/plugincheck/      插件 manifest schema/文档/大小检查与 plugin-check builtin（SCHEMA-*/DOC-*/SIZE-*）
internal/services/pluginconfig/     插件有效配置合并（插件默认 < 项目；workspace 已按 0082 解绑）
internal/services/plugincatalog/    插件发现模型（列表摘要 / 工具 schema 详情 / 选择器解析；HTTP·MCP·CLI 共用）
internal/services/processgate/      framework 决策/大改 CR 门禁（decision-gate / review-gate；DEC-*/REV-*）
internal/services/projectcatalog/   项目目录/离线摘要模型与项目 ID 参数解析（在线/离线共用）
internal/services/projecttemplates/ 新项目/工作区治理骨架生成与模板归档 export/import（默认 project/workspace、治理模板、workflow 行渲染）
internal/services/recordsbuiltins/  标准记录 builtin（records-validate / index-build / index-check / CR record）
internal/services/roundhost/         Host round action、活动 run 互斥与 run 准入适配
internal/services/runhost/          workflow 单次 run 执行、异步入口、decision 等待与 journal 采集
internal/services/twcplan/          TWC planner 调用、候选校验、有限重试、apply/回滚

# storage — 磁盘布局与持久化
internal/storage/projectstore/      项目注册文件（root.txt/project.token）读写、列表与移除（唯一格式实现）
internal/storage/registry/          安装记录、哈希、zip 解析、Python 附加脚本
internal/storage/runstore/          workflow run.json 持久化、列表/查找、缓存淘汰与启动恢复

# platform — 运行时、调度与平台能力
internal/platform/build/            编译、AST 能力扫描、打包（exec/wasm/python）
internal/platform/capability/       能力网关（策略、路径约束）
internal/platform/datadir/          数据目录可写/可删预检、权限错误提示与 Windows ACL/完整性自保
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
twc/workspace/                      TWC 内核：WorkspaceSpec + workspace check（离线）；默认工作区 / runs 助手仅兼容导出，不参与生产运行时
twc/workflow/                       TWC 内核：WorkflowDAG 执行引擎
twc/planner/                        TWC 规划层契约：TwcPlan 请求/响应与 Planner 接口
twc/round/                          v2-09：stateVersion + round start/finish + lease/fencing/context/handoff（dataDir RoundJournal）

sdk/                                Go SDK（exec/wasm）与 sdk/python/truss_sdk.py
templates/                          旧内嵌演示模板（demo-web；/ 与 /demo/ 已重定向到 /workbench/，仅测试/历史保留）
tests/e2e/                          手工端到端冒烟脚本
truss-plugins/timeooout-site-workflow/  文档站构建/校验 Python 插件（含 MkDocs hook）
truss-plugins/timeooout-cr-ledger/      CR 台账 render/check/show Python 插件（独立；当前 cr.json 未引用，改 ledger 后直接运行 render/check）
truss-plugins/timeooout-dev-workflow/   仓库开发工作流 Python 插件；scripts/ 放自检与分发辅助脚本
docs/                               规格与专题文档
.devnote/                           决策与理由（为什么这么选）
.codereview/                        评审与验收归档（历史记录，不是当前进度）
```

</details>

## 许可与社区

[Apache License 2.0](LICENSE)；第三方组件见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 与 `LICENSES/`。
Python 工具链（PSF License）与 Go 工具链（BSD-3-Clause）按需由 runtime 下载、不随 Truss 二进制分发。
