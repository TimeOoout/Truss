# Truss 架构总览

> 对应版本：v2.7.12-alpha（最后核对 2027-01-02）
> 本文回答四个问题：**系统由什么组成、每个包负责什么、状态存在哪、一次操作怎么流动。**

---

## 1. 一句话定位与边界

**Truss 是项目治理与架构维护的脚手架 + 多插件协作运行时。**
v1 已完成地基：安装期用图算法把不可信声明修成可调度对象，运行期用能力网关约束插件行为；
v2（`2.0.0-alpha` 起）的主线是多插件异构协作运行时 + TWC 项目规格前端。
当前已实现 TWC L1（`truss project check` / `workspace check`）、M30 round 检查点（`truss twc round` / `twc context` / MCP round 工具）；
工作区 / 项目运行 / 跨插件调用已落地；多会话协议（M30）round/stateVersion/lease/fencing/context/handoff 已落地（见 §4.2 与 ROADMAP）。

- 能声称：安装期自动校验与修复（183/183 达穷举最优）、能力网关（wasm 强制 / exec 约定）、TWC L1 项目规格离线校验、v2 运行时与工作台已落地（调度 / 能力网关 / 工作流 / 跨插件调用 / MCP / 多会话 round 协议，见 §4 与 `docs/positioning.md`）
- 不能声称：多用户/团队与云服务/市场、运行期自愈、通用资源调度/租户配额（仅 wasm 句柄式 FS 有单插件配额）、事中阻断未授权 IO、TWC 概率规划、exec 强隔离（exec 仅约定 + 审计，wasm 才强制）
  —— 见 `docs/positioning.md`

## 2. 系统总览

0094 完成后，`internal/` 按技术层分组；依赖只能自上而下，禁止反向或跨层旁路（`repocheck` 的 `TestLayerOwnership` / `TestLayerDependencyDirections` 守卫）：

```text
cmd/truss ──▶ internal/app（唯一组合根：装配、启动与生命周期）
                  │
    ┌─────────────┼──────────────┬───────────────┬────────────────┐
    ▼             ▼              ▼               ▼                ▼
internal/      internal/     internal/        internal/       internal/
adapters       host          services         storage         platform
    │             │              │               │                │
    └─────────────┴──────────────┴───────────────┘                │
                  ▼                                               ▼
            internal/contract ◀───────────────────────────────────┘
                  ▲
                  │
               twc/*（领域内核；只允许依赖 contract）

internal/support：低耦合工具（bus / logging / contractdocs / repocheck），仅标准库（contractdocs 使用内嵌 docs 资源）
```

层间允许依赖（同层只保留基线既有边，完整白名单见 `internal/support/repocheck/layering_test.go`）：

- `internal/app` → 所有层与 `twc/*`
- `internal/adapters` → host / services / storage / twc / platform / contract / support
- `internal/host` → services / storage / twc / platform / contract / support
- `internal/services` → storage / twc / platform / contract / support
- `internal/storage` → twc / platform / contract / support
- `internal/platform` → contract（同层既有依赖：pythonenv→runtime/toolchain、runtime→capability、scheduler→runtime）
- `internal/contract` → 仅同层既有依赖
- `internal/support` → 仅标准库
- `twc/*` → contract（保留 twc 领域内的既有依赖）

**进程模型**：exec 插件是独立子进程，通过 127.0.0.1 环回 HTTP 与宿主通信；wasm 插件在宿主 wazero 实例中运行。宿主启动 exec 插件时注入 `TRUSS_HOST_ADDR` / `TRUSS_HOST_TOKEN` / `TRUSS_PLUGIN_DIR` / `TRUSS_PLUGIN_DATA`。

## 3. 包结构

依赖方向严格单向：**上层依赖下层，下层不认识上层**。

| 包 | 职责 | 依赖 |
|---|---|---|
| `internal/contract/manifest` | 清单结构、严格解析（`M-000`）、结构规则 `M-001~M-023`、版本解析 | 标准库 |
| `internal/contract/graph` | 把清单建成有向图：拓扑分层、环检测、幻影节点 | contract/manifest |
| `internal/contract/gate` | 在图上执行 `G-001~G-006` 与批次规则 `M-016`，产出结构化诊断 | contract/graph, contract/manifest |
| `internal/contract/repair` | 图编辑修复：操作原语、代价模型、贪心 + 前瞻、`Optimal` 穷举对照 | contract/gate, contract/graph, contract/manifest |
| `internal/storage/registry` | 安装记录、UUIDv7、产物哈希、数据目录分配、zip 解析 | contract/gate, contract/manifest |
| `internal/storage/projectstore` | 项目注册文件（`root.txt`/`project.token`）读写、列表、移除与项目 ID 规范；唯一格式实现 | platform/datadir, twc/project |
| `internal/platform/runtime` | exec / wasm 运行时：子进程与 wazero 实例生命周期、能力桥、wasm 句柄式只读 FS 与单插件配额、健康检查、`/call` 调用 | platform/capability, contract/manifest |
| `internal/platform/datadir` | 数据目录可写/可删预检、权限错误提示、Windows ACL/完整性标签自保（只处理 Truss 自有 dataDir） | 标准库 |
| `internal/platform/scheduler` | Kahn 分层启动、同层并发、失败回滚、`StopOne` | contract/gate, contract/graph, contract/manifest, platform/runtime |
| `internal/platform/capability` | 能力网关：策略校验、路径约束（含 junction 拦截） | contract/manifest |
| `internal/support/bus` | 事件总线注册表：topic → 订阅插件短名；校验/Retain | 标准库 |
| `internal/support/logging` | 会话日志（`events.jsonl`）、轮转、崩溃现场 | 标准库 |
| `internal/adapters/httpapi` | 路由与请求解码；不含业务逻辑 | platform/capability, contract/gate, contract/manifest, storage/registry, contract/repair, twc/planner, services/plugincatalog |
| `internal/platform/build` | `truss build`：编译、AST 能力扫描、打包（可复现） | contract/manifest |
| `internal/platform/toolchain` | 按需下载 Go 工具链：分块并发、内置哈希、解压 | 标准库 |
| `twc/project` | TWC 内核：项目规格 / workflow 契约（`twc/v1`）、离线 `project check` 与激活闭包检查（P-018） | contract/manifest |
| `twc/workspace` | TWC 内核：工作区配置（`truss.workspace/workspace.json`）与离线 `workspace check`（引用项目时复用 project 检查） | twc/project |
| `internal/services/pluginconfig` | 合并插件有效配置：插件默认 < 项目 `plugins.<id>.config`（workspace pluginDefaults 已按 0082 解绑） | contract/manifest, twc/project |
| `internal/services/plugincatalog` | 插件发现模型（016）：安装记录 → 列表摘要（工具名/简述 + 运行状态）、详情（工具 inputSchema/outputSchema）与选择器解析；HTTP / MCP / CLI 共用 | contract/manifest, storage/registry |
| `internal/services/projectcatalog` | 项目目录/离线摘要模型与项目 ID 参数解析（在线/离线共用；不重复解析注册文件） | storage/projectstore, twc/project |
| `internal/services/instanceregistry` | 本机 Truss 实例注册表（`truss.instance/v1`）读写、健康核对、实例视图、项目根发现与候选排序；注册表唯一发现实现 | twc/project |
| `internal/services/dshroute` | DSH 按项目/工作区路由：`truss.hook-project/v1` 解析/发现、显式优先级、实例候选匹配、workspace 歧义与路径校验、dispatcher 与子进程调用计划（`cmd/truss/hook_route.go` 仅保留事件 glue 与可替换执行入口） | services/instanceregistry, twc/project |
| `internal/services/hookinstall` | Claude Code settings 合并、DSH 原生 hook 插件与 router bundle / 安装提示生成、DSH 项目路由配置安装（hook/router JS 资产由 CLI 传入） | services/dshroute, services/instanceregistry, twc/project |
| `internal/services/projecttemplates` | 新项目/工作区治理骨架生成（默认 project/workspace 字节、治理模板、workflow 行渲染）与模板归档 export/import 编排列（内嵌资产与文件系统安全 helper 由 CLI 注入） | contract/records, twc/project, twc/workspace |
| `internal/services/hookconfig` | 0101 Hook 提示词模板配置：默认模板、`truss.hook-config/v1` 校验、global/project 覆盖合并、占位符渲染、原子存取；不参与 allow/block 决策 | 标准库 |
| `internal/services/archcheck` | framework `arch-check` builtin：调用 `twc/project` 的架构静态规则（ARCH-000/001/002）并输出结构化结果/可操作错误 | twc/project, twc/workflow |
| `internal/services/modecheck` | embedded/governance 的 `mode-boundary` builtin：EMBED-001/002、GOV-001/002 边界检查；framework 下 skipped | twc/workflow |
| `internal/services/plugincheck` | `plugin-check` builtin：插件 tool/字段 schema 与描述（SCHEMA-001）、项目 config 覆盖类型（SCHEMA-002）、Go doc（DOC-001 warning）与文件大小（SIZE-001 warning）检查 | twc/workflow |
| `internal/services/processgate` | framework 流程门禁：git 基线与未评审改动计算、decision-gate（DEC-001/002）、review-gate（REV-001/002）与 CR round 校验 | contract/records, twc/project, twc/round, twc/workflow |
| `internal/contract/records` | Truss 标准记录契约：ROADMAP/devnote/CR round 解析、枚举与外键类型、内嵌标准模板 | 标准库 |
| `internal/services/recordsbuiltins` | 标准记录 builtin：ROADMAP/CR 解析、records-validate、index-build、index-check（只检查不写入）、cr-result、CR record 门禁 | contract/records, storage/runstore, twc/round, twc/workflow |
| `internal/services/devbuiltins` | 开发 workflow builtin：project-check/go-test/go-vet/cross-build/doc-sync/fix(go fmt)/consolidate；合并 recordsbuiltins 的 builtin 表 | services/recordsbuiltins, twc/project, twc/workflow |
| `internal/services/runhost` | workflow 单次 run 执行管线：run 记录落盘、插件调用/builtin 执行、异步入口、decision 等待/回答、run action/check 的 round journal 采集；依赖经 Service 端口注入 | storage/runstore, twc/project, twc/round, twc/workflow, twc/workspace |
| `internal/storage/runstore` | run 记录存储：run.json 原子读写、run 目录、列表/查找、缓存淘汰与启动中断恢复；不持有 stack/Host | platform/capability, twc/workflow |
| `internal/platform/pythonenv` | Python 解释器解析（TRUSS_PYTHON/托管工具链/PATH/自动下载）、版本约束、每插件 venv/pip/uv 准备与懒启动 runtime | contract/manifest, platform/runtime, platform/toolchain |
| `internal/services/goalservice` | Goal 状态机与持久化：GoalState/类型、模板展开、项目 digest、workflow 快照、验收判定、预算/重试与阶段推进、启动恢复对账（CR-391，RecoverActive）；通过函数端口调用 round/run | storage/runstore, twc/project, twc/round |
| `internal/services/twcplan` | TWC planner 调用与有限重试、候选 L1/激活检查（临时目录）、真实项目 apply/备份/写后校验回滚；通过函数端口注入 scheduler 调用与已安装清单 | platform/capability, contract/manifest, twc/planner, twc/project |
| `internal/services/roundhost` | Host round 适配：round action 分派、active run/pendingRuns 互斥、goal 阶段 round gate、run 准入（roundId+fencing+workflow 必须与 active round 一致）、finish 前 run terminal action reconcile 与 activity 端口 | storage/runstore, twc/project, twc/round |
| `internal/host` | Host 基础：项目路径/ID 规范化、ProjectContext/ProjectRegistry（上下文/token 锁、ensure/refresh/approvals/authorize）、RuntimeManager（generation 缓存/重试/失效）、PluginRuntimeState（scheduler/host/token 原子状态与生命周期辅助）、RunState（活动 run scope/root 汇总/PreserveIDs）、LoggedStore（安装/卸载日志/激活状态装饰）、项目注册/审批/权限（注册读写的兼容包装已下沉到 storage/projectstore、services/projectcatalog）、插件 token/scheduler/capability host/runtime factory 构建、HTTP server 配置/serve/shutdown、`activity.json` 快照、实例锁/端口回退、token、已安装产物校验、HTTP 访问日志中间件 | platform/capability, support/logging, contract/manifest, services/pluginconfig, services/projectcatalog, storage/projectstore, platform/pythonenv, storage/registry, platform/runtime, platform/scheduler, twc/project |
| `twc/workflow` | WorkflowDAG 执行引擎：拓扑顺序、`${node.output}` 绑定、builtin 钩子、运行目录 | twc/project, twc/workspace |
| `twc/planner` | TWC 规划层契约：TwcPlan 请求/响应类型与 Planner 接口（实现是 SDK 插件） | 标准库 |
| `twc/round` | M30 检查点协议：项目级 stateVersion + round start/finish + lease/fencing/context/handoff；`round.Store` 固定 canonical 项目根与显式 dataDir，管理 rounds.json 生命周期索引与 rounds/<roundId>.json RoundJournal（原子写/文件锁/事务回滚/冲突拒绝） | twc/project, contract/records |
| `internal/adapters/mcp` | MCP 治理面（stdio JSON-RPC 2.0）：只读治理工具 + 只读插件发现（plugin_list/plugin_describe）+ round 检查点 + 可选 -allow-write 具名写工具（workflow/run/planner/plugin lifecycle）+ resources | support/contractdocs, contract/gate, contract/manifest, storage/registry, contract/repair, platform/datadir, twc/project, twc/round, services/plugincatalog |
| `internal/support/contractdocs` | 内嵌 docs 专题与规则查询（truss docs / explain、MCP resources） | 标准库 |
| `internal/support/repocheck` | 仓库自检门禁：文件头/文档契约/依赖与分层规则（仅测试期 AST/import 解析；非测试文件仅包声明） | 标准库 |
| `internal/app` | 组装：启动顺序、生命周期、`stack` 重建、插件配置、项目工作流入口、TWC planner 适配、事件总线 | support/bus, platform/capability, platform/datadir, services/devbuiltins, services/archcheck, services/modecheck, services/plugincheck, services/processgate, services/goalservice, services/hookconfig, services/projecttemplates, host, adapters/httpapi, support/logging, contract/manifest, services/pluginconfig, platform/pythonenv, storage/registry, services/roundhost, services/runhost, storage/runstore, platform/runtime, platform/scheduler, services/twcplan, twc/planner, twc/project, twc/round, twc/workflow, twc/workspace |
| `sdk`（公开） | 插件作者 API：`Plugin` / `Tool` / `ReadFile` / `WriteFile` / `Call` / `Config` / `Startup` | 标准库 |

**三条硬纪律**（违反即驳回，见 `CONVENTIONS.md`）：
1. 调度层不 import 具体运行时实现
2. `contract/graph` / `contract/gate` / `contract/repair` 不 import 网络、进程、WASM 包
3. HTTP 层不承载业务逻辑

## 4. 数据布局

```text
<data>/                         # 数据目录：默认 exe 同级 .truss（TRUSS_DATA 可覆盖），可用 -data 改
├── index.json                     # 安装记录（原子写；version 字段写当前 truss 版本）
├── admin.token                    # 管理员令牌（0600；Windows 上非 ACL 隔离，审计 B3）
├── .plugin/<publisher>/<name>-<version>/  # 产物 + manifest.json（无 publisher 回退 .plugin/<name>-<version>/）
├── .data/<publisher>/<name>/      # 插件数据目录（跨版本保留）
├── .log/<会话>/                    # events.jsonl + framework.log + meta.json + crash-*.json
├── .toolchain/go/<version>/        # 按需下载的 Go 工具链
├── .toolchain/python/<version>/    # 按需下载的 Python 解释器
├── src/<publisher>/<name>/        页面「粘贴构建」写入的源码（长期保留；publisher 缺省为 unknown）
├── projects/<projectID>/          round 状态：rounds.json、read_rounds.json、rounds.lock、rounds/<roundId>.json、runs/…
└── .temp/                         构建临时区（装完只删本次的产物目录，回收空父目录）
    ├── .work/                      编译临时目录（go build 的工作目录）
    └── <publisher>/<插件名>/       产物 zip + manifest
```

### 4.1 两个 `.temp` 的分工

| 路径 | 位置 | 内容 | 生命周期 |
|---|---|---|---|
| `.temp/plugins/<名>/` | **仓库**（gitignore） | 演示插件源码 | 长期 |
| `<data>/src/` | **数据目录** | 页面粘贴构建的源码 | 长期保留 |
| `<data>/.temp/` | **数据目录** | 编译临时目录、构建产物 | 装完删本次目录（并发安全） |

构建产物按 **publisher/插件名** 分组，和 `.data/`、`.plugin/` 的命名习惯一致。

### 4.2 项目与工作区（v2：TWC L1 配置 + M20 运行时切片已落地）

配置 schema 与离线校验已实现：`twc/project`（`project check`）、`twc/workspace`（`workspace check`）。
运行时已按 devnote 0082 将 workspace 解绑：app 不发现/创建默认工作区、不配置 `workspace:` 逻辑根，也不读取工作区 `permissions`、`pluginDefaults`、`twc.planner`；workspace 仅保留自描述配置、离线 `workspace check` 与项目清单语义。
`project:` / `run:` 逻辑根已提供（`project.read/write`、`run.read/write`）；`runs/workflows/<run-id>/` 由工作流引擎创建并作为 `run:` 根；round 不再创建 `runs/rounds/` 目录，生命周期索引在宿主 dataDir 的 `projects/<projectID>/rounds.json`，过程记录在同目录 `rounds/<roundId>.json` RoundJournal；能力白名单只读取项目 `permissions`（显式 `[]` = 全拒绝）；并发多 run 各有独立 runId/目录/记录，但并发期间 `project:`/`run:` 根 fail closed（仅单活动 run 时可用；逐 run 权限路由未做）。

自描述目录：目录里有 `truss.workspace/workspace.json` 就是工作区根，有 `truss.project/project.json` 就是项目根
（类似 git 找 `.git`）。`.truss/` 只做运行时目录（插件、`admin.token`、插件数据、`index.json`、工具链、临时文件、日志），
不再承载项目 / 工作区配置。

round 的 `rounds.json`、`rounds/<roundId>.json` 与跨进程互斥用的 `rounds.lock` 全部归 dataDir 的 `projects/<projectID>/`；项目目录不因 round 创建 `.truss/`。旧开发项目残留的 `<project>/.truss/`（以前只含 `rounds.lock`）不会自动清理，可手动删除。

```text
workspace/                          # 可选示例：自描述工作区根（0082 后 app 不自动发现/创建）
├── truss.workspace/workspace.json
└── projects/<project-id>/
    └── truss.project/
        ├── project.json             引用的插件、依赖、workflow、plugins.<id>.config
        ├── workflows/<id>.json
        ├── spec.json / decisions.json
        ├── gate-report.json / plugins.lock.json
        └── expansions/ gap-plugins/
```

- 上图 `workspace/` 只是自描述目录布局示例；0082 后 app 不发现/创建默认工作区，工作区与项目地址由 `workspace.json` 描述，可指向任意路径。
- `workspace.json` 可以外链任意路径的项目；
- 插件配置优先级：项目 `plugins.<id>.config` > 插件默认；工作区 `pluginDefaults` 字段仅保留 schema，不再参与运行时；密钥 / 令牌不进项目配置；
- 能力路径使用逻辑根 `plugin:` / `project:` / `run:`，由宿主解析到物理路径；生产 `NewCapabilityHost` 不配置 `workspace:` 根，显式调用该逻辑根 fail closed。
- TWC 是宿主侧可信组件，通过 API 读写项目 / 工作区，不走插件能力网关；
  普通插件不能读写 `truss.project/`、`workspace.json`、`.truss/`；
- 多会话：`twc round start/finish` + context pack + stateVersion + lease/fencing（devnote 0019 / 0071）。

### 4.3 注册/目录概念（taxonomy）

Truss 里几类“注册/目录”生命周期与信任边界不同，命名和归属固定如下（包划分与收敛见 `.devnote/0112` / `.devnote/0113`，均已落地）。

| 术语 | 当前实现 | 持久化 | 不应承担 |
|---|---|---|---|
| 插件注册表（plugin registry） | `internal/storage/registry` | `dataDir/index.json` + `.plugin/` | 项目/实例路由 |
| 宿主项目上下文表（project runtime registry） | `internal/host/registry.go` | 进程内 `ProjectContext`/token | 磁盘注册文件格式 |
| 项目注册文件（project registration） | `internal/storage/projectstore`（`host` 保留兼容包装；CLI 离线摘要 `internal/services/projectcatalog`） | `dataDir/projects/<id>/{root.txt,project.token}` | CLI 输出/HTTP 路由 |
| DSH 实例注册表（instance registry） | `internal/services/instanceregistry`（CLI 薄包装在 `cmd/truss/instance_registry.go`；JS router 另读 `root.txt`） | 用户级 `~/.truss/instances/*.json`（`TRUSS_INSTANCE_DIR` / `-instance-dir` 可覆盖） | 项目/插件注册 |
| DSH 路由匹配（hook project route） | Go：`internal/services/dshroute`（含 dispatcher/子进程调用计划；`cmd/truss/hook_route.go` 仅事件 glue 与可替换执行入口）；JS：`cmd/truss/assets/dsh-router/index.js`（仍是双实现，Go/JS 共用 `truss.dsh-route/v1` fixture 契约）；hook 事件接缝：`cmd/truss/assets/dsh-hooks/index.js` | 无状态 | 插件/项目注册 |

- 只有 `internal/storage/registry` 可以叫插件 registry；其他统一用 `projectstore`、`projectcatalog`、`instanceregistry`、`dshroute` 等具体名称（边界见 `.devnote/0112` / `.devnote/0113`）。
- 落地边界（0112/0113 已完成）：项目注册文件读写在 `internal/storage/projectstore`；项目列表/离线摘要在 `internal/services/projectcatalog`；实例发现/健康/匹配在 `internal/services/instanceregistry`；DSH 路由匹配在 `internal/services/dshroute`，Go/JS 共用 `truss.dsh-route/v1` fixture（`internal/services/dshroute/testdata/dsh-route/cases.json`；Go `contract_test.go` 与 Node `cmd/truss/assets/dsh-router/router.test.mjs` 都读取它，CI 同时运行）；`cmd/truss` 只保留参数、stdin/stdout、退出码与 `truss mcp` 入口胶水（门禁见 `internal/support/repocheck/cmd_boundary_test.go`）。
- 新代码不得在 `cmd/truss` 或 `internal/host` 新增 `*registry.go` 承载可复用格式/匹配逻辑；JS router 只读必要字段，不重新实现校验规则，读取失败 fail-closed 并提示。
- 路由优先级与失败语义以 `docs/agent-hooks.md` 为准：从 cwd 向上最近的显式配置（每层先 `truss.project/hook.json`，再看 `.truss/hook.json` 带 `projectDir`）> 实例注册表 > 自身 exe + `--data` 兜底；显式配置非法、多项目 workspace 歧义必须 fail-closed；`mcp.enabled=false` 不回落注册表；注册表同项目取健康候选中 `updatedAt` 最新、同时间按 id 稳定排序；子进程带 `TRUSS_HOOK_ROUTED=1` 防递归。
- `stale` 与无 `addr` 实例记录不参与有效路由（0113 已实现）：有 `addr` 的注册项在 Go hook dispatcher 与 JS MCP router 选择候选前都会核对 `/healthz`；无应答、`pid` 或 `version` 与记录不一致即跳过。无 `addr` 的注册记录无法核对健康状态，也不再参与路由；同一项目有健康新旧记录时取健康候选中最新的 `updatedAt`，全部不可用时 Go 走兜底、JS 跳过 MCP。`instance list` 仍展示更细的 `pidAlive`/`staleReason` 供排查。
- `--route-by-session` 的隐式注册表回退（0108 过渡兼容）已移除：`--route-by-session` 只保留 session 的 active round 校验（精确 owner，或 `origin=subagent` 且 owner 在祖先链的编辑继承，0115）；全局 hook 命令必须使用 `--route-by-project` + `--instance-dir`。旧配置需重新运行 `truss hook install --host dsh` 并重载/重启 DSH；未升级的旧调用不再自动按项目转发。
- 信任边界：仅信任本机用户控制的注册表/项目配置（可指向项目外 exe/dataDir），不做网络发现/广播；注册文件不存 token/secret。

## 5. 核心数据结构

| 结构 | 位置 | 说明 |
|---|---|---|
| `manifest.Manifest` | manifest | `apiVersion` + `declared`（可被修复修改）+ `observed`（构建期事实，只读） |
| `manifest.Violation` | manifest | `ruleId` / `severity` / `path` / `message`，所有诊断的统一形状 |
| `registry.Record` | registry | 安装事实：`id` / `name` / `version` / `publisher` / `dir` / `entry` / `hash` |
| `scheduler.Instance` | scheduler | 运行时状态：`state`（pending/running/failed/stopped）+ `error` |
| `repair.Op` | repair | 图编辑操作：`add-edge` / `drop-hard` / `drop-soft` / `bump-version` / `tighten-cap` |
| `stack` | app | 可重建的运行时状态：清单、策略、令牌、调度器 |

## 6. 五条工作流

### 6.1 构建：源码 → 安装包

```text
truss build --target=exec ./my-plugin
  1. toolchain.Ensure       拿不到托管工具链时退回 PATH
  2. ScanCapabilities       go/parser 扫 sdk.ReadFile / WriteFile → capabilitiesUsed
  3. go build               -trimpath -buildvcs=false，产物进临时目录
  4. AssembleWith           合成 manifest.json（observed.artifact 写哈希与大小）
  5. 打包                    zip 条目带 0755（exec）/ 0644；SOURCE_DATE_EPOCH 可复现
```

输出：`<data>/.temp/<publisher>/<name>/<name>-exec.zip`（`manifest.json` + `plugin.exe`）。
构建产物是**临时的**：装进 `.plugin/` 之后本次构建的产物目录会被删除并回收空父目录（不删整个 `.temp`，并发构建互不影响）；源码留在 `<data>/src/`。

### 6.2 安装：zip → 注册表 → 激活

```text
POST /v1/plugins/install（X-Truss-Token）
  1. httpapi 校验令牌与体积上限（64 MiB）
  2. registry.parsePackage    zip 路径穿越 / 绝对路径 / 炸弹三层防护
  3. manifest.Parse           严格解码；失败 → M-000（400 + violations）
  4. gate.Check               「已安装 + 待安装」一起校验 → 阻塞则 RejectedError
  5. 落盘                    .plugin/<name>-<version>/ + 哈希核对；exec 产物 0755
  6. stack.reload             停旧调度器 → 重建清单/策略/令牌 → 启动
  7. 响应                     {"installed":[...], "activated":true}
```

### 6.3 调度：分层启动

```text
scheduler.Start
  graph.Layers()            Kahn 拓扑分层
  for layer in layers:      每层并发启动，失败回滚（continueOnError 时只记录）
  startOne:                 Start → Health → 置 running（检查与置位同锁）
```

### 6.4 调用：两个方向

```text
宿主 → 插件：POST 127.0.0.1:<port>/call   带 X-Truss-Token；SDK 侧校验
插件 → 宿主：POST /v1/capability          带插件专属令牌 → 解析身份 → 策略 → 执行 → 审计
```

能力调用的身份**由令牌解析**，请求体里的 `plugin` 字段会被覆盖（CR-027）。
路径约束：必须在插件数据目录内；逐段检查符号链接与 Windows 重解析点（junction）。

### 6.5 卸载：先停再删

```text
DELETE /v1/plugins/{id}
  1. 令牌校验
  2. scheduler.StopOne       产物 exe 被占用时删除会失败
  3. registry.Uninstall      删目录 + 更新 index
  4. stack.reload            撤销旧令牌、移除能力授权、重建调度器
```

升级走同一条路：删除旧版本目录前调用 `beforeRemove` 钩子停进程；
**被拒绝的安装不会触发该钩子**（CR-090）。

## 7. 校验规则体系

| 组 | 范围 | 例子 |
|---|---|---|
| `M-000` | 解析失败（不可自动修复） | 未知字段、顶层 null、尾随内容 |
| `M-001~M-023` | 单个清单的结构 | 名字/版本/依赖范围/能力声明/健康检查/发布阶段/环境标签/配置声明 |
| `C-001~C-003` | 缓存参数 | 上限、模式、键 |
| `G-001~G-006` | 整张依赖图 | 环、幻影节点、版本不满足、隐藏依赖、过度声明、能力越权 |
| `M-016` | 批次 | 重复清单、`null` 清单 |

诊断只在一处产出（Gate），HTTP 层只负责序列化。

## 8. 修复算法

```text
repair.Repair(manifests, cfg)
  candidates      枚举可行操作（加边 / 删边 / 升版本 / 收紧能力）
  pickBest        逐轮选收益最高：score 用"修掉的违规数"，代价用 CostModel + stage penalty
  pickLookahead   一步前瞻解决"先变差再变好"的两步解
  Optimal         小图上穷举（maxOps 剪枝），用于论文对照
  Improve         禁掉一条操作重跑，做局部搜索
```

**代价模型**：`dropHard 5 / dropSoft 3 / bumpVersion 2 / addEdge 1 / tightenCap 1`，
发布阶段额外加权（alpha 0 / beta 1 / rc 2 / release 3），只作用于删边。

## 9. 安全边界

| 面 | 措施 | 强度 |
|---|---|---|
| 安装/卸载 | 管理员令牌（`admin.token`，0600；Windows 上非 ACL 隔离）；Token 由用户手动粘贴到 `/workbench/` 登录页（旧 `/demo/` 301 重定向到 `/workbench/`），服务端不注入；Host 白名单仅允许回环地址（DNS rebinding 加固） | 强（默认拒绝，但不构成多用户隔离） |
| 插件 → 宿主 | 每插件独立令牌，身份由令牌解析 | 强 |
| 宿主 → 插件 | `/call` 校验令牌 | 强 |
| 文件访问 | 逻辑根约束（`plugin:` → 插件数据目录，`fs.*`；`workspace:` → 工作区共享区，`workspace.*`；生产宿主不配置 `workspace:` 根，调用 fail closed）+ 符号链接/junction 拦截 + 旧整文件 16 MiB 上限 / 句柄分块单次 1 MiB | 强（wasm 前唯一强制项）；wasm 另有单插件句柄/总读写配额 |
| 插件行为 | 事后审计（`capability.call`） | 弱（exec 无法阻断，见 `.devnote/0009`） |

## 10. 版本与文档约定

- 版本规则：`alpha` / `beta.N` / `beta` / `rc` / `release`，禁止裸版本号（ROADMAP §0.2）
- 文件头三段式：本文件作用 → 技术路线 → 最后更新版本
- 每个不变量只有一个执行点（`.devnote/0014` 可达性原则）
- CR 编号全局递增；评审与验收文档只追加不覆盖

## 11. 已知边界

| 项 | 状态 |
|---|---|
| wasm 运行时 | wazero v1.12.0；wasip1 模块 stdio NDJSON 工具调用；`truss build --target=wasm` 可用；能力桥旧 fs.read/write/stat/list、句柄式只读 fs.open/fs.read(handle)/fs.close、plugin.call、bus.* 已支持；句柄表按实例隔离并在超时/Stop/实例失败时清理；单插件句柄/总读写与单次读取配额由宿主执行 |
| 强制文件隔离 | 只有 wasm 能强制；exec 是约定 + 审计 |
| 多发布者同名 | 已支持：身份键 `publisher/name`；产物 `.plugin/<publisher>/<name>-<version>/`、数据 `.data/<publisher>/<name>/`，运行时节点 `publisher/name@version`；无 publisher 退回 `name`。短名引用有歧义时写 `publisher/name` |
| repair 口径加固 | 押后 v2（CR-069/070/079/082） |
| `pluginRefs` 证据 | SDK `sdk.Call` 已存在（M22），但 build 的观测扫描尚未填写 `pluginRefs`，产物仍保持 `unverified` |

## 12. 开发模式与流程门禁（0116）

- `project.json#developmentMode` 声明 `framework` / `embedded` / `governance`（缺省按 governance）；`twc/project` 校验 `MODE-001/002/003` 与 `ARCH-000/001/002`；`architecture.json` v1 承载分层/import 规则/敏感路径/决策路径/门禁参数。
- `internal/services/devbuiltins` 提供 dev-workflow 自带任务并合并 `recordsbuiltins`；`internal/app.runhost_adapter.go` 在装配时再合并 `archcheck`（arch-check）、`plugincheck`（plugin-check：SCHEMA/DOC/SIZE）、`modecheck`（mode-boundary：EMBED/GOV）与 `processgate`（decision-gate/review-gate）的 builtin 表，避免产生新的 services 同层依赖；`runhost` 不感知具体规则，只通过 builtins 表调度。
- framework 的 default workflow 必须包含 `arch-check`、`decision-gate`、`review-gate`（`MODE-003`）；`processgate` 以 git 基线计算未评审改动，分别要求 accepted devnote（`DEC-*`）与 accepted CR（`REV-*`）。完整说明见 [docs/development-modes.md](development-modes.md)。
- `truss new/quickstart/project init/project mode` 的模式与 AGENTS 组合逻辑在 `internal/services/projecttemplates`（纯函数）与 `cmd/truss/project_mode.go`（安全写入/回滚），模板资产在 `cmd/truss/assets/agents/`。
