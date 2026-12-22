# 0086 DSH Hook Bridge 接入与安装命令修正

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0086",
  "title": "DSH Hook Bridge 接入与安装命令修正",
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

`truss hook install` 最初只生成 `.claude/settings.json`，并默认 Claude Code 会加载它。但在当前 DeepSeek Harness (DSH) Desktop 会话里，这份文件不会被直接读取，因此虽然 hook 命令、测试与配置都在，实际编辑并没有被 Truss 的 round 检查点拦住。DSH 官方确实提供 `@deepseek-ai/dsh-hooks-claude-code` 桥接包，但 Desktop profile 默认不包含这两个实验依赖，需要显式安装并挂载 bridge。

## 备选方案

A：让每个 DSH 会话自行遵守 AGENTS.md 的命令约定。成本低，但没有强制力，也无法在 PreToolUse/Stop 上自动注入 round 约束。

B：通过 DSH 官方 `dsh-hooks-claude-code` + `dsh-hook-protocol` 实验桥，用本地 bundle 插入配置并读取项目 `.claude/settings.json`。需要处理 profile 依赖安装、工具名小写 matcher、Windows PowerShell 命令 quoting。

C：写一个 DSH 原生插件直接监听 tools/pre-execute。可控但要把 Claude Code hook 的字段、退出码、上下文注入全部重写，超出当前模板与使用流程优化范围。

## 决策

选择 B。使用 plugin_manager 将两个 0.3.0-rc.4 桥接包装入 profile 的本地 bundle `@local/dsh-truss-claude-hooks`（当前实际 bundle 在 `.cache/dsh-truss-claude-hooks-bundle`），通过 `cordis.patch.yml` 插入 `hooks-claude-code-truss` 行，配置 `configPath` 指向项目 `.claude/settings.json`、`projectDir` 指向仓库根。确认 `include:hooks-claude-code-truss` 为 `fiberPhase=active`。

DSH 工具名是小写 `write` / `edit` / `apply_patch`，所以 hook matcher 同时加入这些名字；将 `truss hook install` 生成的命令改为无空白路径不加引号（Windows bridge 用 PowerShell，`"exe" hook ...` 会被解析成非法 token），并在重装时更新已有命令。bridge 在加载时读配置，改配置后要重载插件才能生效。首次用真实 DSH 编辑验证：没有活动 round 时 `apply_patch` 被 `truss hook --host claude-code` 明确拒绝，说明 bridge→hook→round 链路生效；随后用真实 `truss run -workflow cr .` 验证 project-check/cr-render/cr-check/cr-format/doc-sync 通过。

## 后果

- 当前 Desktop profile 依赖本地 `.cache` bundle 路径；清理 `.cache` 前需把 bundle 移到稳定位置并重新链接，否则 hook bridge 会失活。
- DSH hook bridge 是实验包，配置为 process-level、启动时读取；改 `.claude/settings.json` 后需重载 bridge。
- `truss hook install` 仅写 Claude Code 兼容配置，不自动安装 DSH bridge；DSH 用户需按 `docs/agent-hooks.md` 的 DSH 小节安装桥接包。
- 无活动 round 时编辑会被 DSH bridge 拒绝；开 round 后放行。这符合 TWC 的 round 治理约定，但需要使用者养成先 start round 的习惯。
