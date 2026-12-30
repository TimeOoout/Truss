# 0111 Hook 安装不再注册 UserPromptSubmit：会话级注入替代每 step 重复注入

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0111",
  "title": "Hook 安装不再注册 UserPromptSubmit：会话级注入替代每 step 重复注入",
  "date": "2026-12-30",
  "status": "accepted",
  "milestones": [],
  "roundId": "20261230T094850-d23fd574",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

`truss hook install` 原来为 Claude Code 与 DSH 都写入六类事件：`SessionStart`、`UserPromptSubmit`、`PreToolUse`、`PostToolUse`、`Stop`、`SubagentStop`。DSH 的 `@deepseek-ai/dsh-hooks-claude-code` 桥把 `UserPromptSubmit` 接在 `agent/pre-step` 上：只要该 step 有消息就执行一次。`hookDecision` 对该事件无条件渲染注入文本，于是同一段静态说明在每个 LLM step 都追加一次。

会话日志统计（安装后 149 个用户轮次）：`UserPromptSubmit` 调用 763 次，注入 765 段（另 2 段为 SessionStart）；平均每轮 5.13 次，中位数 3，P90 13，最高单轮 52 次；单段中位数 314 字符。注入追加在上下文末尾、不破坏前缀缓存，但重复内容仍消耗上下文，并可能让 compaction 更早发生。

## 备选方案

- **Truss 侧按 session 做内容 hash 去重，加 TTL**：能保留会话中途的 round/goal 动态提示，但需要每 session 状态文件、TTL 与压缩后补注入策略，边界更多。
- **只缩短注入文本**：能降 token，但请求次数不变，仍每 step 注入。
- **只改 DSH**：Claude Code 与 DSH 行为不一致，维护两套事件表。
- **采用**：两个宿主都不再安装 `UserPromptSubmit`；静态说明由 `SessionStart` 与 AGENTS.md 覆盖，写保护仍由 `PreToolUse`/`Stop` 保证。

## 决策

1. `installHookSettings` 的 specs 去掉 `UserPromptSubmit`，两个宿主统一只安装 5 类事件：`SessionStart`、`PreToolUse`、`PostToolUse`、`Stop`、`SubagentStop`。
2. 新增 `pruneTrussHookEvent`：安装时从既有 settings 的 `UserPromptSubmit` 中移除命令含 `hook --host claude-code` 的 Truss 条目；用户自定义 hook 保留；空 group/event 删除。
3. 运行时不变：`hook.go` 仍接受 `user-prompt-submit` 并在 `--host claude-code` 下输出 `additionalContext`，供自定义宿主或手工配置使用；`hookconfig` 默认模板不变。
4. 测试：Claude Code 与 DSH 安装测试改为期望 5 类事件并断言不含 `UserPromptSubmit`；新增 `TestInstallHooksPrunesLegacyTrussUserPromptSubmit` 覆盖两个宿主的旧条目清理、自定义 hook 保留与幂等。
5. 文档：`docs/agent-hooks.md` 说明五类事件、原因、旧条目清理与重载要求；`docs/quickstart.md` 的 goal hook 说明改为仅 SessionStart 注入。
6. 不升版本：本次是 hook 安装行为修复，保持 `v2.7.9-alpha`，随下一次发版。

## 后果

- 主会话：新建/恢复时各注入一次（子代理创建时各一次），每条用户消息、每个 LLM step 不再注入。
- 会话中途另一个会话开始写、自己 round 状态或 goal 阶段变化，不再通过每轮提示告知；但编辑仍被 `PreToolUse` 拒绝并附带说明，round 未收口仍被 `Stop` 拦停。
- 升级：重新运行 `truss hook install --host dsh` / `--host claude-code`；DSH bridge 启动时读取 settings，需要重载/重启 DSH 才生效；Claude Code 需重新加载 settings。
- 验证：`truss run -workflow default .` run `20261230-095003-cf3a` 通过（含 `go test ./...`，版本 `v2.7.9-alpha`）；生成配置事件数为 5、不含 `UserPromptSubmit`。
