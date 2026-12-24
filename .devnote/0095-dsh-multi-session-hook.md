# 0095 多会话独立 DSH Hook：全局单桥与会话路由

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0095",
  "title": "多会话独立 DSH Hook：全局单桥与会话路由",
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
- 状态：已定，待实现
- 相关：0086（DSH Hook Bridge 接入与安装命令修正）、0083（同项目并发草案）
- 范围：仅 DSH hook 的多会话路由；插件 GUI 挂载另开记录

## 背景

v2.6.1-alpha 的 `truss hook install --host dsh` 仍按项目安装：它把当前项目的 `.claude/settings.json` 路径写进 bundle 的 `configPath`，把 `projectDir` 和 `--data` 固定为该项目，并向项目 `AGENTS.md` 写入首次安装提示。

这条路径对单个 DSH 会话可用，但 DSH 的 `dsh-hooks-claude-code` 是进程级桥接：官方 0.3.0-rc.5 文档明确说明“一份配置应用于整个进程，启动时只读取一次”。同一个 DSH profile 下同时开两个项目的会话时，bundle 只能指向其中一个项目，另一个会话即使自己再执行一次 `install_bundle` 也只是替换全局配置；最后安装的项目会覆盖前一个项目。

DSH 的 hook payload 同时带有 `session_id` 和 `cwd`，并且 `cwd` 是该 session 的当前工作目录。因此不能靠“每个项目各装一份 bundle”，而应当只装一份全局桥，在每次 hook 调用时按 payload 动态判断是哪个 session、哪个项目。

同时，Truss 的数据目录需要与刚修好的工具链路径一致：统一为**安装版 truss.exe 旁边的 `.truss`**，不再从项目 cwd 推导，也不在项目目录里维护 DSH 专用数据。

## 备选方案

A：继续按项目安装 bundle 并覆盖 profile。实现最简单，但 DSH 一份配置只服务整个进程，多项目多会话下必然最后写入者生效，不能满足要求。

B：为每个 DSH session 启动独立进程或独立 profile。隔离最彻底，但 DSH 的多个 session 共享同一个桌面进程/profile，用户也要多份登录与插件状态；成本与体验都不合适。

C：写原生 DSH plugin，直接在 `agent/created`、`tools/pre-execute` 等扩展点上按 agent 监听，自己实现 round 判断与上下文注入。可控性最高，但要重写现有 Claude Code hook 的适配、安装与兼容路径，且绑定 DSH 版本；当前不值得先走这条路。

D：DSH profile 只装一个全局 Claude-hook bridge，所有事件调用一个稳定的 `truss hook` 入口；入口读 stdin 里的 `session_id` 与 `cwd`，按 session 找当前项目和 round。保留已有桥接包与 `.claude/settings.json` 兼容格式，只改安装作用域和路由层。选择 D。

## 决策

采用 D：**全局单桥 + 无状态 dispatcher；项目由每次 payload 的 cwd 定位，round 归属由 session_id 判定。**

### 1. DSH 安装改为一次性的 profile 级安装

- `truss hook install --host dsh` 不再为单个项目写 `.claude/settings.json`，也不再把安装 prompt 写入项目 `AGENTS.md`；这些项目级文件仅保留给 `--host claude-code` 的 Claude Code 路径。
- DSH 侧生成一份全局 settings（例如 `<installDir>/.truss/dsh-hooks/truss-claude-settings.json`），并在 DSH profile 中安装一个稳定的 bundle；bundle 的 `configPath` 指向这份全局 settings。
- global settings 内每条事件调用绝对路径的安装版 `truss.exe`，并带上全局 `--data <installDir>/.truss`：
  ```text
  <installDir>\truss.exe hook --host claude-code --route-by-session --data <installDir>\.truss
  ```
  `--data` 只表示整个安装实例的共享 dataDir，不是某个项目的 dataDir；dataDir 取 **安装 exe 同级 `.truss`**，不跟随 cwd，也不让各项目自行传不同值。
- bundle 的 `cordis.patch.yml` **不再设置项目级 `projectDir`**；bridge 因此默认使用 session 的当前 cwd 作为 `CLAUDE_PROJECT_DIR` 和 hook 进程工作目录。
- 首次把 bundle 装入 DSH profile 仍沿用现有 DSH plugin_manager / 权限审批流程；安装提示改由命令输出/文档提供，不再写入项目 `AGENTS.md`。安装完成后对该 profile 的所有 session 生效，新项目不再需要装 bundle。若安装/更新 exe 或数据根变化，重新运行一次全局安装即可。
- 迁移旧版本时，以新的全局 bundle 替换只指向单个项目的 `@local/dsh-truss-hooks-bundle`；旧项目 `AGENTS.md` 的 `TRUSS DSH HOOK SETUP` 标记块不再来自 DSH 安装器，可删除或保留为说明。

### 2. `truss hook` 增加会话路由

- `hookEvent` 增加 `SessionID` 字段（JSON tag 为 `session_id`）；保持对旧 payload（无 session_id）的兼容。
- `--route-by-session` 时，对每条事件：
  1. 从 payload 的 `cwd` 向上解析 Truss 项目根，复用 CLI 的项目/工作区规范化解析（同一 cwd 下的相对路径与符号链接一致）。
  2. 在固定 dataDir 中按项目读取 active round。
  3. `PreToolUse` 等需要 round 的事件，只有当 active round 的 owner session 等于 payload 的 `session_id` 时才放行。
  4. 找不到 `truss.project` 的 cwd 保持放行/no-op，不能拦普通项目。
- 带 `session_id` 的会话不把 owner 为空或属于别人的 round 当成自己的 round；没有 `session_id` 的旧宿主维持当前“项目有 active round 即放行”的兼容语义。所有事件（SessionStart / PreToolUse / PostToolUse / Stop / Subagent*）都走同一路由判定。

### 3. Round 记录 owner session

- `round.StartOptions` 增加可选的 `SessionID`；`round.Round`（以及 RoundJournal 的元数据）增加 `ownerSessionId`，可由 `--session` 显式指定。
- DSH 的 shell 工具会注入 `DSH_SESSION_ID`。`truss twc round start` 在未显式传 `--session` 时自动读取它并随 round start 请求传给 Host；Host 存入 Round。这样 agent 在同一 DSH session 里执行现有 CLI 就会自动成为本轮 owner，不需要手工抄 UUID。
- MCP `round_start` 同样接受可选 `sessionId`（缺省读 `DSH_SESSION_ID`）；`truss goal start` 把 sessionId 存入 GoalState，goal 自动开始的阶段 round 以及后续阶段切换继承同一个 owner session，避免 goal round 在 DSH 路由下无主。
- 当前仍保持**每个项目最多一个 active round**。同一项目的另一个 session 不能借用已有 round，也不能在其未结束时再开一轮；它会在项目 round 未结束期间被拒绝，切到其它项目则各自拥有独立 round。同项目同时多 round 属于 0083 的更大改造，本决策不做。
- `finish` / `renew` 仍以 round id + fencing token 为准，不要求 session 一致；owner 只用于 hook 准入与审计归属，不替代 fencing。

### 4. 实现与验证

- 回归测试覆盖：无 `truss.project` 的 cwd 放行；两个项目各自有/没有 round 的组合；同项目非 owner session 被拒；无 session_id 的旧 payload 兼容；`ownerSessionId` 在 round 状态和 journal 中持久化；CLI/MCP 读取 `DSH_SESSION_ID`，goal 自动阶段 round 继承 owner。
- 真实 DSH 验证需要两个会话同时打开不同 Truss 项目：A 在 active round、B 无 round 时，A 编辑放行、B 被拒；反过来同样成立；随后同一项目内 B 不能复用 A 的 round，finish 后 B 才能 start 自己的 round。
- 安装端测试要断言 global settings 不再写项目路径、bundle 不设 `projectDir`，且 dataDir 固定为安装 exe 同级 `.truss`；`--host claude-code` 的原有项目级安装不回归。

## 后果

- DSH profile 从“每个项目各自装一份、最后写入覆盖全局”改为一份全局 bridge；新项目无需重复安装，两个不同项目的 session 可以同时工作且各自按自己的 round 被放行/拒绝。
- hook 的准入从“项目有 active round”收紧为“项目的 active round 属于当前 session（DSH payload 提供 session_id 时）”。普通 Claude Code 或旧 payload 仍保持原来的项目级语义。
- `DSH_SESSION_ID` 从 shell 环境进入 round owner；没有该变量的环境可以用 `--session` 显式绑定，或维持 unowned round（该 round 不会被带 session_id 的 DSH hook 放行）。
- 数据目录统一到安装 exe 同级 `.truss` 后，DSH hook、托管 Go 工具链和宿主运行时使用同一条路径规则；移动 exe 后必须重跑全局安装。
- 仍有限制：同一个项目的多个 session 不能同时拥有 active round；真正并行需要按 0083 拆 round 状态/所有者模型。所有会话共享安装实例的同一 dataDir 与同一套已安装插件。
- 现有 `.devnote/0086` 中“按项目把 `.claude/settings.json` 配给 DSH”的行为被本决策替代；其 bridge 接入与工具名 matcher 结论仍有效。插件 GUI 的静态页面、实例下拉和 UI token 不在本决策内，另行记录。
