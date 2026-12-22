# 0078 · 单 exe 项目起步（release 收口）：语言无关 starter、ROADMAP SSOT、可选 workflow 与模板导入导出

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0078",
  "title": "单 exe 项目起步（release 收口）：语言无关 starter、ROADMAP SSOT、可选 workflow 与模板导入导出",
  "date": "2026-12-20",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-20（同日修订 2：加入 ROADMAP 唯一事实来源、可选内建 workflow、template export/import）
- 状态：已落地（M31 完成：new/quickstart/help/workflow/template/explain·docs/roadmap check/第一方 bundle/clean-exe smoke 均完成）
- 对应里程碑：M31（v2 release 收口）
- 版本：`v2.5.0-alpha → v2.5.1-alpha`（只改文档/决策，不动代码）

## 背景

对外 release 要在**新环境、只有一个 `truss.exe`** 的情况下开始一个项目。Truss 是**语言无关的项目治理层**：管理架构契约、workflow 编排、ROADMAP、devnote、CR、检查点；不是某种语言的脚手架/测试器。

额外约束：

- 项目需要一份 **ROADMAP.md**，作为整个项目的唯一事实来源；
- **所有 builtin workflow 都是可选的**，不能因为 `truss new` 就强制全部装进项目；
- 需要 **template 导出/导入**，模板能带走项目配置、workflow、plugin 源码等，且可在另一个环境复现。

## 目标 / 非目标

目标（离线地板）：

- 只带一个 exe、无仓库 checkout、无网络，也能创建并校验可自描述的语言无关项目：
  - `truss.project/`（契约 + 至少一个生成的最小 workflow）
  - `truss.workspace/workspace.json`（自引用）
  - `ROADMAP.md`（项目唯一事实来源）
  - `.devnote/`、`.codereview/`、`.gitignore`、短 `AGENTS.md`
  - **不生成 `main.go` / `go.mod` / `package.json` 等实现语言文件**
- 内建 workflow 是 exe 里的**可选目录**，由用户挑选用不用；`truss new` 只写满足 TWC 最低契约的那个 workflow；
- 项目模板可导出为单个 archive 并导入，包含项目配置、workflow、ROADMAP/AGENTS 模板、声明的 plugin 源码、可选项目文件；
- 提供内嵌的契约/规则目录给 agent 按需查询，不把全部 schema/错误编号/插件规范塞进提示词；
- 第一方插件以可选内嵌 bundle 分发（`plugin install --builtin`），不隐藏后台 daemon，不在 new 时自动安装插件。

非目标：

- 不把 Go/Python/Node 工具链打进 exe；不生成特定语言源码、不运行特定语言测试；
- 不做远程模板商店、自动更新、云端编译；TWC L1 schema 不因本决策改变；
- template import 不执行模板内任何脚本、不自动 build/install plugin。

## 决策

### 1. `project init`、`truss new workspace` 与 `truss new project`

- `truss project init` 保持现状：只写 `truss.project/` 的 TWC 契约。其 `dev-workflow` 是 Go 专属示例，不作为新用户默认路径。
- `truss new` **必须显式区分子命令**，不再用 `truss new <dir>` 猜是 workspace 还是 project：
  - **`truss new workspace <dir>`**：创建 workspace 骨架 `truss.workspace/workspace.json`（name/description，projects 为空）、`shared/` 占位；不创建 `truss.project/`，不生成语言源码。打印下一步如何 `truss new project`。
  - **`truss new project <dir> [--template <id|dir|zip>] [--workflow <id>...] [--agents <file>]`**：创建完整语言无关项目骨架（`truss.project/`、`truss.workspace/` 仅按需、`ROADMAP.md`、`.devnote/`、`.codereview/`、`.gitignore`、短 `AGENTS.md`）。
    - 从目标目录向上查找已有 `truss.workspace/`：有则把项目（id/path）登记进该 workspace 的 `workspace.json.projects`（校验 workspace，失败回滚）；
    - 没有则在该项目根创建**同址单项目 workspace**（`truss.workspace/workspace.json` 自引用），让单 exe 一步即可开始一个自描述项目；
    - 模板带的 `truss.workspace/` 仅在无已有 workspace 时写入；已有 workspace 时只合并登记，不覆盖 workspace 配置。
  - 两者都拒绝覆盖非空目标（除非显式 `--force`）、不启动宿主、不安装插件、不创建 `.truss/`、不执行模板脚本。
  - `truss new` 缺子命令/参数时打印帮助并退出 2；不隐式当成 project。
- `truss new project` 只写一个合同要求的最小 workflow（`workflows/default.json`，节点 `project-check`）；其它内建 workflow 可选，不默认复制；写后做 project/workspace/ROADMAP 结构校验，失败回滚。

### 1.1 每个新项目必须带 `AGENTS.md`（agent 的首屏入口）

`truss new project`（以及 `truss quickstart`）始终生成项目根 `AGENTS.md`（文件名按仓库既有约定大写；用户口语的 agent.md 统一为 `AGENTS.md`）。优先级：

1. **显式 `--agents <file>`**：用户给的文件原样复制到 `AGENTS.md`（不替换变量、不解释内容；UTF-8 文本、非空、大小上限校验）；
2. 否则 **template 里的 `AGENTS.md`**（模板作者提供的项目专用入口）；
3. 否则 **exe 内嵌默认模板**，用项目名渲染。

- 校验失败在写入任何项目文件前报错；模板 `import` 同样以 `files/AGENTS.md` 为准。
- 内嵌默认 `AGENTS.md` 是**短协议 + 指针**，不复制 schema/错误编号/插件规范：
  - 先读 `ROADMAP.md`（唯一事实来源）；查看启用 workflow：`truss workflow list`（初始 starter 只有 `default`；`devnote`/`cr`/`release` 需要 `workflow add`）；
  - 流程：选 workflow → `truss twc context -workflow <id> -node <入口>` → `truss twc round start -workflow <id> -node <节点>` → 工作 → `truss run -workflow <id> .` → `truss twc round finish ...`；
  - 失败读校验输出的 `ruleId`，查 `truss explain <RULE-ID>` / MCP resource，不静默重试；写插件前读 `truss docs plugin`；
  - 决策/长任务用 workflow `decision` 节点；回答用 `truss twc answer -run ... -node ... -answer ...`（或宿主 API/另一个 MCP 客户端）；需要防绕过 hook 时看 `docs/agent-hooks.md` / `truss hook`；
  - 不把状态写进 AGENTS（状态只看 ROADMAP）。
- 用户把 `AGENTS.md` 交给 agent（或让 agent 读它）即可开始项目；这不需要任何语言工具链或网络，agent 只需能运行 `truss` CLI / 访问 Truss 的 MCP/hook。

### 1.2 help / list（统一命令目录）

- `truss help`（以及 `truss --help`）列出全部顶层命令与一句用途；`truss help <command>` / `truss <command> --help` 显示参数与示例。**裸 `truss` 仍然启动宿主**，不改成 help。
- 选择型命令提供 `--list`：`truss new project --list` 列出内嵌 starter 与本地 starter/template；`truss new workspace --list` 列出可选 workspace 骨架（首版一个标准骨架）；`truss workflow list` 列出项目已启用 workflow，`--available` 列出 exe 内可选的内建 workflow 目录。
- help/list 文本由单一命令注册表生成，测试保证每个顶层子命令都出现在 `truss help` 中，避免 help 与实现/README 漂移。

### 2. ROADMAP.md = 全项目唯一事实来源（SSOT）

`truss new` 在项目根生成 `ROADMAP.md`（Markdown，人可读，结构固定、可机检）。它是项目级状态/方向/交付的唯一事实来源：

- 必须含：
  - 顶部元信息：项目名、当前版本/阶段、当前目标/焦点、最后更新；
  - 里程碑表（编号、标题、状态、说明）；
  - workflow 索引（哪些 workflow 是当前项目启用的，链接到 `truss.project/workflows/<id>.json`）；
  - 决策索引（链接 `.devnote/`）；
  - CR/验收入口（链接 `.codereview/STATUS.md` 或最新轮次，若有）；
  - 变更记录（倒序，日期 + 变化 + 验证证据）。
- **规则**：只有 ROADMAP 写“现在做到哪、下一步、当前版本/里程碑状态”；README/docs/devnote/CR 只写理由、细节和历史证据，不复制进度结论（可以链接 ROADMAP）。生成的派生视图必须标注来自 ROADMAP。
- 机检：新增 `roadmap-check` 校验（内置函数/CLI `truss roadmap check` 待实现）：顶部字段存在、版本格式、表格/链接不悬空；`project check` 不把 ROADMAP 当 TWC schema，而是 `truss new` 写入后校验 + 可选 workflow 节点调用。
- 版本：新项目从 `v0.1.0-alpha` 开始（或模板声明初始值）；发布 tag/README/构建版本从 ROADMAP 的当前版本读取，避免多份版本真相。本仓库现有 `cr_ledger` 生成的 ROADMAP/README 块视为派生视图；对普通新项目默认不引入 ledger，ROADMAP 本身就是事实源。

### 3. 内建 workflow 可选目录

- exe 内嵌 **workflow 目录模板**（可编辑 JSON）：`default`（project-check）、`devnote`、`cr`、`release` 等，全部走语言无关节点：builtin `project-check` / `cr` / `cr-fix` 与 `decision(agent|human)`；**不引用** `go-test` / `go-vet` / `cross-build` / `fix` / `doc-sync` 等 Go/自举专属 builtin。
- `truss new` 只生成最小合同 workflow（`default` = project-check），因为 TWC 要求至少一个 workflow。**其余 builtin workflow 全部是可选安装**：
  - 例如 `truss workflow list` 列出 exe 内可用的内建目录模板；
  - `truss workflow add <id> [--id <name>]` 或 `truss new --workflow devnote,cr` 把选中的目录模板复制进项目 `truss.project/workflows/` 并校验（命令名暂定，实现时定稿）；
  - 不自动安装；用户可改任何内建 workflow 的 JSON。
- 含 `decision` 的 workflow 需要外部回答者（`truss twc answer` / HTTP / 另一个 MCP 客户端）；这是已定的交互模型，不把 Truss 变成会话托管器。
- 语言测试/构建由项目自己决定：写插件节点，或让 `decision(agent)` 在会话中执行语言对应验收命令并回报。`go-test` 等保留给 Truss 仓库自举/Go 示例，不是新项目默认。

### 4. Agent 的契约知识：按需可查，不塞进提示词

- **校验结果是主入口**：`project check` / `truss check` / `truss build` 诊断带 `ruleId`、`severity`、`path`、`message`；规则补文档定位/修复提示。
- **契约/规则目录**（CLI 与 MCP 同源）：
  - CLI：`truss explain <RULE-ID>`（例 `truss explain P-017`）、`truss docs plugin` / `truss docs workflow`；
  - MCP：resources `truss://schema/twc`、`truss://schema/plugin-manifest`、`truss://rule/P-017`、`truss://guide/plugin`、`truss://guide/workflow`；工具返回的诊断带同一 ruleId 链接；
  - 规则文本以 `docs/twc-schemas.md`、`docs/manifest.md`、`docs/sdk-capabilities.md` 为源生成，CI 防漂移，不手写第二份。
- 短 `AGENTS.md`（`truss new` 写入）只放协议与指针：选 workflow / `twc context` → `round start` → `truss run` → `round finish`；失败读 ruleId 查 `truss explain` 或 MCP resource；写插件前读 `truss docs plugin`；不复制整本 schema/规则表。
- `truss hook` 的 session-start 注入同样短协议/指针；`twc_context` 按节点注入 nodeSpec + 相关 rule 链接。

### 5. Template 导出 / 导入（含插件源码）

采用单一模板格式 `truss-template/v1`（zip 或目录），与内嵌 starter 同构；`truss new project --template <id|dir|zip>` 与 `truss template import` 共用同一校验/落盘实现。

```text
template.json           # 元信息与文件/插件声明
files/                  # 要写入目标项目根的文件树
  truss.project/        # project.json + workflows/*.json + gap-plugins/...（必需）
  truss.workspace/workspace.json
  ROADMAP.md
  AGENTS.md
  .devnote/README.md
  .codereview/README.md
  truss-plugins/<publisher>-<name>/   # plugin 源码（plugin.json + 源码/构建文件）
  ...任意可选项目文件（不要求语言，不运行）
template.json:
{
  "schemaVersion": "truss-template/v1",
  "id": "team-governance",
  "version": "0.1.0",
  "description": "...",
  "requires": {"truss": ">=v2.5.1-alpha"},
  "plugins": [
    {"ref": "github.com/timeooout/dev-workflow@1.0.0", "path": "truss-plugins/timeooout-dev-workflow"}
  ],
  "include": ["ROADMAP.md", "AGENTS.md", ".devnote/**", ".codereview/README.md"]
}
```

- **`truss template export <project-dir> [-o <file>.truss-template.zip] [--include <path>...]`**
  - 固定包含 `truss.project/`、`truss.workspace/workspace.json`、`ROADMAP.md`、`AGENTS.md` 及声明的 project 文件；`include` 默认可含 `.devnote/` 模板骨架、`.codereview/` 模板骨架、项目源码/文档等；
  - 自动/按项目根 `truss.template.json` 声明收集 plugin 源码：项目引用的 plugin（`project.json.plugins` 的 ref）应在模板中声明 `path`（例如 `truss-plugins/timeooout-dev-workflow`）；找不到源码时 export 报错并列出缺失 ref（不静默导出残缺模板）；
  - **排除**：`.truss/`、`runs/`、`.git/`、`.cache/`、二进制/构建输出、admin token/secret 等运行态/敏感文件（明确 deny-list，无法 override）；
  - export 不编译插件；源码原样打包，`template.json` 记 ref/path/版本；zip 条目只用相对安全路径（无绝对路径/`..`/symlink）。
- **`truss template import <archive|dir> <target-dir>`**（等价于 `truss new project --template <archive|dir> <target-dir>`，只是入口不同）：
  - 先读 `template.json` 并校验 schema/path；拒绝 zip-slip、symlink、超限、未知/不支持版本；
  - 写 `files/` 到目标目录（空目录或显式 `--force`），替换 `{{name}}` 为项目名；**不执行任何脚本、不自动 build/install 插件**；
  - 写后跑 `project check` + `workspace check` + ROADMAP 结构校验；失败回滚本次写入；
  - 输出下一步：`project check`、启动宿主、按模板 plugin 列表逐个 `truss build <source-dir>` → `truss plugin install <zip>`（build/install 需要对应语言工具链时明确提示；或用内嵌 bundle）。
- 模板不改变 TWC schema；`plugins[].path` 指向 `files/` 内的源码目录（不作为 runtime 安装目录，运行时仍装到 `.truss/plugins/`）。

### 6. 第一方 bundle 与工具链边界

- release 构建可把第一方插件 zip 作为 `bundles/<name>/...` 内嵌；`truss plugin install --builtin <id>` 走普通 zip 同款 Gate/哈希/注册表路径；不自动安装、不自动启动。
- Go/Python 工具链不内嵌；`new/default` 的 `project-check` 完全离线可用；template 内含的插件源码需要按项目语言自行 build（或使用内嵌 bundle 的预构建包）；缺失时明确报错/提示。

## 新环境最小路径

```text
truss.exe new project my-app         # 离线：语言无关骨架 + ROADMAP.md + default 最小 workflow
cd my-app
truss.exe project check .            # 离线
truss.exe help                       # 全部命令一览
truss.exe new project --list         # starter 列表
truss.exe                            # 前台启动宿主
truss.exe workflow list --available  # 可选内建 workflow 目录
truss.exe workflow add cr            # 可选：复制进项目
truss.exe run -workflow default .    # builtin project-check 即可运行
truss.exe template export . -o my-app.truss-template.zip   # 导出含配置/workflow/ROADMAP/plugin 源码
truss.exe template import my-app.truss-template.zip other-copy
# 独立 workspace：
truss.exe new workspace my-ws
truss.exe new project my-ws/app
```

### 7. Quickstart（单 exe 第一次使用）

新增 `docs/quickstart.md`（面向首次使用者）并提供便捷入口 **`truss quickstart [dir]`**：等价于按默认参数执行 `truss new project <dir>`，成功后在终端打印一张精简的下一步卡片（不启动宿主、不安装插件）；不引入新的模板格式。`truss quickstart` 接受与 `new project` 相同的 `--template` / `--workflow` / `--list`。

#### 人类用户的 5 分钟路径（离线地板）

```text
truss.exe help                         # 命令总览
truss.exe new project hello            # 语言无关骨架 + ROADMAP.md + default 最小 workflow
cd hello
type ROADMAP.md                        # （Unix: cat ROADMAP.md）项目唯一事实来源；改目标/里程碑在这里
truss.exe project check .              # 离线：OK
truss.exe                              # 终端 A：前台启动宿主，保持运行
# 终端 B：
truss.exe run -workflow default .      # builtin project-check；输出 runId / 结果
truss.exe run list                     # 看运行历史
truss.exe workflow list --available    # devnote / cr / release 等内建 workflow 全部可选
truss.exe workflow add devnote         # 可选：复制到 truss.project/workflows/
```

- 前 3 步不需要宿主/网络/Go/Python；`default` 只含 builtin `project-check`。
- 不生成任何实现语言文件；项目可以继续用任意语言写代码，Truss 只管理契约、workflow、ROADMAP、devnote、CR。
- `ROADMAP.md` 是状态唯一事实来源；README/文档不复制进度结论。
- 需要语言测试时由项目加插件节点或 `decision(agent)` 在会话里执行验收；Go 示例不作为默认。

#### Agent 用户路径

1. `truss new project hello --agents ./team/AGENTS.md` 可用团队自己的 AGENTS；省略时生成内嵌默认（或使用 template 的 AGENTS）。生成的短 `AGENTS.md` 只包含协议与指针（不贴 schema/规则表），把文件交给 agent（或让 agent 读项目根 `AGENTS.md`）即可开始：
   - 先读 `ROADMAP.md` 与 `truss.project/workflows/<id>.json`；
   - 选 workflow → `truss twc context -workflow <id> -node <入口>` → `truss twc round start` → 工作 → `truss run -workflow <id> .` → `round finish`；
   - 失败读 `ruleId`：`truss explain P-017` 或 MCP resource；
   - 写插件读 `truss docs plugin`（指南 + manifest schema + `truss check` 反馈）；不背规则编号。
2. 在会话里粘贴/说明：`按 AGENTS.md 和 ROADMAP.md 走 Truss workflow；先 context/round start 再改，完成后 truss run 并 round finish`。需要 hook 防绕过时按 `docs/agent-hooks.md` 配 Claude Code adapter（`truss hook --host claude-code`）；MCP 写工具需 `truss mcp -allow-write`。
3. 可选内建流程（`workflow add devnote/cr/release`）中的 `decision(agent|human)` 节点会在需要判断时暂停 run，用 `truss twc answer -run <id> -node <id> -answer ...`（或 HTTP / 另一个 MCP 客户端）回答；单一 agent 不能同步自答时的 async/resume 另行设计。
4. 需要 CR/记录：`cr` 的 builtin 只检查 `.codereview` 归档存在，真实评审由独立 agent/human 完成；验收记录写 RESULT/acceptance，不覆盖历史。

#### Template 往返（跨环境复现）

```text
# 环境 A：已有项目（含 truss-plugins/<源码> 与 truss.template.json，若有声明）
truss.exe template export . -o hello.truss-template.zip --include src
# 环境 B：只有一个 exe
truss.exe new project copy --template hello.truss-template.zip
# 导入只落盘 + 校验，不执行脚本/不自动 build/install；按打印的 build → plugin install 步骤做
```

- 导出包含 `truss.project/`、`workflow`、`ROADMAP.md`、`AGENTS.md`、声明的 plugin 源码与 `--include` 文件；排除 `.truss/runs/.git/.cache/secrets`。
- 引用插件找不到源码时 export 报错；导入按 `template.json.plugins[].path` 落盘并做 zip 安全校验；项目配置不要直接改运行时 plugin 注册表。

#### Quickstart 验收（release smoke）

- 干净临时目录只有 exe、无网络：`quickstart`/`new project`、`project check` 成功；`truss help` 有全部命令；`new project --list` 列 starter。
- 启动宿主后 `run -workflow default .` 成功；无需 Go/Python 源码或工具链。
- agent 路径能读 `AGENTS.md` + `ROADMAP.md`，走 `devnote` 的 decision 暂停与回答（或至少上下文/round 的工具流程），不依赖背诵 schema/错误编号。
- 文档 `docs/quickstart.md` 不复制当前版本/里程碑状态，只链接 ROADMAP；README 首页用同一套命令。

## 备选方案

| 方案 | 取舍 |
|---|---|
| A. 扩展 `project init` 写语言脚手架 | 把 Truss 变成脚手架/测试器，超职责；拒绝 |
| B. 只做 Go starter | 与“任意语言、只管理架构/编排/devnote/CR”冲突；拒绝 |
| C. 所有内建 workflow 自动安装 | 新项目被一堆不需要的流程占满，且包含 agent/human 决策暂停；拒绝；只保留最小合同 workflow，其余可选 |
| D. ROADMAP 只是普通文档，多处状态并写 | 必然漂移；拒绝；ROADMAP 为 SSOT，其余只引用/派生 |
| E. template 只导出 JSON 配置 | 换环境无法复现 plugin 源码；拒绝；导出 files + plugin sources，导入不执行 |
| F. 远程模板/规则网络拉取 | 离线新环境不可用、信任链未做；后续可选叠加（采用本地/内嵌 starter + 本地 import） |

## 影响 / 实施顺序（后续单独提交，本 devnote 不改代码）

1. **ROADMAP 模板/结构校验 + 语言无关 starter + `truss new workspace|project` + `truss help` / `--list`**（最小 default workflow、workspace、AGENTS、离线校验、失败回滚）。
2. **可选 workflow 目录**：内嵌 `devnote`/`cr`/`release` 等 JSON + `truss workflow list/add`（或 `new --workflow`）；不自动装。
3. **规则目录**：`truss explain` / `truss docs` / MCP resources；从现有 docs/rules 生成，CI 防漂移；AGENTS 生成短协议。
4. **template export/import**：`template.json` + files + plugin sources；zip 安全检查、`{{name}}`、写后校验/回滚、排除 runtime/secrets。
5. **第一方 bundle 内嵌 + `plugin install --builtin`**；release smoke：干净目录只有 exe + 无网络 → new → project check → 启动宿主 → run default；Windows/Linux CI smoke。

## 后果

- 新用户只有 exe 就能创建语言无关治理骨架、ROADMAP 唯一事实源和最小可运行 workflow；所有额外 builtin workflow 可选复制，不强迫使用。
- 规则按需可查：agent 只读短协议/validator 输出/相关 rule，不消耗上下文背全量 schema。
- template export/import 能在环境之间复现项目配置、workflow 与 plugin 源码；导入不执行/不自动编译，安全边界明确。
- 含 decision 的 workflow 仍需外部回答者；单一 agent 同步自答的 async/resume 运行留待后续（不在本决策范围）。
