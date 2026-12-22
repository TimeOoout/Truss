# 0019 · 多会话协作协议：自描述目录、上下文包与轮次确认

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0019",
  "title": "多会话协作协议：自描述目录、上下文包与轮次确认",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（部分落地：M30 round 已完成；git worktree 后置）
> 前置：`.devnote/0015-collaboration-runtime.md`（工作区 / 项目 / 插件配置）、
> `.devnote/0017-twc-composer.md`（TWC 与多用户边界）、
> `.devnote/0018-twc-dev-workflow.md`（多会话单一职责与单写入者）

## 背景

0018 定了「多会话单一职责 + 单写入者」，但没有定三件事：

1. **状态放在哪、怎么识别**：原 0015 把工作区放在 `<data>/workspaces/`、插件配置放在
   `.data/<publisher>/<name>/config.json`，与「目录即项目、可进 git、可复现」冲突；
2. **每轮工作怎么确认状态**：会话上下文压缩后会失忆，多会话之间不知道彼此改了什么；
3. **并发怎么防冲突**：多会话同时改同一项目 / 同一产物，会产生进程级冲突
   （多个 Truss 实例抢 `index.json`、端口）与数据级冲突（同一文件/槽位被并发写）。

另一个取舍：曾考虑让 **Truss 作为主入口 / 编排者**（框架开会话、管 LLM、派发节点、持有租约），
但那会把 Truss 拖进「Agent 平台」赛道，工作量异常大，也和现有宿主（dsh / Trae / Claude Code）
重复。因此改为**检查点模式**：宿主与会话主导，Truss 只做状态 / 契约 / 校验服务。

## 备选方案

| 方案 | 说明 | 优劣 |
|---|---|---|
| **A. Truss 作主入口（编排者）** | 框架开会话、管 LLM、派发节点、持有租约 | 保证强；工作量大，等于重做一个 Agent 平台，适配现有宿主差 |
| **B. 纯文件约定** | 状态都在 `truss.project/`，会话自己读写，无版本 / 锁 | 最轻；并发与跳步无法发现，漂移仍可能发生 |
| **C. 检查点协议（选）** | 自描述目录 + context pack + `round start/finish` + stateVersion + 可选 lease | 工作量小、任何宿主能接；协作式保证，防跳步靠 finish 验收 |

## 决策

### 1. 自描述目录（取代 0015 §2 / §3 的布局）

- **工作区**：目录含 `truss.workspace/workspace.json` 即工作区根；
- **项目**：目录含 `truss.project/project.json` 即项目根；`truss.project/` 内含
  `project.json`、`spec.json`、`workflow.dag.json`、`decisions.json`、`gate-report.json`、
  `plugins.lock.json`、`expansions/`、`gap-plugins/`；
- **`.truss/` 只做运行时目录**：插件、`admin.token`、插件数据、`index.json`、工具链、
  临时文件、日志；不再承载工作区 / 项目配置；
- **默认工作区**：与 `.truss` 同级的 `workspace/`（首次启动自动创建）；workspace 是逻辑父，
  project 可内嵌 `projects/<project-id>/`，也可在 `workspace.json` 里外链任意路径；
- **识别**：`truss` 以路径启动时向上查找最近的 `truss.project/` 或 `truss.workspace/`
  （类似 git 找 `.git`）；`labels` 等只是元数据，不参与权限；
- **插件配置迁到项目配置**：从 `.data/<publisher>/<name>/config.json` 迁到
  `project.json` 的 `plugins.<id>.config`；优先级：项目 > 工作区 `pluginDefaults` > 插件默认；
  密钥 / 令牌不进项目配置（走宿主 secret 或环境变量）。

> 命名用 `truss.workspace/` 与 `truss.project/`，避免与运行时根 `.truss/` 同名冲突，
> 并保留 0017 已定的 `truss.project/`。

### 2. 逻辑根与权限边界

- 能力路径改为**逻辑根**，由宿主解析到物理路径：
  `plugin:` / `project:` / `workspace:` / `run:`；
- **TWC 是宿主侧可信组件**，通过 API 读写 project / workspace，不走插件能力网关；
- 普通插件不能读写 `truss.project/`、`workspace.json`、`.truss/`；
- 这样 workspace 放在 `.truss` 内还是外都不影响授权，解决「workspace 在运行目录外就越权」的矛盾。

### 3. 上下文包（context pack）与交接（handoff）

- 节点契约除 `inputs/outputs` 外，增加 `read`（范围：task / module / global，默认 task）、
  `acceptance`、`constraints`；
- `twc context <node>` 生成最小上下文包：brief + 上游槽位产物 + 接口文档片段 +
  允许读写的文件列表 + 收尾验收命令；
- 节点结束写结构化 handoff（node / status / artifacts / checks / next / openQuestions）；
  下一节点只读 handoff 与自己的 inputs，不依赖上一会话的记忆。

### 4. 轮次协议：每轮 start / finish 走一遍 Truss

```text
twc round start --node <node>
  → 返回 context pack + 当前 stateVersion/etag（+ 可选 lease）
  → 记录 round.started（actor = session / node）

（Agent 工作：读 brief、改文件、跑命令）

twc round finish
  → 跑 project check / Gate
  → 写 handoff（产物、检查结果、下一步）
  → 递增 stateVersion；若 stateVersion 已变 → 报冲突，要求重读 / rebase
  → 释放 lease
```

- **乐观并发**：写操作带 `baseVersion`，版本不一致即拒绝；够用且轻；
- **需要写互斥时加 lease**：`leaseId + fencingToken`（递增），TTL + 心跳回收；
  过期 / 被抢占的写直接拒绝，防止「僵尸会话」；
- **单宿主进程**：一个数据目录只允许一个 Truss 实例（`.truss/truss.lock`），
  会话是客户端（MCP / HTTP / CLI），避免进程级冲突；
- **run 隔离**：每次运行独立 `runs/<run-id>/{input,shared,output,tmp}`；
  插件安装 / 升级用全局锁；
- **代码类工作**：每个会话用 git worktree / 分支，最后走 PR / 合并，不并发改同一工作树。

### 5. Truss 不做编排者，MCP 只做工具层

- 会话由宿主创建（dsh / Trae / Claude Code 等）；Truss 提供 MCP 工具 / 资源
  （context / check / gate / state / handoff / lease）与 CLI；
- MCP 不负责开子会话：想「像子 agent」，由宿主开子会话（模式 A）；需要 Truss 内部跑节点时
  再提供 `twc.run_node`（模式 B，后置）；
- **防止跳过 start**：三层兜底——指令（AGENTS.md）+ 宿主 hooks（支持时自动调）+
  finish 时校验 start 记录与 stateVersion（没走 start 不给写 handoff）。

## 必须守住的边界与风险

1. **不做多用户**：沿用 0017 §9；workspace 留作未来租户边界，project 是纯内容单位。
2. **状态由宿主管理**：会话不直接改 `workspace.json` 来「标记状态」；状态写用原子写 + 版本。
3. **检查点模式是协作式保证**：不是强制编排；防跳步靠 finish 验收，不靠信任。
4. **不过度碎片化**：节点太细会累积交接误差；契约 / schema 要稳定，交接物可机检。
5. **逻辑根是权限模型变更**：需同步 CONVENTIONS / 能力网关文档，普通插件不得直读项目状态。
6. **可进 git / 不提交**：`truss.project/`、`truss.workspace/` 可提交；
   `.truss/`、`runs/`、lease、临时产物不提交。

## 落地路径

| 阶段 | 内容 |
|---|---|
| v2.0.0-alpha 前 | 自描述目录模型 + `project check` + `twc context` + `twc round start/finish`（先只做 stateVersion，不加 lease）+ MCP 治理面只读 |
| v2.0.0-alpha | 用两个会话试跑「主线推进 + 文档矫正」；用 Truss 仓库自举；插件配置迁入项目配置 |
| 之后 | lease + fencingToken、run 目录隔离、git worktree 流程；再考虑 `twc.run_node` |

## 尚未决定（后续 devnote / schema）

- `stateVersion` 的粒度（项目级 / 文件级）与存储位置；
- lease 是否在 alpha 就需要，还是等真实并发冲突出现；
- context pack 的生成规则与大小上限；
- `truss.workspace/` 与 `truss.project/` 是否允许单文件变体；
- 插件配置是否需要兼容读取旧 `.data/<publisher>/<name>/config.json`（v2 为破坏性变更，倾向不兼容）。

## 影响

- **取代 / 修订**：本决定取代 0015 §2（工作区布局）与 §3（插件配置位置）；
  0018 的多会话角色补充了状态确认与并发协议；
- **ROADMAP**：待同步——M20 / M21 / M23 的目录与配置模型，v2 增加 round / context 工具；
- **CONVENTIONS / 架构**：逻辑根权限模型、目录约定需更新；
- **代码**：本决定仅文档，不动代码；实现从目录模型 + `round` 命令 + `project check` 开始。

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
