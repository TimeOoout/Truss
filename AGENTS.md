# Agent 工作约定

## 会话启动：先选定并进入 TWC workflow

新会话在改代码或文档前，先按以下顺序做，不要凭记忆直接开工：

1. 读 `ROADMAP.md` 顶部（当前版本、阶段、验收基线）与对应 workflow 定义：`truss.project/workflows/<id>.json`（旧 `workflow.dag.json` 已移除，不再兼容）；有多个 workflow 时先按任务选择 id（普通推进、CR、页面编辑等），无法判断就问用户。
2. 用 `truss twc context -workflow <id> -node <node>` 读取该节点的 context（brief / acceptance / upstream / nodeSpec）；没有指定节点时先选该流的入口节点。
3. 开始工作前运行 `truss twc round start -workflow <id> -node <node> [-dir .]`，保留返回的 round id 与 fencingToken。
4. 完成修改后运行 `truss run -workflow <id> .`，按该流的结果修到通过，再按协议完成 round finish / handoff。

说明：`truss run` 只执行 DAG 内的确定性 builtin 或插件节点，不会自动新建 LLM 会话；CI 的 `roundselfcheck` 也只验证仓库默认 workflow。新会话的“自动选流/起会话”由本文件的启动约定与宿主调度负责，不能假定 `truss run` 替你做。

## 每个会话怎么编排自己的 workflow

会话的职责是编排并运行自己负责的那条 workflow，让 Truss 执行可复现步骤；LLM 只做判断、写代码和修复失败节点，不要用 token 手工重放已经编排好的检查。

### 编排原则

- 确定性步骤优先用 builtin（`project-check` / `go-test` / `go-vet` / `cross-build` / `doc-sync` / `fix` / `consolidate` / `cr` / `cr-fix` / `records-validate` / `index-build`（重建索引）/ `index-check`（只检查不写入）/ `cr-result`）；需要业务动作时才用 `plugin` + `tool`（如 `dev-workflow`、`cr-ledger`）。不要写不存在的 builtin；当前没有通用 `shell`/LLM 节点，需要时先提出并实现。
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

- **普通推进流**：例如 `default`（check → test → vet → cross-build → doc-sync → records-validate → index-check → cr-ledger-check → cr → cr-fix → consolidate）；当前仓库的 `workflows/default.json` 就是这条。`records-validate` 校验记录 schema/索引/视图，`index-check` 只读检查 `.devnote/README.md`、ROADMAP 决策/轮次表与 `truss-meta` 是否最新（不写盘；过期时运行 devnote/cr workflow 或 `index-build` 重建），`cr-ledger check` 校验 CR 台账生成物。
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
