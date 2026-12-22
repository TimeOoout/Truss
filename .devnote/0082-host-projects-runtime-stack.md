# 0082 · Host / ProjectContext / RuntimeStack 目标架构与所有权重整（设计稿）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0082",
  "title": "Host / ProjectContext / RuntimeStack 目标架构与所有权重整（设计稿）",
  "date": "2026-12-21",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-21
- 状态：已拍板，大部分实施（2026-12-21）：已完成启动栈 ownership 收口/审批单一化/active runtime routing、生产 workspace 解绑、runs 与 state 迁到 dataDir、token 方案 B 核心、activity.json 快照、hook 读快照/自动拉起/fail-closed、run 的 round 凭据准入、Host round API + ActMu、legacy stack 字段清理；round 状态已由 Host SetDataDir 写到 `<dataDir>/projects/<id>/rounds.json`，`.truss/rounds.json` 仅兼容镜像。仍待：完整 ActiveRun/ActiveRound 状态机与绑定 finish/崩溃恢复细则；更完整并发/回归验收。当前仍单项目单 run/round + 跨项目并发，同项目并发见 0083。
- 对应范围：M33–M35 重整；CR-298～305/309/311（宿主生命周期、项目上下文、runtime、token、审批、入口一致性）

## 背景

M31–M35 在单项目宿主之上快速叠加了：单 exe 起步、daemon/REPL、多项目共享宿主、项目级 runtime stack、运行时审批、MCP 写工具。实现中出现两个并行世界：

- **启动栈 `st`**：`app.Run` 创建，同时持有全局 registry/插件，以及遗留的“当前项目”字段（`ws`/`proj`/`projectRoot`/`approvals`）。
- **项目上下文 `projectContext` + 项目 runtime stack**：每个项目一套 Spec/WS/Token/ApprovalManager/RunMu/Runtime，项目 workflow 通过它运行。

两份状态导致的问题（第十四轮 CR）：

- CR-299：启动项目有两套 `ApprovalManager`（`st.approvals` 与 `pc.Approvals`），审批看得到/批不到；
- CR-298：全局插件安装/卸载触发刷新，把所有项目 runtime 标 `RuntimeStale`，活动 run 的插件 token 立即失效；
- CR-304：项目 token 过期时 CLI 回退 admin token，`/v1/runs` 忽略 `X-Truss-Project`，跨项目泄漏运行历史；
- CR-301/300：入口层各自解释路径与阻塞语义（MCP 透传相对路径、`workflow_run` 同步等待 decision）；
- CR-303/302：daemon/REPL 生命周期在入口层而非 Host 层收口。

根因不是某几条实现 bug，而是**没有先定义“每个状态归谁、生命周期怎么流转、入口如何映射到 app 服务”**。本稿只定义目标模型与迁移边界；作者确认后再逐片实现。

## 设计目标 / 非目标

**目标**

1. 一个项目只有一份项目状态（ProjectContext）与一套审批/Run 互斥；
2. 一个项目可同时拥有多个 runtime generation，活动 run 不被全局插件 reload 打断；
3. 所有入口（CLI/REPL/HTTP/MCP/hook）只做“解析项目作用域 + 鉴权”，业务统一落到 app 服务方法；
4. daemon/REPL 是 Host 的适配层：单实例锁、PID/addr 原子写、EOF/stop 语义明确；
5. 状态文件写入原子化，并发读取不出现半截内容。

**非目标**

- 不做多用户/RBAC/远程调度/多租户（v4）；
- 不新增逐请求 run token（同项目内并发 run 仍留待后续；当前保持项目内串行、跨项目并发）；
- 不在本重整里加新功能（M12/M13/M15 继续押后）。

## 对象与所有权（唯一所有者）

| 对象 | 所有者 | 包含 | 不负责 |
|---|---|---|---|
| **Host** | 进程 | dataDir 锁、PID/addr、HTTP server、日志、registry 文件、`admin.token`、全局插件安装/卸载入口、`ProjectContext` 表 | 不持有任何“当前项目”的 Spec/WS/根路径/审批；不直接执行插件 |
| **Registry** | Host | 全局插件安装记录/产物哈希（dataDir） | 不按项目区分 |
| **ProjectContext** | Host 的 `projects[projectID]` | Root、PjDir、ID、Spec、project token、**唯一** ApprovalManager、RunMu、当前 Runtime 指针 + generation（不承载 workspace 配置） | 不直接执行插件、不解释 HTTP、不依赖 workspace |
| **RuntimeStack(gen N)** | ProjectContext | scheduler、插件实例、capability.Host、插件 token 表、逻辑根绑定（plugin/project/workspace/run） | 不持有审批管理器、不感知其他项目 |
| **Run** | 所属 ProjectContext | runId、run.json（原子写）、状态机、pendingDecision、pendingApprovals、使用的 runtime generation | 不允许跨项目读取/写入 |
| **Adapter** | CLI/REPL/HTTP/MCP/hook | 解析 cwd/token → project scope；调用 app 服务；格式化输出 | 不实现业务路径解析、不回退 token、不各自等待/重试 |

**必须删除的启动栈字段**：`st.ws`、`st.proj`、`st.projectRoot`、`st.approvals`。启动目录如果是项目，也在首次需要时登记为普通 `ProjectContext`，不再有“启动项目特例”。

## 不变式（实现与测试都必须遵守）

1. **I1 单一项目状态**：任一项目任一时刻只有一个 `ProjectContext`、一个 `ApprovalManager`、一个 `RunMu`。
2. **I2 单宿主**：同一 dataDir 同时只有一个宿主持有实例锁；daemon 启动与锁获取必须原子串行化，PID 文件只能由持锁进程写入。
3. **I3 活动 run 不失效**：全局插件安装/卸载只影响之后的新 run；已有活动 run 的插件 token 与 runtime 在其结束前保持可用（目标插件被卸载时可显式失败并提示）。
4. **I4 generation 单调**：每个 ProjectContext 的 runtime generation 只增不减；新 run 在 `RunMu` 下使用最新 generation；旧 generation 在 `activeRuns==0` 后退休。
5. **I5 入口同源**：同一意图在 CLI/REPL/HTTP/MCP 映射到同一个 app 服务方法；路径在 Adapter 侧解析为绝对项目根，业务不再按进程 cwd 猜测。
6. **I6 token 不静默提权**：项目作用域操作只用 project token；token 缺失/过期时由宿主级“注册/ensure 项目”动作签发或重建，不静默回退 admin。admin token 只用于宿主级操作，不能直接访问项目作用域端点。
6b. **I6b workspace 解绑**：项目运行时（check/activate/run/审批/runs）不得读取或依赖 `truss.workspace/`；workspace 仅可选清单/批处理，不参与宿主运行时路径与权限解析。
7. **I7 审批唯一且精确**：审批只存在于所属 ProjectContext；审批 ID 全局唯一（含项目标识）；一次性 grant 仅在路径/根校验通过且操作成功后 consume。
8. **I8 状态写入原子**：`run.json`、`rounds.json`、`index.json`、token/pid 等状态文件使用同目录临时文件 + `Rename`（失败清理临时文件）；读取方不得看到半截 JSON。
9. **I9 生命周期显式**：REPL EOF/quit 取消宿主；`stop` 必须等待宿主退出并释放锁后才清理 PID/addr；崩溃残留由 `stop/status` 校验进程映像后自愈。
10. **I10 阻塞可控**：MCP `workflow_run` 不长阻塞到 decision 完成；返回 runId/当前节点或 pending 状态，由 agent 通过 `run_get`/`run_answer` 驱动。
11. **I11 Run/Round 互斥且宿主唯一权威**：同一项目内 `ActiveRun` 与 `ActiveRound` 由 ProjectContext 统一持有（`ActMu` 保护状态转移，状态落盘 dataDir）；round 存在时仅允许携带匹配 `roundId+fencing` 的单个 run，否则拒绝新 run 与新 round；active run 存在时拒绝新 run、新 round 以及绑定 round 的 `finish`；round 状态变更只经宿主 app 服务，CLI/MCP 不再直接读写 `.truss/rounds.json`。

## 生命周期状态机

### Runtime generation

```text
Absent ──首次 run──> Building(N) ──成功──> Active(N)
Active(N) ──全局插件变更──> Active(N) + Pending(N+1)
  ├─ 新 run：在 ProjectContext.RunMu 下构建 N+1，成功后成为 Active(N+1)
  └─ 旧 N：activeRuns>0 继续提供 token 路由；activeRuns==0 后 Retire（Stop scheduler、撤销 tokens）
Building 失败：保留上一个 Active（若有），新 run 报错并记录；不产生半初始化 runtime
```

### Host / daemon

```text
启动：获取 dataDir 锁（原子）→ 写 PID/addr（持锁后）→ HTTP ready
停止：POST /v1/admin/stop(pid) → 宿主 Shutdown → 释放锁并退出 → 客户端确认进程退出后清理 PID/addr
异常：stop/status 发现 PID 不存在或映像不匹配 → 清理残留并报告“未运行”
```

### Run（保持现有语义，明确归属）

```text
queued → running → (waitingDecision | waitingApproval → running)* → succeeded | failed | aborted
run.json 每次状态变化原子写；读取方只看完整快照（可带 stateVersion 轮询）
```

## Token 与请求解析规则

1. `admin.token`：仅宿主级端点（`/healthz`、`/v1/admin/stop`、全局插件 install/uninstall/list/status、`/v1/logs`）。
2. `project.token`：绑定 projectID（`<data>/projects/<id>/project.token`），用于该项目 run/run 查询/审批/twc/能力。
3. 项目作用域解析：**只认 project token 绑定的项目**；admin token 不能直接调用项目作用域端点（`X-Truss-Project` 不再作为 admin 授权进入项目作用域的手段）。**没有“回退 admin 当项目 token”这条路径**。
4. CLI/REPL 在项目目录内自动定位 `truss.project/`；项目 token 缺失/过期时，经由宿主级 ensure/注册动作签发或重建 project token，再用它访问项目端点；无法签发则明确报错，不回退 admin。
5. 项目登记与 token 签发属于宿主级操作（admin），CLI 在项目首次使用时自动触发 ensure；ProjectContext 采用懒加载（见“已定决策”）。
6. MCP 写工具发送前对 `dir`/`project` 做 `filepath.Abs`（空值取 MCP 进程 cwd）；与读工具一致。

---

## Run / Round 互斥关系（2026-12-21 修订）

作者决定：**Run 与 Round 必须互斥**（run 可能改文件，即使加只读字段也无法避免读到未更新状态），唯一例外是“在 active round 内发起的 run”。不采用只读 workflow 字段作为替代方案。

**规则（同一项目内）**：

| 当前状态 | 允许的操作 | 拒绝的操作 |
|---|---|---|
| 空闲 | `round start`、直接 `run` | — |
| active round（lease 未过期），无 run | 在**该 round 内**启动 run（必须携带匹配的 `roundId` + `fencing`）；`round renew/context/state`；`round finish` | 新 `round start`；**不携带匹配 round 凭据的新 run** |
| active run（直接发起，无 round） | run 继续/完成/回答 decision；`round context/state` 查询 | 新 `run`；`round start` |
| active round + 绑定 run（run.roundId=该 round） | run 继续/完成；`round renew/context/state` | 新 `run`；新 `round start`；**`round finish`（须先完成/中止 run）** |
| active round lease 已过期，但仍有 active run | run 继续/完成 | 新 `round start`/接管；新 `run` |
| active round lease 已过期，无 active run | `round start`（接管旧 round 标 expired）、直接 `run` | — |

**实现归属与并发控制**：

1. **宿主是唯一权威**：项目的活动状态 `ActiveRun{runId, roundId?}` 与 `ActiveRound{roundId, fencing, leaseExpiresAt}` 收归 Host 的 `ProjectContext`，由 `ProjectContext.ActMu` 保护状态转移；状态变更后原子落盘到 `<dataDir>/projects/<id>/`（round 状态、active-run 标记）。CLI/MCP/HTTP 的 `twc round start/finish/renew/context` 与 `run` 都调用同一 app 服务，**不再由 CLI 直接读写 `.truss/rounds.json`**；round 操作因此需要宿主在运行（与 run/approval 一致）。
2. **不再有独立文件锁当权威**：现有 `rounds.lock`/`.truss/rounds.json` 的跨进程写路径废弃（旧数据迁移/忽略）；跨进程唯一性由“一个 dataDir 一个宿主”的实例锁 + 所有变更经宿主串行保证。`RunMu` 仍作为 run 执行串行锁保留（次级防御），但准入判断以 `ActiveRun/ActiveRound` 状态机为准。
3. **不跨长任务持有状态锁**：`ActMu` 只覆盖状态检查+占位（短临界区），**不**在 run 执行/等待 decision 期间持有；执行互斥由 `ActiveRun` 占位 + `RunMu` 保证。因此活动 run 期间 `round context/state/renew` 可正常响应，不会死锁。
4. **round 内启动 run 的凭据**：`run` 请求新增可选 `roundId`、`fencing`；若项目存在 active round，必须提供且与当前 round 一致才允许启动，并在 `run.json` 记录 `roundId`。CLI 在项目内可直接从当前 active round 读取凭据自动附带；MCP `workflow_run` 显式传参或从 `round_state` 获取；不匹配/缺失 → 明确拒绝（“有活动 round，请在该 round 内启动 run 或先结束 round”）。
5. **round finish 前置条件**：若仍有 `ActiveRun.roundId == 当前 round` 或任何活动 run，拒绝 finish，要求先完成/中止 run；防止 round 结束后后台 run 继续写文件。
6. **崩溃/重启**：宿主重启后旧 run 已不存在，启动时清理 `ActiveRun` 并标记对应 run 为 aborted；round 若 lease 未过期可继续使用，过期则需 `round start` 接管（无 active run 时）。
7. **跨项目**：互斥仅限同一项目；不同项目（含不同 worktree/目录）仍可并发。同目录多写者并发仍按 0083 留 v2+，不在本次实现。

**必须补的回归测试**：

- active round 存在时：无凭据/错误凭据的 `run` 被拒；携带匹配 `roundId+fencing` 的 `run` 允许且记录 roundId；新 `round start` 被拒。
- active run 存在时：新 `run` 被拒；`round start` 被拒；`round context/state/renew` 可用且 `round finish`（绑定该 run 时）被拒，run 完成后完成/新操作恢复正常。
- active round lease 过期但 active run 仍在：同一接管/新 run 被拒，run 结束后允许。
- 宿主重启：ActiveRun 清空、run 标记 aborted；未过期 round 保留、过期可接管。
- 跨项目两个 run 仍可并发执行；活动 run 期间 round 查询/续租无死锁。

---

## Agent hook（独立进程 guard）

**运行形态**：`truss hook` 不是常驻服务、也不需要 `truss serve` 参与；agent 宿主在 `SessionStart`/`PreToolUse`/`PostToolUse`/`Stop` 等事件时**直接 exec 一个独立的 `truss hook` 短进程**（stdin 传事件 JSON，stdout 返回 decision/context，进程随即退出）。不影响启动速度，也不依赖 HTTP。

**状态来源（必须随切片 1 改）**：

- 现状读取 `<项目根>/.truss/rounds.json`，**切片 1 把 round/活动状态收归宿主后失效**；
- 改为读取宿主原子发布的只读快照：`<dataDir>/projects/<id>/activity.json`（含 `ActiveRun{runId,roundId?}`、`ActiveRound{roundId,fencing,leaseExpiresAt,runId?,workflow,node}`、`updatedAt`）。
- dataDir 解析优先级与 CLI 一致：`--data` > `TRUSS_DATA` > exe 同级 `.truss` 默认；project id 用与宿主相同的规范化项目根 hash；hook 命令配置可带 `--data`（非默认 dataDir 时）。
- **宿主未启动时 hook 自动启动宿主**（2026-12-21 作者决定）：hook 读不到存活宿主/心跳过期时，先以当前项目/相同 dataDir 调用等价的 `truss serve -daemon`（复用 daemon 启动锁与 PID/addr 原子机制），等待 ready（带超时，如 5s）；启动成功后再读快照做判定。启动失败才 fail-closed：按“无 active round”处理并拒绝编辑，返回明确错误（含失败原因与手动 `truss serve -daemon` 命令）。开发者不需要手动开终端启动宿主。
- **快照可信性**：快照带 `hostPID`/`heartbeatAt`（宿主定期刷新，如 ≤5s）与 generation；hook 在宿主存活且心跳未过期时才信任 `ActiveRun/ActiveRound` 状态；宿主已退出且重启失败时不信任旧快照。
- 无快照/无法解析时按“无 active round”处理（编辑被拒），不读宿主内存。
- 不再回退旧 `.truss/rounds.json`（alpha 期直接切换；旧文件在切片 1 清理/忽略）。
- 因此精确说法是：**hook 执行本身不需要连接宿主；宿主没开时由 hook 自动拉起，之后再依赖宿主发布的快照**。这与 `truss run`/`round start` 本来就需要宿主一致。

**目标开发体验（正常用 agent 即可）**：

- 开发者只像平时一样对 agent 提需求，不手动敲 Truss 命令；
- 首次编辑前 hook 自动起宿主，并在需要时自动创建当前会话的 round（建议：默认 workflow 的入口节点；是否默认 `--auto-round` 与无 workflow 时的降级行为待确认）；
- agent 正常 Read/Grep/Edit；PostToolUse/Stop 里自动触发 `truss run`/校验并回填失败信息，agent 自行修复；
- 需要 decision/approval 时由宿主/MCP 工具提示，人只在被要求时回答；
- 不支持 hooks 的宿主退化为 AGENTS.md + MCP 软约束；Git/CI 证据门禁兜底。

**行为与扩展（切片 4 收紧）**：

1. `truss hooks install --host claude-code [--mode warn|block] [--project|--user]`：幂等写入带 managed 标记的 `.claude/settings.json`（自动定位 exe 路径 / dataDir），`--print` 输出给其他宿主，`uninstall` 移除；quickstart 文档改为一条命令。
2. `PreToolUse` 覆盖所有写路径：`Write|Edit|MultiEdit|NotebookEdit`、`Bash`、MCP 写工具；解析 stdin 的 `tool_input`（`file_path`/`command`），编辑类要求存在 active round，Bash 拦截直接写文件/直接跑测试命令并提示走 `truss run`；只读工具/只读命令放行。
3. 增加 `Stop`/`SubagentStop`：active round 未 finish 或绑定 run 未完成时按模式提醒/阻断；阻断信息给出确切下一步命令（`round finish` / `truss run` / `run_answer`）。
4. `SessionStart`/`UserPromptSubmit` 注入内容从 workflow DAG 推导入口节点并给出可直接复制的 `twc context/round start/run` 命令；并提示当前 `ActiveRound/ActiveRun`。
5. 默认行为与 `--mode`：建议首次/默认 `warn` 或项目配置显式 `block`；提供 `TRUSS_HOOK_DISABLED=1` 逃生口；文档明确 hooks 是 **best-effort 客户端约束**，最终硬门禁在 CI/Git（见后续 truss verify，不在本次五切片内）。
6. 测试：activity.json 快照读取（缺失/过期/active run/active round/round+run 互斥）、Claude stdin（含 `tool_input`、Bash、MCP 写工具）、Stop/SubagentStop、非默认 dataDir、Windows 路径与引号。

---

## 接口归属（Adapter → App 服务）

| 入口 | 作用域 | App 服务（唯一实现） | 备注 |
|---|---|---|---|
| `truss run` / REPL run | 项目 | `RunWorkflow(projectCtx, dir, workflow, roundId?, fencing?)` | 需满足 Run/Round 互斥；返回 runId/结果；长任务可返回 pending |
| `truss run list|get` | 项目 | `ListRuns(projectCtx)` / `GetRun(projectCtx,id)` | 无 project 作用域时不列全局 |
| `truss twc round start|finish|renew|context|state` | 项目 | `ProjectContext` round/activity 服务（宿主唯一权威） | 需宿主运行；不再直接读写 `.truss/rounds.json`；遵守互斥规则 |
| `truss project check|activate` | 项目/工作区 | `twc/project` 检查/激活 | 离线路径不依赖宿主 |
| `truss workflow list|add` | 项目 | 项目 workflow 管理 + ROADMAP 同步 | 保持 SSOT 校验 |
| `truss plugin install|...` | Host | 全局插件安装/卸载 + reload 策略 | 只影响新 generation |
| `truss approval list|approve|deny` | 项目 | `projectCtx.Approvals` | 无项目上下文需显式 `-project`/报错 |
| `truss status|logs|stop` | Host | Host 状态/日志/生命周期 | REPL 只是调用相同实现 |
| `truss hook` | 项目（独立进程） | 读取宿主发布的只读 `activity.json` 快照做 guard | 不依赖宿主 HTTP；切片 1 改快照来源，切片 4 补 install/Stop/Bash/MCP 覆盖；best-effort |
| `truss mcp`（stdio） | 项目或 Host | 桥接 HTTP；写工具非阻塞 | `workflow_run` 返回 runId + 当前节点 |
| HTTP `/v1/capability` 等 | 插件 token → RuntimeStack | capability.Host | token 路由到 generation，不依赖全局字段 |

## 关键时序（目标）

1. **单项目 run**：Adapter 解析项目 → ProjectContext（复用/新建）→ RunMu → 构建/复用 Active runtime → 创建 Run（原子 run.json）→ 执行 DAG → decision 暂停返回 pending → `twc answer` 继续 → 完成更新 run.json。
2. **run 期间插件装卸**：全局 install/uninstall → Host 更新 registry → 给各 ProjectContext 标 Pending(N+1) → 活动 run 继续用 N；新 run 在 RunMu 下构建 N+1；N 的 activeRuns 归零后 Retire。
3. **审批**：插件请求 → 所属 RuntimeStack 的能力网关 → `projectCtx.Approvals`（带 projectId/runId）→ `/v1/approvals` 用同一 manager 列出 → 审批回答校验归属 → 插件重试通过 → 一次性 grant 在成功操作后 consume。
4. **多项目并发**：项目 A/B 各有 ProjectContext/RunMu/RuntimeStack；插件 token 路由到各自 stack；`run list` 按 project token 过滤；全局管理操作走 Host。

## 迁移切片（每片独立提交 + 回归测试）

1. **切片 1：所有权收口 + workspace 解绑 + Run/Round 互斥** — 删除启动栈项目字段/审批；ProjectContext 懒加载（首次项目操作时 ensure）；`/v1/approvals` 无项目作用域时报错或按显式项目；运行时不读取 `truss.workspace/`（runs/rounds 移入 `<dataDir>/projects/<id>/`，删除 `workspace:` 逻辑根与 workspace 默认配置合并）；把 round 状态/活动状态（ActiveRun/ActiveRound）收归 Host ProjectContext 统一管理并落实上述互斥规则（CLI/MCP round 改走 app 服务、废弃直接读写 rounds.json/独立锁）；宿主原子发布 `<dataDir>/projects/<id>/activity.json` 并同步把 `truss hook` 的状态来源切到该快照（不再读 `.truss/rounds.json`）；修 CR-299。测试：启动项目审批只见一套；删除所有 `truss.workspace/` 后 quickstart/check/run/approvals/runs 全通；Run/Round 互斥测试矩阵（见上）全绿；hook 在快照缺失/过期/活动 run/互斥下的行为正确。
2. **切片 2：Runtime generation** — 用 `Active/Pending/Retire` 取代 `RuntimeStale bool`；`refresh` 只标 Pending；旧 generation token 在 activeRuns>0 时仍可路由；修 CR-298。测试：活动 run 期间全局安装插件仍可调能力。
3. **切片 3：Token/作用域（方案 B）** — 去掉 CLI 项目 token→admin 回退；admin 仅宿主级，项目端点只认 project token；缺失/过期时 ensure/重建项目 token；`/v1/runs` 始终按项目 token 绑定过滤；MCP/CLI 路径统一 Abs；CLI/REPL 自动从当前 active round 取 `roundId+fencing` 传入 run；修 CR-304/301。测试：过期 project token 明确报错且不泄漏他项目 run；round 内 run 的凭据绑定生效。
4. **切片 4：入口与生命周期 + Hook 收紧** — MCP `workflow_run` 非阻塞返回 runId+pending，并支持 `round_id/fencing` 参数；REPL EOF 取消；daemon 启动锁/PID 原子、stop 等退出、锁错误提示分层；`truss hooks install --host claude-code`（托管块、warn/block、dataDir 自动传递），PreToolUse 覆盖 Bash/MCP 写工具并解析 `tool_input`，新增 Stop/SubagentStop，SessionStart 给入口节点命令；修 CR-300/302/303/309/311。测试：并发 daemon 启动单活；MCP 同会话 decision 可答；MCP 在 active round 内/外启动 run 的允许与拒绝；hook install/幂等/Bash/Stop/Claude stdin 形状。
5. **切片 5：小项与模板** — run.json 原子写（CR-308）、审批 ID/consume（CR-306/307）、锁提示/flag 重排（CR-310/312）、quickstart/workflow add 的 devnote/CR 模板（CR-313）。测试随项补齐。

## 已定决策（2026-12-21 作者拍板）

1. **Token 采用方案 B**：`admin.token` 只做宿主级操作；项目作用域端点只认 project token；`X-Truss-Project` 不再作为 admin 进入项目作用域的手段；CLI 项目 token 缺失/过期时自动 ensure/重建，绝不静默回退 admin。
2. **ProjectContext 懒加载**：启动目录是项目也不自动登记；首次项目操作（run/审批/查询/ensure）时按规范化项目根创建并签发/读取 project token。
3. **不引入数据库，审计文件持久化**：`run.json`、rounds、events 日志、审批决定审计写入磁盘（同目录原子写）供跨进程/重启查询；**pending approval 不持久化**，宿主重启即失效并要求重新申请（fail-closed）。
4. **迁移五切片全部执行**（切片 1–5），按切片独立提交与验收。
5. **项目与 workspace 解绑**：workspace 仅保留可选项目清单/批处理语义，不参与运行时、权限、配置、runs 路径；仓库 `truss.workspace/` 可删除，`twc/workspace` 在无引用后移除。
6. **当前并发范围不变**：保持**单项目单 run/round、跨项目并发**；需要同仓库并行时用 worktree/独立目录（视为不同项目根）。同项目内并发 run/round 的评估与方案见 [0083](0083-same-project-concurrency-draft.md)（v2+ 草案，不进入本次五切片）。
7. **Run 与 Round 互斥（2026-12-21 修订）**：同一项目内 run 与 round 互斥；唯一例外是在 active round 内发起的 run（携带匹配 `roundId+fencing`）。active round 存在时不开新 round、不开无绑定 run；active run 存在时不开新 run/round；绑定 round 的 run 未结束时不能 finish round。活动状态由宿主 ProjectContext 统一持有；round 操作改走 app 服务（需宿主运行），不再直接读写 `.truss/rounds.json`。不采用“只读 workflow 字段”替代互斥。

## 延后到 v2+

- 同项目内并发 run/round（同一目录多写者）：见 [0083-same-project-concurrency-draft.md](0083-same-project-concurrency-draft.md)。本次不实现写租约/多 active round/逐 run token；`project:`/`run:` 并发多 run fail closed 的安全边界保持不变。

## 后果

- 改动集中在 `internal/app`（stack/projects/project_runtime）与入口层（cmd/truss、httpapi、mcp），不改变插件 SDK 与 manifest/TWC schema；对用户是行为修复而非破坏性变更。
- 完成切片 1–4 后，第十四轮 CR 的 P2 从根上消除；后续再讨论 v3 外部执行器/agent 编排时，可直接用“Run 非阻塞 + runtime generation”作为基础。
- 成本：一次 `internal/app` 级别的重构和测试补齐；收益是恢复“你设计、AI 实现”的边界，后续不再靠打补丁维持多项目语义。

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
