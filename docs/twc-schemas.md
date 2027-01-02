# Truss 项目与工作区规格（TWC L1 schema `twc/v1`）

> 对应版本：v2.7.12-alpha（最后核对 2027-01-02）
>
> 状态：v2 的首个切片已实现（`twc/project` + `truss project check`，`twc/workspace` + `truss workspace check`）。
> 这是**离线契约检查**，不依赖已安装插件，也不调用 LLM。

## 1. 目录与文件

自描述项目目录（`.devnote/0019`）：

```text
truss.project/
├── project.json          ProjectSpec（必需）
├── architecture.json     ArchitectureSpec（可选；framework 模式必需；0116）
├── embed.json            EmbedSpec（embedded 模式配置；0116/0100）
├── workflows/<id>.json   WorkflowDAG（至少一个；多 workflow）
├── gap-plugins/<id>.json GapPluginSpec（可选，0..N）
└── templates/<id>.json   TemplateContract（可选，0..N）
```

`truss.project/workflows/<id>.json` 至少要有一个；旧的 `workflow.dag.json` 在 v2.4.0-alpha 已移除、不再兼容。选择规则：显式指定 `workflow` id 优先；未指定时仅在只有一个 `workflows/*.json` 时自动选择它，多个时必须显式指定。workflow id 取文件名（去 `.json`），需匹配 `[a-z0-9][a-z0-9._-]*`，不可重复。`truss run -workflow <id>`、`POST /v1/project/run {"workflow": "<id>"}`、`truss twc round start -workflow <id>` 与 `truss twc context -workflow <id>` 均支持选择。

自描述工作区目录：

```text
truss.workspace/
└── workspace.json        WorkspaceSpec（必需；名称、描述、项目引用、插件默认配置、默认权限）
```

`spec.json` / `decisions.json` / `gate-report.json` / `plugins.lock.json` / `expansions/`
属于后续（L2 / 运行产物），本切片尚未定义。

发现方式：`truss project check [目录]` 从该目录向上找最近的 `truss.project/`；`truss workspace check [目录]` 向上找最近的 `truss.workspace/`（都类似 git 找 `.git`）。

## 2. schema

所有文件顶层必须带 `"schemaVersion": "twc/v1"`；解析为**严格 JSON**（未知字段拒绝、顶层不能是 `null`、
结尾不能有多余内容）。与插件清单的 `truss/v1` 是两套契约。

### 2.1 ProjectSpec（`project.json`）

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `schemaVersion` | string | 是 | `twc/v1` |
| `name` | string | 是 | 小写字母、数字、`. _ -` |
| `description` | string | 是 | 给 agent 理解项目的简介 |
| `plugins` | map | 否 | 键是插件 id（`publisher/name`），值是 `{version, config}`；`config` 是插件配置。`project check` 只校验 `config` 是 JSON 对象且不含疑似密钥字段（P-005）；覆盖值的声明 `type` 在能扫描到插件源码清单时由 `plugin-check` 的 `SCHEMA-002` 校验，合并后的 `type`/`required` 在运行时由 `pluginconfig.Resolve` 校验（见 §6） |
| `acceptance` | string[] | 是 | 至少一条验收标准 |
| `permissions` | string[] | 否 | 项目级能力白名单；元素非空（P-019）；**显式 `[]` = 全拒绝**，未写 = 无白名单限制（不再回退工作区，0082/CR-360） |
| `twc` | object | 否 | `{planner}`：TWC planner provider（插件短名或 `publisher/name`）；工作区 `twc.planner` 已按 0082 解绑，运行时仅项目配置 > `TRUSS_TWC_PLANNER`（P-020） |
| `failurePolicy` | string | 否 | `abort`（默认）/ `skip` / `retry` |
| `runsCacheMaxBytes` | int64 | 否 | `runs/workflows/<run-id>/` 缓存容量上限（字节）；`0`/省略 = 不自动清理。每次新 workflow run 启动时清理最旧目录，保留活动 run 与 active round RoundJournal 已登记的 run。 |
| `approvals` | object | 否 | M32 运行时权限申请策略：`{enabled: bool, approver: "agent"|"human"}`；默认关闭。approver 省略按 human 处理。启用后插件只能申请已声明但被 allowlist 拦截的能力。 |
| `developmentMode` | string | 否 | 0116 开发范式：`framework` / `embedded` / `governance`；缺省/空按 `governance` 兼容旧项目；非法值报 `MODE-001`；新项目默认写 `governance`。详见 [docs/development-modes.md](development-modes.md)。 |

### 2.2 WorkflowDAG（`workflows/<id>.json`）

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `schemaVersion` | string | 是 | `twc/v1` |
| `description` | string | 否 | 面向用户的用途说明：这条 workflow **什么时候用、做什么**（不要只重复节点列表）；仅用于展示与选择，不参与执行语义。旧 workflow 文件可省略该字段，仍然合法。Workbench snapshot 的 `workflows[].description` 优先取这里的值；缺失或为空时回退 `internal/services/projecttemplates.WorkflowDescription` 的内置默认说明（覆盖 `default` / `devnote` / `cr` / `page` / `release`），仍为空则返回空字符串，由前端显示“未填写用途说明”。 |
| `inputs` | map | 否 | 0088 运行输入声明：`{type: string|number|boolean|object|array, required?, default?, description?}`；**input 名必须匹配 nameRE `^[a-z0-9][a-z0-9._-]*$`**（小写字母/数字开头，仅 a-z 0-9 . _ -；用 `display_name`，不要 camelCase `displayName`）；required=true 与非 null default 互斥，default 必须匹配 type |
| `nodes[].id` | string | 是 | 小写 slug，唯一 |
| `nodes[].builtin` | string | 否 | 宿主内置任务名（如 `project-check` / `go-test` / `go-vet` / `cross-build` / `doc-sync` / `records-validate` / `index-check` / `arch-check` / `plugin-check` / `decision-gate` / `review-gate` / `mode-boundary`）；与 `plugin`+`tool` 互斥，且不参与插件声明检查 |
| `nodes[].plugin` | string | 与 `builtin` 二选一 | 必须在本项目 `ProjectSpec.plugins` 中声明；与 `tool` 成对使用 |
| `nodes[].tool` | string | 与 `builtin` 二选一 | 工具名（配合 `plugin`） |
| `nodes[].after` | string[] | 否 | 依赖节点 id；不能自指、必须存在、整体无环 |
| `nodes[].inputs` | map[string]any | 否 | 仅 plugin+tool 节点的工参映射；值为任意 JSON 字面量或整值引用 `${inputs.name}` / `${project.root}` / `${<node>.output}`；`${<node>.output}` 的目标必须在当前节点的 `after` 传递闭包内（可达上游，P-033） |
| `nodes[].capabilities` | string[] | 否 | 节点能力声明 |
| `nodes[].timeoutSeconds` | int | 否 | 不能为负 |
| `nodes[].onFailure` | string | 否 | `abort` / `skip` |
| `nodes[].decision` | object | 否 | 中途决策节点：`{actor: "agent"|"human", prompt, options?}`；与 builtin/plugin+tool 三选一。执行到该节点暂停 run，等待回答后以回答 JSON 作为输出。 |

decision 节点：`actor` 只能是 `agent` / `human`，`prompt` 必填；`options` 可省略（自由回答），给出时不能有空值/重复。`timeoutSeconds` 省略时 decision 节点不设自动超时；设置后按该超时等待。run record 的 `pendingDecision` 暴露当前问题，回答通过宿主 `POST /v1/runs/{id}/answer` 或 `truss twc answer -run <id> -node <id> -answer <文本>` 写入。

`description` 示例（省略 `description` 即旧文件写法，同样通过 `project check`，旧项目无需迁移）：

> 兼容边界：`description` 是 0117 新增字段；旧版二进制严格解析 workflow JSON，遇到该字段会报 `P-000 unknown field`。升级 exe 后使用带 `description` 的 workflow；仍在旧版二进制下运行的项目请先省略该字段。

```json
{
  "schemaVersion": "twc/v1",
  "description": "新项目默认 workflow：只运行 project-check 校验项目契约；项目成长后可改用 dev-workflow 模板或按需加入 go-test 等节点。",
  "nodes": [
    {"id": "project-check", "builtin": "project-check"}
  ]
}
```

仓库与内建模板（`truss.project/workflows/*.json`、`truss workflow add` 的 `devnote` / `cr` / `release`、`truss new project` 的两个 default 模板）都已填写用途说明；`truss workflow list` 仍只输出 workflow id，便于脚本消费。

### 2.3 GapPluginSpec（`gap-plugins/<id>.json`）

`{ schemaVersion, id, description, inputs, outputs, capabilityWhitelist, template }`

- `id` 必填（小写 slug），`description` 必填；
- `inputs` / `outputs` 同 Slot；
- `capabilityWhitelist` 的元素非空；
- `template` 可选，指向模板 id。

### 2.4 TemplateContract（`templates/<id>.json`）

`{ schemaVersion, id, version, description, compatible, params }`

- `id`、`version`、`compatible`（兼容的 schema 版本，如 `twc/v1`）必填；
- `params`：参数名 → `{type, description, required, default}`，type 与 Slot 相同（string/number/boolean/object/array/file）。

### 2.5 ArchitectureSpec（`architecture.json`，0116）

framework 模式必需，其他模式可选（存在则同样校验 schema/静态规则）。严格 JSON，未知字段拒绝。完整语义与门禁流程见 [docs/development-modes.md](development-modes.md) 与 [.devnote/0116](../.devnote/0116-development-modes.md)。

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `schemaVersion` | string | 是 | `twc/v1` |
| `mode` | string | framework 是 | 必须等于 `project.json#developmentMode`（严格小写）；不一致报 `MODE-002` |
| `sourceRoots` | string[] | 否 | 源码根 glob；声明后 `ARCH-002` 检查其中文件是否落入某个 layer |
| `layers` | `{id, paths[]}[]` | framework 推荐 | layer id 非空且唯一；同一文件不能命中多个 layer；`layers[].paths` 不能为空 |
| `importRules` | `{from[], forbid[], message?}[]` | framework 推荐 | 匹配 `from` 的非测试 Go 文件 import 命中 `forbid` 时 `ARCH-001`；`from`/`forbid` 不能为空 |
| `sensitivePaths` | string[] | framework 是 | 大改 CR 门禁触发路径；必须覆盖 `truss.project/architecture.json` |
| `decisionPaths` | string[] | framework 是 | 决策记录门禁触发路径；必须覆盖 `truss.project/architecture.json` |
| `guards.review` | object | framework 是 | `{baselineRef?, maxFiles?=10, maxChangedLines?=500, excludePaths?, requireOnMilestone?=true}`；阈值显式非正报 `ARCH-000`/`MODE-002`；`excludePaths` 省略用默认 7 项，显式 `[]` 表示不排除 |
| `guards.decision` | object | framework 是 | `{requireOnMilestone?=true}`；`requireAccepted` 固定为 true（写入按未知字段报 `ARCH-000`） |
| `governance` | object | 否 | `{forbidTrussRuntime?: bool}`，供 governance 的 `GOV-002` 检查 |

路径语义：相对项目根的 `/` 分隔 glob；`*` 段内匹配（不跨 `/`），`**` 任意深度，`?` 单字符；Windows `\` 归一化为 `/`，空路径段（`//`、结尾 `/`）与 `.` 段在匹配前清理。`arch-check`/`project check` 与 `decision-gate`/`review-gate` 使用同一 glob 语义。`guards.review`/`guards.decision` 不能通过 `enabled` 关闭；修改 `architecture.json` 本身会触发 `DEC-*`/`REV-*` 门禁。

### 2.6 EmbedSpec（`embed.json`，embedded 模式）

`truss.project/embed.json`（严格 JSON）：`schemaVersion` 固定 `twc/v1`；`trussVersion` 非空；`runtimeVariant` 省略/空等价 `cli-only`，可选 `full`；`dataDir` 非空；`port` 必填且 `0..65535`（0=自动）；`lifecycle` 可选对象或字符串。缺失/非法由 `EMBED-002` 报告。`embed-smoke`/`EMBED-003` 依赖 devnote 0100 的实现，当前未启用。

## 3. 工作区 Workspace（`truss.workspace/workspace.json`）

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `schemaVersion` | string | 是 | `twc/v1` |
| `name` | string | 是 | 小写 slug |
| `description` | string | 是 | 给 agent 理解工作区的简介 |
| `projects[]` | `{id, path}` | 否 | `id` 小写 slug 且唯一；`path` 相对工作区根目录（`truss.workspace/` 的父目录），不能向上逃出工作区；外链用绝对路径 |
| `pluginDefaults` | map | 否 | 插件 id → `{config: JSON object}`；仅保留 schema/离线校验，运行时已按 0082 解绑不消费（项目 `plugins.<id>.config` 生效） |
| `permissions` | string[] | 否 | 仅保留 schema/离线校验，运行时已按 0082 解绑不参与能力白名单（元素非空） |
| `twc` | object | 否 | `{planner}`：仅保留 schema/离线校验；运行时只读项目 `twc.planner` 与环境变量（0082 解绑） |

规则（`workspace check` 除 W-* 外还会把引用项目的 `project check` 诊断级联进来，路径前缀 `projects/<id>/`）：

| 规则 | 级别 | 含义 |
|---|---|---|
| `W-000` | error | `workspace.json` 缺失 / 读取失败 / JSON 解析失败（未知字段、顶层 null、多余内容） |
| `W-001` | error | `schemaVersion` 不是 `twc/v1` |
| `W-002` | error | `name` 缺失或非法 |
| `W-003` | error | `description` 缺失 |
| `W-004` | error | 项目 id 缺失/非法/重复，或 path 非法（空 / 相对路径逃逸） |
| `W-005` | warning | 引用的项目目录不存在或缺 `truss.project/`（允许先声明后创建，不使工作区失败） |
| `W-007` | error | `pluginDefaults` 的插件 id 非法，或 `config` 不是 JSON 对象 / 含疑似密钥字段 |
| `W-008` | error | `permissions` 含空字符串 |
| `W-009` | error | 工作区 `twc.planner` 为空/含空白/超过 256 字节 |

## 4. 诊断规则

诊断与 `manifest.Violation` 同形：`{ruleId, severity, path, message}`；path 形如 `project.json#name`、
`workflows/<id>.json#nodes[0].after[1]`。

| 规则 | 级别 | 含义 |
|---|---|---|
| `P-000` | error | 文件缺失 / 读取失败 / JSON 解析失败（含未知字段、顶层 null、多余内容） |
| `P-001` | error | `schemaVersion` 不是 `twc/v1` |
| `P-002` | error | ProjectSpec `name` 缺失或非法 |
| `P-003` | error | ProjectSpec `description` 缺失 |
| `P-004` | error | 槽位 name 缺失/重复、type 非法 |
| `P-005` | error | 插件 id 非法、缺少 `version`，或 `config` 不是 JSON 对象 / 含疑似密钥字段 |
| `P-006` | error | `acceptance` 为空或含空字符串 |
| `P-007` | error | `failurePolicy` 非法 |
| `P-010` | error | workflow 没有节点 |
| `P-011` | error | 节点 id 缺失/非法/重复 |
| `P-012` | error | 节点既没有 `builtin`、`plugin`+`tool` 也没有 `decision`；或 `builtin` 与 `plugin`/`tool` 混用；或 builtin 名非法 |
| `P-013` | error | `after` 引用不存在或指向自身 |
| `P-014` | error | workflow 的 `after` 存在环 |
| `P-015` | error | 节点 `onFailure` 非法 |
| `P-016` | error | `timeoutSeconds` 为负 |
| `P-017` | error | 节点（非 builtin）引用的插件未在 `project.json` 的 `plugins` 中声明 |
| `P-018` | error | 激活检查（`project activate`）：引用插件未安装/版本不匹配，或硬依赖闭包不满足 |
| `P-019` | error | ProjectSpec `permissions` 含空字符串 |
| `P-020` | error | ProjectSpec `twc.planner` 为空/含空白/超过 256 字节 |
| `P-034` | error | GapPluginSpec `id`/`description` 缺失或非法 |
| `P-035` | error | GapPluginSpec `capabilityWhitelist` 含空字符串 |
| `P-021` | error | TemplateContract id/version/compatible 缺失或非法 |
| `P-022` | error | 模板参数类型非法 |
| `P-023` | error | workflow id（`workflows/<id>.json` 文件名）非法 |
| `P-024` | error | workflow id 重复 |
| `P-025` | error | ProjectSpec `runsCacheMaxBytes` 为负数 |
| `P-026` | error | decision 节点字段非法，或与 builtin/plugin/tool 混用 |
| `P-027` | error | ProjectSpec `approvals.approver` 只能是 agent / human |
| `P-030` | error | workflow 顶层 `inputs`：名字非法、`type` 不在枚举内，或 `required=true` 且 `default` 非 null |
| `P-031` | error | workflow `inputs.<name>.default` 与声明的 `type` 不匹配 |
| `P-032` | error | 只有 plugin+tool 节点可以写 `nodes[].inputs`（builtin/decision 写了报错） |
| `P-033` | error | `nodes[].inputs` 的 `${...}` 引用必须整体为一个引用、`${inputs.name}` 必须已声明，且只支持 `${inputs.name}` / `${project.root}` / `${<node>.output}`；`${<node>.output}` 的目标节点必须存在且在引用节点的 `after` 传递闭包内（可达上游；不能是自身、并行或下游节点） |
| `MODE-001` | error | ProjectSpec `developmentMode` 非法（只允许 framework / embedded / governance；缺失/空按 governance 兼容） |
| `MODE-002` | error | framework 模式下 `architecture.json` 缺失、`mode` 不一致、未覆盖 `truss.project/architecture.json` 于 `sensitivePaths`/`decisionPaths`，或 `guards`/阈值非法 |
| `MODE-003` | error | framework 模式 default workflow 缺少 builtin 节点 `arch-check` / `decision-gate` / `review-gate` 任一 |
| `ARCH-000` | error | `architecture.json` 读取/解析失败、未知字段、字段/glob/layer/阈值非法 |
| `ARCH-001` | error | 非测试 Go 文件的 import 命中 `importRules.forbid`（跳过 `_test.go`；v1 静态扫描 Go） |
| `ARCH-002` | error | layer 重叠，或 `sourceRoots` 下文件不属于任何 layer |
| `SCHEMA-001` | error | `plugin-check`：tool 缺 description，inputSchema/outputSchema 缺失/非对象/缺 `type:"object"`，或 properties 字段缺 description/type、`required` 引用不存在的属性/格式非法 |
| `SCHEMA-002` | error | `plugin-check`：项目级 `plugins.<id>.config` 覆盖值类型与扫描到的插件 `config` 声明不符（string/number/boolean/object/array；number 仅 JSON 数字） |
| `DOC-001` | warning | `plugin-check`：Go 导出符号/方法缺 doc comment（测试、生成文件除外） |
| `SIZE-001` | warning | `plugin-check`：源码文件超过 800 行或 25600 字节 |
| `DEC-001` | error | `decision-gate`：未评审改动触发决策条件，但没有与当前 round 或本次改动关联的 accepted devnote |
| `DEC-002` | error | `decision-gate`：候选 devnote 非 accepted、关联/覆盖缺失或 meta 非法 |
| `REV-001` | error | `review-gate`：未评审改动触发大改/敏感路径/里程碑/模式条件，缺少覆盖它的 accepted CR |
| `REV-002` | error | `decision-gate`/`review-gate`：git 基线、CR round/验收/P0–P2 记录无效（含 `baseCommit`/`headCommit` 非固定提交哈希），或缺少 git 历史 |
| `EMBED-001` | error | `mode-boundary`：embedded 宿主 Go 代码 import Truss `internal/` |
| `EMBED-002` | error | `mode-boundary`：`embed.json` 缺失/非法（schemaVersion/trussVersion/runtimeVariant/dataDir/port/lifecycle） |
| `EMBED-003` | error | `mode-boundary`：embed smoke 失败（依赖 0100，当前未启用） |
| `GOV-001` | error | `mode-boundary`：governance 命中 `architecture.json#importRules` 的非 internal 规则 |
| `GOV-002` | error | `mode-boundary`：`governance.forbidTrussRuntime=true` 时生产 Go 代码引入 Truss 运行时/SDK（internal 归 EMBED/ARCH） |

> `P-008`（工作区槽位）随 0088 移除 `ProjectSpec.workspace` 后不再产生。

## 5. 用法

```bash
truss project check [目录]          # 向上找 truss.project；有 error 时退出码 1
truss project check -json [目录]    # 输出 Report JSON（ok / files / violations）
truss workspace check [目录]        # 向上找 truss.workspace；级联检查引用项目
truss project activate [-data 数据目录] [目录]   # 激活期依赖闭包检查（P-018）
truss workspace check -json [目录]  # 工作区 Report JSON
```

示例目录可放在任意位置；把整个 `truss.project/` 纳入版本控制即可共享项目规格。
本仓库根目录有自己的一份 `truss.project/`（TWC 自举）：`truss project check .`；
也有一份 `truss.workspace/`（项目 `truss` 指向仓库根目录）：`truss workspace check .`。
两者都由 `go test ./internal/support/repocheck` 守着。

## 6. 尚未覆盖 / 运行时未消费

- **`project check` 不检查插件是否已安装、tool 是否存在**；激活期用 `project activate` 做安装/版本/硬依赖闭包检查（P-018，tool 存在性仍未查）。
- **插件配置类型与必填**：`project check` 只校验项目 `plugins.<id>.config` 是 JSON 对象且不含疑似密钥字段。`plugin-check` 在项目根或 `plugins/`/`truss-plugins/` 能扫描到插件源码 `plugin.json` 的 `config` 声明时，对项目覆盖值做声明类型校验（`SCHEMA-002`：string/number/boolean/object/array；`number` 必须是 JSON 数字，不能是字符串）；未声明 key 或无源码清单时跳过。运行时 `pluginconfig.Resolve` 仍按安装后的 `manifest.declared.config` 校验合并结果的 `type` 并强制 `required: true`（无 default 且项目未提供时报错，错误信息指名插件与参数）。
- **0088 inputs**：顶层 `inputs` 声明与节点 `inputs` 引用由 `project check` 静态校验；运行时 preflight 合并 default、拒绝未知 key、缺失必填（错误含名称与 description）及类型不符。CLI 用 `truss run --input key=value` / `--inputs-file <json>`；HTTP/MCP 传 `inputs` 对象；解析后的 inputs 写入 run.json。仅 plugin+tool 节点可配 inputs。
- **builtin 任务已实现**：`project-check` / `go-test` / `go-vet` / `cross-build` / `doc-sync` / `fix` / `consolidate`（见 `internal/services/devbuiltins/builtins.go`），以及记录类 `records-validate` / `index-build` / `index-check` / `cr-result` / `cr` / `cr-fix`（见 `internal/services/recordsbuiltins/builtins.go`，合并进同一张 Builtins 表）；其中 `index-build` 重建记录索引与 ROADMAP 派生表，`index-check` 是同一逻辑的只检查不写入模式（索引或 `truss-meta` 过期即失败），`doc-sync` 只跑 `go test ./internal/support/repocheck` 不改写文档，`fix` 只做 gofmt。
- **`failurePolicy: retry` 目前仅 schema/校验**（工作流只看节点 `onFailure` 的 abort/skip）。旧 `nodes[].outputs`、`nodes[].slots`、`WorkflowDAG.outputs`、`ProjectSpec.inputs|outputs|workspace` 已按 0088 删除（严格 JSON 遇到会报 P-000）。
- **运行目录与逻辑根**：`runhost` 通过 `runstore.EnsureRunDir` 创建 `runs/workflows/<run-id>/{input,shared,output,tmp}`；`twc/workflow.Run` 要求显式 `RunDir`，写入 `input/`、`output/` 节点文件；decision 节点由 `runhost` 回调写入 `decision/`；生产 runtime 的 `project:` / `run:` 已接能力网关（SDK 统一发 `fs.read/write`，宿主按 path 前缀判 `project.read/write`、`run.read/write`）；`permissions` 白名单只读项目配置（显式 `[]` = 全拒绝）。`workspace:`/`workspace.*` 仅保留通用 capability API，生产 `NewCapabilityHost` 已按 0082 解绑、不配置 workspace 根。并发多 run 各用独立 runId/目录/记录，并发期间 `project:`/`run:` 根 fail closed。
- **MCP 工具已实现**：默认只读治理工具 + round 检查点（含 `round_journal`、`plugin_list`/`plugin_describe`、`goal_*` 等），`-allow-write` 追加具名写工具（`workflow_run`、`plugin_call`、`twc_plan` 等）；完整列表与边界见 `docs/mcp.md`。
- **TWC L2 / L2.5**（澄清、候选 DAG 生成、缺口展开）与 `spec.json`：属于 v3。
- **`failurePolicy: retry` 的运行时动作仍未消费**；planner 宿主入口与写回（`/v1/twc/plan`、`internal/app/twc_plan.go` 与 `internal/services/twcplan/`，含 workflow id 选择）、SDK 事件总线 / wasm / Python 模式均已实现（见 ROADMAP 的 M22/M25/M10/M11）。
