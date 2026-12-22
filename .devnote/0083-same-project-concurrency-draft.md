# 0083 · 同项目并发 run/round（v2+ 草案）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0083",
  "title": "同项目并发 run/round（v2+ 草案）",
  "date": "2026-12-21",
  "status": "draft",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-21
- 状态：草案 / 可行性评估（**不实施**；当前 v2 收口与 0082 切片仍保持“单项目单 run/round + 跨项目并发”）
- 关联：0082（Host/ProjectContext/RuntimeStack 重整）、0081（多项目并发）

## 背景与当前边界

v2 的并发模型刻意保持简单：

- **隔离单位 = 项目根目录（`truss.project/` 所在目录）**；
- 同一项目目录内：一个活动 run、一个活动 round，两者互斥（唯一例外是在 active round 内发起并携带匹配 `roundId+fencing` 的 run），项目级 `RunMu` 串行；
- 不同项目目录：各自 `ProjectContext` / `RuntimeStack` / token，可并行（M35 已实现）；
- 需要同一仓库并发时，当前可行做法是 `git worktree` / 克隆到不同目录 → 在宿主看来是两个不同项目根 → 天然并行，`round`/run/审批互不共享。

用户期望的最终形态是：“多个 run/agent 在没有共同要操作的文件时允许同项目并发。” 本稿评估这件事放到 v2+ 是否值得做、以什么形态做；**本次不做实现**。

## 备选方案

### 方案 A：worktree/目录隔离（推荐先做）

- 同仓库并发 run 必须使用独立 worktree/目录：每个并发任务一个 `git worktree add`，各自拥有独立的 `truss.project/`、runs、round、token、ProjectContext；
- 完成后通过正常 git 合并/CR 汇总；宿主不需要知道两个 worktree 属于同一仓库；
- 不需要写租约、不需要多 active round、不需要改插件 SDK/能力上下文；
- 代价：磁盘/目录管理、合并冲突由 git 承担、项目身份按路径（已有行为）；需要时可加一个薄辅助命令（如 `truss worktree`）而不是改运行时。

所需改动：几乎为零（现有跨项目并发已覆盖）；仅需文档/示例/可选辅助命令。

### 方案 B：同目录并发 run + 写范围租约（重）

让多个 run 共享同一项目根目录，仅在写范围不重叠时并发：

- 引入 `RunContext`（runId + run 级 token/能力上下文），插件每次能力请求可解析到 run（可能涉及 SDK/协议/所有入口）；
- 每个 run/round 声明可写路径范围，`ProjectContext` 维护租约表，冲突时排队/拒绝；
- Round 从“项目唯一 active”改为按会话/run 作用域多 active，状态存储从单文件改为 per-round 文件 + 索引；
- 审批、runs、hook、MCP、REPL、daemon 均需感知 run 作用域；测试组合显著增加；
- 仍有无法靠路径覆盖的冲突（生成同一文件、外部工具写盘、插件访问 project 根），最终仍需要 worktree/合并兜底。

风险/成本明显高于 A，适合存在真实“多写者同目录”需求的阶段，而不是现在。

### 方案 C：保持现状（串行）

同目录单 run/round，跨项目/目录并发。最简单，也是当前 v2 收口的选择。

## 建议与触发条件

- **当前（v2/v2+ 初期）采用 C**：单项目单 run/round + 跨项目并发；需要同仓库并行时用 A（worktree，零运行时改动）。
- **v2+ 若出现真实需求**，先提供 A 的辅助命令/文档打磨（worktree 创建、示例、合并提示），而不是直接做 B。
- **只有当以下信号同时出现时才评估 B**：有真实用户在**同一目录**要求多个 agent/run 并行；确实无法用 worktree 解决（如共享未提交状态/大仓 worktree 成本）；且有工程能力维护 run 级 token、租约、round 多 active 及完整并发测试。
- 若将来做 B，建议顺序：RunContext/run 级 token → 异步 run 接口 → 多 active round（按会话） → 路径写租约 → 冲突压力测试；并提供“强制串行/强制 worktree”回退策略。

## 对 Round 的含义

- 方案 A/C 下 Round 保持现状：一项目根一 active round（lease/fencing/stateVersion），无需改动语义；
- 若未来走 B：Round 才需要升级为会话/run 作用域（每 session 或 (runId,node) 一个 active），与当前设计无关，不在本稿实施范围。

## 结论

**同项目并发 run/round 在技术上可做（方案 B），但对当前阶段复杂度不划算；v2+ 先以方案 A（worktree/目录隔离）满足并发诉求，当前保持方案 C（单项目单 run/round + 跨项目并发）。** 本稿作为未来评估入口，不进入 0082 本次五切片。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
