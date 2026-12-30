# 0088 Workflow IO 字段清理与 Round 决策动作日志

- 日期：2026-12-22
- 状态：草案（实施中）
- 相关：0087（记录契约与标准 Workflow 顺序）、0082（Host/Round 状态归属）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0088",
  "title": "Workflow IO 字段清理与 Round 决策动作日志",
  "date": "2026-12-22",
  "status": "accepted",
  "milestones": ["v2-19"],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

现在存在两套半成品“输入/输出”语义，且都没有记录“每一轮做了什么决策、执行了什么动作”：

1. Workflow 的输入接口只实现了一半：`WorkflowDAG.inputs`/`ProjectSpec.inputs` 只声明槽位，没有 `truss run`/Host/MCP 的传参入口；`nodes[].inputs` 只能绑定 `${node.output}` 和 `${project.root}`，无法接收 agent 在运行前提供的数据；`nodes[].outputs`、`nodes[].slots`、`ProjectSpec.outputs` 与 `workspace` 则完全没有运行时消费者，而插件工具运行时实际上需要 agent 提供参数；
2. `round start` 在 `runs/rounds/<round-id>/` 下创建空的 `input/shared/output/tmp` 目录，但 `truss run` 另建 `runs/workflows/<run-id>/` 并把 `run:` 逻辑根指向它；自举 workflow 都在 `project:` 上操作，round 四个目录始终为空；
3. Round 目前只有 id/workflow/node/status/summary/baseVersion/checks/handoff 等外壳，没有结构化的 decisions/actions 记录；workflow 的 `decision` 节点回答只落在 run 记录里，难以按轮次索引。

结果是：workflow 的输入声明与节点绑定都不可用，插件拿不到 agent 提供的数据；未消费的 outputs/slots 看起来像过程记录但实际不可用，round 目录看起来有产物但实际为空，0087 要求的“每轮决策/动作可追踪”也缺少 canonical 载体。

## 备选方案

A：继续实现 workflow 槽位数据流（slots / workspace 读写路由 / 节点输入输出），把 round 目录填满。成本高，需要重做 run 目录与 round 目录归属、SDK 路径映射与 `workspace:` 能力；当前自举与模板都不依赖节点间数据流，投入产出不划算。

B：拆分两个概念并清理未消费字段：
- Workflow 保留拓扑与执行契约（`after`、`builtin/plugin+tool`、`decision`、`timeoutSeconds`、`onFailure`），并补全“agent/调用方 → 插件”的显式输入契约：workflow 顶层声明 `inputs`，插件节点 `inputs` 作为工具实参映射；删除未消费的 `nodes[].outputs`/`nodes[].slots`、`WorkflowDAG.outputs`、`ProjectSpec.inputs/outputs/workspace` 与空目录（无正式发布，无需兼容迁移）；
- Round 增加结构化决策/动作日志（journal），作为每轮过程的 canonical 记录；workflow run 结果通过 `runId` 关联，不重复存动作明细。

C：把 decisions/actions 塞进 workflow 的 inputs/outputs 或 workflow 节点字段。会让静态 DAG 定义混入运行态审计数据，节点复用、模板校验和索引都变复杂，不可取。

## 决策

选择 B。

### 1. Workflow 输入契约与未消费字段清理

#### 保留并重做：agent/调用方 → 插件节点的输入

原意是插件运行时需要 agent 提供数据；保留输入能力，但把“槽位/数据流”改成明确的“运行参数 + 插件实参映射”。

- **Workflow 声明输入**（`WorkflowDAG.inputs`，按名字索引的对象）：

```json
"inputs": {
  "slug": {"type": "string", "required": true, "description": "页面 slug"},
  "content": {"type": "string", "required": false, "default": ""}
}
```

  - 类型限定 `string|number|boolean|object|array`；`required` 默认 false；`default` 必须匹配类型且与 `required: true` 互斥；输入名符合 `nameRE`。
  - 输入声明属于单个 workflow；`ProjectSpec` 不再保留另一套 `inputs/outputs`。

- **插件节点映射工具实参**（`nodes[].inputs`，JSON 对象，值可以是任意 JSON 字面量或整值引用）：

```json
{
  "id": "write-page",
  "plugin": "timeooout-page",
  "tool": "WritePage",
  "inputs": {
    "slug": "${inputs.slug}",
    "root": "${project.root}",
    "decision": "${scope.output}"
  }
}
```

  - 仅 `plugin + tool` 节点可写 `nodes[].inputs`；`builtin`/`decision` 节点写了按非法字段拒绝，避免“写了但没人消费”。
  - 引用只支持整值替换（字符串值必须整体是 `${...}`）：`${inputs.<name>}` 取 workflow 输入并保留其 JSON 类型；`${project.root}` 取项目根路径字符串；`${<node>.output}` 取上游节点整体输出。不支持表达式、字符串拼接或嵌套路径。
  - 其它字符串/数字/对象等按字面量原样传给插件；插件 tool 的 `inputSchema` 仍由插件自身解释，宿主只按 workflow 声明做类型校验，不引入完整 JSON Schema 校验器。

- **运行入口传值**：
  - CLI：`truss run -workflow <id> --input key=value`（字符串，可重复）与 `--inputs-file <json 文件>`（JSON 对象，适合复杂/结构化数据）；同一 key 重复报错。
  - Host HTTP 与 MCP `workflow_run`：请求体/参数增加 `inputs` 对象。
  - 宿主在节点执行前合并 default，拒绝未知 key、缺失必填项和类型不符，并列出缺失的输入名与 description；校验失败不启动 run。解析后的 `inputs` 存入 `run.json`，journal 只引用 runId，不重复存。

- **与 decision 节点的分工**：运行前一次性给出的数据走 workflow `inputs`；运行中需要暂停向 agent/human 提问时继续用 `decision` 节点，其回答成为节点输出，可通过 `${<node>.output}` 传给下游插件（当前回答为字符串）。

- `project check` 静态校验：输入声明的名字/类型/default；`nodes[].inputs` 只允许出现在插件节点；`${inputs.x}` 必须已声明；`${node.output}` 必须引用 DAG 中已有节点（运行到该节点时仍按现有规则要求输出已产生）。

#### 删除未消费字段与目录

- 删除 `nodes[].outputs`、`nodes[].slots`、`WorkflowDAG.outputs`、`ProjectSpec.inputs/outputs/workspace`；`project check` 对这些字段按未知/已移除字段拒绝。
- 现有虚拟字段的测试 fixture 同步删除/更新；如果后续确实出现节点间传文件需求，重新设计为显式 `artifacts`（固定路径、produces/consumes、校验规则），不恢复通用槽位。
- `round start`/`finish` 不再创建 `runs/rounds/<roundId>/` 目录（含四个空子目录与 context/handoff 快照）；Context 仍由命令按需返回；round 的持久化记录只存 dataDir：`<dataDir>/projects/<projectID>/rounds.json`（生命周期索引）与 `<dataDir>/projects/<projectID>/rounds/<roundId>.json`（RoundJournal），不写项目仓库、不随 git 提交。
- **CR 评审记录改名**：原 `.codereview/<roundId>/round.json` 的 schema 从 `truss.round/v1` 改为 `truss.cr-round/v1`，避免与会话 RoundJournal 混淆；同步更新 0087 提到的 CR round 记录模板、`records.SchemaRound`、校验器与文档（`round.json` 文件位置和字段不变）。

### 2. Round Journal（每轮决策与动作）

新增 `RoundJournal`（schema `truss.round-journal/v1`），只存 dataDir：`<dataDir>/projects/<projectID>/rounds/<roundId>.json`，不写仓库、不进 git。`round start` 创建初始文件（数组为空）；活动期间由宿主在 round 锁内以临时文件 + rename 原子增量更新；`round finish` 校验并落定 `finishedAt/outcome/handoff`；租约过期接管时将旧 journal 定格为 `outcome: "expired"`。

journal 只存引用、摘要和路径，不复制完整命令输出或文件内容（完整数据在 run.json 与 `artifacts` 指向的文件中）。

```json
{
  "schema": "truss.round-journal/v1",
  "roundId": "20261222T040108-9255f865",
  "workflow": "cr",
  "node": "review",
  "actor": "agent",
  "goal": "按 0087 契约核对并修复本轮 CR 记录",
  "baseVersion": 12,
  "startedAt": "2026-12-22T04:01:08Z",
  "finishedAt": "2026-12-22T04:20:00Z",
  "outcome": "ok",
  "runIds": ["20261222T041200-abcd1234"],
  "decisions": [
    {
      "id": "D1",
      "source": "decision-node",
      "node": "choose-scope",
      "runId": "20261222T041200-abcd1234",
      "actor": "agent",
      "question": "本轮修哪些 finding？",
      "options": ["P0-P2", "全部"],
      "choice": "P0-P2",
      "at": "2026-12-22T04:10:00Z"
    },
    {
      "id": "D2",
      "source": "agent",
      "question": "P3 如何处理？",
      "choice": "进入 BACKLOG",
      "rationale": "不阻塞本轮验收",
      "at": "2026-12-22T04:11:00Z"
    }
  ],
  "actions": [
    {
      "id": "A1",
      "kind": "decision",
      "ref": "D1",
      "result": "ok",
      "at": "2026-12-22T04:10:00Z"
    },
    {
      "id": "A2",
      "kind": "decision",
      "ref": "D2",
      "result": "ok",
      "at": "2026-12-22T04:11:00Z"
    },
    {
      "id": "A3",
      "kind": "run",
      "ref": "20261222T041200-abcd1234",
      "result": "ok",
      "at": "2026-12-22T04:15:00Z"
    },
    {
      "id": "A4",
      "kind": "check",
      "ref": "C1",
      "result": "ok",
      "at": "2026-12-22T04:18:00Z"
    }
  ],
  "artifacts": [
    {
      "path": ".codereview/20261222T040108-9255f865/round.json",
      "kind": "cr-round"
    }
  ],
  "checks": [
    {
      "id": "C1",
      "kind": "project-check",
      "passed": true,
      "violations": 0,
      "evidence": "round finish 自动检查 truss.project：0 violation",
      "at": "2026-12-22T04:18:00Z"
    }
  ],
  "handoff": {
    "summary": "补齐 CR 轮次记录并修复校验失败项",
    "next": ["重跑 records-validate 与 index-build"],
    "openQuestions": []
  }
}
```

#### 顶层字段

| 字段 | 存在时机 | 所有者 | 约束 |
| --- | --- | --- | --- |
| `schema` | 始终 | 宿主 | 固定 `truss.round-journal/v1` |
| `roundId` | 始终 | 宿主 | 等于 `rounds.json` 当前/最近 Round.ID 及文件名（`<roundId>.json`） |
| `workflow` | 始终 | 宿主 | `round start` 时的 workflow id 快照 |
| `node` | 始终 | 宿主 | `round start` 时的 node id 快照 |
| `actor` | 可选 | 调用方 `round start --actor` | `human \| agent \| system`；未指定则省略；goal 自动循环为 `agent/system` |
| `goal` | 可选（goal 模式必填） | `round start --goal`，为空时 finish 可补 | 非空字符串；非空后 finish 不改写（修订写入 decisions） |
| `baseVersion` | 始终 | 宿主 | start 时的 `stateVersion`，非负整数 |
| `startedAt` | 始终 | 宿主 | RFC3339 UTC，等于 Round.StartedAt |
| `finishedAt` | finish/过期后必填 | 宿主 | RFC3339 UTC，不得早于 `startedAt`；active 时省略 |
| `outcome` | finish/过期后必填 | 宿主 | `ok \| failed \| expired`；与 `rounds.json` 的最终 outcome 一致 |
| `runIds` | 始终（`[]`） | 宿主 | 绑定到本 round 的 runId 列表，唯一，按首次绑定顺序；每个 run 的 `run.json.roundId` 反向匹配 |
| `decisions` | 始终（`[]`） | 宿主/调用方 | 决策列表，见下 |
| `actions` | 始终（`[]`） | 宿主 | 时间线索引，见下 |
| `artifacts` | 始终（`[]`） | 调用方 finish 提交 | 本轮产物登记，见下 |
| `checks` | 始终（`[]`） | 宿主 | 校验结果列表，见下 |
| `handoff` | `ok`/`failed` 必填；`expired` 可省略 | 调用方 finish 提交 | `summary` 非空，见下 |

数组字段序列化为 `[]`（不得为 `null` 或缺失）；`actor`/`goal`/`handoff`/`finishedAt`/`outcome` 按上述时机省略或出现。

#### `decisions[]`

| 字段 | 必填 | 约束/说明 |
| --- | --- | --- |
| `id` | 是 | 宿主顺序分配 `D1`、`D2`…，本轮唯一且不复用；调用方不指定 |
| `source` | 是 | `decision-node \| human \| agent` |
| `question` | 是 | 非空；decision 节点取 `DecisionRequest.prompt` |
| `choice` | 是 | 非空；decision 节点取回答文本，不要求属于 `options` |
| `options` | 否 | 字符串数组；decision 节点复制 `DecisionRequest.options`，空则省略 |
| `rationale` | 否 | 非空字符串；手工/agent 补充决策可填，decision 节点自动记录留空 |
| `node` | source=decision-node 时必填 | decision 节点 id |
| `runId` | source=decision-node 时必填 | 必须在 `runIds` 中 |
| `actor` | 否 | `human \| agent \| system`；decision 节点取 `DecisionRequest.actor`，手工决策自行声明 |
| `at` | 是 | RFC3339 UTC，回答/提交时间，须在 `[startedAt, finishedAt]` 内（active 时无上界） |

`decision-node` 回答由宿主自动追加；`round finish` 可追加 `source=human|agent` 的决策。手工决策提交中不传 `id`，由宿主分配并返回映射。

#### `actions[]`

`actions` 是宿主自动维护的时间线，只引用 `runIds`/`decisions`/`checks` 中的对象并记录结果，不重复存明细；不记录 agent 的逐次文件编辑（文件级结果由 `artifacts` 表达，避免高频噪声与不可信自报）。

| 字段 | 必填 | 约束/说明 |
| --- | --- | --- |
| `id` | 是 | 宿主顺序分配 `A1`、`A2`…，本轮唯一 |
| `kind` | 是 | `run \| decision \| check` |
| `ref` | 是 | `run` 对应 `runIds` 中的 runId；`decision` 对应 `D<n>`；`check` 对应 `C<n>`；`(kind, ref)` 本轮唯一 |
| `result` | 是 | `ok \| failed`；必须与被引用记录一致（run 成功/失败、decision 恒为 ok、check 的 `passed` 映射） |
| `at` | 是 | RFC3339 UTC；run 取 run 结束时间，decision/check 取对应记录的 `at` |

run 在进入终态（succeeded/failed）后追加一条 `run` action；decision 回答后立即追加；check 记录后追加。数组顺序按追加顺序，消费方可用 `at` 排序。

#### `artifacts[]`

| 字段 | 必填 | 约束/说明 |
| --- | --- | --- |
| `path` | 是 | 相对项目根的 POSIX 路径（不可绝对路径、不可含 `..`、不可越出项目根）；本轮唯一；finish 时文件必须存在 |
| `kind` | 是 | `devnote \| cr-round \| acceptance \| evidence \| other` |

- `devnote`：指向 `.devnote/NNNN-*.md`，其 `truss-meta.roundId` 必须等于本轮 `roundId`；
- `cr-round`：指向 `.codereview/<roundId>/round.json`，其 `roundId` 必须等于本轮 `roundId`；
- `acceptance`：指向 `.codereview/<roundId>/` 下的验收证据文件；
- `evidence`：测试/校验/运行证据文件；
- `other`：其他本轮产物。
- 该字段取代旧 `Round.Handoff.Artifacts`，不再在 `handoff` 中重复。

#### `checks[]`

| 字段 | 必填 | 约束/说明 |
| --- | --- | --- |
| `id` | 是 | 宿主顺序分配 `C1`、`C2`…，本轮唯一 |
| `kind` | 是 | `project-check \| records-validate \| index-build \| doc-sync \| test \| vet \| build \| other` |
| `passed` | 是 | bool |
| `violations` | 是 | 非负整数；`passed=true` 时必须为 0，失败时允许 0（evidence 说明错误） |
| `evidence` | 是 | 非空；runId、测试名、命令或输出摘要路径 |
| `runId` | 否 | 若由 workflow run 节点产生，必须在 `runIds` 中 |
| `at` | 是 | RFC3339 UTC |

`checks` 由宿主自动采集：workflow run 完成时记录校验类节点（`project-check`/`records-validate`/`index-build` 等）的执行结果；`round finish` 自带 `project-check` 也记一条。保留失败尝试的 check 记录；`outcome=ok` 的通过门禁由 finish 行为保证（finish 时 project-check 未通过则拒绝 ok），不要求历史 checks 全通过。

#### `handoff`

| 字段 | 必填 | 约束/说明 |
| --- | --- | --- |
| `summary` | `ok`/`failed` 时必填 | 非空；本轮结果摘要 |
| `next` | 否 | 非空字符串数组；下一步动作（由旧版单个 string 改为数组） |
| `openQuestions` | 否 | 非空字符串数组；未决问题 |

#### 校验与归类

- 所有 ID（`D<n>`/`A<n>`/`C<n>`）由宿主分配，调用方不直接编辑 journal JSON；journal 写入必须在 round 锁内原子替换。
- finish 时校验：schema/必填/枚举/时间顺序；ID 唯一；`actions` 引用闭合且 `(kind, ref)` 唯一；`decision-node` 决策的 `node/runId` 合法；`runIds` 与 `run.json.roundId` 双向一致；artifact 路径存在且 `roundId` 交叉匹配；不存在仍处于 running/waiting 的本轮绑定 run。
- 本地 `records-validate` 在 dataDir 存在时额外执行上述 journal 校验；journal 只存 dataDir、不进 git，因此 CI 的 `records-validate`/`index-build` 不依赖它，git 内 devnote/CR/ROADMAP 的外键仍由各自结构化记录校验与派生。
- `rounds.json` 只保留生命周期索引：`id/workflow/node/status/outcome/baseVersion/startedAt/finishedAt/fencingToken/leaseExpiresAt` 与 `journalPath`；`summary/handoff/runIds/decisions/actions/artifacts/checks` 只以 journal 为 owner，不在 Round 状态中重复存储。

### 3. 与 workflow/run 的衔接

- 活动 round 下执行 `truss run` 时，把 `runId` 绑定到当前 round：run 记录增加 `roundId` 与解析后的 `inputs`，journal 追加 `runIds`；run 进入终态后追加 `run` action 并采集其校验类节点的 `checks`。
- workflow `decision` 回答同时落 run 记录（现有 answer 文件/输出）与 journal `decisions`（`choice` 取回答文本，无自动 rationale）并追加 `decision` action。
- `round finish` 接受 `actor/goal（为空时）/decisions/artifacts/handoff` 输入，补记 finish 的 project-check 与 check action，校验并落定 journal；不再写任何空槽位目录或 `runs/rounds` 快照。
- 本地 `index-build`/查询可读 journal 展示轮次时间线；ROADMAP、`.devnote`、`.codereview` 的 git 索引仍从 git 内结构化记录重建，CI 不依赖 dataDir 的 journal。

## 实施顺序

1. 重做 workflow 输入契约：workflow 顶层 `inputs` 声明 + 插件节点 `inputs` 实参映射（`${inputs.name}`/`${project.root}`/`${node.output}`），CLI（`--input`/`--inputs-file`）/Host/MCP 传参与 preflight 校验，`run.json` 记录 `inputs`；删除未消费的 `outputs/slots/workspace` 与 `runs/rounds` 快照，更新 `project check`/fixture/测试；CR round 记录 schema 改名 `truss.cr-round/v1`；
2. 增加 RoundJournal（`truss.round-journal/v1`）类型与落盘/查询（仅 dataDir；CLI/MCP/Host API 同步），按上述字段与所有权实现 start/run/decision/finish 自动采集；
3. 接通本地 journal 校验（dataDir 存在时由 `records-validate` 调用），补悬空引用、重复 ID、字段缺失、artifact roundId 不一致、活跃 run 未结束等失败用例；确认 CI 路径仍只依赖 git 记录；
4. 用真实 devnote/cr workflow 走一遍 `round start → run`（带 `--input`/`--inputs-file`）`→ decision → finish`，确认插件拿到 agent 输入、journal 非空、引用闭合，且 git 内索引可从记录重建；
5. goal/模板后续再消费 RoundJournal；本步不做多 active round、不做节点间数据流复刻。

## 后果

- 删除未消费的 workflow `outputs/slots/workspace` 槽位和空目录，减少误解与 schema 负担；保留并重做 `inputs` 作为“agent/调用方 → 插件”的运行参数契约，不再兼作节点数据流；以后需要节点间传文件时按真实需求重新设计 `artifacts`。
- 每轮决策/动作有单一 canonical 记录（RoundJournal，`truss.round-journal/v1`，仅 dataDir），run 记录通过 `runId` 关联，不再靠目录或自然语言拼接；CR 评审记录改为 `truss.cr-round/v1`，与会话日志按 `roundId` 关联但语义不再混淆。
- Round 状态不重复存内容字段，避免 `rounds.json` 与 journal 双写漂移；journal 通过 `roundId` 与 git 内 devnote/CR 记录交叉引用。
- ROADMAP/索引/CR 台账/站点全部从 git 内结构化记录派生；本机轮次时间线从 journal 查询；任何字段可追溯到 roundId/runId/devnoteId/findingId。
- 迁移成本为零（尚无正式发布）；需要同步删除现有 schema 校验测试与文档中关于 outputs/slots/workspace 运行时的描述，并更新 AGENTS/文档中的 workflow 输入用法。

## 实施进度（2026-12-22）

已完成：WorkflowDAG.inputs 声明/类型/default 校验、节点 inputs 改 json.RawMessage 并支持 ${inputs.name}/JSON 字面量、CLI --input/--inputs-file、HTTP sync/async/MCP inputs 注入、run.json inputs、preflight 前移；CR round schema 改名 truss.cr-round/v1；RoundJournal 初版 start/finish 落盘、AppendRunEvent、AppendDecision。待续：journal 锁内增量更新与完整校验/查询、rounds.json 索引瘦身、checks/artifacts、删除 outputs/slots/workspace 与空目录。

### 实施进度更新（后续轮次）

已实现并验证：workflow inputs（声明/默认/类型/preflight、节点 JSON 字面量与 ${inputs.*} 映射、CLI/HTTP/MCP 传参、run.json inputs）；删除未消费 nodes[].outputs/slots、ProjectSpec inputs/outputs/workspace 与 round start 空目录快照；CR schema truss.cr-round/v1。RoundJournal：新 schema 字段（baseVersion/outcome/handoff/structured artifacts/checks）、D/A/C ID 分配、finish 自动 project-check check/action、run 生命周期（start 绑定 runIds、终态 run action ok/failed）、decision-node 自动写 decision+action、workflow check 类节点自动采集 checks+action、lease 过期 outcome=expired、锁内原子更新、rounds.json slim + journalPath。records-validate 在 dataDir 存在时校验 journal（schema/枚举/ID/引用闭合、runIds↔run.json.roundId 双向、artifact 路径/kind/存在/roundId 交叉）；CLI/HTTP/MCP journal 查询已接入。后续已接续：更完整失败用例、纯计算插件端到端对照、文档/ledger 收尾与独立验收（见下）。

### CR-334～CR-345 修复记录

按 CR 复验修复：finish 先 ValidateJournal/读 journal 失败不覆盖/空 summary 拒绝/所有 journal 写错误向上传播/artifact 存在性与 roundId 交叉校验；MCP round_* 统一走 host HTTP；start --actor/--goal、finish 手工 decisions 与 next[]；lease 过期不绑定；runs 缓存清理后的 journal 降级校验；ROADMAP 链接 .devnote/；inputs-file null 拒绝；journal 时间/结果/rounds.json 一致性；ParseRound 强制 truss.cr-round/v1；清理 runs/rounds 死代码与锁文件；hook matcher 升级。

### CR-346～CR-347 残余修复记录

start/finish 在 journal 写失败时按 rounds.json 原字节回滚 state（无 state 文件时删除），补失败注入测试；runs 缓存清理保留 active round RoundJournal 已登记的 run，并允许 active journal 在 run.json 已被淘汰时按终态 run action 降级校验；终态 run 必须有 run action（ok/failed round 强制、run.json 终态在 records-validate 强制）；手动 decision ID 随 finish 响应 `decisions` 返回；重建 ROADMAP 索引链接并实际 git rm 锁文件、修正 .gitignore；MCP/architecture/quickstart 与 schema/缓存注释对齐 dataDir RoundJournal。另归档 0090 自动上下文包（draft）、0091 架构维护与周期收口、0092 internal/app 拆分与宿主分层收口。

### CR-348～CR-351 修复记录

引入最小 `round.Store`：`OpenStore(projectRoot, dataDir)` 只接收已解析的 canonical 项目根，state/journal 路径、读写、append、事务全部收进 Store，移除 `round.SetDataDir`、包级 dataDirOverride 与本地 `.truss` fallback；app/workflow/records/roundselfcheck 均显式传 dataDir（records-validate 经 workflow.Env.DataDir 接收）。CLI/Host/MCP round 请求统一 canonical root，修子目录 journal/state 查错或 403；过期接管事务快照 state + 旧/新 journal，旧 journal、state、新 journal 任一步失败均按原字节恢复；RecordRun 幂等并 upsert run action，finish 前按 run.json 终态 reconcile 缺失 action，register/unregister journal 写失败记录到 run.Error 并返回错误。ROADMAP M30、round/round_admission 注释与 CLI usage 同步清理。B 方案（journalDir 切项目 `.truss`）与 app 拆分不在本切片。

### CR-352～CR-354 残余修复记录

事务快照现在对“事务前不存在”的新 journal 也记录 key，restore 时删除 orphan file；写入顺序改为 journal（旧 expired → 新 active）先于 state（Start），Finish 也是 journal 先于 state；OpenStore 在加锁后自动恢复崩溃中间态：journal 终态但 state 仍 active 时补齐 Last/outcome（ok/failed 递增 stateVersion，expired 不递增），active state 缺 journal 时落定 failed，未提交的 orphan active journal 删除。补 start/finish/expired 三处 panic 式崩溃模拟与缺 journal 恢复测试。records-validate 新增 RunRecordsBuiltinWithDataDir 测试入口并断言 journal 真正参与校验；Journal 限制 roundId 为安全 slug；projects/round_service/twc_round 注释与 CLI 头补齐。

### 0092 前置 0：删除 app 侧 round mirror

删除 `internal/app/round_service.go` 的 `roundStateMirror`、`mirrorRoundState`、`restoreRoundMirror` 以及 round action/goal finish 路径中的 mirror 调用；项目目录不再生成 `.truss/rounds.json` / `.truss/rounds/`，host 只通过 `round.Store(root, dataDir)` 读写 rounds.json/RoundJournal（锁仍为 `.truss/rounds.lock`）。删除 `TestRoundStateMirrorAndRestore`，新增 round action 不写 legacy mirror 的回归测试；清除本地已生成的 legacy rounds.json。此切片不改变协议、不移动锁、不做 recordsbuiltins 拆分。

### 2026-12-30 收尾（本轮）

- **ValidateJournal 加固**：补 decision/action/check ID 格式（`D<n>`/`A<n>`/`C<n>`，禁止 0 起始）、`checks.kind` 枚举、`checks.violations` 非负、decision `actor` 枚举与 `options`/`rationale` 非空、handoff `next`/`openQuestions` 非空、active 不得带 `finishedAt`、`question`/`choice`/`evidence` 去空白校验。
- **失败用例**：新增 `twc/round/journal_validate_test.go` 表驱动用例（约 60 个失败场景）；`internal/app/round_journal_validation_test.go` 补 `records-validate` 跨文件失败用例（终态 run 缺 action、run action 与 run.json 不一致、run roundId 不一致、run 绑定缺失、finish 后仍绑定未终态 run、run.json 缺失、artifact 缺失/交叉引用、悬空 action 引用）。
- **纯计算插件对照**：`internal/app/plugin_standalone_test.go` 的 `TestStandaloneAndWorkflowInputsSamePlugin` 已覆盖同一插件 standalone 与 workflow `inputs` 调用的参数一致性；`TestStandalone...` 断言 standalone 不产生 run/round/journal；本轮核对后无需新增实现。
- **文档与索引**：`AGENTS.md` 更新 workflow `inputs`/`outputs` 口径；`docs/quickstart.md` 补 journal 校验规则；devnote 0088 标 `accepted`；fresh index 待 devnote workflow 刷新。
- **剩余**：无（0088 本轮收口）。
