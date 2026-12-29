# Agent hooks 与 workflow decision（M14 收口）

Truss 不托管会话，但可以给 agent 宿主提供 **opt-in hook**，让会话先走 Truss 的 workflow / round 协议，而不是一直手工重跑检查命令。`truss hook` 读取规范化 JSON 事件并输出 JSON；还没有接 hook 的宿主仍可按 `AGENTS.md` 使用 CLI/MCP。

## Hook 做什么、不做什么

- 宿主（Claude Code / DSH 等）在会话事件发生时**执行配置里的 hook 命令**，把事件 JSON 从 stdin 传入，再读取命令 stdout 的 JSON 决定 allow / block 或注入提示词。`truss hook` 只是这个命令的实现：它读取当前项目的 round、规则与模板，输出决定或上下文。
- `truss hook` 本身**不会启动插件、执行项目源码或修改项目文件**；编辑放行/拒绝由宿主根据它的输出执行。
- 需要“每个项目用自己版本的 Truss 来处理 hook”时，仍由宿主的配置决定执行哪个 `truss.exe`。每项目独立配置 + dispatcher 是已记录、**尚未实现**的设计（devnote 0105）；当前行为见下面 DSH 一节。

## truss hook

```bash
# 会话开始：注入当前项目 workflow 与 Truss 工作约定
truss hook --event session-start --dir .

# 工具调用前：编辑类工具要求存在未过期的 activity round
truss hook --event pre-tool --dir . --tool Edit

# 或从 stdin 读事件 JSON
echo '{"event":"session-start","dir":"."}' | truss hook
```

输出形如：

```json
{"decision":"allow","event":"session-start","context":"[Truss hook] ..."}
{"decision":"block","event":"pre-tool","message":"编辑前先走 Truss 检查点..."}
```

- `session-start` / `userpromptsubmit`：列出项目 `workflows/<id>.json`；明确**纯问答/只读不需要 round**，准备修改项目文件时才 `truss twc context` + `truss twc round start --access write`，再用 `truss run -workflow <id> .`。若存在其他 session 的 active write round，只注入“文件可能正在变化、只读可继续、等 finish/lease 过期再写”的提示，不阻止只读；自己的 round 会附上 round 信息。
- `pre-tool`：`Write` / `Edit` / `MultiEdit` / `NotebookEdit` / `apply_patch` 等编辑类工具若没有活动且未过期的 **write** round，返回 `decision:"block"` 并以退出码 2 结束；其他 session 的 active write round 会带 owner/session/round/lease 信息拒绝编辑；只读工具和不在项目中的路径放行。
- `post-tool`：编辑后返回提醒消息，要求用 `truss run -workflow <id> .` 验证，不要手工重放已编排的检查步骤。

宿主适配器（例如 Claude Code / 自定义 CLI 包装）只需把宿主的会话事件映射到 `session-start` / `pre-tool` / `post-tool`，把 `decision:"block"` 当作拒绝编辑即可；Truss 本身不做会话编排。

事件规范化与 `--host` 约定（CR-376 / CR-377）：

- `--event` 与 stdin 的 `event` / `hook_event_name` 同时接受短横线（`session-start`、`user-prompt-submit`、`pre-tool`、`post-tool`、`stop`、`subagent-stop`）与无横线 / CamelCase 拼写（`SessionStart`、`UserPromptSubmit`、`PreToolUse`、`PostToolUse`、`Stop`、`SubagentStop`）；`hookDecision` 与 Claude Code `hookOutput` 共用 `normalizeHookEvent`，所有上述拼写在 `--host claude-code` 下输出一致的 `hookSpecificOutput`（`session-start` / `user-prompt-submit` → `additionalContext`，`pre-tool` block → `permissionDecision:"deny"`，`post-tool` → `additionalContext`，`stop` / `subagent-stop` block → `{"decision":"block","reason":...}`）。
- `--tool <工具名>` 可在命令行直接指定工具（等价于 stdin 的 `tool` / `tool_name`），供 `--event pre-tool|post-tool` 判断受保护工具。
- 模板参数 `{{host}}` 取最终选定的宿主名：优先 `--host`，其次事件 JSON 的 `host`，再次由 stdin 带 `hook_event_name` 自动识别为 `claude-code`，仍未指定时统一为 `generic`；`{{hook_event}}` 为规范化后的短横线事件名（如 `pre-tool`）。

### Claude Code adapter

`--host claude-code`（或 stdin 带 `hook_event_name` 时自动识别）输出 Claude Code hooks 的 `hookSpecificOutput` 形状：`SessionStart` / `UserPromptSubmit` 注入 `additionalContext`，`PreToolUse` 编辑类工具在无活动 round 时返回 `permissionDecision:"deny"`，`PostToolUse` 返回提醒 context。示例 `.claude/settings.json`（命令路径按本机 `truss` 可执行文件调整）：

```json
{
  "hooks": {
    "SessionStart": [
      {"hooks": [{"type": "command", "command": "E:/path/to/truss.exe hook --host claude-code"}]}
    ],
    "PreToolUse": [
      {"matcher": "Write|Edit|MultiEdit|NotebookEdit", "hooks": [{"type": "command", "command": "E:/path/to/truss.exe hook --host claude-code"}]}
    ],
    "PostToolUse": [
      {"matcher": "Write|Edit|MultiEdit|NotebookEdit", "hooks": [{"type": "command", "command": "E:/path/to/truss.exe hook --host claude-code"}]}
    ]
  }
}
```

也可以让 CLI 生成/合并这份项目设置（保留已有设置和其他 hook，重复执行幂等；默认写当前可执行文件与数据目录）：

```bash
truss hook install --host claude-code -dir . [-exe /abs/path/truss] [-data /abs/path/.truss]
```

安装会写入 `SessionStart`、`UserPromptSubmit`、`PreToolUse`、`PostToolUse`、`Stop`、`SubagentStop` 六类事件；这是 Claude Code 的项目级配置路径，只有在宿主实际加载 `.claude/settings.json` 后 hook 才会自动触发。

Claude Code 会把 hook 的 stdin JSON 原样传给命令；Truss 读取其中的 `cwd`、`hook_event_name`、`tool_name`。DSH 的全局配置还会用 `session_id` 做 round owner 校验（见下）。`--event` 显式事件仍可用于自定义包装脚本。

### DeepSeek Harness（DSH）全局安装与多会话路由

DSH 不直接读 `.claude/settings.json`；它需要官方实验包 `@deepseek-ai/dsh-hooks-claude-code`（+ peer `@deepseek-ai/dsh-hook-protocol`）作为 bridge。DSH Desktop 默认不带这两个包。

DSH bridge 的配置是**进程级**的：启动时只读取一次，并在整个 DSH profile 的所有会话中生效；因此不能在每个项目里各装一份，否则最后安装的项目会覆盖前一个。DSH 的 hook payload 同时带 `session_id` 和 `cwd`（该 session 的当前工作目录），所以安装一次全局 bridge，并在每次 hook 调用时按 payload 动态路由。

注意：DSH 全局 hook 的 `--data` 只绑定**一个** dataDir。一个 dataDir 可以由一个 Truss 宿主服务多个项目（单实例多项目）；但便携/嵌入式项目各自带 exe/dataDir 时，当前全局 hook 一次只能指向其中一个实例。详见下文“多项目与多实例（当前限制）”。

运行一次全局安装：

```bash
truss hook install --host dsh [-exe /abs/path/truss] [-data /abs/path/.truss] [-dsh-version <与 DSH 运行版本精确匹配，如 0.4.0-rc.1>]
```

它会：

- 把数据目录固定为**安装版 truss.exe 同级的 `.truss`**（默认按 `-exe` 所在目录计算；未显式传 `-exe` 时就是当前可执行文件）；`-data` 可显式改整个安装实例的共享 dataDir，但它不再是某个项目的数据目录；
- 写 `<data>/dsh-hooks/truss-claude-settings.json`（六类事件，命令含 `--host claude-code --route-by-session --data <绝对 dataDir>`，不含任何项目路径；matcher 同时包含 DSH 的 `write` / `edit` / `apply_patch`）；
- 在 `<data>/dsh-hooks/truss-claude-hooks-bundle/` 生成稳定的本地 DSH bridge bundle（包名 `@local/dsh-truss-hooks-bundle`，行 id `truss-dsh-hooks`）：`package.json` 依赖精确锁定 `@deepseek-ai/dsh-hooks-claude-code` 与 `@deepseek-ai/dsh-hook-protocol`，`cordis.patch.yml` 的 `configPath` 指向全局 settings 且 **不设置 `projectDir`**（所以 bridge 使用每个 session 自己的 cwd）；版本默认从 `DSH_INSTALL_DIR/package.json` 读取，**DSH Desktop 的安装目录在 app.asar 内时可能读不到而回退 `0.3.0-rc.5`**，此时必须用 `-dsh-version` 改成与当前 DSH 精确匹配的版本（可从 `cordis_inspect` 的 `Runtime.getVersion` 或 DSH 版本确认）；
- 写全局安装提示 `<data>/dsh-hooks/truss-dsh-setup.md`；DSH 安装器不再写项目的 `.claude/settings.json` 或 `AGENTS.md`（`--host claude-code` 仍走项目级路径）。

把 `truss-dsh-setup.md` 的提示交给 DSH agent：它按提示核对 DSH 版本、只在 bundle 目录安装官方依赖，然后用 `plugin_manager install_bundle` 安装 bundle 绝对路径；没有 `plugin_manager` 工具时提示用户到 **Plugins → Add plugin** 选择该目录。Truss 不自动修改 DSH profile，也不静默安装插件；下载、安装脚本和 `install_bundle` 都要经过 DSH 的权限/审批。必须使用与 DSH 运行版本精确匹配的版本，不要用 npm 的 `latest` 标签。安装前请先卸载旧版只绑定单个项目的 `@local/dsh-truss-hooks-bundle` / 旧 `@local/dsh-truss-claude-hooks` 残留。若 bundle 激活失败并报找不到 `@deepseek-ai/schemastery` 等依赖，确认已在 bundle 目录按 `package.json` 安装官方依赖（本机验证 `pnpm install --config.node-linker=hoisted` 可绕过 pnpm 隔离链接问题），再在 DSH 中重新启用 `truss-dsh-hooks`。

安装成功后对整个 DSH profile 生效，新项目不需要再次安装；bridge 在 DSH 进程启动时读取，若未生效可重载/重启 DSH。验证通过后可以删除 `truss-dsh-setup.md`。

### 多项目与多实例（当前限制）

- **单实例多项目**：一个 Truss exe + 一个 dataDir + 一个宿主，可以管理多个项目；DSH 全局 hook 的 `--data` 指向该 dataDir 即可，各项目的 round 按 `cwd` / `session_id` 区分。
- **便携/嵌入式多实例**：项目各自带 `truss.exe` 与 `.truss`（或不同项目固定不同版本）时，当前 DSH 全局 hook **一次只能指向其中一个实例**。切换实例要重新执行 `truss hook install --host dsh -exe <该实例 exe> -data <该实例 dataDir>`、在 DSH profile 中替换 bundle 并重载 DSH；切换前先收尾旧实例 dataDir 里的 active round，因为新 hook 看不到它们。
- **Claude Code 没有这个全局限制**：`truss hook install --host claude-code -dir .` 写项目级 `.claude/settings.json`，每个项目可以指向自己的 exe/dataDir。
- **每项目独立路由尚未实现**：全局 dispatcher + 每项目 `truss.project/hook.json`（`trussExe` 可选、`dataDir`）是 devnote 0105 记录的设计。它实现前不要把 DSH 全局 hook 当成能自动路由多个实例；也不要把项目配置写成“已经支持”。
- 无论哪种安装，hook 使用的 dataDir 都必须对宿主与 CLI 可写；遇到 `Access is denied` 时优先按数据目录/沙箱权限排查（Truss 会预检并尽量自保自有 dataDir，但低权限令牌可能无法自修 ACL），不要误判为项目损坏。

多会话路由规则：每条 hook 用 `cwd` 解析当前 Truss 项目，用 `session_id` 校验 active round 的 `ownerSessionId`。`truss twc round start --access write` 默认读取 DSH shell 注入的 `DSH_SESSION_ID` 并记录下来，也可用 `--session <id>` 显式指定；同 session 对同一 workflow/node 重复 start 会幂等返回现有 round id/fencing，不会开第二个；其它 session 有 active write round 时只读继续、编辑等待其 finish 或 lease 过期。`access` 默认 `write`；`read` round 独立存 `read_rounds.json`（不写 rounds.json/journal），可多个并发、不占写锁、不授权编辑、Stop 不要求 finish、30 分钟 lease 自动过期，SessionStart 仅提示存在只读会话而不报写冲突。没有 `truss.project` 的 cwd 直接放行；没有 `session_id` 的旧宿主 payload 维持原来“项目有 active round”的兼容语义；带 `session_id` 但 round 未绑定 owner 或属于其它 session 时拒绝编辑。当前同一项目仍只允许一个 active write round。

## workflow decision 节点

WorkflowDAG 节点新增可选 `decision` 字段，用于长任务中途让 agent 或人做决策：

```json
{
  "id": "choose-approach",
  "decision": {
    "actor": "human",
    "prompt": "选择发布方案：A 直接发布，B 先跑完整 E2E？",
    "options": ["A", "B"]
  }
}
```

- `actor` 必填：`agent` 或 `human`；`prompt` 必填；`options` 可省略（自由回答），给定时不能为空或重复；
- `decision` 节点与 `builtin` / `plugin`+`tool` 三选一（不能混用）；
- 执行到该节点时 run 暂停，`run.json` 的 `pendingDecision` 暴露 `{nodeId, actor, prompt, options, runId, runDir}`，状态为 `waiting`；
- 回答：`POST /v1/runs/{id}/answer`，body `{"node":"choose-approach","answer":"A"}`；或 CLI：

  ```bash
  truss twc answer -run <run-id> -node choose-approach -answer "A"
  ```

- 回答字符串以 JSON 字符串成为该节点输出，下游可用 `${choose-approach.output}`；继续后 run 回到 `running`；
- `timeoutSeconds` 省略时 decision 节点不设自动超时（等待人/agent）；显式设置则按超时失败；
- `decision` 节点需要宿主正在执行该 run（进程存活），回答文件写入 `runs/workflows/<run-id>/decision/<node>.answer.json`。

## 提示词模板配置（0101 Slice 4）

`truss hook` 的提示文本拆为 16 个模板 key（sessionStartIntro / sessionStartWorkflows / sessionStartOwnedRound / sessionStartOtherWriteRound / sessionStartReadRounds / sessionStartGoal / preToolNoRound / preToolOtherOwner / preToolGoalStageMismatch / postToolVerify / stopRoundOpen / stopGoalBlocked / stopGoalExhausted / stopGoalDone / stopGoalHalted / stopGoalHostError）。未配置时使用 `internal/services/hookconfig` 的内置默认模板，与 0101 前的提示文本等价；配置只替换提示文本，**不改变** allow/block 判定和退出码。

- 全局：`<dataDir>/hooks/config.json`；项目：`<projectRoot>/truss.project/hooks.json`。
- 文件 schema：`truss.hook-config/v1`，`prompts` 是允许 key → 字符串。占位符白名单与 0101 devnote 一致（`{{hook_event}}`、`{{project_name}}`、`{{workflow_ids}}`、`{{active_round_id}}`、`{{owner_session}}`、`{{goal_id}}`、`{{goal_stage}}` 等）；未知 key/占位符、单模板 >16 KiB、总 >64 KiB 拒绝保存。空字符串表示显式清空该段；删除 key 则恢复继承。
- 合并顺序 default < global < project（按 key）；每次 hook 事件重新读取配置，保存后下一次调用立即生效。手工破坏/非法的配置层会被忽略并回退到下层/默认模板，不崩溃；warning 在 `GET /v1/workbench/hooks` 返回。
- 工作台 Hooks 页可查看默认/全局/项目/最终生效模板、来源、参数、配置路径和 Claude Code/DSH 安装文件状态；编辑保存或重置覆盖使用工作台 cookie + Origin + X-Truss-CSRF；也可用 `PUT/DELETE /v1/workbench/hooks/{global|project}` 与 `GET /v1/workbench/hooks?project=<id>`（admin token 或工作台会话）。
