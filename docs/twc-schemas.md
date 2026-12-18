# Truss 项目与工作区规格（TWC L1 schema `twc/v1`）

> 对应版本：v2.0.0-alpha
>
> 状态：v2 的首个切片已实现（`internal/project` + `truss project check`，`internal/workspace` + `truss workspace check`）。
> 这是**离线契约检查**，不依赖已安装插件，也不调用 LLM。

## 1. 目录与文件

自描述项目目录（`.devnote/0019`）：

```text
truss.project/
├── project.json          ProjectSpec（必需）
├── workflow.dag.json     WorkflowDAG（必需）
├── gap-plugins/<id>.json GapPluginSpec（可选，0..N）
└── templates/<id>.json   TemplateContract（可选，0..N）
```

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
| `plugins` | map | 否 | 键是插件 id（`publisher/name`），值是 `{version, config}`；`config` 是插件配置 |
| `inputs` / `outputs` | Slot[] | 否 | 槽位：`{name, type}`，type ∈ string/number/boolean/object/array/file；名字不重复 |
| `acceptance` | string[] | 是 | 至少一条验收标准 |
| `permissions` | string[] | 否 | 项目级能力白名单 |
| `failurePolicy` | string | 否 | `abort`（默认）/ `skip` / `retry` |
| `workspace` | object | 否 | `{read: [...], write: [...]}`，槽位只能是 input/shared/output/tmp |

### 2.2 WorkflowDAG（`workflow.dag.json`）

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `schemaVersion` | string | 是 | `twc/v1` |
| `nodes[].id` | string | 是 | 小写 slug，唯一 |
| `nodes[].builtin` | string | 否 | 宿主内置任务名（dev-workflow 用，如 `project-check` / `go-test` / `go-vet` / `cross-build` / `doc-sync`）；与 `plugin`+`tool` 互斥，且不参与插件声明检查 |
| `nodes[].plugin` | string | 与 `builtin` 二选一 | 必须在本项目 `ProjectSpec.plugins` 中声明；与 `tool` 成对使用 |
| `nodes[].tool` | string | 与 `builtin` 二选一 | 工具名（配合 `plugin`） |
| `nodes[].after` | string[] | 否 | 依赖节点 id；不能自指、必须存在、整体无环 |
| `nodes[].inputs` | map[string]string | 否 | 输入绑定（如 `"${read.output}"`） |
| `nodes[].outputs` | string[] | 否 | 输出槽位名 |
| `nodes[].slots` | object | 否 | 节点读写的工作区槽位（input/shared/output/tmp） |
| `nodes[].capabilities` | string[] | 否 | 节点能力声明 |
| `nodes[].timeoutSeconds` | int | 否 | 不能为负 |
| `nodes[].onFailure` | string | 否 | `abort` / `skip` |

### 2.3 GapPluginSpec（`gap-plugins/<id>.json`）

`{ schemaVersion, id, description, inputs, outputs, capabilityWhitelist, template }`

- `id` 必填（小写 slug），`description` 必填；
- `inputs` / `outputs` 同 Slot；
- `capabilityWhitelist` 的元素非空；
- `template` 可选，指向模板 id。

### 2.4 TemplateContract（`templates/<id>.json`）

`{ schemaVersion, id, version, description, compatible, params }`

- `id`、`version`、`compatible`（兼容的 schema 版本，如 `twc/v1`）必填；
- `params`：参数名 → `{type, description, required, default}`，type 同上枚举。

## 3. 工作区 Workspace（`truss.workspace/workspace.json`）

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `schemaVersion` | string | 是 | `twc/v1` |
| `name` | string | 是 | 小写 slug |
| `description` | string | 是 | 给 agent 理解工作区的简介 |
| `projects[]` | `{id, path}` | 否 | `id` 小写 slug 且唯一；`path` 相对工作区根目录（`truss.workspace/` 的父目录），不能向上逃出工作区；外链用绝对路径 |
| `pluginDefaults` | map | 否 | 插件 id → `{config: JSON object}`；优先级：项目 `plugins.<id>.config` > 工作区 `pluginDefaults` > 插件默认 |
| `permissions` | string[] | 否 | 工作区默认能力白名单（元素非空） |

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

## 4. 诊断规则

诊断与 `manifest.Violation` 同形：`{ruleId, severity, path, message}`；path 形如 `project.json#name`、
`workflow.dag.json#nodes[0].after[1]`。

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
| `P-008` | error | 工作区槽位不是 input/shared/output/tmp |
| `P-010` | error | workflow 没有节点 |
| `P-011` | error | 节点 id 缺失/非法/重复 |
| `P-012` | error | 节点既没有 `builtin` 也没有 `plugin`+`tool`；或 `builtin` 与 `plugin`/`tool` 混用；或 builtin 名非法 |
| `P-013` | error | `after` 引用不存在或指向自身 |
| `P-014` | error | workflow 的 `after` 存在环 |
| `P-015` | error | 节点 `onFailure` 非法 |
| `P-016` | error | `timeoutSeconds` 为负 |
| `P-017` | error | 节点（非 builtin）引用的插件未在 `project.json` 的 `plugins` 中声明 |
| `P-018` | error | 激活检查（`project activate`）：引用插件未安装/版本不匹配，或硬依赖闭包不满足 |
| `P-020` | error | GapPluginSpec id/description/能力白名单非法 |
| `P-021` | error | TemplateContract id/version/compatible 缺失或非法 |
| `P-022` | error | 模板参数类型非法 |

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
两者都由 `go test ./internal/repocheck` 守着。

## 6. 尚未覆盖

- **`project check` 不检查插件是否已安装、tool 是否存在**；激活期用 `project activate` 做安装/版本/硬依赖闭包检查（P-018，tool 存在性仍未查）。
- **不检查 `inputs` 绑定表达式**：`"${read.output}"` 目前只作为字符串保存。
- **builtin 任务的执行**（`project-check` / `go-test` / `go-vet` / `cross-build` / `doc-sync`）尚未实现：schema 只接受它们的声明，执行器归 M25 dev-workflow 模板。
- **默认工作区自动创建（与 `.truss` 同级）、`shared/` 共享区、`workspace:` 逻辑根**：已实现（M20 运行时切片，见 `.devnote/0025`）。
- **运行目录**：`internal/workflow` 引擎可创建 `runs/<run-id>/{input,shared,output,tmp}`；`project:` / `run:` 逻辑根已接能力网关（`project.*` / `run.*`），`run:` 随活动 workflow 设置；`permissions` 白名单已在能力网关运行时生效（项目 permissions 优先，否则工作区 permissions；未配置则不额外限制，且仍须插件已声明）；并发多 run 各有独立 runId/目录/记录，但并发期间 `project:`/`run:` 根 fail closed（仅单活动 run 时可用）。
- MCP `project check` 工具：交给后续 M24。
- TWC L2 / L2.5（澄清、候选 DAG 生成、缺口展开）与 `spec.json`：属于 v3。
