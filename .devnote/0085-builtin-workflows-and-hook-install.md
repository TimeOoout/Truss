# 0085 内置 devnote/cr 门禁与 Hook 安装

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0085",
  "title": "内置 devnote/cr 门禁与 Hook 安装",
  "date": "2026-12-22",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-22
- 状态：已定
- 对应里程碑：v2.5.8-alpha 模板与使用流程优化

## 背景

0084 的 Goal/Hook 目标循环已通过独立验收，但内置 devnote workflow 仍只有 project-check → agent 写 devnote → project-check，没有确定性的格式检查与索引编制；内置 cr workflow 只检查 README/RESULT 是否存在，没有统一的记录格式门禁。另外 `truss hook` 只有手动配置示例，没有可执行的安装入口，仓库自身也没有落盘 `.claude/settings.json`，因此开发轮次仍可能绕过 TWC round。

## 备选方案

A：只更新文档、让用户手写 Claude Code settings。优点是无代码变更；缺点是容易漏配，不能保证 PreToolUse round 绑定与 Stop gate 生效。

B：新增 builtin 检查与 `truss hook install`，确定性生成/合并 `.claude/settings.json`。优点是可重复安装、可审计、可在单 exe 环境直接使用；缺点是增加设置合并与格式兼容的维护成本。

## 决策

选择 B。新增 builtin：`devnote-check`（格式）、`devnote-index`（据文件头重建索引）、`cr-format`（最新 CR 轮次 README/RESULT 存在与基础 Markdown 检查）。内置 devnote workflow 变为 project-check → write-devnote → devnote-check → devnote-index → project-check；内置 cr workflow 在 cr-fix 后追加 cr-format。`truss hook install` 合并写 `.claude/settings.json` 的 SessionStart/UserPromptSubmit/PreToolUse/PostToolUse/Stop/SubagentStop hooks，并默认指向当前可执行文件与数据目录。

格式兼容：已有 devnote（编号 <=0071）保留历史差异；编号 >=0072 必须有日期与状态元数据；>=0085 的新 devnote 必须包含背景/备选方案/决策/后果四节。版本随本轮更新为 v2.5.8-alpha。

## 后果

- 新增 devnote 必须按完整模板；旧 devnote 不批量改写，避免无意义的大规模文档 churn。
- 安装 hook 会修改项目 `.claude/settings.json`（合并而非覆盖，重复安装幂等）；不改变当前 DSH 会话行为，Claude Code 会话才会实际触发 hook。
- 后续新增 builtin 时应在 builtinTasks 与 workflow 资产/测试同步登记。

## 补充：DSH 自带 hook bridge（2026-12-22）

DSH 有官方实验桥 `@deepseek-ai/dsh-hooks-claude-code` / `@deepseek-ai/dsh-hook-protocol`（0.3.0-rc.4，Desktop 默认不随安装依赖携带）。要让 hook 对本 agent 生效，需在当前 profile 安装这两个包并插入配置了 `configPath` 的 bridge 行；本次已通过本地 bundle `@local/dsh-truss-claude-hooks` 安装并确认 `include:hooks-claude-code-truss` 为 active。DSH 工具名为小写 `write`/`edit`/`apply_patch`，因此 matcher 也包含它们；Windows bridge 以 PowerShell 执行命令，无空格路径不能带引号，`truss hook install` 已改为按需引用并会更新旧命令。
