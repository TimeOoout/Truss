# Truss

[![CI](https://github.com/TimeOoout/Truss/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/TimeOoout/Truss/actions/workflows/ci.yml)
[![GitHub Pages](https://img.shields.io/badge/GitHub%20Pages-online-blue?style=flat)](https://timeooout.github.io/Truss/)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue?style=flat)](LICENSE)
<!-- BEGIN CR-LEDGER:README-VERSION -->
[![Version](https://img.shields.io/badge/version-v2.7.0--beta-orange?style=flat)](ROADMAP.md)
<!-- END CR-LEDGER:README-VERSION -->
[![Go](https://img.shields.io/badge/go-1.27%2B-00ADD8?style=flat)](go.mod)

<!-- BEGIN CR-LEDGER:README-HEADER -->
> 对应版本：v2.7.0-beta（最后核对 2026-12-25）
>
> 进度、里程碑、验收基线的唯一事实来源是 [ROADMAP.md](ROADMAP.md)；本 README 只做入口。
<!-- END CR-LEDGER:README-HEADER -->

**Truss 是项目治理与架构维护的脚手架 + 多插件协作运行时。** 它把项目规格做成可校验的 TWC ( Truss Workflow Composer ) 契约，
用 Gate/Repair 做确定性治理，用 Core 调度插件、工作流与能力网关，再用 MCP/轮次协议让多会话开发可治理、可交接。

它不是：代码生成器、通用 Agent 平台 / 会话编排者、聊天机器人。

## 现在能做什么

- **插件契约与治理**：manifest 校验、安装期 Gate 修复、能力白名单与路径约束；
- **项目 / 工作区 / 工作流**：`truss.project/` 与 `truss.workspace/` 的 TWC L1 契约，`WorkflowDAG` 执行与运行历史；
- **按需插件运行时**：安装后按 Open/Close/ReapIdle 启停；跨插件调用 `plugin.call`、SDK 事件总线；
- **TWC planner**：`POST /v1/twc/plan`、`truss twc plan`、provider 配置、显式 `-apply`（备份/校验/回滚）；
- **三种 SDK 执行模式**：Go exec、Go wasm（wazero wasip1，stdio NDJSON 能力桥）、Python（标准库 SDK、
  自动下载/托管解释器、每插件 venv 依赖自检）；
- **开发流程模板**：`truss project init`（内置 `dev-workflow` / `minimal`，也支持外部目录模板）；
- **MCP 治理面**：`truss mcp`（project_check / check / repair dry-run / status / logs，以及 M30 round_start / round_finish / round_state / round_renew / twc_context）。
- **MCP 写工具（显式授权）**：`truss mcp -allow-write -addr 127.0.0.1:7777 -data .truss` 启用 workflow_run / run_list / run_get / run_answer / twc_plan / twc_apply / plugin_install / plugin_uninstall / plugin_open / plugin_close。
- **agent hook 与中途决策**：`truss hook`（session-start / pre-tool / post-tool 的 opt-in 防绕过 hook）与 workflow `decision` 节点（agent/human 暂停决策，`truss twc answer`）；见 [docs/agent-hooks.md](docs/agent-hooks.md)。
- **按需契约/文档**：`truss explain <RULE-ID>` 查规则、`truss docs <topic>` 查专题（plugin/workflow/schema/quickstart…）；MCP 同源 resources。
- **运行时权限审批（M32）**：`project.json.approvals` 开启后，插件可申请被 allowlist 拦截但已在 manifest 声明的能力；`truss approval list|approve|deny` / HTTP `/v1/approvals` / MCP `approval_list|approval_answer` 审批。
- **交互 REPL 与后台宿主（M33）**：默认终端启动宿主后进入 `truss> `（`run` / `status` / `plugin install --builtin ...` / `quit` 等复用 CLI）；`truss serve -daemon` 后台宿主（PID `<data>/truss.pid`、日志 `<data>/truss.log`）与 `truss stop`。
- **多项目共享宿主（M34/M35）**：数据默认在 exe 同级 `.truss`（`-data`/`TRUSS_DATA` 覆盖），全局插件共享；round 的 `rounds.json`、journal 与 `rounds.lock` 都归 dataDir 的 `projects/<projectID>/`，项目目录不因 round 生成 `.truss/`；`truss run --project <dir>` 从任意目录按项目加载 permissions/approvals/版本；REPL `project use <dir>`；每个项目独立 runtime（scheduler/host/tokens/approvals），不同项目 workflow（含插件）可并发。
- **独立演示模板**：`templates/demo-web/`（不内嵌令牌，手动填 token 仅存 sessionStorage）。

能力详情与限制：[docs/sdk-capabilities.md](docs/sdk-capabilities.md)、[docs/project-templates.md](docs/project-templates.md)、
[docs/agent-hooks.md](docs/agent-hooks.md)、[docs/mcp.md](docs/mcp.md)、[docs/cli.md](docs/cli.md)、[docs/architecture.md](docs/architecture.md)。

## 快速开始（Release / 单 exe）

下载 `truss` / `truss.exe` 后，不需要先 clone 仓库或安装 Go 就能创建语言无关项目。主路径是**创建骨架后交给 coding agent**：

```bash
truss version
truss quickstart my-app
cd my-app
truss project check .
```

把项目里的 `AGENTS.md` + `ROADMAP.md` 交给 coding agent 即可开始：agent 会按 `AGENTS.md` 的短协议推进（只读问答不需要 round，修改前 `truss twc context` → `round start`，改后 `truss run -workflow <id> .` → `round finish`）。需要常驻宿主或浏览器控制台时（由 agent 或你执行）：

```bash
truss serve -daemon           # 后台常驻宿主（前台交互可直接运行 truss）
truss status                  # 检查宿主与插件状态
truss workbench               # 登录并打开浏览器工作台
```

手动验证（进阶，可选）：宿主运行中执行 `truss run -workflow default .` 与 `truss run list`。

首次启动无子命令（当前目录没有 `truss.project`）会打印 `quickstart` / `help` 提示；未知子命令会报错退出（exit 2），不会静默启动宿主。`truss version`（或 `--version` / `-version`）离线打印版本。

- 初始只有内置 `default`（`project-check`），零网络零插件可运行
- `devnote` / `cr` / `release` 通过 `truss workflow list --available` / `truss workflow add <id>` 选用
- 第一方插件可离线安装：`truss plugin install --builtin dev-workflow|site-workflow|cr-ledger`
- agent：把项目根 `AGENTS.md` + `ROADMAP.md` 交给它；规则用 `truss explain <RULE-ID>`、文档用 `truss docs <topic>`
- 完整步骤与模板导入导出见 [docs/quickstart.md](docs/quickstart.md)

## 从源码构建（开发）

需要 **Go 1.27+**（macOS 尚未验证，不在当前支持矩阵）。宿主只应监听本机回环地址。

**Linux：**

```bash
go build -trimpath -ldflags "-s -w" -o bin/truss ./cmd/truss
./bin/truss                 # 默认 127.0.0.1:7777
```

**Windows（PowerShell）：**

```powershell
go build -trimpath -ldflags "-s -w" -o bin\truss.exe .\cmd\truss
.\bin\truss.exe             # 默认 127.0.0.1:7777
```

打开 <http://127.0.0.1:7777/demo/>（`/` 会 302 到 `/demo/`）可以直接在页面里校验/修复清单；平台命令与更多入口见 [docs/architecture.md](docs/architecture.md)。

**第一个项目（另开一个终端，宿主保持运行）：**

```bash
./bin/truss project init -template minimal ./hello-truss
./bin/truss project check ./hello-truss
./bin/truss run ./hello-truss
```

`truss project init` 默认生成 `dev-workflow` 模板（`check → fix → test`）；`-template minimal` 只生成 `project-check` 节点。
模板接口与自定义模板见 [docs/project-templates.md](docs/project-templates.md)。

**构建并安装插件（宿主保持运行）：**

```bash
./bin/truss build --target=python --out .truss/.temp truss-plugins/timeooout-site-workflow
./bin/truss plugin install .truss/.temp/<生成的插件包>.zip
./bin/truss plugin install --builtin site-workflow   # exe 内嵌 bundle，无需本地 zip
./bin/truss plugin list
./bin/truss plugin status
./bin/truss plugin open <name@version>
```

`plugin install` 也接受目录（按文件名排序安装其中全部 `*.zip`）或多个 zip，用于 bundle 安装；`plugin uninstall|close` 同样可用。命令通过运行中的宿主与 `-data` 的 `admin.token` 执行；未显式传 `-addr` 时先读取 `<data>/truss.addr`，读不到才回退 `127.0.0.1:7777`（显式 `-addr` 始终优先）。

**观测宿主与运行历史（宿主保持运行）：**

```bash
./bin/truss status                 # /healthz + 插件运行状态
./bin/truss logs -lines 50         # 最近事件（-json 可输出原始 JSON）
./bin/truss run list               # 运行历史
./bin/truss run get <run-id>       # 单个 run 详情（含 pendingDecision）
```

## 写一个插件

Go SDK 的最小插件（exec / wasm 共用源码）：

```go
package main

import (
	"context"
	"github.com/TimeOoout/truss/sdk"
)

func main() {
	sdk.Serve(sdk.Plugin{
		Name: "hello",
		Tools: []sdk.Tool{{Name: "Echo", Run: func(ctx context.Context, in []byte) ([]byte, error) {
			return in, nil
		}}},
	})
}
```

- `plugin.json` 里声明 `name`、`version`、`tools` 等，然后 `truss build --target=exec|wasm|python`；
- Python 插件入口固定为 `plugin.py`，同目录的 `sdk/python/truss_sdk.py` 可随构建打包；
- 三种模式的能力、venv `python.requiresPython/dependencies`、限制见 [docs/sdk-capabilities.md](docs/sdk-capabilities.md)
  与 [docs/manifest.md](docs/manifest.md)。

## 核心概念

| 词 | 含义 |
|---|---|
| manifest / plugin | 作者的声明与插件包；`declared` 是声明、`observed` 是构建/安装事实 |
| TWC L1 | 项目 (`twc/v1`) / 工作区 / 工作流的离线确定性契约；`truss project check` / `workspace check` |
| workspace / project | 自描述目录 `truss.workspace/`、`truss.project/`；运行时逻辑根 `plugin:` `project:` `run:`（workspace 已按 0082 解绑） |
| workflow | 拓扑 DAG，节点是 builtin 或 plugin+tool；输出槽位、运行目录、运行历史 |
| Gate / Repair | 安装期依赖图与能力规则校验；代价模型确定性修复 |
| 能力网关 | `fs.*` / `project.*` / `run.*` / `plugin.call` / `bus.*`，声明 + 项目 permissions + 审计（通用 capability API 保留 `workspace.*`，生产 runtime 不配置 workspace 根） |

## 结构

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
twc/round/                          M30：stateVersion + round start/finish + lease/fencing/context/handoff（dataDir RoundJournal）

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

依赖方向单向（逐包依赖表见 [docs/architecture.md](docs/architecture.md) §3）。包清单由 `internal/support/repocheck` 门禁测试
保证与 `internal/`、`twc/` 实际目录一致。

## 参与开发

### 开发环境与提交前检查

Linux：

```bash
gofmt -l cmd internal twc sdk        # 应为空
go vet ./...
go test ./...
go run ./cmd/truss project check .
go run ./cmd/truss workspace check .
```

Windows 命令相同（`gofmt`、`go` 在 PATH 中即可）。CI（`.github/workflows/ci.yml`）在 `ubuntu-latest` 与
`windows-latest` 跑 `go vet`、`go test`、`gofmt -l`（Linux）和 `project check` / `workspace check`。
手工 E2E 脚本在 [tests/e2e/README.md](tests/e2e/README.md)（不随 `go test` 自动跑，会写 `.cache/e2e-*`）。

### DCO 与提交

本项目采用 **Developer Certificate of Origin 1.1**（不要求 CLA）：每个提交都必须带

```text
Signed-off-by: Your Real Name <you@example.com>
```

用 `git commit -s` 自动追加；push 和 PR 的每个新 commit 都会由 `.github/workflows/ci.yml` 的 DCO job 检查。
详见 [CONTRIBUTING.md](CONTRIBUTING.md)、[AGENTS.md](AGENTS.md)。PR 模板在 `.github/pull_request_template.md`。

### 改代码时的约定

- 工程约束（文件头、测试、版本规则）见 [CONVENTIONS.md](CONVENTIONS.md) 与 [ROADMAP.md](ROADMAP.md) §0；
- 契约 / 规则变化同时更新 `ROADMAP.md`、[docs/twc-schemas.md](docs/twc-schemas.md) 或 [docs/manifest.md](docs/manifest.md)；
- 大决策写 `.devnote/`；评审 / 验收记录只追加编号，不覆盖历史；
- 新增第三方依赖必须在 `.devnote/` 论证并同步 `THIRD_PARTY_NOTICES.md` / `LICENSES/`。

## 安全与信任模型

> 安全边界提示：exec/Python 插件继承宿主环境变量（仅过滤 4 个 TRUSS_* 敏感键），python.dependencies 的 pip 构建钩子会以宿主当前用户权限执行；不要运行不可信插件/manifest，详见 docs/sdk-capabilities.md。

- HTTP 服务只应绑定 `127.0.0.1`；内置 `LocalHostOnly` 校验 `Host` 仅允许 `127.0.0.1` / `localhost` / `[::1]`
  （DNS rebinding 加固）；不要把端口暴露到局域网或公网。
- `admin.token` 是**本机全权凭证**：持有它可以调用 install / build / project run / twc plan apply 等管理端点，
  `dir` 参数可指向任意项目目录；请按本机全权密钥保护它。
- 插件能力必须先声明 + 通过项目 permissions 白名单，能力调用写审计日志；workspace 已按 0082 解绑，不参与运行时权限；
- exec 是子进程（弱隔离，能力网关靠约定 + 审计）；wasm 使用 wazero/WASI，无 preopen/网络（能力经 stdio 桥）；
  Python 插件运行在用户解释器 + 每插件 venv。具体限制见 [docs/sdk-capabilities.md](docs/sdk-capabilities.md)。
- 安全问题请先私下联系维护者（不要先公开 issue）。

## 文档地图

| 文档 | 内容 |
|---|---|
| [ROADMAP.md](ROADMAP.md) | 版本、里程碑、验收基线（唯一进度来源） |
| [docs/architecture.md](docs/architecture.md) | 包结构、数据布局、请求生命周期 |
| [docs/manifest.md](docs/manifest.md) | 清单字段与规则 |
| [docs/twc-schemas.md](docs/twc-schemas.md) | 项目 / 工作区 / 工作流 TWC schema 与 P-*/W-* 规则 |
| [docs/sdk-capabilities.md](docs/sdk-capabilities.md) | Go exec / wasm / Python SDK 能力矩阵 |
| [docs/project-templates.md](docs/project-templates.md) | `truss project init` 模板接口 |
| [docs/licenses.md](docs/licenses.md) | 许可证与第三方依赖记录 |
| [CONTRIBUTING.md](CONTRIBUTING.md) / [AGENTS.md](AGENTS.md) | 贡献流程与 DCO |
| [.devnote/](.devnote/) / [.codereview/](.codereview/) | 决策与理由 / 评审与验收归档 |

## 版本与路线图

<!-- BEGIN CR-LEDGER:README-CURRENT -->
当前 **v2.7.0-beta**。版本规则：`alpha` / `beta.N` / `beta` / `rc.N` / `rc` / `release`，
只有满足 ROADMAP §0.2.2 的**新阶段边界**才按 MINOR+1 开始；阶段内的小更新/修复按 PATCH+1，不确定时按 PATCH。详细规则、当前里程碑与验收计数只看 [ROADMAP.md](ROADMAP.md)。
<!-- END CR-LEDGER:README-CURRENT -->
<!-- BEGIN CR-LEDGER:README-SUMMARY -->
当前为 **v2.7.0-beta**：第十八轮 CR-371～CR-374 验收通过；0096 插件 Web UI、0097 rounds.lock 迁移、0098 惰性 round/write+read access、0099 只读工作台（登录/ticket/cookie/双语）已实现；0100 便携开发包设计已归档待后续；0101 工作台受控控制台 Slice 1 已实现（审批、停止 active run、自动刷新/反馈）；0101 Slice 2–5 已实现（Rounds/Run 详情与控制、插件管理、Hooks 提示词模板配置、Goals 控制与 SSE）。 第十九轮 CR（CR-375～CR-383，9 条）9 条已修复待独立复验（round `2026-12-25`）。
<!-- END CR-LEDGER:README-SUMMARY -->

## 许可与社区

[Apache License 2.0](LICENSE)；第三方组件见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 与 `LICENSES/`。
Python 工具链（PSF License）与 Go 工具链（BSD-3-Clause）按需由 runtime 下载、不随 Truss 二进制分发。
贡献即表示同意按 Apache-2.0 授权并遵守 DCO 1.1（见 [CONTRIBUTING.md](CONTRIBUTING.md)）。
