# 0098 Round 惰性启动、access 模式与活跃写提示

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0098",
  "title": "Round 惰性启动、access 模式与活跃写提示",
  "date": "2026-12-24",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-24
- 状态：write/惰性启动与 read round 独立存储首版已实现
- 相关：0095（DSH 多会话 hook 按 owner session 路由）、0083（同项目并发草案：worktree 隔离优先）、0096（插件 Web UI 的实例选择）

## 背景

当前 hook 的行为把所有项目会话都当成“要开工改代码的会话”：

- `SessionStart` / `UserPromptSubmit` 每次都提示 agent“先 `truss twc context`，再 `truss twc round start`”；
- `PreToolUse` 在编辑工具前要求存在属于当前 session 的 active round；
- `Stop` / `SubagentStop` 在存在属于当前 session 的 active round 时阻止停止，要求先 `round finish`；
- 项目同一时间只允许一个 active round。

因此在一个项目里只想对话、问问题或做只读排查时：

1. agent 会被 SessionStart 文案诱导去 `round start`，但项目已有另一个会话的 active round，于是 start 被拒；
2. 如果当前没有别的 round、agent 真的开了 round，纯聊天结束时又会被 Stop hook 拦住要求 finish；
3. 一个项目里同时开多个“只想聊聊/看看代码”的会话会互相干扰。

另外，“是否需要写文件”和“是否需要留下记录”是两件事：

- CR / 代码审查可能只读源码，但希望留下记录；
- CR 如果要写 `.codereview/` 结果或 ledger，又实际会写项目文件；
- 实现类任务既写文件又需要记录；
- 纯聊天既不写文件也不需要 round 记录。

单靠一个语义枚举（`kind: write|review|analysis...`）很难同时表达这两件事，也容易随着使用场景增加而枚举爆炸。

## 备选方案

A. 保持现状：所有项目会话都要求 round，项目单 active round。问题如上，纯聊天被误伤，放弃。

B. 只做惰性启动，不加任何 round 类型：纯聊天不建 round；要改文件时 hook 再要求 start write round。能解决大部分纯聊天问题，但以后若出现“并发的只读分析/审查 round”，无法区分它是否会占写锁，也无法避免 prompt 误报。

C. 增加通用语义枚举 `kind: write | review | analysis | ...` 并直接参与并发判断：语义边界模糊（CR 可能读也可能写报告），每种新工作形态都要改规则，放弃。

D. 惰性启动 + 最小 `access` 维度（采用）：
- `access: "write" | "read"`（默认 `write`）作为并发/权限位；
- 完整语义 `kind`（CR/review/analysis 等）和是否持久记录继续待定，不参与锁和权限判断。

## 决策

采用 D。

### 1. Round 惰性启动

- **纯聊天 / 只读问答 / 咨询**：不创建 round，也不受项目现有 active write round 的写入冲突阻塞；可以正常结束会话。
- **准备修改项目文件**：在第一次写文件前由 agent 执行 `truss twc context -workflow <id> -node <节点>` + `truss twc round start -workflow <id> -node <节点>`，进入 write round。
- **hook 调整**：
  - `SessionStart` / `UserPromptSubmit` 不再无条件提示“先 round start”，改为说明：
    - 纯问答/只读不需要 round；
    - 准备改文件时再 `twc context` + `round start`；
    - 如果项目已有 active write round，显示其状态与提示（见下节）。
  - `PreToolUse` 保留编辑工具拦截：无 write round 时提示按 workflow 启动；有 write round 但属于其他 session 时拒绝编辑并说明 owner/session/round。
  - `Stop` / `SubagentStop` 只对本会话拥有的 **write** round 要求 finish；纯聊天不创建 round，因此不会被停住。
  - Goal 的 stop 校验逻辑不变。
- `AGENTS.md` 默认模板同步写入上述规则，避免 agent 机械地在会话开头就 start。

### 2. 活跃 write round 的冲突与提示

区分当前项目状态和当前会话动作：

| 项目状态 | 当前会话动作 | 行为 |
|---|---|---|
| 无 active write round | 聊天/只读/准备写 | 正常；写前再 start |
| active write round 属于当前 session | 继续工作 | 正常；显示当前活动 round；Stop 需 finish |
| active write round 属于其他 session | 聊天/只读 | 允许；注入提示“有人正在写，文件可能变化” |
| active write round 属于其他 session | 尝试编辑/执行受保护写入 | block；提示等待该 round finish 或 lease 过期，不抢占、不自动开第二个 |
| 只有 active read round（未来） | 聊天/写/启动 write | 不占用写锁，不触发写冲突提示；write round 照常可开 |
| 只有 active read round（未来） | 只读会话 | 仅提示存在只读会话，不作为写冲突 |

提示可以由 hook 注入给 agent，由 agent 转述给用户，内容示例如下：

> 另一个会话正在修改这个项目（round <id>，owner session <id>，lease 到期 <time>），读取的文件可能正在变化；只读问答可继续，发现结果异常可等该 round finish 或 lease 过期后重试。

当前模型里所有 round 默认都是 write round，因此活跃写提示直接基于 active round；等 read round 实现后，再按 `access` 判断，避免把只读 round 当成写锁。

同一 session 再次 `round start` 的行为：

- 已有属于当前 session 的 active write round 时，不要创建第二个；返回/复用现有 round（可查 `round state`），实现上可让同 owner 的 `round start` 幂等返回现有 round id/fencing，避免 agent 重试报错。
- 属于其他 session 的 active write round 时继续拒绝，但错误信息写清 round id、owner、lease 到期时间、只读可继续/写入需等待。

### 3. `access` 字段与待定的 `kind`

最小并发/权限维度：

```text
access: "write" | "read"   # 默认 write；缺失时按 write 处理
```

- `write`：占用项目写锁；允许编辑；每项目最多一个 active；有 fencing/lease；Stop 要求 finish；可以运行读写 workflow。
- `read`（后续切片）：
  - 不占用项目写锁，允许多个并发，也不阻止 write round start；
  - 不授予编辑权限（PreToolUse 仍要求 write round）；
  - 不用于运行会写项目文件的 workflow；
  - Stop 不强制 finish，可超时/自动过期；
  - 存储上不塞进现有 `rounds.json` 的单 active 语义，可独立存放在 dataDir 的只读会话记录中（如 `read_rounds/<id>.json` 或在未持久化前仅存内存）；是否写 journal 另行决定。
- `kind`（CR / review / analysis / implement 等语义标签）继续待定，最多只作为说明性字段；不参与并发、锁、权限判断。
- “是否需要记录”与 `access` 分开考虑：CR 只读审查可以只读且有记录；CR 写报告则按 `access: write` 占写锁；当前先不冻结 tracked/journal 规则，等实际使用场景明确后再定。

### 4. 并发读取到未写完文件

Truss 不控制系统文件写入，也不承诺快照隔离：

- write round 修改文件时，并发的 read 会话可能读到中间状态；
- 这是文件系统/写方的责任；开发者应使用原子写入（临时文件 + rename）、锁或独立 worktree；
- 对普通用户，通过 agent 提示“有 write round 正在进行，读取结果可能变化”；不因此硬拦截只读会话；
- 若以后需要强隔离，再走 0083 的同项目 worktree 方案，不在本次实现。

## 后果

- 纯聊天、只读会话不再被 round 流程卡住，也不需要为聊天 finish round；
- 编辑仍受单 write round 约束，保持单写入者与 fencing 安全；
- 新增 `access` 概念后，hook、CLI/MCP/HTTP `round start`、state 查询、journal、AGENTS 模板、文档和测试都要同步；`read` 模式的存储与并发细节可在后续切片实现，但字段语义先冻结为 write/read；
- 潜在风险：如果 agent 不遵守惰性启动提示，直接报告“已完成修改”但实际没写文件，需靠现有检查/验收发现；惰性启动只减少误建 round，不替代真实检查；
- 待定项：`kind` 枚举、只读会话是否持久记录（tracked/journal）、CR 报告的写归属，等实际使用样本明确后再写后续 devnote。


## 实施记录（2026-12-24）

- 实现惰性 round 提示：SessionStart/UserPromptSubmit 明确纯问答/只读无需 round，准备写文件才 start；其它 session 有 active write round 时只提示“文件可能变化、只读可继续、等待 finish/lease”，PreToolUse 编辑仍按 owner/write 拒绝，Stop 只拦本会话 own write round。
- `Round`/`Journal`/`activity.json` 新增 `access`，默认/空值按 write；`twc round start --access write`（CLI/MCP/HTTP）透传；`read` 值已校验保留但当前明确拒绝创建（后续切片）。同 session 相同 workflow/node 的重复 start 幂等返回现有 round id/fencing，不增 fencing、不新建第二个；其它 owner 错误带 round id、owner、lease 和只读可继续提示。
- AGENTS.md 模板、quickstart、agent-hooks、CLI help 同步。新增 access_test 与 hook 冲突提示测试。

- 0098 后续实现：read round 独立存 `<data>/projects/<id>/read_rounds.json`（不写 rounds.json/journal、不增 stateVersion/fencingCounter）；可多个并发、可同时存在 write round、不占写锁、不授权编辑、Stop 不要求 finish、30 分钟租约自动过期；同 owner 相同 workflow/node start 幂等返回现有 read round。`round state` 返回 `readRounds`；SessionStart 只提示存在 active read round，不作为写冲突；PreToolUse 编辑仍须 write round。CLI/MCP/help/docs 同步。
