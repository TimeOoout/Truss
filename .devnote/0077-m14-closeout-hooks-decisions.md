# 0077 · 收口到对外 release：M14 范围、agent hook 与 workflow decision

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0077",
  "title": "收口到对外 release：M14 范围、agent hook 与 workflow decision",
  "date": "2026-12-20",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-20
- 状态：已定（部分落地：workflow decision 字段与 truss hook 基础已落地；真实宿主 adapter 待接）
- 对应里程碑：M14 / M21

## 背景

v2.4.0-beta 已形成可用的项目治理、多插件运行时、多 workflow 与多会话检查点，但对外 release 前仍需解决两个真实使用问题：

1. agent 会话倾向于自己反复执行命令，绕过 Truss 的 workflow / round 协议；只靠 AGENTS.md 提示不可靠。
2. 长任务在工作流中途需要停下来问 agent 或人（例如选方案、确认高危步骤），当前 workflow 只有确定性 builtin / plugin 节点，无法暂停等待回答。

同时，M12/M13/M15 仍是大块新功能，继续铺开会拖延对外可用 release。

## 决策

- **M12（共享缓存）、M13（组件包）、M15（文件访问审计）推迟到 v2+**，不属于本次 release 阻塞项；保留在 ROADMAP 中，状态标为已推迟。
- **M14 是收口前最后一个里程碑**：完成 M14 后进入 feature freeze，只做 bug/docs/CI/release checklist，然后对外发布；不再在本周期新增功能范围。
- **M14 增加 agent hook**：Truss 提供宿主可调的 hook 入口（`truss hook`），会话开始/工具调用前读取项目、workflow、round 状态，向 agent 注入“先 context / round start / 用 truss run 执行”的指令，并在需要时阻止绕过 Truss 的编辑。hook 是宿主适配层，不把 Truss 变成会话编排器；没有 hook 的宿主仍可用 AGENTS.md + CLI/MCP。
- **workflow 增加 `decision` 节点字段**：
  ```json
  {"id": "choose", "decision": {"actor": "human", "prompt": "选哪个方案？", "options": ["A", "B"]}}
  ```
  `actor` 只能是 `agent` 或 `human`；decision 节点不能同时写 builtin/plugin/tool。执行到该节点时 run 进入等待（run record 暴露 pendingDecision），通过宿主 API/CLI 回答问题后继续，回答的 JSON 成为该节点输出供下游 `${choose.output}` 使用；`timeoutSeconds` 省略时不设自动超时。
- 实现顺序：workflow schema/校验与暂停回答 → agent hook → 文档/测试 → M14 完成并开始 release 收口。

## 备选方案

- **A. 继续只靠 AGENTS.md/提示词**：零实现成本，但无法阻止 agent 绕过，实际已在多个会话中出现；拒绝。
- **B. 让 Truss 自己开子 agent/托管 LLM**：能强约束，但把 Truss 拖进 agent 平台赛道，超出收口目标；拒绝。
- **C. 宿主 hook + 可暂停的 decision 节点（采用）**：保持 Truss 作为工具/状态层，宿主继续负责会话；增加通用 hook 入口与可恢复的等待点。
- **decision 做成 continuation 回调（外部插件进程）**：灵活但需要跨进程生命周期与重放；先用 run record + answer API 的暂停-回答模型，后续如需再扩展。

## 后果

- 对外 release 的范围收敛到 M14 + 现有能力；M12/M13/M15 不阻塞。
- 长任务可在 workflow 中间安全等待 agent/人回答，不再要求把所有判断塞进确定性节点。
- hook 属于 opt-in 宿主集成；不同宿主的协议适配放在客户端文档/适配脚本，不影响核心 runtime。
- 需要更新 workflow schema、docs/twc-schemas、run 状态/HTTP/CLI 与测试；M14 的验收以真实 agent 会话经过 hook 走通一条 workflow 为准。
