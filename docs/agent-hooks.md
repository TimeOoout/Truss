# Agent hooks 与 workflow decision（M14 收口）

> 对应版本：v2.7.11-alpha（最后核对 2027-01-02）

Truss 不托管会话，但可以给 agent 宿主提供 **opt-in hook**，让会话先走 Truss 的 workflow / round 协议，而不是一直手工重跑检查命令。`truss hook` 读取规范化 JSON 事件并输出 JSON；还没有接 hook 的宿主仍可按 `AGENTS.md` 使用 CLI/MCP。

## Hook 做什么、不做什么

- 宿主（Claude Code / DSH 等）在会话事件发生时**执行配置里的 hook 命令或加载 Truss hook 插件**，把事件 JSON 从 stdin 传入，再读取命令 stdout 的 JSON 决定 allow / block 或注入提示词。`truss hook` 只是这个命令的实现：它读取当前项目的 round、规则与模板，输出决定或上下文。
- `truss hook` 本身**不会启动插件、执行项目源码或修改项目文件**；编辑放行/拒绝由宿主根据它的输出执行。
- 需要“每个项目用自己版本的 Truss 来处理 hook / MCP”时，DSH 的原生 hook 插件会把事件交给全局 dispatcher，按实例注册表或项目覆盖配置转发给对应的 `truss.exe` 与 dataDir；MCP 也会按 Agent 会话挂载对应实例（devnote 0105 / 0108 / 0115）。行为见下面 DSH 一节。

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

- `session-start`（以及运行时仍支持、但安装器默认不注册的 `user-prompt-submit`）：列出项目 `workflows/<id>.json`；明确**纯问答/只读不需要 round**，准备修改项目文件时才 `truss twc context` + `truss twc round start --access write`，再用 `truss run -workflow <id> .`。若存在其他 session 的 active write round，只注入“文件可能正在变化、只读可继续、等 finish/lease 过期再写”的提示，不阻止只读；自己的 round 会附上 round 信息。DSH 子会话继承父会话 write round 时注入继承提示（直接在该 round 编辑，不另开、不 finish）。
- `pre-tool`：`Write` / `Edit` / `MultiEdit` / `NotebookEdit` / `apply_patch` 等编辑类工具若没有活动且未过期的 **write** round，返回 `decision:"block"` 并以退出码 2 结束；其他 session 的 active write round 会带 owner/session/round/lease 信息拒绝编辑；只读工具和不在项目中的路径放行。DSH 子会话（`session_origin=subagent`）的祖先链包含 round owner 时继承编辑授权；兄弟子会话、`side`/`rewind`、无血缘或血缘缺失仍拒绝。
- `post-tool`：编辑后返回提醒消息，要求用 `truss run -workflow <id> .` 验证，不要手工重放已编排的检查步骤。

宿主适配器（例如 Claude Code / 自定义 CLI 包装）只需把宿主的会话事件映射到 `session-start` / `pre-tool` / `post-tool`，把 `decision:"block"` 当作拒绝编辑即可；DSH 由内置的原生 hook 插件代为映射和调用 routed `truss hook --host generic`。Truss 本身不做会话编排。

事件规范化与 `--host` 约定（CR-376 / CR-377）：

- `--event` 与 stdin 的 `event` / `hook_event_name` 同时接受短横线（`session-start`、`user-prompt-submit`、`pre-tool`、`post-tool`、`stop`、`subagent-stop`）与无横线 / CamelCase 拼写（`SessionStart`、`UserPromptSubmit`、`PreToolUse`、`PostToolUse`、`Stop`、`SubagentStop`）；`hookDecision` 与 Claude Code `hookOutput` 共用 `normalizeHookEvent`，所有上述拼写在 `--host claude-code` 下输出一致的 `hookSpecificOutput`（`session-start` / `user-prompt-submit` → `additionalContext`，`pre-tool` block → `permissionDecision:"deny"`，`post-tool` → `additionalContext`，`stop` / `subagent-stop` block → `{"decision":"block","reason":...}`）。
- `--tool <工具名>` 可在命令行直接指定工具（等价于 stdin 的 `tool` / `tool_name`），供 `--event pre-tool|post-tool` 判断受保护工具。
- 模板参数 `{{host}}` 取最终选定的宿主名：优先 `--host`，其次事件 JSON 的 `host`，再次由 stdin 带 `hook_event_name` 自动识别为 `claude-code`，仍未指定时统一为 `generic`；`{{hook_event}}` 为规范化后的短横线事件名（如 `pre-tool`）。

### Claude Code adapter

`--host claude-code`（或 stdin 带 `hook_event_name` 时自动识别）输出 Claude Code hooks 的 `hookSpecificOutput` 形状：`SessionStart` / `UserPromptSubmit` 注入 `additionalContext`，`PreToolUse` 编辑类工具在无活动 round 时返回 `permissionDecision:"deny"`，`PostToolUse` 返回提醒 context。安装器默认不注册 `UserPromptSubmit`（原因见下），注入提示词由 `SessionStart` 承担，并注册 `PreToolUse`、`PostToolUse`、`Stop`、`SubagentStop`；`UserPromptSubmit` 仍可由自定义配置或 `--event user-prompt-submit` 触发。示例 `.claude/settings.json`（命令路径按本机 `truss` 可执行文件调整）：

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

安装会写入 `SessionStart`、`PreToolUse`、`PostToolUse`、`Stop`、`SubagentStop` 五类事件，**不安装 `UserPromptSubmit`**：旧 DSH Claude Code bridge 曾把 `UserPromptSubmit` 接在 `agent/pre-step` 上，每个 LLM step 都会触发，同一段说明会在一个用户轮次里重复注入多次；Claude Code 也统一不安装以避免两个宿主行为不一致，静态指引已由 `SessionStart` 与 AGENTS.md 覆盖。`truss hook` 运行时仍支持 `--event user-prompt-submit` 供自定义配置使用。安装时会清理旧的 Truss `UserPromptSubmit` 条目（保留用户自定义的其他 hook）；这是 Claude Code 的项目级配置路径，只有在宿主实际加载 `.claude/settings.json` 后 hook 才会自动触发。

Claude Code 会把 hook 的 stdin JSON 原样传给命令；Truss 读取其中的 `cwd`、`hook_event_name`、`tool_name`。DSH 原生插件还会传 `session_id`、`session_origin`、`parent_session_id` 与 `ancestor_session_ids`，用于 round owner 校验与子会话继承（见下）。`--event` 显式事件仍可用于自定义包装脚本。

### DeepSeek Harness（DSH）：原生 hook 插件、全局 dispatcher、实例注册表与按会话 MCP

DSH 不直接读 `.claude/settings.json`；Truss 通过自带的原生 hook 插件 bundle `@local/dsh-truss-hooks-bundle` 接入 DSH，不再依赖官方包 `@deepseek-ai/dsh-hooks-claude-code` / `@deepseek-ai/dsh-hook-protocol`，也不写 `truss-claude-settings.json`。MCP 仍用 `@deepseek-ai/dsh-mcp-client` 连接。DSH 插件与 MCP row 都是 **profile 级**的；Truss 安装两个本地 bundle：原生 hook 插件（内含全局 dispatcher 调用）和按 Agent 会话挂载的 MCP router。

全局只安装一次：

```bash
truss hook install --host dsh [-exe /abs/path/truss] [-data /abs/path/.truss] \
  [-instance-dir /abs/path/instances] [-dsh-version <与 DSH 精确匹配，如 0.4.0-rc.2>]
```

- `-data`（默认安装版 exe 同级 `.truss`）只是 hook 未命中项目/注册表时的兜底 dataDir，不再绑定某个项目。
- `-instance-dir` 默认 `TRUSS_INSTANCE_DIR` 或 `<用户目录>/.truss/instances`；会写进全局 hook 命令和 router bundle 的 `registryDir`。受限环境若默认目录不可写，可显式指到共享可写目录，并让各宿主用同一个 `TRUSS_INSTANCE_DIR` 启动（或用 `truss instance register` 补登记）。
- 写 `truss-claude-hooks-bundle/`（`@local/dsh-truss-hooks-bundle`，行 `truss-dsh-hooks`；`index.js` 来自 `cmd/truss/assets/dsh-hooks/index.js`，`//go:embed` 进 exe 后原样写入。无 npm 依赖，不需要 `pnpm install`）。它直接监听 DSH 扩展点，覆盖五类事件（对应旧 Claude Code 适配器的 `SessionStart`、`PreToolUse`、`PostToolUse`、`Stop`、`SubagentStart`）：
  - `agent/created` → `session-start`：启动/恢复/clear/compact 时会话就绪后注入 Truss 指引；对 `origin: "subagent"` 的子会话注入父会话 write round 继承提示。
  - `tools/pre-execute`（编辑类工具 matcher `/write|edit|patch|notebook|multiedit/i`）→ `pre-tool`：无 active write round 或其他会话持有时返回 `deny`；继承祖先 round 的子会话放行。
  - `tools/post-execute` → `post-tool`：把 `truss run -workflow <id> .` 验证提醒作为 `additionalContexts` 附回。
  - `agent/turn-stopping` → `stop`：round/goal 尚未完成时 `steer` 下一轮；子会话继承不触发阻断。
  - `subagent/start` → 记录 `parentSessionId` 血缘（深度上限 16），供多层子会话回溯；`agent/created` 直接从 `agent.session.header.parentSession/origin` 取血缘，不依赖旁路文件。
- 插件调用 `truss hook --host generic --route-by-project --data <兜底 dataDir> --instance-dir <注册目录>`；dispatcher 与 MCP router 的显式配置/注册表规则见下。
- 写 `truss-session-router-bundle/`（`@local/dsh-truss-session-router`，行 `truss-dsh-session-router`）：依赖精确锁定 `@deepseek-ai/dsh-mcp-client`，`cordis.patch.yml` 配 `defaultTrussExe`、`registryDir`、`serverName: truss`、`toolLoading: on-demand`、`allowWriteByDefault: true`。
- 写 `truss-dsh-setup.md` 安装提示，其中包含“如何构建 / 刷新插件（给 agent）”：源码位置、`go build ... ./cmd/truss`、重新运行 `truss hook install --host dsh`、重装 bundle 并重载 DSH；hook bundle 无 npm 依赖，router bundle 才需要安装 `@deepseek-ai/dsh-mcp-client`。
- 安装会删除旧的 `<data>/dsh-hooks/truss-claude-settings.json`（不再使用）；旧 bridge bundle 在 profile 中仍是包名 `@local/dsh-truss-hooks-bundle`，但行模块名从 `@deepseek-ai/dsh-hooks-claude-code` 变成 `@local/dsh-truss-hooks-bundle`。实测 DSH 0.4.0-rc.2 下，直接 `install_bundle` 会返回 `already-installed`，`set_plugin include:truss-dsh-hooks enabled=true` 会返回 `unaddressable`；需先 `remove_bundle target=@local/dsh-truss-hooks-bundle`，再 `install_bundle target=<hook bundle 目录>`，并用 `plugin_manager list_plugins` 确认 `include:truss-dsh-hooks` 的 `moduleName=@local/dsh-truss-hooks-bundle`、`enabled=true`、`fiberPhase=active`。只重装 hook bundle，不要动 router；`application=restart-required` 时让用户重启 DSH。`truss hook install` 自身不修改 DSH profile。

版本默认从 `DSH_INSTALL_DIR/package.json` 读取，读不到时回退 `0.4.0-rc.2`；用 `-dsh-version` 指定与运行版本精确匹配的版本，不要用 npm 的 `latest`。`-dsh-version` 影响 router bundle 的 `@deepseek-ai/dsh-mcp-client` 精确依赖；原生 hook bundle 无官方依赖。按 Agent 隔离挂载 MCP 需要 DSH >= 0.4.0-rc.1。

把 `truss-dsh-setup.md` 交给 DSH agent：它核对版本、只在 router bundle 目录安装官方依赖（例如 `pnpm install --config.node-linker=hoisted`；hook bundle 无 npm 依赖），用 `plugin_manager install_bundle` 安装/更新两个 bundle，停用旧的全局 `truss-mcp` row，并用 `truss instance list` 确认实例注册。没有 `plugin_manager` 时用 **Plugins → Add plugin** 选择 bundle 目录。Truss 不自动改 profile，也不静默下载或执行安装脚本。

#### 自动发现：实例注册表

每个 `truss serve` 宿主就绪后自动在注册目录写 `<dataDir-id>.json`（schema `truss.instance/v1`，含 `exe`、`dataDir`、`workspace`、`addr`、`pid`、`version`、`updatedAt`）。注册是持久的；宿主退出不删除（下次启动更新），`truss instance unregister` 可手工移除。

- `truss instance list [-json]` 查看注册；`truss instance register -data <dataDir> [-exe ...] [-workspace ...] [-addr ...]` 用于给升级前已在运行的旧宿主补登记（`workspace` 默认取 dataDir 名为 `.truss` 时的父目录）；`truss instance unregister` 移除。补登记时请确保 `<dataDir>/truss.addr` 存在或用 `-addr` 明确指定：无 `addr` 的记录仍可列出，但不参与路由。
- **实时核对与过期记录**（019）：`instance list` 会向每个注册项的 `addr/healthz` 取实时 `version` 与 `pid`，输出 `liveVersion`、`livePID`、`pidAlive` 与 `stale`/`staleReason`。若记录里的 `version`/`pid` 与健康检查不一致、addr 无应答，或旧宿主（`/healthz` 无 `pid`）且记录 pid 已不在，即标 `stale`（JSON 中 `stale:true`），不要把它当成当前宿主；重新执行 `truss instance register`（或重启宿主使其自动注册）即可更新。healthz 报出的 `pid` 与记录一致时信任健康检查，不会因本地探活受限误报。
- **注册失败可观测**：宿主启动时写注册失败会同时输出 stderr 警告和宿主日志（`events.jsonl` / `framework.log` 中的 `host.ready.failed`，可用 `truss logs` 查看）；仅看 `alive=yes` 不代表记录是最新的——以 `instance list` 的 `liveVersion`/`livePID` 与当前宿主对照为准。
- **`instance register` 写入回退**（020）：若注册目录允许直接写文件但拒绝创建临时文件（受限令牌/沙箱的 `Access is denied`），`writeInstanceRegistration` 会回退为直接覆盖目标 JSON（无 BOM UTF-8）；仍失败时错误信息会提示用 `-instance-dir` 或 `TRUSS_INSTANCE_DIR` 指向可写目录，并给出临时文件/直接写入的具体原因。
- 匹配时动态读取每个实例 `<dataDir>/projects/*/root.txt`，忽略 `_old*` 与已失效的项目根；项目新增/注销不需要同步注册表。
- **stale 过滤**：选择路由候选前，注册项必须带 `addr` 才会核对 `/healthz`；无应答、`pid` 或 `version` 与记录不一致即视为 stale 并跳过。无 `addr` 的记录无法核对，也不参与路由。全部候选不可用时，hook dispatcher 走自身 exe + `--data` 兜底，MCP router 跳过挂载。
- 匹配规则：
  1. 会话 `cwd` 在某个已注册项目内：取最深的项目根；同一项目有多个健康实例注册时取 `updatedAt` 最新的一条。
  2. 否则，若 `cwd` 在某个健康实例的 `workspace` 内且该 workspace 只对应一个已注册项目：用该实例。这覆盖“Bot 会话 cwd 在 `Bot-Lienis` 根、Truss 项目在 `lienis-assistant` 子目录”的情况。
  3. `workspace` 下有多个项目，或 cwd 在同一深度命中多个项目根：报歧义，用显式 `hook.json` 的 `projectDir` 消解；不会猜测。
- 注册项的 `exe`/`dataDir` 不存在时按失败处理，不静默回退到别的实例。
- 注册表和 `hook.json` 可以指向项目外的 exe，只应使用自己信任的注册表和项目配置；Truss 不扫描任意目录、不执行项目源码。

#### 显式覆盖：项目与工作区 `hook.json`

```bash
truss hook install --host dsh -dir <项目或工作区> [-project <子项目>] [-exe ...] [-data ...]
```

- 普通项目：`-dir` 自身就是项目根（含 `truss.project/`）时写 `<project>/truss.project/hook.json`，不写 `projectDir`。
- 工作区：`-dir <workspace>` 自身不是项目根、但直接子目录恰有一个 Truss 项目时自动识别；也可用 `-project` 显式指定（必须指向 `-dir` 自身这个项目或 `-dir` 内的子项目）。写 `<workspace>/.truss/hook.json`，包含相对 workspace 的 `projectDir`。有多个子项目时自动识别会报错并要求 `-project`。
- **显式 `-dir` 不会向上逃逸**（CR-384）：作用域只限 `-dir` 自身及其下子项目。若 `-dir` 位于某个外层 Truss 项目内但自身不是项目根，且其下没有 Truss 子项目（或 `-project` 指回外层项目），命令报错并提示把 `-dir` 指向项目根或工作区根，**不会改写外层项目的 `truss.project/hook.json`**。
- schema `truss.hook-project/v1`：

  ```json
  {
    "schema": "truss.hook-project/v1",
    "trussExe": "bin/truss.exe",
    "projectDir": "lienis-assistant",
    "dataDir": ".truss",
    "mcp": { "enabled": true, "allowWrite": true }
  }
  ```

- `trussExe` 可省略：hook 用 dispatcher 自身 exe，MCP router 用 bundle 的 `defaultTrussExe`。写了 `trussExe` 时必须指向存在的文件，否则显式配置 fail-closed 报错、不回落注册表。`dataDir` 必填。相对路径相对于配置所在的路由根（项目配置 = 项目根；工作区 `.truss` 配置 = workspace 根），不是相对 cwd。`.truss/hook.json` 中 `projectDir` 必填（除非 workspace 根本身有 `truss.project`），且必须指向含 `truss.project/` 的目录。
- `mcp.enabled=false` 时该会话不挂 Truss MCP；`mcp.allowWrite` 控制 `-allow-write`（默认 true）。hook 判定本身不受这两个字段影响。
- 显式配置优先于注册表；从 cwd 向上每层先看 `truss.project/hook.json`，再看 `.truss/hook.json`。首次/修改配置后，hook 下一次事件立即生效；MCP 在 Agent 创建或 router 重新激活时读取，改配置后请新开会话或重载 router。
- 已有 `hook.json` 重新安装时保留 `mcp` 字段；非法 JSON / schema / 未知字段 / 不可用 `trussExe` fail-closed 报错，不回退到错误实例。
- Go `internal/services/dshroute` 与 JS `cmd/truss/assets/dsh-router` 共用 `truss.dsh-route/v1` fixture（`internal/services/dshroute/testdata/dsh-route/cases.json`）；改路由规则必须同步 Go/JS/fixture，CI 同时跑 Go 契约测试与 `node cmd/truss/assets/dsh-router/router.test.mjs`。

#### Hook 路由

- 原生插件调用 `truss hook --host generic --route-by-project --data <兜底 dataDir> --instance-dir <注册目录>`。
- dispatcher 从 stdin 事件 JSON 的 `cwd`（或显式 `--dir`）查找：显式 `hook.json` → 实例注册表。命中后用该实例的 exe 执行 `hook --host generic --route-by-session --data <dataDir> --dir <projectRoot>`，原样转发 stdin/stdout/stderr 与退出码；子进程带 `TRUSS_HOOK_ROUTED=1` 防递归。未命中时用 dispatcher 自身 exe + `--data` 兜底；显式配置/注册表非法时报错，不静默用错实例。
- 旧的全局命令形态 `--route-by-session --data <旧 dataDir>` 的隐式路由回退**已移除**：`--route-by-session` 现在只保留 session 的 active round 校验（精确 owner，或 `origin=subagent` 且 owner 在祖先链的编辑继承），不再触发按项目发现/转发。全局 hook 必须使用 `--route-by-project --data <兜底 dataDir> --instance-dir <注册目录>`；升级后需重新运行 `truss hook install --host dsh` 并重载/重启 DSH，旧配置在重载前不会自动按项目分流。
- 路由命中后校验 active write round：精确 owner 允许编辑；`session_origin=subagent` 且 owner 在 `parent_session_id` / `ancestor_session_ids` 祖先链中的子会话继承编辑授权；没有 owner round、兄弟/无关会话、`side`/`rewind` 或无血缘的编辑被拒绝。继承只授予编辑权限：按协议子会话不应调用 `round finish`/`renew`，也不触发 Goal check/Stop 阻断；当前服务端 `finish`/`renew` 仍只校验 fencing（未按 session 强制 owner-only），因此这是协议约定而非硬隔离。hook 本身不启动项目源码或插件。
- 新增项目或修改 `hook.json` 不需要重启 DSH；只有首次安装/更新原生 hook 插件 bundle（或替换插件使用的 truss.exe）、更新 router 依赖，或 profile 中重装 bundle 后才需要重载/重启 DSH。hook 插件与 router 都在 DSH 启动/重载时加载。

#### MCP 按 Agent 会话路由

- `truss-session-router` 在 `agent/created` 时按 Agent 会话当前 cwd（`workingDirectory`，否则 session header cwd）解析路由，并通过 `agent.ctx.plugin(@deepseek-ai/dsh-mcp-client, config)` 挂载；router 激活时也会给已存在的 Agent 补挂，Agent 销毁/插件卸载时清理。子代理各有自己的 Agent scope，也会各自挂载。实际挂载走异步 `resolveSessionRouteAsync`：带 `addr` 的注册项先核对 `/healthz`，stale 的跳过。
- 启动 `truss mcp -data <dataDir> [-allow-write]`，不传 `-addr`：MCP server 从 `<dataDir>/truss.addr` 解析宿主地址，因此 Truss 会话和 Bot-Lienis 会话分别连到各自宿主，不会互相串。MCP 子进程 `cwd` 为项目根。
- 每个 Agent 的 `serverName` 默认 `truss`，工具名仍为 `mcp__truss__*`；因为挂在各自 Agent scope，不同会话可复用同名 namespace。`toolLoading` 默认 `on-demand`，`failOnStartupError:false`，连接错误只影响该 Agent 的 Truss 工具。
- 只给命中显式配置或注册表的 Agent 挂载；没有路由的会话不会得到 Truss MCP。`mcp.enabled=false` 时跳过。
- 启用 router 前必须停用/移除 profile 中固定指向某个实例的旧 `truss-mcp` row（`serverName: truss`），否则同名工具会冲突/遮蔽。旧 row 停用后，router 即为每个 Agent 提供独立的 Truss MCP。
- MCP 路由在 Agent 创建时确定；会话中切换 cwd/项目或修改配置后，需新开会话或重载 router。hook 则每个事件重新解析。

#### 多项目与多实例行为

- 单实例多项目、每项目独立 exe/dataDir、多个项目共用外部实例都支持；不再需要为跨 dataDir 编辑临时开 shadow round。
- Claude Code 仍使用项目级 `.claude/settings.json`，没有 DSH 的全局限制。
- 无论哪种安装，hook/MCP 使用的 dataDir 必须对相应宿主/CLI 可写、可读；遇到 `Access is denied` 先按数据目录/沙箱权限排查。
- 自定义注册目录时，确保 DSH 原生插件/router、启动的 Truss 宿主（`TRUSS_INSTANCE_DIR`）与 `truss instance` 命令使用同一个路径；全局安装会把 `-instance-dir` 写进原生插件配置和 router bundle，宿主侧用环境变量或 `truss instance register` 对齐。

多会话路由规则：每条 hook 路由后以确定性的项目根读取 round，用 `session_id` 校验 active round 的 `ownerSessionId`。`truss twc round start --access write` 默认读取 DSH shell 注入的 `DSH_SESSION_ID` 并记录下来，也可用 `--session <id>` 显式指定；同 session 对同一 workflow/node 重复 start 会幂等返回现有 round id/fencing，不会开第二个；其它 session 有 active write round 时只读继续、编辑等待其 finish 或 lease 过期。`access` 默认 `write`；`read` round 独立存 `read_rounds.json`（不写 rounds.json/journal），可多个并发、不占写锁、不授权编辑；同 owner（或均为空 owner）对同一 `(workflow,node)` 重复 `round start --access read` 幂等返回现有 round（空 owner 不再每次新建累积）。read round 可用 `truss twc round finish -round <id>` 显式结束/释放（无需 `-fencing`；终态 `status=finished` + `finishedAt` 保留在 `read_rounds.json` 作为审计，但不再计入 active read rounds / `state.readRounds`）；未显式结束时仍按 30 分钟 lease 自动过期（TTL 兜底，访问时 prune），Stop 不要求 finish，SessionStart 仅提示存在只读会话而不报写冲突。没有 `truss.project` 的 cwd 直接放行；没有 `session_id` 的旧宿主 payload 维持原来“项目有 active round”的兼容语义；带 `session_id` 但 round 未绑定 owner 或属于其它 session 时拒绝编辑。当前同一项目仍只允许一个 active write round。

DSH 子会话继承（0115）：原生插件把子会话的 `session_origin`、`parent_session_id`、`ancestor_session_ids` 随事件传给 Truss。只有 `session_origin=subagent` 且 active write round 的 owner 出现在祖先链（深度上限 16）时才允许编辑；兄弟子会话、`side`/`rewind`、无血缘或血缘缺失 fail-closed。`OwnerSessionID` 仍是父会话，继承只授予编辑权限（按协议不应调用 `round finish`/`renew`，当前服务端仍只以 fencing 保护 finish/renew；不触发 Goal/Stop）；多个子会话并发编辑不由 hook 互斥，靠 Agent Teams 任务板/write scope 协调。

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

- 回答必须是非空、非纯空白字符串：`AnswerRun` / HTTP / CLI 在写 claim 前拒绝空答案（HTTP 400，不产生 `.claim`/answer 文件，可继续作答；CLI `truss twc answer` exit 2）；不要用空字符串“跳过” decision 节点。
- 回答字符串以 JSON 字符串成为该节点输出，下游可用 `${choose-approach.output}`；继续后 run 回到 `running`；
- `timeoutSeconds` 省略时 decision 节点不设自动超时（等待人/agent）；显式设置则按超时失败；
- `decision` 节点需要宿主正在执行该 run（进程存活），回答文件写入 `runs/workflows/<run-id>/decision/<node>.answer.json`。

## 提示词模板配置（0101 Slice 4）

`truss hook` 的提示文本拆为 17 个模板 key（sessionStartIntro / sessionStartWorkflows / sessionStartOwnedRound / sessionStartOtherWriteRound / sessionStartInheritedRound / sessionStartReadRounds / sessionStartGoal / preToolNoRound / preToolOtherOwner / preToolGoalStageMismatch / postToolVerify / stopRoundOpen / stopGoalBlocked / stopGoalExhausted / stopGoalDone / stopGoalHalted / stopGoalHostError）。未配置时使用 `internal/services/hookconfig` 的内置默认模板，与 0101 前的提示文本等价；配置只替换提示文本，**不改变** allow/block 判定和退出码。

- 全局：`<dataDir>/hooks/config.json`；项目：`<projectRoot>/truss.project/hooks.json`。
- 文件 schema：`truss.hook-config/v1`，`prompts` 是允许 key → 字符串。占位符白名单与 0101 devnote 一致（`{{hook_event}}`、`{{project_name}}`、`{{workflow_ids}}`、`{{active_round_id}}`、`{{owner_session}}`、`{{goal_id}}`、`{{goal_stage}}` 等）；未知 key/占位符、单模板 >16 KiB、总 >64 KiB 拒绝保存。空字符串表示显式清空该段；删除 key 则恢复继承。
- 合并顺序 default < global < project（按 key）；每次 hook 事件重新读取配置，保存后下一次调用立即生效。手工破坏/非法的配置层会被忽略并回退到下层/默认模板，不崩溃；warning 在 `GET /v1/workbench/hooks` 返回。
- 工作台 Hooks 页可查看默认/全局/项目/最终生效模板、来源、参数、配置路径和 Claude Code/DSH 安装文件状态；编辑保存或重置覆盖使用工作台 cookie + Origin + X-Truss-CSRF；也可用 `PUT/DELETE /v1/workbench/hooks/{global|project}` 与 `GET /v1/workbench/hooks?project=<id>`（admin token 或工作台会话）。
