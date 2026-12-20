# 0078 · 单 exe 项目起步（release 收口）：语言无关的 starter、内建 workflow 与 agent 契约目录

- 日期：2026-12-20（同日修订：删除 Go/源码脚手架假设，改为语言无关 + 内建 workflow）
- 状态：已定（架构；实现尚未开始）
- 对应里程碑：M31（v2 release 收口）
- 版本：`v2.5.0-alpha → v2.5.1-alpha`（只改文档/决策，不动代码）

## 背景

对外 release 要在**新环境、只有一个 `truss.exe`** 的情况下开始一个项目。上一版草案把 Go 源码脚手架塞进 starter（`go-service` + `go.mod/main.go`）；那是错的：

- Truss 的职责是管理**架构契约、workflow 编排、devnote、CR、检查点**，不是某种语言的脚手架或测试运行器；
- 用 Truss 的项目可以是任意语言；默认模板不应该含 `go-test` / `go-vet` / `cross-build` / `fix`（gofmt）这类语言内置任务；
- 与 agent 对接时，agent 不应靠整篇系统提示记住 schema、P-*/M-* 错误编号与插件设计规范；规则应可查询、可校验、可追溯，上下文只放必要协议与指针；
- `truss project init` 现在只生成 `truss.project/`；新用户还要知道先启动宿主、插件 zip 从哪来、要写哪些 workflow。

## 目标 / 非目标

目标（离线地板）：

- 只带一个 exe、无仓库 checkout、无网络，也能创建并校验一个可自描述的语言无关项目：
  - `truss.project/`（契约 + 一组内置 workflow）
  - `truss.workspace/workspace.json`（自引用）
  - `.devnote/`、`.codereview/`、`.gitignore`、短 `AGENTS.md`
  - **不生成 `main.go` / `go.mod` / `package.json` 等实现语言文件**
- 宿主启动后即可用内建 workflow 做 Truss 擅长的事：契约检查、记录架构决策（devnote）、CR 流程、release 决策；
- 提供内嵌的**契约/规则目录**给 agent 按需查询，而不是把所有 schema、错误编号、插件规范塞进提示词；
- 第一方插件以可选内嵌 bundle 分发（`plugin install --builtin`），不隐藏后台 daemon，不在 new 时自动安装插件。

非目标：

- 不把 Go/Python/Node 工具链打进 exe；
- 不生成特定语言源码、不运行特定语言测试、不把 Go 模板当默认 starter；
- 不做远程模板商店、自动更新、云端编译；TWC L1 schema 本身不因本决策改变。

## 决策

### 1. `project init` 与新入口分离

- `truss project init` 保持现状：只写 `truss.project/` 的 TWC 契约（已有外部模板契约/测试不动；其 `dev-workflow` 是 Go 专属示例，不作为新用户默认路径）。
- 新增 **`truss new <dir>`** 作为对外项目起步入口：
  1. 从 exe 内嵌的 starter 或本地 starter 目录读取**语言无关骨架**，不执行 starter 里的脚本；
  2. 写入 `truss.project/`、`truss.workspace/`、`.devnote/`、`.codereview/`、`.gitignore`、短 `AGENTS.md`；
  3. 写入至少一组内置 workflow（见 §2），并做 `project.CheckProjectDir` + `workspace.CheckDir`，失败回滚；
  4. 拒绝覆盖非空目录（除非显式 `--force`）；不启动宿主、不安装插件、不创建 `.truss/`；
  5. 打印下一步命令（先离线 `project check`，然后启动 `truss`，再 `truss run -workflow ...`）。
- starter 包格式仍是 `starter.json` + `files/` 的树（内嵌或本地目录/zip），但**`files/` 没有语言源码要求**；只有 `truss.project/` 与 `truss.workspace/workspace.json` 是必需骨架。`{{name}}` 替换沿用旧规则。

### 2. 内建 workflow（语言无关，随 exe 分发）

`truss new` 写入 `truss.project/workflows/` 的内建 workflow 模板，统一只用语言无关的 builtin 与 `decision` 节点（agent/human 暂停点），不引用 `go-test` / `go-vet` / `cross-build` / `fix`。第一版集合：

| workflow | 节点（概念） | 用途 |
|---|---|---|
| `default` | `project-check` | 最低依赖：契约校验；`minimal` starter 也只用它 |
| `devnote` | `project-check → decision(agent: 写/更新 devnote) → project-check` | 让 agent 在长任务中途记录决策（备选、取舍、后果） |
| `cr` | `project-check → decision(agent: 独立评审并写 `.codereview/<round>/README.md`) → builtin cr → decision(human: 验收) → builtin cr-fix` | 语言无关的 CR 编排：评审/记录门禁/人验收；builtin cr/cr-fix 只检查归档记录 |
| `release` | `project-check → decision(agent: 更新文档/发布说明) → decision(human: 发布批准) → project-check` | 对外发布前的文档/批准流程 |

- 这些是**可编辑的 workflow JSON 模板**，不是运行时魔法；项目可增删节点或加自己的插件工具。
- 语言的测试/构建由项目自己决定：可写一个插件节点、或让 `decision(agent)` 在会话中执行语言对应验收命令并回报；Truss 不内置语言测试任务作为新项目默认。
- `go-test` / `go-vet` / `cross-build` / `fix` / `doc-sync` 等保留给 Truss 仓库自举或 Go 示例，不进入语言无关 starter。
- 含 `decision` 的 workflow 需要有人在 run 等待时回答（另一个终端 `truss twc answer`、HTTP 或另一个 MCP 客户端）；这是已知交互模型，不把 Truss 变成会话托管器。

### 3. Agent 的契约知识：按需可查，不塞进提示词

**不要让 agent 记住全部 schema / 错误编号 / 插件规范**；但规则必须对 agent 可发现、可理解、可验证：

- **校验结果是主入口**：`project check` / `truss check` / `truss build` 的诊断已有 `ruleId`、`severity`、`path`、`message`；后续每个规则补上文档定位/修复提示（不复制大段规范）。
- **契约/规则目录**（实现时新增，同一份数据供 CLI 与 MCP 使用）：
  - CLI：`truss explain <RULE-ID>`（例 `truss explain P-017`）、`truss docs plugin` / `truss docs workflow`（或等价入口）；
  - MCP：`resources/list` + `resources/read` 暴露 `truss://schema/twc`、`truss://schema/plugin-manifest`、`truss://rule/P-017`、`truss://guide/plugin`、`truss://guide/workflow`；工具返回的校验错误带同一 ruleId/链接；
  - 规则文本以现有 `docs/twc-schemas.md`、`docs/manifest.md`、`docs/sdk-capabilities.md` 为源生成目录，CI 检查两者不漂移（不手写第二份）。
- **短 `AGENTS.md`（由 `truss new` 写入）只放协议与指针**：
  - 如何选 workflow / `truss twc context` / `round start` / `truss run` / `round finish`；
  - 失败时读 ruleId，用 `truss explain <id>` 或 MCP resource 查，不要静默重试；
  - 需要写插件时先读 `truss docs plugin` / MCP `guide/plugin`；
  - 完整 schema、P-*/M-* 清单、插件字段规范都不复制进 AGENTS.md。
- `truss hook` 的 session-start 注入同样的短协议/指针；`twc_context` 按节点注入必要 nodeSpec 与相关 rule 链接，不注入整本手册。
- 对写插件：SDK 示例 + manifest schema + `truss check`/`truss build` 的结构化反馈 + `docs plugin` 指南即足够；agent 无需预先记住 G-*/M-*/W-*/P-* 编号。

### 4. 第一方 bundle

- release 构建把第一方插件 zip 作为 `bundles/<name>/...` 内嵌；`truss plugin install --builtin <id>` 走与普通 zip 相同的 Gate/哈希/注册表路径；不自动安装、不自动启动。
- Python 插件仍按 M11：本机 Python 或托管下载；不把工具链含进 exe。语言无关 starter 不依赖 Python。

### 5. 新环境使用路径

```text
truss.exe new my-app                 # 无宿主、无网络；语言无关骨架 + 内建 workflow
cd my-app
truss.exe project check .            # 离线；读取 P-* 诊断指引
truss.exe                            # 前台启动宿主（创建 .truss/、admin.token）
truss.exe run -workflow default .    # 另一个终端；语言无关 builtin 流程
truss.exe run -workflow devnote .    # 到 decision 节点按提示回答
```

（`default`/`devnote` 等 workflow 名称可按实现验收微调；核心是随 exe 内嵌、语言无关、用 decision 调 agent/human。）

## 备选方案（修订后）

| 方案 | 说明 | 取舍 |
|---|---|---|
| A. 扩展 `project init` 写语言脚手架 | 把 starter 当语言模板 | Truss 变成多语言脚手架/测试器，超职责；拒绝 |
| B. 只做 Go starter | 快但不通用 | 与“任意语言、只管理架构/编排/devnote/CR”冲突；拒绝 |
| C. **语言无关 `truss new` + 内建 workflow 集 + 契约目录（采用）** | 新环境起点是治理骨架；语言动作由项目插件/agent 决定；规则按需查询 | 需新增 starter/workflow/契约目录，但符合定位且离线可用 |
| D. 首次运行联网拉模板/规则 | 生态灵活 | 离线新环境不可用，信任链未做；后续可选叠加 |

## 影响 / 实施顺序（后续单独提交）

1. **内建 workflow 模板 + 语言无关 starter + `truss new`**（含 workspace 自引用、失败回滚、含 decision 的模板校验）。
2. **规则/文档目录按需查询**：`truss explain` + `truss docs` + MCP resources（从现有文档/规则生成并 CI 防漂移）；生成短 `AGENTS.md`。
3. **第一方 bundle 内嵌 + `plugin install --builtin`**（复用现有 zip 安装路径）。
4. **release smoke**：干净目录仅放 exe，无网络跑 `new` → `project check` → 启动宿主 → `run default`；确认无任何 Go/Python 文件要求和 Go builtin 依赖。

## 后果

- 新用户只有 exe 就能创建语言无关的 Truss 项目骨架和内置 workflow；不需要事先有仓库、模板目录、插件 zip 或某种语言工具链。
- Truss 不伪装成语言脚手架/测试运行器；Go 专属 builtin/template 仅保留为 Truss 自举或示例。
- agent 的提示保持短：规则由 validator + `explain`/MCP resource + 文档目录按需提供，减少上下文占用和漂移。
- 含 decision 的默认 workflow 需要外部回答者；若要让单一 agent 同步自答，后续需要异步/恢复式 run（不在本决策范围）。
