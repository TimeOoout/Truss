# 0084 · 按 Workflow 反复驱动 Agent：Hook 目标循环（A，当前）与 Truss Outbound 编排（B，v3）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0084",
  "title": "按 Workflow 反复驱动 Agent：Hook 目标循环（A，当前）与 Truss Outbound 编排（B，v3）",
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
- 状态：已定、**切片 1–3 已通过独立验收（ca3b31b，2026-12-22，阻塞项清零）**；方案 B 留 v3。in-scope 已落地：Goal 状态协议 CLI/Host/MCP、引用式 workflow、模板、自动/独立阶段 round、确定性验收节点校验、Stop gate/预算/digest、Host 互斥/清理、真实 e2e。明确不做/非阻塞：inline stage（已拒绝）、子 workflow 嵌套、并发 goal、CR-331 P3 backlog；下一步模板与使用流程优化。
- 关联：0019（多会话检查点，Truss 不做 Agent 编排者）、0077（M14 hooks/decision 收口）、0081（多项目并发）、0082（Host/ProjectContext/RuntimeStack 所有权）、0083（同项目并发，当前不做）
- 对应范围：v2 模板与使用流程优化；v3 有界编排前置设计

## 背景

目标体验：用户只填一张简单的目标表（goal：输入、输出、验收、约束等），Truss 能按 workflow（dev / cr / test 等模板）推动 agent 一轮一轮工作，中间穿插确定性检查与 CR，直到验收通过或触发止损，最终进展可审计。

现有积木：

- `truss run` 执行 workflow DAG（builtin / 插件节点），run 记录落盘；
- `twc round` 提供会话检查点（lease / fencing / stateVersion / context / handoff），`hook` 在 agent 宿主事件上做 guard；
- `truss mcp` 提供只读/写工具面，`workflow_run` 支持异步启动（返回 runId）；
- 单项目单 run/round 互斥（0082），跨项目并发；Core 不含 LLM（设计约束）。

缺口：workflow DAG 目前是**同步一次跑完**，没有“由外部 agent 执行、分步推进”的节点语义；hook 只会检查“有没有 active round”，不会根据目标状态推进下一轮或判断该不该让 agent 停止；Truss 也不会主动调用模型/agent。

因此“像长任务链 goal 一样反复调用 agent”有两种本质不同的实现，必须先分清“谁在循环调用谁”。

## 方案 A：Hook 目标循环（宿主驱动当前 agent）

### 基本形态

**循环由 agent 宿主的 Stop/继续机制驱动，hook 负责在关键事件上返回“阻断/继续 + 下一步指令”；Truss 只维护目标与阶段状态，不主动拉起 agent。**

```text
用户填 goal 表
   ↓
Truss 生成/绑定 goal 状态（阶段 = workflow 节点/模板）
   ↓
Claude Code 等宿主里，agent 正常工作
   · SessionStart/UserPromptSubmit hook：注入 goal、当前阶段、验收、上下文
   · PreToolUse hook：编辑/Bash/MCP 写工具前要求 active round + 当前 goal 阶段
   · PostToolUse hook：记录/提醒
   · Stop hook → truss goal stop-gate：
       阶段验收未过且未超预算 → decision:block + 失败/下一轮要求（agent 继续）
       阶段通过且还有下一阶段 → finish 当前 round、开下一 round、注入下一阶段（block 继续）
       全部通过 / 预算耗尽 / 需要人工 → allow，输出总结与证据
```

### Goal / Stage 状态

- **Goal**：`<dataDir>/projects/<id>/goals/<goalId>.json`（由 Host 管理，原子写），字段包含：
  - 表单：`goal`、`inputs`、`outputs`、`acceptance`（必须可机检）、`constraints`、`budget`；
  - 流程：阶段列表（由模板或 plan 生成，每个阶段引用/内嵌 workflow，带工作说明与验收检查）；
  - 状态：`running | waiting_human | blocked | done | failed | aborted`、当前阶段索引、各阶段 attempts、关联 roundIds/runIds/evidence；
- **单项目单 active goal**：与单项目单 run/round 对齐；需要并行项目用不同项目根/worktree（0083）。
- **阶段边界**：一个阶段通常对应一个 round；跨阶段通过 `twc context` / handoff 传递最小上下文，不在 goal 文件里存对话。
- **验收**：只接受确定性检查（`project check`、workflow 的 builtin/检查节点、测试/构建命令、输出契约）；agent 自述不算通过。

### Goal 嵌套 Workflow（引用式，已定）

- **Goal 是容器/运行实例，Workflow 是可复用的 DAG 定义；goal 可以包含/嵌套 workflow，但 workflow 不反向包含 goal**（不把 goal 作为 DAG 节点，避免把运行态、循环/预算/停止语义和宿主 hook 语义塞进确定性的 Core 工作流引擎）。
- 嵌套有两种形式：
  1. **引用**：阶段声明 `workflowRef = workflows/<id>.json` + version + 内容 sha256；`goal start` 时锁定哈希，运行中 workflow 定义被改动则拒绝或要求迁移；
  2. **内嵌快照**：模板/planner/任务专属的 workflow 可以直接内嵌在 goal 的阶段里（`inlineWorkflow`），启动时校验并冻结；不写回项目的 `workflows/`，证据记录哈希，保证复现。
- 层级固定为：`Goal（目标/表单/预算/阶段状态） → Stage（绑定一个 workflow 或内嵌快照，通常对应一个 round） → Run/Round（执行记录/检查点）`。一个 stage 内可以继续嵌套子 workflow（A 阶段最多 1 层、禁止环；B/v3 再支持更深嵌套、分支与预算/取消向下传播）。
- workflow 节点声明执行者（`executor: truss | agent`，默认 truss）：
  - `truss` 节点（现有 builtin/插件）：由 Truss 在检查阶段执行；
  - `agent` 节点：由当前 agent 在 bound round 内完成，Truss 只做准入与确定性验收；
  一个 stage 完成 = 其 workflow 的验收/检查节点通过且输出契约满足。
- 宿主/hook 语义只存在于 goal 层适配器，不写进 workflow schema/Core；goal/stage 契约按宿主无关设计，A（hook）与 B（outbound runner）共用。

### Hook 细化规则

1. **上下文注入**：`SessionStart` / `UserPromptSubmit` 输出 `truss goal context` 的精简结果（goal、当前阶段、验收、下一步命令）；不灌入历史归档。
2. **写保护**：沿用现有 `PreToolUse` guard；有 goal 时要求存在该 goal 绑定的 active round；Bash 与 MCP 写工具继续收紧（只读命令放行）。
3. **Stop gate（核心）**：
   - 读取宿主传入的 `stop_hook_active` 与 Truss 的 attempts/预算，防无限循环；
   - 阶段未完成：若 attempts < 上限且检测到**有进展**（项目文件 digest 变化或检查结果变化），`decision:block` + 失败摘要/修复要求；否则放行并标记 blocked/needs-human；
   - 阶段已完成：先跑确定性验收；通过则 finish 当前 round、进入下一阶段（必要时自动 start round）并 block 给下一阶段；失败则按未完成处理；
   - 全局：`done`、尝试上限、总轮次/时间预算耗尽、需要人工 decision/approval、用户 abort → allow 停止并给出总结/待办。
4. **进展检测**：对比项目内容 digest（排除 `.truss/`；git 可用时辅以 diff），避免 agent 反复空转只消耗 token。
5. **人工出口**：workflow decision、Runtime 审批不能自动回答；目标是 allow + 提示人类/由人工通过 CLI/MCP 回答后继续。
6. **CR 的边界**：A 中循环发生在**同一个 agent 会话**内，无法真正获得“独立上下文/独立角色”的 CR；因此 A 的 CR 阶段只能是：
   - 确定性检查 + 清单式二次自查（同会话，弱独立）；或
   - 宿主提供子 agent（如手动/宿主机制）时用于审查，但 Truss 不保证；
   真正的独立 CR 节点/多角色由 B 提供。

### 上限与止损（已定数值）

- **goal 总轮次上限 15 轮**：`maxRounds = 15`，每个阶段的一次执行轮次（通常对应一个 round；失败轮也计入）占用 1 轮；达到 15 轮立即停止并标记 `blocked/needs-human`；
- **每轮最多重试 3 次**：`maxRetriesPerRound = 3`（即该轮 attempts 最多 4 次：首次执行 + 3 次重试）；重试耗尽仍未通过则本轮失败，不再自动 block；
- 连续无进展即停、验收连续失败即停、预算/总轮次耗尽即停（时间/token 预算仍可配置，作为额外上限）；
- 任何自动 block 都必须有可读原因和下一步命令；宿主不支持 Stop block 时退化为提示/allow，不假装强制；
- hook 仍是 **best-effort 客户端约束**，硬门禁仍是提交/CI 证据校验（`truss verify`，后续实现）；文档需明确。

### A 的能力边界（明确不做）

- 不主动调用 LLM/agent（没有 outbound runner），依赖用户打开支持 hooks 的 agent 宿主；
- 只支持当前会话内的单 agent 目标循环；不做多 agent 分工/并行分支/多角色独立 CR；
- 无法摆脱会话上下文增长（长任务可能 30%→60% 上下文）；大任务应换新会话/分阶段或等 B；
- 不跨宿主统一：首个适配仍以 Claude Code hooks 为主，其他宿主只退化为 AGENTS.md/MCP 软约束。

## 方案 B：Truss Outbound Agent 编排（v3）

### 基本形态

**Truss 成为编排者：goal 表单 → workflow DAG → 逐节点调用 agent runner → 确定性验收/独立 CR → 推进或有限修复。**

```text
goal 表单
  → 编译/选择 workflow DAG（含 agent 节点、truss 检查节点、独立 CR 节点）
  → Truss 按拓扑逐节点：
       agent runner（Claude Agent SDK / Claude Code headless / Codex exec / API）执行节点
       返回结构化结果（变更、命令、结果、风险）
       Truss 跑确定性验收 / gate / repair
       必要时进入独立 CR 节点（独立上下文、只读权限、结构化 findings）
       P0/P1 findings → 独立 fix 节点 → 回检查
       通过 → 解锁下游；预算/重试耗尽 → blocked/人工
  → 全部完成：证据归档、总结
```

### 组成

- **外部执行器协议**（先把如今 `workflow_run` 的一次性执行扩展为分步）：`workflow start / next / report / complete / fail / status` 或等价 API；节点可标注 executor=`truss|agent`；
- **Agent Runner 接口/适配器**：输入节点契约 + context pack + 预算；输出结构化 JSON；不把任何模型/供应商写进 Core；
- **隔离**：每节点独立上下文/会话；需要并行时按 0083 走 worktree/目录隔离；插件仍受能力网关约束；CR 只读；
- **预算与恢复**：每节点 attempts、token/时长/成本上限、幂等/lease/fencing、崩溃恢复、人工审批/decision 路由；
- **可观测与评估**：首次过 gate 率、修复轮数、CR 发现、人工介入次数、耗时/成本；
- **定位**：Truss 仍只售“治理/编排/证据”，不绑定模型；A 的 goal/stage/验收/证据模型与 B 共用，hook 在 B 时代只保留本地 guard 角色。

### B 的前置条件

- v2/v2+ 的 goal/阶段契约、确定性验收、模板（dev/cr/test）、单项目单 run/round 稳定；
- v3 的 TWC L2/L2.5（概率规划）与 stepwise workflow 引擎；
- Agent runner 适配与成本/失败模型、证据格式；
- 真实需求证明（A 的单会话循环不够用：长任务上下文/独立 CR/无人值守）。

## 对比与决策

| 维度 | A：Hook 目标循环 | B：Truss Outbound 编排 |
|---|---|---|
| 谁驱动循环 | agent 宿主的 Stop/继续机制 | Truss 调 agent runner |
| 是否主动调用模型 | 否 | 是（外部适配器，Core 无 LLM） |
| 上下文 | 同一会话累积 | 每节点可新会话/handoff |
| CR 独立性 | 弱（同会话自查） | 强（独立节点/角色/只读） |
| 多 agent/并行 | 不支持 | 支持（按隔离模型渐进） |
| 无人值守/长任务 | 不适合（需宿主打开） | 适合（有预算/恢复） |
| 实现复杂度 | 低（复用 hook/round/run/goal 状态） | 中高（runner、协议、上下文、成本） |
| 生效前提 | 支持 Stop hook 的宿主（如 Claude Code） | 任意能跑 runner 的环境/CI |
| 当前定位 | **v2 模板与使用流程优化先做** | **v3 主线，当前只保留兼容设计** |

**决策：**

1. **当前只实现 A**：新增 goal/阶段状态机与 `goal` 服务；把 hook（SessionStart/PreToolUse/PostToolUse/Stop）升级为 goal loop 适配器；验收坚持确定性检查；先以 Claude Code 为宿主验证 dev/cr/test 模板。
2. **B 留到 v3**：不在 v2 里引入 outbound agent runner、跨 agent 调度、并行分支；但 A 的 goal/阶段/验收/证据/结构化结果契约按“宿主无关”设计，未来 B 直接复用，hook 层只变成其中一个适配器。
3. 不在 Core 引入 LLM；任何“agent 工作”都在外部进程/宿主完成，Truss 保持确定性状态与校验。
4. **Goal 与 Workflow 采用引用式嵌套**：goal 可包含/引用 workflow（含内嵌快照、stage 级子 workflow），workflow 不反向包含 goal；上限固定为 **goal 15 轮、每轮最多重试 3 次**。

## A 的落地切片（建议）

1. **Goal 状态与协议**：`goal start/status/next/context/check/finish/abort`（CLI + Host API + MCP），单项目单 active goal；goal/stage 状态原子落盘；表单 schema 与验收定义；测试。
2. **模板与阶段执行**：dev/cr/test 模板转化为 goal 阶段（agent 工作段 + truss 检查段），复用现有 workflow 检查节点与 `twc round`；确定性验收与证据写入。
3. **Hook Stop gate 与防循环**：接入 `stop_hook_active`、attempts/预算、进展 digest、CR 自查清单、人工 decision/审批出口；SessionStart 注入 goal context；PreToolUse 绑定当前阶段/round。
4. **端到端案例**：用户一句 goal → 自动 round → 改代码 → 检查失败 → block 修复 → 通过 → 进入检查/CR 阶段 → 完成/预算耗尽停止；全程 run/round/evidence 可查，产出指标。

## 已确认问题（2026-12-21）

- **A 的 CR 阶段**：允许宿主子 agent 参与（用于独立些的审查/复核）；Truss 不假设所有宿主都有子 agent，仍保留确定性检查 + 清单式自查作为基线。
- **自动开 round 默认策略**：**自动 start 当前阶段对应的 round**；goal 启动/推进时由 Truss 创建或复用阶段 round，不需要用户手动 `truss twc round start`。
- **验收定义表达形式**：引用 workflow 的检查节点（确定性 builtin/插件检查节点）；agent 自述与仅口头验收不算通过。
- **阶段与 round**：一个 goal 的每个阶段固定为一个独立 round；失败轮次的 round 正常归档，并在 round/run 状态中记录失败原因，供后续阶段和审计查看。
- **内嵌 workflow 快照校验**：要求通过 `project check` 等价校验（project/workflow schema 与 DAG 合法性）；A 的子 workflow 嵌套深度上限为 **1 层**，禁止环。
- **B 的 agent runner 范围/成本与凭证配置**：留到 v3 再定（当前只做 A）。

- **无进展判定阈值**：**连续 2 次** Stop gate 未检测到项目 digest 变化或检查结果未改善，即判定 blocked/needs-human（不必耗尽 3 次重试）。
- **额外时间预算默认值**：**默认 4 小时**；goal 从开始到预算耗尽最多 4 小时，可配置覆盖；token/成本预算同样可配置。

## 实施进度（2026-12-21，切片 1 初版）

- 新增 `internal/app/goal.go`：GoalState/GoalStage/GoalBudget 模型；`goals/<goalId>.json` 原子落盘（<dataDir>/projects/<id>/goals/）；单项目单 active goal；默认预算 maxRounds=15 / maxRetriesPerRound=3 / timeBudgetMinutes=240。
- stage 支持引用 workflow（读取/解析并记录 sha256，可校验输入 sha）或内嵌 workflow 快照（先 project check 等价校验，再 ParseWorkflowDAG；A 深度限制留给 stage 引用嵌套的后续实现）；acceptanceNodes 默认取 builtin 节点。
- 新增 Host service：start/status/context/next/check/abort/finish 的 app API 与 `POST /v1/project/goal/{action}`（复用 project-token-only + AuthorizeProjectRun 鉴权）。
- 新增 CLI `truss goal start -file <goal.json>|status|context|next|check|finish|abort`（hostHTTP + project token ensure）。
- 新增 TestGoalStateStartStatusContextAbort 覆盖 start/status/context/abort、持久化、单 active goal 拒绝与默认预算。
- 待下次切片：MCP goal tools；模板化 dev/cr/test stages；自动 start 阶段 round；check 真正执行确定性验收节点并写证据；hook Stop gate/预算/进展 digest；嵌套 depth<=1 校验与引用 sha 迁移拒绝；更多回归。

## 实施进度补充（0084 slice 1：MCP goal tools）

- 新增只读 MCP 工具 `goal_status`、`goal_context`（Host `/v1/project/goal/{status,context}` 客户端，路径经 resolveMCPProjectDir）。
- 新增写 MCP 工具 `goal_action`（start/status/context/next/check/finish/abort，payload map + dir 自动 Abs），受 `-allow-write` 约束。
- 更新 MCP tool count 断言：read-only 12 / allow-write 25。
- 验证：go test ./... 459 pass；go vet 通过；构建 13,279,744 B（v2.5.7-alpha）。
- 仍待：goal action 结果结构化测试、Hook Stop gate、自动 stage round/模板（下一轮）。

## 实施进度补充（0084 slice 2：自动 start 阶段 round）

- GoalStage 增加 roundId/roundFencing/roundNode 与可选起始 node；GoalStageSpec 可显式 node，缺省取 workflow 的第一个节点并校验存在。
- goal start 在写入 Goal 之前用 twc/round.StartWithWorkflow(pc.Root, workflow, node) 自动开始第一阶段 round，记录 RoundID/Fencing/Attempts=1；失败则 goal start 失败。
- goal context 返回 roundId/roundFencing/roundNode，供 hook/agent 衔接。
- goal_test 更新：断言 start 后阶段已有 roundId、fencing、node=check。
- 验证：go test ./... 459 pass；go vet 通过；构建 13,283,328 B（v2.5.7-alpha）。
- 仍未完成：阶段验收真正执行与自动推进/归档、hook Stop gate、模板化 dev/cr/test、嵌套 depth 校验、MCP/端到端回归。

## 实施进度补充（0084 slice 3：Hook Goal 上下文 + 基础 Stop gate）

- hook 读取 dataDir/projects/<id>/goals/*.json 的 running goal，SessionStart/UserPromptSubmit 注入 goal id/stage/instructions/预算用量。
- PreToolUse 在 goal 存在且 active round 与当前 stage.roundId 不一致时阻断。
- Stop/SubagentStop 基础 gate：running goal 在预算内 → block 提示尚未验收通过并运行 truss run / truss goal check；TotalRounds>=MaxRounds、NoProgress>=2 或 DeadlineAt 过期 → allow 并输出预算耗尽/连续无进展原因。
- 新增 TestHookGoalContextAndStopGate（上下文注入、未完成 block、耗尽 allow）。
- 尚未：check 真正执行验收并推进 stage、自动 finish/start round、stop_hook_active 防递归、真正 digest 进展检测。
- 验证：go test ./... 460 pass（378 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,288,960 B（v2.5.7-alpha）。

## 实施进度补充（0084 slice 2：goal check 真正执行验收并推进）

- `goal check` 在释放 ActMu 后以 forced runId + stage 的 RoundCredentials 调 runProjectWorkflow 执行引用 workflow（inline 暂不支持），随后重新加锁更新 goal。
- run 成功：stage=succeeded、Evidence=runId、finish 当前 round；若有下一阶段，校验其 workflow sha256 与锁定值一致后自动 StartWithWorkflow 下一阶段 round，CurrentStage++、TotalRounds++、Attempts=1；无下一阶段则 goal=done。
- run 失败/无记录：stage.Attempts++、LastError、NoProgress++；attempts 超过 MaxRetriesPerRound+1、NoProgress>=2 或 TotalRounds>=MaxRounds → goal=blocked + FinishReason。
- 新增 TestGoalCheckRunsAcceptanceAndCompletes：start→check 执行 builtin project-check→stage succeeded+evidence→goal done。
- 验证：go test ./... 461 pass（379 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,298,688 B（v2.5.7-alpha）。
- 仍未：inline workflow check、模板 dev/cr/test、stop_hook_active/真实 digest、Hook 自动调用 goal check、嵌套 depth<=1、更多端到端回归。

## 实施进度补充（0084 slice 3：Stop gate 自动调用 goal check）

- hookEvent 增加 `stop_hook_active`；为 true 时 Stop 直接 allow 并提示人工查看，避免无限循环。
- running goal 预算内 Stop 会调用 Host `/v1/project/goal/check`（hostHTTP + project token），按返回 goal 状态决定：
  - done → allow + 全部阶段通过摘要；
  - blocked/failed/aborted → allow + 人工查看；
  - running → block + 当前 stage/轮次/LastError/下一步 instructions；
  - check 失败 → block + 错误。
- 新增 TestHookStopCallsGoalCheckAndAllowsDone（fake host /v1/project/goal/check 返回 done → allow）；更新基础 gate 测试断言。
- 验证：go test ./... 462 pass（380 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,302,784 B（v2.5.7-alpha）。
- 仍待：真实 digest 无进展（当前 noProgress 仅失败累计）、模板 dev/cr/test、嵌套 depth 校验、inline check、端到端真实案例。

## 实施进度补充（0084 slice 3：真实项目 digest 无进展检测）

- GoalState 新增 progressDigest（排除 .truss/.git/runs/shared 的项目树 sha256）；goal start 记录初始 digest。
- goal check 失败（run 失败或无记录）时：比较操作前后 digest；无变化才 NoProgress++，有变化重置 0 并更新 digest；成功重置 0 并更新 digest。
- 新增 TestGoalProjectDigestChangesAndExcludesTruss。
- 验证：go test ./... 463 pass（381 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,306,368 B（v2.5.7-alpha）。
- 仍待：模板 dev/cr/test、嵌套 depth<=1、inline check、完整端到端、hook 自动拉起 goal plan 等。

## 实施进度补充（0084 slice 2：内置 dev/test/cr goal 模板）

- goal start payload 支持 `template`（dev/test/cr）和可选 workflow override；无 stages 时生成单阶段模板：
  - dev：workflow default，instructions 实现变更并 truss goal check；
  - test：workflow default，instructions 补齐/运行测试并 goal check；
  - cr：workflow cr（可 override），instructions 确定性检查+清单自查，允许宿主子 agent 参与独立复验；
- 未知 template 报错；模板阶段仍走同一 snapshot 校验与自动 round。
- 新增 TestGoalTemplateDevStage（template=dev → stage dev/default + auto roundId）。
- 验证：go test ./... 464 pass（382 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,308,928 B（v2.5.7-alpha）。
- 仍待：多阶段 dev→cr/test 组合模板、嵌套 depth<=1、inline check、完整 e2e/验收。

## 实施进度补充（0084 slice 2：inline builtin workflow check 基础）

- projectGoalCheck 在 stage.WorkflowID==inline 时不再直接报未实现：解析内嵌 RawMessage 的 WorkflowDAG，读取/解析项目 spec，调用 runBuiltinOnlyWorkflow（forced runId + RoundCredentials context）执行内置节点；插件节点不在该路径支持范围。
- 限制：inline stage 的自动 round start 仍依赖 round.StartWithWorkflow 项目 workflow id，尚不能为纯 inline 自动建 round；因此该路径目前只是后续 inline 支持的运行基础，未宣称 inline goal 可用。
- 验证：go test ./... 464 pass（382 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,310,464 B（v2.5.7-alpha）。

## 实施进度补充（0084 多阶段/失败回归）

- 新增 TestGoalCheckAdvancesAcrossTwoStageRounds：dev→test 两阶段，stage1 check 通过自动 finish stage1 round、start stage2 独立 round（RoundID 不同、TotalRounds=2），stage2 check 后 goal=done。
- 新增 TestGoalCheckFailureNoProgressBlocks：未知 builtin 使 run 失败；连续两次项目 digest 不变 → NoProgress=2、goal=blocked、LastError 记录。
- 验证：go test ./... 466 pass（384 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,310,464 B（v2.5.7-alpha）。

## 实施进度补充（0084 slice 2：逗号分隔多阶段模板）

- goal start 的 template 支持逗号分隔（如 "dev,test" 或 "dev,cr,test"），逐个生成 stage，重名报错；workflow override 仍可覆盖。
- 新增 TestGoalTemplateMultipleStages（dev,test → 两个 stage，第一 round 自动启动）。
- 验证：go test ./... 467 pass（385 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,310,976 B（v2.5.7-alpha）。

## 实施验证（0084 真实 e2e，2026-12-22）

- 在 .cache/goal-e2e-case 用真实 bin/truss.exe 跑通：quickstart demo → serve -daemon（127.0.0.1:51837）→ goal start -file（template=dev）→ 自动 stage round（20261221T160220-4bc427b6, fencing=1, node=project-check）→ hook --host claude-code --event stop → hook 调 goal check 执行 default workflow → run 20261221-160220-e680 succeeded → stage succeeded/evidence=[runId] → round finish → goal status=done（finishReason=all stages accepted, totalRounds=1）。
- 验证 goal 文件落盘 <dataDir>/projects/8f59bc8f3a927d0c/goals/20261221-160220-0a0c18a7.json，run.json 存在、evidence 可查；Stop allow 后 Claude adapter 输出 {} exit 0。
- 同时修复 `truss goal start -file` 接受 UTF-8 BOM（Windows PowerShell 写文件常见）。
- 该案例覆盖 goal→auto round→确定性检查→done；尚未覆盖“修改→失败→修复→block/再次验收”的完整失败重试真实案例（已由 app 回归测试覆盖逻辑）。

## 实施验证（0084 真实 失败→修复→通过 e2e，2026-12-22）

- .cache/goal-e2e-fail：quickstart demo→serve daemon(127.0.0.1:64140)→goal start template=dev（goal 20261221-160311-3ea8de3a、round 20261221T160311-2f67b8f5）→ 将 project.json acceptance 置空破坏验收 → hook Stop 自动 goal check：project check P-006 失败，HTTP 409/block 输出 decision block+reason；goal 保留 running，attempts=2、lastError 记录，runIds 含失败 run 20261221-160311-3d4f；NoProgress=0（因项目内容变化，digest 判定有工作）。
- 恢复 project.json → 第二次 hook Stop 自动 goal check：run 20261221-160311-0f32 succeeded → evidence 记录 → round finish → goal done（totalRounds=1, attempts=2, finishReason=all stages accepted），hook allow 输出 {}。
- 该真实案例覆盖 修改→失败→hook block→修复→通过→done 的完整 A 循环；仅 NoProgress 连续无变化场景由 app 回归测试覆盖。
- 注意：.cache 位于仓库外部 workspace 搜索范围，quickstart 再次登记 demo；已恢复 truss.workspace/workspace.json，不计入产品改动。

## 实施修复（0084 Goal check 失败应返回状态而非 HTTP 409）

- 问题（e2e 暴露）：run 在写记录前被 project check 拒绝时 projectGoalCheck 返回 error；虽然 LastError/Attempts 已落盘，Hook 只显示 "goal check HTTP 409: ..."，无法给出结构化的阶段失败摘要。
- 修复：projectGoalCheck 对已落盘的验收失败返回 active goal state,nil；HTTP 200 + result，Hook 正常读取 stage.LastError 并 block 输出失败摘要+下一步；CLI goal check 也显示状态而非退出 1。
- 重新真实 e2e：.cache/goal-e2e-fail2 第一次 Stop → {"decision":"block","reason":"goal ... 的阶段 dev 尚未通过验收（轮次 1/15）。失败摘要：project check 失败: P-006 ... 下一步：..."}；恢复 project.json 后第二次 Stop → {} 且 goal done。workspace.json 已恢复。
- 验证：go test ./... 467 pass；go vet 通过；构建 13,310,976 B。

## 实施进度补充（0084 sha 快照迁移拒绝）

- projectGoalCheck 在执行引用 workflow 前重新读取文件并对比 stage.WorkflowSHA256；不一致或读取失败 → stage.LastError、goal.Status=blocked、FinishReason=workflow snapshot changed，不创建 run。
- 新增 TestGoalCheckRejectsChangedWorkflowSnapshot：start 后修改 default workflow → check 返回 blocked + sha256 提示 + RunIDs 为空。
- 验证：go test ./... 468 pass（386 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,312,000 B。

## 实施进度补充（0084 HTTP goal 路由契约测试）

- 新增 TestProjectGoalRouteRequiresProjectTokenAndDispatchesAction：admin token 对 /v1/project/goal/status 403；project token 200 且 action=status、dir=/p 正确传给 goalAction。
- 注：测试直接调用共享 handleProjectRound（goal 路由同 handler），路由表注册已由 build/集成运行覆盖。
- 验证：go test ./... 469 pass（387 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,312,000 B。

## 第十五轮 CR 修复（CR-323～CR-332）

- CR-323/324：goal 所有 round start/finish 走 roundStartLocked/roundFinishLocked（活动 run/pending 准入、mirror、activity 发布）；abort/finish/blocked 清理当前 stage round；补 active run 拒绝/activity/abort→新 goal 测试。
- CR-325：验收节点必须全部在 run.Result.Steps 中 status=ok；onFailure:skip 不再推进；补测试。
- CR-326：inline stage 在 goal start 明确拒绝，删除 inline 绕过路径。
- CR-327：下一阶段不可用/sha 不一致/start 失败直接 blocked。
- CR-328：projectContext.GoalMu 串行化 goal actions（含长 check 与 abort/finish）。
- CR-329：宿主不可达/HTTP 错误时 Stop 改 allow + 指引，不再假称验收失败。
- CR-330：TotalRounds=已消费尝试配额（start 预留1，retry 消耗1，超 MaxRounds precheck blocked）；Attempts=当前阶段尝试数（初始1，失败+1，>MaxRetriesPerRound+1 blocked）；补 maxRounds=1 边界测试。
- CR-332：goal 写失败回滚 round；删除 check 死分支；context 越界保护。CR-331 P3 backlog。
- 基线：go test ./... 472 pass（390 顶层+82 子测试，3 环境 skip）；go vet 通过；构建 13,323,776 B。

## CR-333 补修（MaxRounds 成功推进边界）

- 成功推进 next stage 前检查 active.TotalRounds >= MaxRounds：满则 blocked + FinishReason=goal 总轮次预算耗尽，不 roundStartLocked 下一阶段；最后阶段恰好用满仍正常 done。
- 测试：TestGoalMaxRoundsBlocksSuccessfulStageAdvance、TestGoalMaxRoundsExactLastStageCanCompleteDone。
- 基线：go test ./... 474 pass；go vet 通过；构建 13,324,288 B。

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
