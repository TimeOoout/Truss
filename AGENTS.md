<!-- truss:agents:begin -->
# AGENTS.md — truss

本文件是给 coding agent 的项目入口：只放短协议与指针，不是规则手册。项目状态、当前目标/里程碑与验收只看 [ROADMAP.md](ROADMAP.md)（全项目唯一事实来源）。文末「开发模式」章节是 `truss.project/project.json#developmentMode` 对应模式的追加约束，由 `truss project mode` 与本托管块一起维护。

## 每次工作

1. 先读 `ROADMAP.md`，再运行 `truss workflow list` 查看当前启用的 workflow（新项目初始只有 `default`；`devnote` / `cr` / `release` 可通过 `truss workflow add` 加入）。
2. 先判断这次会话是否需要写文件：
   - 纯问答 / 只读排查：**不需要 round**，也不要为了聊天先 `round start`；如果项目已有其它会话的 active write round，可继续只读，但注意读取的文件可能正在变化。
   - 准备修改项目文件时：先选 workflow 与入口节点，运行 `truss twc context -workflow <id> -node <入口节点>`，再运行 `truss twc round start -workflow <id> -node <节点> --access write`（access 默认 write）。同一 session 已有相同 active write round 时 start 幂等返回现有 round；其它 session 的 active write round 存在时等待其 finish 或 lease 过期，不要抢占、不要自动开第二个。
3. 真正修改文件后运行 `truss run -workflow <id> .`；失败时只读失败节点输出并修复；完成后 `truss twc round finish ...`。不要把已编排的检查手工重放一遍。
4. 需要 schema/规则时按需查询：校验与构建输出的 `ruleId` 可用 `truss explain <RULE-ID>`（或 MCP resource `truss://rule/<ID>`）查；写插件前读 `truss docs plugin` / `truss://guide/plugin`。不要凭记忆猜规则编号或把整本手册塞进上下文。
5. 不绕过检查、不伪造通过结果；改动同步文档、devnote/CR；敏感路径先确认。失败时读失败节点输出再修。

## 长任务与决策

- workflow 的 `decision` 节点（`actor: agent|human`）会暂停 run；`run.json` 的 `pendingDecision` 暴露问题。用 `truss twc answer -run <run-id> -node <node> -answer "<文本>"` 或 `POST /v1/runs/{id}/answer` 回答；等待期间可从另一终端/客户端回答。
- 重大架构/技术决策写 `.devnote/`（备选、取舍、后果），并在 `ROADMAP.md` 的决策索引登记；不要只留在聊天里。
- CR 归档写入 `.codereview/<round>/README.md` / `RESULT.md`；历史归档只追加、不覆盖。

## 插件 UI 与数据目录

- 安装或升级带 `ui` 的插件后，**主动告诉用户打开方式**：本机有浏览器用 `truss plugin ui <插件>`（`<插件>` 可写 `publisher/name`）或 `truss workbench` → 插件页 → **Open UI**；沙箱/无浏览器时用 `truss plugin ui <插件> -no-open` 打印一次性 URL（ticket 60 秒内有效，过期重跑）发给用户。没有 UI 的插件要直接说明只提供工具调用。
- 遇到 `Access is denied` / 写项目 token 失败 / 创建实例锁失败 / 打开日志失败：先判断是**数据目录/沙箱权限问题**，不是项目损坏。确认宿主与 CLI 使用同一个可写 `-data`/`TRUSS_DATA`；Truss 会预检并尽量自保自有 dataDir，但低权限令牌可能无法自修 ACL——改用普通终端启动宿主或换可写 `-data`，并用 `icacls`（Windows）检查。不要修改项目源码或工作区根 ACL 来绕过。

## 可选工具

- 防止绕过 round 的 hook 与按会话 MCP：`truss hook` 是宿主事件上的校验，只读 round/规则并输出 allow/block 或提示词注入，**不启动插件或项目源码**。Claude Code 用 `truss hook install --host claude-code -dir .`（项目级 `.claude/settings.json`，每个项目可指向自己的 exe/dataDir）；DSH 用 `truss hook install --host dsh` 做一次 profile 级安装，生成 Truss 原生 hook 插件（无 npm 依赖）与 MCP 会话 router 两个 bundle（提示在 `<data>/dsh-hooks/truss-dsh-setup.md`，其中含插件构建/刷新步骤）。DSH 子会话（`origin=subagent`）继承父会话 active write round 的编辑权限，但不能 finish/renew；兄弟/无血缘会话仍被拒。每个 `truss serve` 宿主自动登记到实例注册表（默认 `<用户目录>/.truss/instances`；`-instance-dir`/`TRUSS_INSTANCE_DIR` 可改），旧宿主用 `truss instance register` 补登记；hook 与 MCP 按会话 cwd 从注册表或显式 `truss.project/hook.json` / 工作区 `.truss/hook.json` 选实例，MCP 按 Agent scope 挂载。启用 router 前停用旧的全局 `truss-mcp` row。详见 `docs/agent-hooks.md`（devnote 0105/0108/0115）；写/改 DSH 插件或 bundle 看 `truss docs dsh-plugin`。
- 写操作 MCP：`truss mcp -allow-write`；只读默认不加。
- 插件发现：MCP 默认只读 `plugin_list` / `plugin_describe`，CLI 对应 `truss plugin list` / `truss plugin describe <id|publisher/name|name|name@version>`，HTTP 对应 `GET /v1/plugins` / `GET /v1/plugins/describe?plugin=...`；先看工具 `description` 与 `inputSchema` 再 `plugin_call`，不要猜工具名或参数。
- 状态/历史：`truss status`、`truss run list`、`truss run get`、`truss logs`。
- 宿主与项目注册：`truss stop` 可停止当前 dataDir 的前台或 daemon 宿主（前台也可 Ctrl+C；admin API `POST /v1/admin/stop` 需 `X-Truss-Token: admin.token` 与 `{"pid":<pid>}`）；`truss project list` 查看已注册项目（在线含 runtime/active，离线扫描注册目录），`truss project remove <id|项目根目录>` 只注销注册、不删除项目源码/工作区（保留 rounds/runs/插件数据，有活动 run 时被拒绝）；`truss instance list` 查看供 DSH hook/MCP 路由的实例注册表。

## 开发模式：framework（Truss 主体开发）

本项目以 Truss 为产品主体，插件承载业务功能；模板默认约束、可执行检查与可操作报错共同保证 agent 自动开发的质量。以下约束优先于个人习惯。

### 架构与实现

- 动手前先读 `truss.project/architecture.json` 与其中的 `sourceRoots`、`layers`、`importRules`、`sensitivePaths`、`decisionPaths`、`guards`，明确代码应放在核心壳、SDK 还是插件；`truss project check .` 与 default workflow 的 `arch-check` 执行 `ARCH-000/001/002`。
- 业务功能优先做成插件交付；核心壳层保持薄，不堆业务逻辑。插件是功能的交付单元，插件之间不直接 import，需要协作时走 `sdk.Call`。
- 插件与 SDK 只依赖公开 SDK/契约，**不 import 宿主的 `internal/` 实现**；不复制宿主内部代码绕过边界。
- 每个插件 tool / 公开接口必须有清晰的 `description`、输入/输出 schema、字段 `description`、错误语义、权限/能力要求、输入约束、幂等性与副作用说明，并配契约测试或最小测试；schema 字段不写会过期的注释（如“目前/暂时/最新版本”）。
- 导出、拆分与注释遵循 framework 检查：导出符号与公开函数有 doc comment；单文件过大（`SIZE-001`）时拆分或在记录中说明理由；交付前运行整项目导出验证（`truss project export` 能力可用后）。
- framework 的 `default` workflow 必须保留 `project-check`、`arch-check`、`decision-gate`、`review-gate`、测试、`records-validate`、`index-check` 等门禁节点；`MODE-003` 会阻止删除或改名 `arch-check` / `decision-gate` / `review-gate`。

### 决策记录（先记录，再实现）

- 准备改动 `decisionPaths`（至少包含 `truss.project/architecture.json`；`sensitivePaths` 也必须保留它）、完成里程碑或切换 `developmentMode` 时，**先**写 `.devnote/` 决策记录：背景、备选方案、决策、后果，并把 `roundId` 指向当前 write round、`status` 写 `accepted`；随后运行 `index-build` 更新索引，再实现并运行 default workflow。
- 不能等 `decision-gate` 以 `DEC-001`/`DEC-002` 失败后才补记录，也不能把决定只留在聊天里；记录质量由 CR 与人工验收判断，门禁只检查是否存在、是否关联、是否覆盖本次完成的里程碑。
- 调整 `architecture.json`（包括阈值、`baselineRef`、`excludePaths`、`sensitivePaths`、`decisionPaths`）本身就是在改敏感核心路径，同样先有决策记录并触发 CR 门禁。
- CR 门禁与架构/模式实现属于治理契约；修改 `internal/services/processgate/**`、`internal/services/{archcheck,modecheck,plugincheck,projecttemplates}/**`、`internal/app/runhost_adapter.go`、`cmd/truss/project_mode.go` 或 `twc/**` 时，需要决策记录与独立 CR（Truss 自身 `architecture.json` 的 `decisionPaths` 已覆盖这些路径）。

### 大规模更新后的独立 CR

- 未评审改动触及 `sensitivePaths`、累计超过大改阈值（默认 `> 10` 个文件或 `> 500` 行变更，测试计入、记录/文档按 `excludePaths` 排除）、完成里程碑或切换 `developmentMode` 时，在提交评审基线后发起独立 CR；评审者不能是实现者本人。
- 策略上完成里程碑包括：既有里程碑由非“已完成”变为“已完成”，或未评审窗口内新增且当前为“已完成”的里程碑；`decision-gate` 会要求 accepted devnote 的 `milestones` 覆盖它们。
- 按 CR 流程写入 `.codereview/<round>/round.json`、`README.md`、`RESULT.md`：`status` 为 `accepted`、`acceptance` 通过（含 `date`/`evidence`、`reviewer`/`verifier`），findings 中 P0–P2 必须全部修复；使用 cr-ledger 的项目还需 `render` / `check` 并保持台账一致。
- 在覆盖这次改动的 accepted CR 完成前，不宣称完成、不发布、不移动版本。`review-gate` 以最近 accepted CR 的 `headCommit`（或 `guards.review.baselineRef`）为基线重新计算未评审改动；无可用基线时以 git 根提交为基线。
- CR 记录里的 `baseCommit`/`headCommit` 必须是 7–40 位十六进制提交哈希，**不能写 `HEAD`、分支名或 tag 等会移动的符号引用**；`guards.review.baselineRef` 仍可指向 commit/tag。`decision-gate`/`review-gate` 也会校验最新 accepted CR 记录本身的验收状态与 P0–P2 修复。
- 门禁依赖 git 历史：`truss quickstart` / `project init` 不会自动 `git init` 或提交；请由用户/agent 建立基线提交并保持基线是 `HEAD` 的祖先。没有 git 历史时 `review-gate` 以 `REV-002` 给出初始化/提交/`baselineRef` 指引。

### 门禁失败怎么修

- 机械问题按 `ARCH-xxx` / `SCHEMA-xxx` / `DOC-xxx` / `DEC-xxx` / `REV-xxx` 错误里的“修复：”步骤处理，**不改规则、不删除门禁节点、不把模式改成 governance 来绕过**。
- `DEC-001`：触发条件成立但没有 accepted 候选 devnote。按 `.devnote/_TEMPLATE.md` 新建/更新记录 → 设置 `status: accepted` 与 `roundId` → 填 `milestones`（若完成里程碑）→ 运行 `truss run -workflow devnote .` 或 `index-build` → 重跑 default workflow。
- `DEC-002`：候选 devnote 未 accepted、关联不足或未覆盖本次完成的里程碑；按错误指出的文件与缺项补齐后重建索引再重跑。
- `REV-001`：触发大改/敏感路径/里程碑/模式条件但没有覆盖它的 accepted CR；提交评审基线，另起独立 review 会话按 `cr` 流程写记录、修复 P0–P2、完成 acceptance，更新 ledger（如有）后重跑 default workflow。
- `REV-002`：git 基线、CR round、acceptance 或 P0–P2 记录无效；按错误提示修正基线引用/记录/验收状态，不能静默回退到更早轮次。
- 不确定是否属于大改时，按大改处理或先问用户。
<!-- truss:agents:end -->

## 每个会话怎么编排自己的 workflow

会话的职责是编排并运行自己负责的那条 workflow，让 Truss 执行可复现步骤；LLM 只做判断、写代码和修复失败节点，不要用 token 手工重放已经编排好的检查。

### 编排原则

- 确定性步骤优先用 builtin（`project-check` / `go-test` / `go-vet` / `cross-build` / `doc-sync` / `fix` / `consolidate` / `cr` / `cr-fix` / `records-validate` / `index-build`（重建索引）/ `index-check`（只检查不写入）/ `cr-result` / `arch-check` / `plugin-check` / `decision-gate` / `review-gate` / `mode-boundary`）；需要业务动作时才用 `plugin` + `tool`（如 `dev-workflow`、`cr-ledger`）。不要写不存在的 builtin；当前没有通用 `shell`/LLM 节点，需要时先提出并实现。
- **既没有可用 builtin、也没有现有插件工具时**：不要删掉步骤、退回 LLM 手工反复执行，或编造一个不存在的 builtin/工具名。先读插件编写文档并自己写一个最小插件，再把它接进 workflow：
  - 入口：`README.md` 的「做插件」、`docs/sdk-capabilities.md`、`docs/manifest.md`；Python 示例见 `truss-plugins/timeooout-dev-workflow/`（`plugin.json` + `plugin.py`）；
  - 写 `plugin.json` 与入口（Python 固定 `plugin.py`；Go 用 `sdk.Serve`），声明所需 `tools` 与最小 `capabilities`；
  - 构建并安装：`truss build --target=python|wasm|exec [源目录]`（Go 编译用 `--go`），按宿主安装流程装入并把插件加入项目 `project.json` 的 `plugins`；
  - 在 workflow 里新增 `plugin` + `tool` 节点，先 `truss project check .` 再 `truss run -workflow <id> .` 验证。
  - 如果当前环境没有权限安装/构建，或能力边界不清，把缺口与原样命令记入 round handoff 并问用户；不要假装已经自动化。
- `after` 只控制执行顺序；数据传递用 `inputs`（`${<node>.output}` 会把上游整个 JSON 输出传下去）。节点没有 `outputs`/`slots` 字段（0088 已删除）；实际返回的整体 JSON 才是下游可见的输出，不要在 workflow 定义里写未声明的输出/槽位字段。
- 每个 workflow 一个文件：`truss.project/workflows/<id>.json`。只修改本会话负责的 workflow，不要顺手改其他角色的流；改完先跑 `truss project check .`。
- 失败时只读 `steps[].error` 和 `<dataDir>/projects/<projectID>/runs/workflows/<run-id>/output/<failed-node>.json`（即 run 结果里的 `runDir`），修完重跑同一条 `truss run -workflow <id> .`；不要让 LLM 重新逐条执行已经通过的节点。
- workflow 是确定性执行，round 是检查点：开工 `round start`、结束 `round finish`，两者都要走。`cr` / `cr-fix` 只检查记录文件，不是自动评审，也不能替代独立会话的 review。

### 角色流示例

- **普通推进流**：例如 `default`（check → arch-check → plugin-check → test → vet → cross-build → doc-sync → records-validate → index-check → decision-gate → cr-ledger-check → review-gate → cr → cr-fix → consolidate）；当前仓库的 `workflows/default.json` 就是这条。`arch-check`/`plugin-check` 校验架构与插件规范；`records-validate` 校验记录 schema/索引/视图，`index-check` 只读检查 `.devnote/README.md`、ROADMAP 决策/轮次表与 `truss-meta` 是否最新（不写盘；过期时运行 devnote/cr workflow 或 `index-build` 重建），`decision-gate`/`review-gate` 强制决策记录与大改独立 CR，`cr-ledger check` 校验 CR 台账生成物。framework 模式的规则、基线与门禁修复流程见 [docs/development-modes.md](docs/development-modes.md)。
- **CR 流**：`truss.project/workflows/cr.json`（记录契约流，当前未引用 cr-ledger 插件）：`project-check → review(agent) → records-validate → human-accept(human) → cr-result → index-build → doc-sync → recheck`。真正的 findings 仍由独立 review 会话产生并写入 `.codereview/<round>/`；改 `.codereview/ledger.json` 后的 render/check 见下节，不走这条 workflow。
- **主页面/页面编辑流**（例如 `workflows/page.json`）：先检查是否已有该文件；没有就由负责主页面的会话创建它，节点只引用存在的 builtin/已安装插件工具（例如项目检查、文档/资源检查、页面构建、必要的插件工具）。如果页面构建/校验没有对应 builtin 且现有插件也没有该 tool，按上面的规则读插件编写文档、写并安装一个小插件，再用 `plugin` + `tool` 节点接入；不要阻塞在“没有自动化”上。创建或修改后必须 `truss project check .`，然后按下面流程跑。

### 主页面会话的推荐节奏

1. 读 `ROADMAP.md` 与自己的 workflow 文件；没有 `workflows/page.json` 就先建最小 DAG（可从 `project-check` 入口开始），不要等 LLM 手工跑每条命令。
2. `truss twc context -workflow page -node <入口节点>`。
3. `truss twc round start -workflow page -node <入口节点>`，保留 round id/fencing。
4. 编辑 → `truss run -workflow page .` → 只读失败节点的输出/错误 → 修复 → 重跑；必要时在 round 里记录 handoff。
5. 全部通过后 `truss twc round finish -round <id> -fencing <token> -outcome ok -summary "..."`；有未决项写进 handoff，不要靠口头记忆。

如果你负责的是新角色（不是 default/CR/page），沿用同样规则：新建或认领自己的 `workflows/<id>.json`，先 `project check`，再 `context`、`round start`、`truss run -workflow <id> .`、`round finish`。

## CR 台账与冷热分层

- `.codereview/ledger.json` 是 CR 编号、等级、所属轮次、是否修、验证证据与责任轮次的唯一事实源。不要手改 `.codereview/README.md` 的索引块、根 README 与 ROADMAP 的 `CR-LEDGER` 块、`.codereview/STATUS.md` 或 `.codereview/BACKLOG.md`；改 ledger 后直接运行 `python truss-plugins/timeooout-cr-ledger/cr_ledger.py render` 与 `check`（或通过 cr-ledger 插件的 `render`/`check` 工具；当前 `cr` workflow 不执行它们）。
- `.codereview/bugs/` 是迁移前的只读历史台账快照，可能已过时；不要更新它，也不要把它当作当前状态来源。
- **热层（< 1 屏）**：默认先读 `.codereview/STATUS.md`，再只看当前轮的 `RESULT.md` 与最新 `acceptance`。查某一条用 `python truss-plugins/timeooout-cr-ledger/cr_ledger.py show CR-2xx` 或 `grep -rn 'CR-2xx' .codereview`；不要默认把历史轮次正文全量读入上下文。归档原文仍须全量保留、append-only。
- **验收政策**：P0–P2 或违反已承诺契约的 finding 必须在验收前修复；未修 P3 进入 `BACKLOG.md`，记录 `ownerRound` 后可带账关闭。`ledger.json.policy.enforceFromRound` 之前的已归档轮次为 legacy 迁移，不追溯改写。

## 提交身份与 DCO 签名

本仓库的维护者提交身份（也是 DCO 1.1 `Signed-off-by`）：

```
Hang Jiayu (TimeOoout) <TimeOoout@outlook.com>
```

- 每次提交都必须带 DCO sign-off：优先用 **`git commit -s`**（自动追加 `Signed-off-by`）。
- 如果 `git config user.name` / `user.email` 未设置或不一致，先在本仓库设置：

  ```powershell
  git config user.name 'Hang Jiayu (TimeOoout)'
  git config user.email 'TimeOoout@outlook.com'
  ```

- 仓库本地配置在 `.git/config`（不随 git 版本化、不跨 clone 共享）；换机器/重新 clone 时需重新设置。
- 历史上未签的旧提交不追溯；新提交（含 amend）按上述规则执行。
- 项目许可证：Apache-2.0（见 `LICENSE`、`CONTRIBUTING.md`、`THIRD_PARTY_NOTICES.md`）。
