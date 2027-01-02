# Quickstart · 单 exe 开始一个项目

> 对应版本：v2.7.12-alpha（最后核对 2027-01-02）

只需一个 `truss` / `truss.exe`，不需要先 clone 仓库、准备模板目录或预构建插件。Truss 是语言无关的治理层：管理架构契约、workflow 编排、ROADMAP、devnote 与 CR；不生成任何语言源码。

## 人类用户：5 分钟离线路径

主路径是**创建项目骨架后把入口交给 coding agent**（不需要先手动开多个终端）：

```bash
truss version
truss help
truss quickstart my-app
cd my-app
truss project check .
truss roadmap check .
```

从 v2-23 起，`quickstart` / `new project` 支持 `--mode governance|embedded|framework`，默认写入 `governance`。`--mode framework` 会额外生成 `truss.project/architecture.json` 和带 `arch-check` / `plugin-check` / `decision-gate` / `review-gate` 的 default workflow；`--mode embedded` 会生成 `truss.project/embed.json` 预设与带 `mode-boundary` 的 default workflow；governance 的 default workflow 也含 `project-check` + `mode-boundary`（未配置 `governance.forbidTrussRuntime` 时直接通过，配置后 GOV-002 生效）；`AGENTS.md` 由公共底座 + 当前模式 overlay 组成并放在托管块中。已有项目用 `truss project mode <mode>` 切换（先写 accepted devnote，再走独立 CR）；详细字段、阈值与门禁修复流程见 [docs/development-modes.md](development-modes.md)。

把项目根目录的 **`AGENTS.md` + `ROADMAP.md`** 交给你的 coding agent 即可开始。`AGENTS.md` 告诉 agent：纯问答/只读不需要 round；准备修改文件时 `truss twc context` → `truss twc round start --access write` → `truss run -workflow <id> .` → `truss twc round finish`；需要常驻宿主时 agent 或你可以用 `truss serve -daemon` 后台启动，并用 `truss status` 检查。

带 Web UI 的插件装好后，agent 应主动告诉你怎么打开：本机默认免登录，直接打开规范 URL `http://127.0.0.1:7777/ui/<publisher%2Fname>/`（无 publisher 时 `/ui/<name>/`）即可（不需要 ticket、不必先运行 CLI/工作台；短名 `/ui/<短名>/` 会 302 到规范 URL）；也可以运行 `truss plugin ui <插件>`（仍走一次性 ticket，兼容旧流程）；沙箱/无浏览器时用 `truss plugin ui <插件> -no-open` 打印一次性 URL（60 秒内有效，过期重跑），或从 `truss workbench` 插件页点 **Open UI**。`#ticket=` 过期/失效时：本机免登录下壳页回退到直接会话并继续加载；严格模式（`truss serve -require-local-auth`）或非本机访问时显示 ticket 错误，需要重新生成 ticket/登录。没有 UI 的插件应直接说明只提供工具调用。

需要后台常驻宿主或浏览器工作台时（agent 或你执行，宿主运行后也可继续执行 workflow 与插件安装）：

```bash
truss serve -daemon        # 后台常驻宿主（默认本机免登录）
truss status               # 检查宿主与插件状态
truss workbench            # 可选：读 admin.token 申请一次性 ticket 打开工作台（本机也可直接打开 http://127.0.0.1:7777/workbench/）
truss run -workflow default .   # 可选：手动触发默认 workflow
truss run list
truss workflow list --available
truss workflow add devnote
truss plugin install --builtin dev-workflow   # exe 内嵌第一方插件，无需本地 zip（需宿主运行中）
truss plugin list
```

本机回环访问默认免登录：直接打开 `http://127.0.0.1:7777/workbench/` 或 `http://127.0.0.1:7777/ui/<name>/` 即可，不需要登录页、ticket 或先运行 `truss workbench` / `truss plugin ui`。`truss workbench` 与 `truss plugin ui` 仍以一次性 ticket 快捷打开（自动登录，兼容严格模式与旧脚本），不是本机免登录的前置条件。需要强制登录（共享机器/排障，或经本机反向代理、SSH 隧道、端口转发访问）时用 `truss serve -require-local-auth`（可与 `-daemon` 一起用，开关会透传）或顶层 `truss -require-local-auth`；本机反代/隧道若改写 Host 且不附加转发头，服务端无法与普通本机直连区分，因此必须显式开启。非本机、带 `Forwarded` / `X-Forwarded-*` / `X-Real-IP` 等代理转发头，或浏览器同源信号（`Sec-Fetch-Site` / `Origin`）不通过的请求不会自动登录。本机免登录仍保留写请求同源 `Origin` + CSRF、HttpOnly + SameSite=Strict cookie 与插件 iframe sandbox；本机上的任意程序/扩展可以访问工作台，这是明确的便利性取舍。详见 [docs/workbench.md](workbench.md) 与 [docs/plugin-ui.md](plugin-ui.md)。

### 手动验证 / 进阶：前台宿主 + 手动 run

如果想观察前台宿主输出或 REPL，先在一个终端保持宿主前台运行：

```bash
cd my-app
truss                       # 前台启动宿主（终端默认进入 truss> REPL；-repl=false 可关闭）
```

再在另一个终端（仍在 `my-app` 目录）执行：

```bash
truss status
truss run -workflow default .
truss run list
truss plugin install --builtin dev-workflow
```

`truss quickstart my-app` = 使用默认 minimal starter 执行 `truss new project my-app` 并打印下一步。也会创建：

- `truss.project/`（`project.json`、`workflows/default.json`）
- 独立项目不再生成 `truss.workspace/`；已有外部 workspace 中创建的 project 仍会登记到该 workspace（可选清单语义）
- `ROADMAP.md`：项目的**唯一事实来源**（当前目标、里程碑、workflow 索引、变更记录只在这里写）
- `AGENTS.md`：给 agent 的短协议与指针
- `.devnote/`、`.codereview/`、`.gitignore`

不启动宿主、不安装插件、不执行模板脚本。初始只有 `default`（builtin `project-check`）；`devnote` / `cr` / `release` 等内建 workflow 全部可选，按需 `workflow add`。

workflow 定义可带可选 `description` 用途说明（仓库与内置 workflow 模板已填写；面向“这条流什么时候用”）；工作台 Workflow 页展示用途说明、节点列表与默认折叠的原始 JSON，未填写时提示未填写用途说明；`truss workflow list` 仍只输出每行一个 id。自定义 workflow 可在定义顶层写 `"description"`，字段说明见 [docs/twc-schemas.md](twc-schemas.md)。

宿主启动后，第一方插件可从 exe 内嵌源码离线安装：

```bash
truss plugin install --builtin dev-workflow
truss plugin install --builtin cr-ledger
```

`site-workflow` 是仓库文档站（Pages）的构建/校验插件，**不再随 exe 内嵌**；需要时可从 `truss-plugins/timeooout-site-workflow` 源码 `truss build --target=python` 后安装，或作为项目插件单独分发。

需要 Python 的插件首次打开时仍按本机 PATH / 托管 Python 规则解析；不随 exe 打包 Python 工具链。

宿主在终端启动后会显示 `truss> ` 提示符，可直接输入 `run -workflow default .`、`status`、`plugin install --builtin dev-workflow`、`help`、`quit` 等命令（与 CLI 同一套解析）；`-repl=false` 可关闭。想让宿主脱离终端：

```bash
truss serve -daemon
truss status
truss stop
```

后台宿主日志在 `<data>/truss.log`；前台与 daemon 宿主启动就绪后都会写 `<data>/truss.pid` 与 `<data>/truss.addr`，`truss stop -data <data>` 可停止当前 dataDir 的宿主（前台也可 Ctrl+C 或 `POST /v1/admin/stop`）。M34 起 data 默认是 **exe 同级的 `.truss`**（可用 `-data` / `TRUSS_DATA` 覆盖），全局插件和宿主状态不再落在用户项目里。

`Access is denied` / 打开日志失败 / 写项目 token 失败 / 创建实例锁失败通常是 Windows 数据目录或沙箱权限问题，不是项目损坏：确认宿主与 CLI 使用同一个可写 `-data`/`TRUSS_DATA`。Truss 启动会预检并尽量自保自有 dataDir（只动这个目录树，不碰 exe 安装目录、项目源码或工作区根 ACL）；若低权限令牌无法自修 ACL，改用普通终端启动宿主或换可写 `-data`，Windows 可用 `icacls "<dataDir>"` 检查。

round 状态、RoundJournal 和跨进程锁 `rounds.lock` 都在 `<data>/projects/<projectID>/`；项目目录不会因为 round 生成 `.truss/`（旧项目残留的仅含 `rounds.lock` 的 `.truss/` 可手动删除）。

### 多项目共享宿主（M34）

一个宿主进程可以按顺序服务多个项目：全局安装的插件共享；每个 `truss run <dir>` 按目标 `project.json` 加载版本/permissions/approvals；项目 token 存在 `<data>/projects/<id>/project.token`，不写项目目录。

```bash
cd project-a && truss run -workflow default .
cd ../project-b && truss run -workflow default .
# 或显式选择：
truss run --project ../project-b -workflow default .
```

REPL 会话可以切换当前项目（只影响当前终端会话）：

```text
truss> project use ../project-b
truss> status
truss> run -workflow default .
```

M35 起每个项目有独立 runtime（scheduler/host/tokens/approvals）；不同项目的 workflow（含插件 workflow）可并发，同一项目内 run 仍串行。插件能力按插件 token 路由到所属项目 runtime。

项目注册可以查看与注销：`truss project list`（宿主可达时含 runtime/active 运行态，不可达时离线扫描 `<data>/projects`）与 `truss project remove <project-id | 项目根目录 | project:<id>>`。remove 只注销注册（删除 `<data>/projects/<id>/{root.txt,project.token}`），**不删除项目源码/工作区**，保留 rounds/runs/插件数据；有活动 run 时宿主返回 409 拒绝。详见 [docs/cli.md](cli.md)。

### 自定义 AGENTS.md

```bash
truss new project --agents ./team/AGENTS.md my-app
truss quickstart --agents ./team/AGENTS.md my-app
```

优先级：`--agents <file>`（原样复制） > template 的 `AGENTS.md` > exe 内嵌默认模板（渲染项目名）。默认模板只写协议/指针，不复制 schema 和错误编号；项目状态只看 `ROADMAP.md`。

### Workspace 与 project 分开建

```bash
truss new workspace my-ws
truss new project my-ws/app
truss project check my-ws/app
truss workspace check my-ws
```

`truss new workspace` 只生成 `truss.workspace/workspace.json` 与 `.gitignore`；`truss new project` 在已有 workspace 中会自动登记项目，否则创建独立项目（不再生成同址 workspace）。workspace 仅作为可选清单，运行时与项目权限不读取它。

## Agent 路径

1. `truss new project` 生成 `AGENTS.md`；把这个文件（以及 `ROADMAP.md`）交给 agent 即可开始。
2. agent 按 `AGENTS.md` 走：纯问答/只读排查**不需要 round**；准备修改项目文件时才 `truss twc context` → `truss twc round start --access write`（默认 write）→ 工作 → `truss run -workflow <id> .` → `round finish`。同 session 相同 start 幂等返回现有 round；其他 session 有 active write round 时只读继续、编辑等待 finish/lease 过期。
3. 校验/构建失败带 `ruleId` / `path`：查 `truss explain <RULE-ID>` 或 MCP resource `truss://rule/<ID>`。写插件前读 `truss docs plugin`（也支持 `truss docs workflow|schema|quickstart`）；MCP resources 同样按需提供这些文档内容。
4. 需要 `devnote` / `cr` / `release` 流程时先 `truss workflow add <id>`。其中的 `decision(agent|human)` 节点会暂停 run：用 `truss twc answer -run <run-id> -node <node> -answer "<文本>"` 或 `POST /v1/runs/{id}/answer` 回答（等待时从另一终端/客户端操作）。
5. 需要防 agent 绕过 round 时运行 `truss hook install --host claude-code -dir .`（写入/合并项目 `.claude/settings.json`）。DSH 用户运行一次 `truss hook install --host dsh`：它生成 Truss 原生 hook 插件 bundle（无 npm 依赖，内含 dispatcher 调用与子会话 write round 继承）、按会话挂载的 MCP router bundle，以及 `<data>/dsh-hooks/truss-dsh-setup.md` 交给 DSH agent 安装（提示中含插件构建/刷新步骤）；每个 `truss serve` 宿主会把 exe/dataDir 自动登记到实例注册表（默认 `<用户目录>/.truss/instances`，可用 `-instance-dir` / `TRUSS_INSTANCE_DIR` 覆盖），旧宿主用 `truss instance register` 补登记。启用 router 前停用旧的全局 `truss-mcp` row；Truss 不改 DSH profile（详见 `docs/agent-hooks.md`）。需要 MCP 写工具时 `truss mcp -allow-write`（router 默认带 `-allow-write`，项目 `mcp.allowWrite:false` 可关）。
   - Hook 只是宿主事件上的校验；`truss hook` 读取 round/规则并输出 allow/block 或提示词注入，**不会启动插件或项目源码**。Claude Code 项目级 hook 可让每个项目用自己的 exe/dataDir；DSH 由原生 hook 插件把事件交给全局 dispatcher，按实例注册表或显式 `truss.project/hook.json` / 工作区 `.truss/hook.json` 选择对应实例，MCP 按 Agent 会话 cwd 挂载对应实例的 MCP。DSH 子会话（`origin=subagent`）继承父会话 write round 的编辑权限；按协议由父会话 finish/renew，子会话不触发 Goal/Stop（当前服务端 finish/renew 仍只校验 fencing）。注册项须带 `addr` 且通过 `/healthz` 核对（无应答或 pid/version 不一致的 stale 记录、以及无 `addr` 记录都不参与路由）；旧 `--route-by-session` 隐式路由已移除，升级后需重新运行 `truss hook install --host dsh` 并重载/重启 DSH。workspace 下多项目或未注册实例用显式配置消歧；受限环境把注册目录放到共享可写路径，并让 hook install、router 配置、宿主 `TRUSS_INSTANCE_DIR` 与 `truss instance` 命令一致。
6. 安装带 `ui` 的插件后主动告诉用户打开方式：本机默认免登录，直接打开规范 URL `http://127.0.0.1:7777/ui/<publisher%2Fname>/`（无 publisher 时 `/ui/<name>/`；短名 `/ui/<短名>/` 会 302 到规范 URL）；也可以让用户运行 `truss plugin ui <插件>`（或 `publisher/name`，仍走一次性 ticket）；沙箱/无浏览器时用 `truss plugin ui <插件> -no-open` 打印一次性 URL（60 秒内有效，过期重跑）；或让用户从 `truss workbench` 插件页点 **Open UI**。`#ticket=` 过期/失效时本机免登录下回退直接会话，严格模式（`truss serve -require-local-auth`）或非本机访问时需重新生成 ticket/登录。没有 UI 的插件直接说明只提供工具调用。

## Template 往返

```bash
# 环境 A：已有项目；自动包含 truss.project、workflow、ROADMAP.md、AGENTS.md、.devnote/.codereview 骨架
# 以及项目引用且位于 truss-plugins/*/plugin.json 的第一方插件源码
truss template export -o my-app.truss-template.zip --include src .

# 环境 B：只有一个 exe
truss new project --template my-app.truss-template.zip app-copy
# 或：truss template import my-app.truss-template.zip app-copy
```

导出与导入共用 `truss-template/v1`（`template.json` + `files/`），会替换 `{{name}}`。导入做 zip 路径/符号链接/大小检查与 project/workspace 校验，失败回滚；**不执行脚本、不自动 build 或 install 插件**。模板里的插件源码需按打印提示自行 `truss build` → `truss plugin install`（需要对应语言工具链；若是第一方内建插件，可直接 `truss plugin install --builtin dev-workflow|cr-ledger`，无需本地 zip；`site-workflow` 不内嵌，需从源码构建）。

## Goal 目标循环（0084 方案 A）

在运行中的 Host 上，可以给当前项目挂一个 Goal，让 Claude Code 等宿主的 Stop hook 反复验收并推进阶段（当前只做 Hook 驱动的 A；Truss 主动调用 agent 的 B 留 v3）：

```bash
# goal.json：也可以 template=dev,test 或 dev,cr,test 生成多阶段（cr 需要项目已有 cr workflow）
cat > goal.json <<'JSON'
{"goal":"实现 X 并让测试通过","template":"dev,test"}
JSON

truss goal start -file goal.json
truss goal status
truss goal context
truss goal check
truss goal abort -reason "手动停止"
```

- 每个 stage 是独立 round：goal start 自动 start 当前阶段 round；goal check 执行该 stage 引用的 workflow，成功后 finish round 并自动 start 下一阶段。
- 验收以 workflow 的确定性检查节点为准（agent 口头自述不算）；验收失败是 Goal 的审计状态，`--lastError`/attempts/noProgress 会写回 goal 文件。
- Hook：`truss hook --host claude-code` 的 SessionStart 注入 goal context（`truss hook install` 不注册 UserPromptSubmit）；PreToolUse 绑定当前 stage round；Stop 在预算内自动触发 goal check：
  - 未通过 → block + 失败摘要/下一步；
  - done → allow + 总结；
  - blocked / 连续 2 次无进展 / 15 轮上限 / 4 小时时间上限 → allow 并提示人工。
- 默认预算：15 轮、每阶段 3 次重试、4 小时；`-file` 中的 budget 可覆盖。`stop_hook_active=true` 时不再 block，避免宿主无限循环。
- 若项目存在活动 run，`goal abort/finish` 会先返回“项目有活动 run”错误并保持 goal running；请先等待/结束该 run，再 abort/finish（当前不提供强制停止 run 的路径）。
- 宿主启动恢复：`runstore` 先把中断的 run 标为 failed，随后对账 `running` goal 的当前 stage——把绑定 round 中未记账的失败/缺失 run 计为中断尝试（累计 Attempts/TotalRounds/NoProgress 并写入 LastError）；重试耗尽、连续无进展、预算或期限耗尽时 goal 置为 `blocked` 并收口对应 active round，仍可重试时保留 round，下一次 `goal check` 直接在同一 round 重试。`waiting_human` 状态没有写入方，已从 active 查询中移除。

## 标准记录契约（0087）

新项目以及 `truss workflow add devnote/cr` 使用同一份内嵌标准模板（`internal/contract/records`）：

- ROADMAP 顶部 ` ```truss-meta ` JSON：`schema: truss.roadmap/v1`、`updatedAt`、`currentVersion`、`latestRound`、`latestCommit`；里程碑/决策索引/轮次表由 `index-build` 重建，`index-check` 只检查不写入（索引或 `truss-meta` 过期会让 default workflow 失败）。
- devnote：顶部 ` ```truss-meta ` JSON（`schema: truss.devnote/v1`，id/title/date/status/milestones/roundId/crIds/supersedes/supersededBy），正文固定 `## 背景 / ## 备选方案 / ## 决策 / ## 后果`。
- CR：`.codereview/<roundId>/round.json` 是该轮评审记录（roundId/date/baseCommit/headCommit/status/reviewer/verifier/notesFile/findings[]/acceptance），README/RESULT/acceptance 是视图；已关闭 round 必须有 acceptance 与 evidence。仓库级 CR 台账唯一事实源是 `.codereview/ledger.json`（`cr_ledger.py render/check` 生成 README/ROADMAP/STATUS/BACKLOG 视图）；`.codereview/bugs/` 是只读历史快照。
- default workflow：project-check → go-test → go-vet → cross-build → doc-sync → records-validate → index-check → cr-ledger check（`github.com/timeooout/cr-ledger`）→ cr → cr-fix → consolidate；其中 `cr`/`cr-fix` 只检查最新一轮 CR 记录文件存在，不是自动评审。
- devnote workflow：project-check → agent 写 devnote → records-validate → index-build → project-check。
- cr workflow：project-check → agent 写 round.json+README → records-validate → human disposition/acceptance → cr-result → index-build → doc-sync → project-check。
- 不要手改 ROADMAP 派生表、`.devnote/README.md` 或 `.codereview/README.md`；只写结构化记录（devnote truss-meta / round.json），然后让 `index-build` 生成索引；default 的 `index-check` 会校验这些生成物是否最新。

## 更多

- 全部命令：`truss help` 或 `truss help <command>`
- CLI ↔ HTTP 对照：`docs/cli.md`
- MCP 治理面：`docs/mcp.md`
- agent hooks / decision：`docs/agent-hooks.md`
- 项目契约 schema：`docs/twc-schemas.md`
- 版本与当前状态只看仓库根 `ROADMAP.md`。

## Workflow inputs（0088）

- workflow 顶层声明 `inputs`：type ∈ `string|number|boolean|object|array`，`required` 与 `default` 互斥，default 必须匹配 type。
- 插件节点 `inputs` 可写字面量或整值引用：`${inputs.<name>}`、`${project.root}`、`${<node>.output}`；builtin/decision 节点不能写 `inputs`。
- CLI：`truss run -workflow <id> --input key=value --inputs-file <json> <dir>`（key 重复报错；`--input` 值为字符串）。
- HTTP sync/async run 与 MCP `workflow_run` 均接受 `inputs` 对象；宿主 preflight 合并 default、拒绝未知 key、缺失必填（错误含名称+description）和类型不符，校验失败不启动 run；解析后的 inputs 记入 run.json。
- 异步 run 启动超过 3 秒等待窗口时仍返回预分配 `runId` 与 `status:"starting"`；用 `run get <run-id>` 轮询同一个 run，不要因超时重试新建 run。

## RoundJournal（0088）

- 本地 dataDir：`<dataDir>/projects/<projectID>/rounds/<roundId>.json`；`rounds.json` 只保留生命周期索引与 `journalPath`（summary/handoff/checks 等内容只在 journal）。
- schema `truss.round-journal/v1`：结构含 `runIds/decisions/actions/artifacts/checks/handoff`（数组始终序列化为 `[]`）；ID 由宿主分配，格式为 `D<n>`/`A<n>`/`C<n>`（n≥1）；`checks.kind` ∈ `project-check|records-validate|index-build|doc-sync|test|vet|build|other`，`violations` 非负，`passed=true` 时必须为 0；decision 的 `actor` 可选 `human|agent|system`，options 不得含空项；handoff 的 `next`/`openQuestions` 不得含空项；active round 不得带 `finishedAt`。
- 自动采集：run 启动绑定 runIds、run 终态写 run action、decision 回答写 decision + action、workflow check 类节点写 checks + action、finish 写 project-check check/action 与 handoff；lease 过期写 `outcome: expired`。
- start 可带 `--actor human|agent|system` 与 `--goal`；finish 可带 `--actor`、`--goal`（仅 start 未设置时补写）、可重复 `--next`、`--decision-json '<json对象>'` 或 `--decisions-file <json数组>`（手工 decision：source=human|agent、question、choice、rationale）。`ok`/`failed` finish 必须有非空 `--summary`；finish 前会校验 journal、artifact 存在性与 devnote/cr-round roundId。finish 响应的 `decisions` 返回本次手工提交 decisions（含宿主分配 ID，顺序与输入一致）。
- journal 与 `rounds.json` 当前/最近状态一致；run action result 必须与 run.json 终态一致；`outcome=ok|failed` 的 round 每个 runId 都必须有 run action，活跃 journal 中 run.json 已终态的 run 也必须有 action（run.json 被缓存淘汰时由该 action 做降级校验）。MCP round_start/round_finish/round_state/round_journal/round_renew 均经宿主 HTTP。
- 查询：HTTP `POST /v1/project/round/journal`（体 `{dir, round?}`）、CLI `truss twc round journal [-round <id>]`、MCP 只读工具 `round_journal`。
- `records-validate` 在 dataDir 存在时校验 journal：schema/枚举/ID 格式/引用闭合、runIds ↔ run.json.roundId 双向一致、终态 run 的 action 与 run.json 终态一致、finish 后不得绑定未终态 run、artifact 路径/kind/roundId 交叉匹配；本地 journal 不进 git，CI 只依赖 git 内记录。

## Standalone 插件直调（0089）

- 语义：不解析项目、不建 workflow/run/round/journal；主 stack scheduler 按 `name`（最高版本）或 `name@version` 调用已安装插件，按需打开硬依赖；仅写宿主审计 `plugin.standalone_call`。
- **没有项目上下文**：standalone 直调下 `TRUSS_PROJECT_ROOT` 为空，`project:` / `run:` 逻辑根不可用；需要项目根的插件工具请走 workflow `truss run`，或让插件显式接收 `root` 参数（`truss plugin call` 当前不接受 `--project`）。
- HTTP：管理员 `POST /v1/plugins/call`，体 `{plugin, tool, input}`，返回 `{plugin, version, data}`。
- CLI：`truss plugin call <plugin[@version]> <tool> [--input key=value ...] [--inputs-file <json>]`；宿主未运行时自动拉起 daemon；stdout 只输出 `data` JSON。
- MCP：写工具 `plugin_call {plugin, tool, input}`。
- 发现：`truss plugin list`（`GET /v1/plugins`，含 `plugin`/`nodeId`/运行状态/工具名+简述）与 `truss plugin describe <selector>`（`GET /v1/plugins/describe?plugin=...`，含每个工具的 `inputSchema`/`outputSchema`）；MCP 默认只读工具 `plugin_list` / `plugin_describe` 与之一致（宿主不可达时回退离线注册表，状态 `unknown`）。选择器支持安装记录 `id`、`publisher/name`、唯一短名或 `name@version`；短名歧义会列出候选。
- 输入只保证是 JSON 对象（`--inputs-file` 容忍 UTF-8 BOM），不做完整 JSON Schema 校验；工具参数结构由插件自己按 inputSchema 校验；`__truss_event` 不可直接调用。
- hook：单条 `truss plugin call ...` 与 MCP `plugin_call` 无活动 round 时放行；带 `&&`/`||`/`;`/`|`/重定向的组合命令仍要求 round。
