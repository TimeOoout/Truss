# 0105 DSH hook 与 MCP：实例注册表、按项目覆盖与按会话路由

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0105",
  "title": "DSH hook 与 MCP：实例注册表、按项目覆盖与按会话路由",
  "date": "2026-12-30",
  "status": "accepted",
  "milestones": [],
  "roundId": "20261230T051707-bab80c50",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

DSH 的 hook bridge 是进程级配置：一个 profile 启动时读取一次全局 settings，所有会话
共用；payload 带 `session_id` 和 `cwd`，可以按 session/cwd 路由 round，但所有被管理
项目的 round 状态都落在同一个 `--data` 指定的 dataDir 里。DSH 的 MCP row 同样是
profile 级全局的，一条 `dsh-mcp-client` 只能固定一个 exe 与 dataDir。

这与 [0100](0100-portable-embedding-.md) 的便携/嵌入式形态冲突：项目可以各带一份
`truss.exe` 和 `.truss`，固定各自版本，不能共用一个 dataDir（同一 dataDir 只允许一个
宿主）。实际使用中同时存在两个会话：

- Truss 仓库会话：cwd 为 `E:\...\Truss`，round 在 `Truss/.truss`，使用 Truss 自带的
  `bin/truss.exe`。
- Bot-Lienis 会话：cwd 为 `D:\...\Bot-Lienis` 根，但真正的 Truss 项目在子目录
  `lienis-assistant/`，round 在 `Bot-Lienis/.truss`；它使用 Bot-Lienis 目录里的
  `truss.exe`。

当时的全局 hook 指向 Truss 的 exe/dataDir，Bot 会话的 hook 看不到 Bot 的 round；全局
`truss-mcp` 又指向 Bot-Lienis 的 exe/dataDir，Truss 会话的 MCP 工具连到 Bot 实例。
“为每个项目重装全局 hook”会互相覆盖并要重启 DSH；“只写项目级 hook.json”也解决不了
Bot 会话：它的 cwd 是 workspace 根，向上找不到子目录里的 `truss.project`，并且它尚未
被注册到任何实例。需要一个**自动发现层**，同时保留**显式覆盖**来处理工作区多项目、
未注册实例与指定 exe/dataDir 的场景。

## 备选方案

- **A. 单一全局 Truss + 共享 dataDir**：安装最简单，但不支持逐项目 exe/版本固定，否决。
- **B. 每项目各装一份全局 DSH hook / MCP row**：DSH profile 级配置互相覆盖，且切换要
  重启 DSH，否决。
- **C. 只做全局 dispatcher + 每项目 `hook.json`**：能处理普通项目，但 Bot 这类
  “会话在 workspace 根、项目在子目录”的会话找不到配置，新增项目也要逐个手写文件，否决。
- **D. 固定实例注册表 + 插件发现（采用）**：每个 Truss 宿主启动时在固定用户级目录登记
  `{exe, dataDir, workspace}`；hook dispatcher 与 MCP router 按会话 cwd 动态发现对应
  实例，项目清单直接读 `<dataDir>/projects/*/root.txt`。workspace 映射解决 Bot 根目录
  cwd 的场景；无法唯一匹配时再用显式配置消歧。
- **MCP 挂载方式**：`dsh-mcp-manager` 管理的是 profile 全局平面，无法按 Agent 动态路由；
  DSH Agent preset 是按 session 选 preset，需要人工切换且改动系统提示/工具前缀。采用
  `@deepseek-ai/dsh-mcp-client` 的 **Agent scope** 能力：router 在 `agent/created` 用
  `agent.ctx.plugin(mcpClient, config)` 挂载，`serverName: truss` 在各自 scope 内独立，
  Agent 销毁自动清理。

## 决策

### 1. 自动发现层：实例注册表

- **固定目录**：默认 `<用户目录>/.truss/instances`；`TRUSS_INSTANCE_DIR`、hook 的
  `--instance-dir`、`hook install --host dsh -instance-dir` 可覆盖。受限环境（例如 DSH
  sandbox 不能写用户目录）可把它指到共享可写目录；全局安装会把该目录同时写入 hook 命令
  和 router bundle 配置，宿主侧用同一环境变量启动或用 `truss instance register` 补登记。
- **注册项**（schema `truss.instance/v1`，文件名 `<dataDir-id>.json`）：`id`、`exe`、
  `dataDir`、`workspace`（可选，默认 dataDir 名为 `.truss` 时取父目录）、`addr`、`pid`、
  `version`、`updatedAt`。宿主在 `OnReady` 自动写入，持久保留；`truss instance register`
  用于旧宿主补登记，`unregister` 手工移除，`list` 查看（含 `alive` 与动态项目列表）。
- **项目清单不复制**：每次路由动态读取各实例 `<dataDir>/projects/*/root.txt`，忽略
  `_old*` 与已失效项目根。项目的注册/注销自然会反映到路由。
- **匹配规则**：
  1. cwd 位于某个已注册项目内：取最深的项目根；同一项目被多个实例注册时取
     `updatedAt` 最新的一条；exe/dataDir 不存在时报错，不静默换实例。
  2. 否则，cwd 位于某个实例 `workspace` 内，且该 workspace 内只注册了一个项目：用该
     实例。Bot-Lienis cwd 根目录因此能命中 `lienis-assistant`。
  3. workspace 下有多个项目，或 cwd 命中多个项目根：报歧义，要求显式配置的
     `projectDir`；不做猜测。
- **信任边界**：注册项与 `hook.json` 可指向项目外 exe；Truss 只读取用户级注册表/配置
  和已注册项目的 `root.txt`，不扫描任意目录、不执行项目源码。只应使用自己信任的注册表
  与项目配置。

### 2. 显式覆盖：项目与工作区 `hook.json`

- 普通项目：`<project>/truss.project/hook.json`，不写 `projectDir`。
- 工作区：`<workspace>/.truss/hook.json`，必须用 `projectDir` 指向含 `truss.project/`
  的子项目（除非 workspace 根本身有 `truss.project`）。
- schema `truss.hook-project/v1`：`schema`、可选 `trussExe`、可选 `projectDir`、必填
  `dataDir`、可选 `mcp:{enabled, allowWrite}`。相对路径相对于路由根（项目配置=项目根；
  工作区 `.truss` 配置=workspace 根），不是相对 cwd。`mcp.enabled` 默认 true，
  `mcp.allowWrite` 默认 true。
- `truss hook install --host dsh -dir <项目或工作区> [-project <子项目>]` 生成/更新；
  普通项目在项目根写 `truss.project/hook.json`；`-dir` 是 workspace 根时，无
  `truss.project` 且直接子目录恰有一个项目则自动识别，多个子项目必须用 `-project`，
  写 `<workspace>/.truss/hook.json`。已有 `mcp` 字段在重装时保留。
- 配置发现：从 cwd 向上，每层先看 `truss.project/hook.json`，再看 `.truss/hook.json`；
  显式配置优先于注册表。非法 JSON/schema/未知字段 fail-closed，不回退到错误实例。
- hook 每个事件重新读取配置；MCP 在 Agent 创建或 router 重新激活时读取，改配置后需要
  新开会话或重载 router。

### 3. Hook dispatcher

- 全局命令：`truss.exe hook --host claude-code --route-by-project --data <兜底 dataDir>
  --instance-dir <注册目录>`。`--data` 只是未命中项目/注册表时的兜底。
- dispatcher 从事件 `cwd`（或显式 `--dir`）按“显式配置 → 实例注册表”选路；命中后用
  该实例 exe 执行 `hook --host claude-code --route-by-session --data <dataDir>
  --dir <projectRoot>`，原样转发 stdin/stdout/stderr 和退出码；子进程带
  `TRUSS_HOOK_ROUTED=1` 防递归。未命中时用 dispatcher 自身 exe + 兜底 dataDir。
- **旧 bridge 兼容**：升级前 DSH 内存里的命令可能仍是
  `--route-by-session --data <旧 dataDir>`。新 exe 在 `--route-by-session` 且未带递归
  守卫时也执行显式+注册表路由；若未显式给 `--instance-dir` 且 `<--data>/instances/`
  存在，则把它作为注册目录。这样已打开的 DSH 会话不必先重启 bridge 也能分流；DSH
  重启后使用完整 `--route-by-project` 命令。

### 4. MCP 按 Agent 会话路由

- 生成独立 bundle `@local/dsh-truss-session-router`（行 `truss-dsh-session-router`，
  依赖精确匹配的 `@deepseek-ai/dsh-mcp-client`），不与 hook bridge bundle 混在一起，
  可独立安装/更新；需要 DSH >= 0.4.0-rc.1。
- router 配置：`defaultTrussExe`、`registryDir`、`serverName: truss`、
  `toolLoading: on-demand`、`allowWriteByDefault: true`。cwd 取自
  `workingDirectory.get(session)`，回退 session header 的 `cwd`。
- 在 `agent/created` 时解析路由并调用 `agent.ctx.plugin(mcpClient, config)`；
  `apply` 时也给已存在的 Agent 补挂，`agent/disposed` 移除记录，插件 `ctx.effect` 清理
  已挂 fiber。子代理是独立 Agent，同样各自挂载。
- MCP 子进程：`truss mcp -data <dataDir> [-allow-write]`，**不传 `-addr`**，由
  `<dataDir>/truss.addr` 解析宿主地址；`cwd` 为项目根。配置固定
  `transport:"stdio"`、`serverName`、`toolLoading`、`startupTimeoutMs:15000`、
  `toolCallTimeoutMs:60000`、`failOnStartupError:false`、重连与 on-demand catalog 字段。
- 只给命中显式配置或注册表的 Agent 挂载；没有路由或 `mcp.enabled=false` 不挂。
  `mcp.allowWrite` 决定 `-allow-write`。启用 router 前必须停用/移除 profile 中旧的
  固定实例 `truss-mcp` row，否则 `serverName: truss` 的同名工具会冲突/遮蔽。
- MCP 路由在 Agent 创建时确定；会话中切换 cwd/项目或改项目配置需要新开会话或重载
  router。hook 则每个事件重新解析。

### 5. 安装与 CLI

- `truss hook install --host dsh` 全局生成：hook settings（含 `--route-by-project` 与
  `--instance-dir`）、`truss-claude-hooks-bundle/`、`truss-session-router-bundle/`、
  `truss-dsh-setup.md`。不修改 DSH profile；由 DSH agent 按提示安装两个 bundle。
- `truss instance list|register|unregister` 管理注册表；宿主就绪后自动注册。
- 默认 DSH 版本回退值更新为 `0.4.0-rc.1`；安装提示要求核对实际运行版本并安装官方
  `@deepseek-ai` 包，不使用 latest。
- 版本推进 `v2.7.6-alpha → v2.7.7-alpha`（PATCH +1）；本轮不创建 tag。

## 后果

- 两个同时运行的会话可分别使用自己的 hook 与 MCP：hook 按注册表/配置选择 exe 与
  dataDir；MCP 按 Agent scope 各自连到自己的宿主（Truss 7788 / Bot-Lienis 7777），不再
  互相遮蔽；不再需要为跨 dataDir 编辑临时开 shadow round。
- 新增实例默认只需让宿主启动并写入注册表；旧宿主用 `truss instance register` 补登记。
  普通项目无需手写 `hook.json`；workspace 多项目、未注册实例或显式指定 exe/dataDir 时
  才使用覆盖配置。
- 首次安装/更新 hook bridge 与 MCP router 需要 DSH 安装两个 bundle 并停用旧
  `truss-mcp` row；hook 全局命令与 router bundle 的完整生效可能需要重载/重启 DSH。
  已打开的旧会话可借助新 exe 的隐式路由与 router 的现有 Agent 补挂先工作。
- 代价：DSH profile 多一个本地 router bundle 和按 Agent 的 MCP 子进程（子代理也会各
  自启动一份 `truss mcp`）；每个 Agent 的 MCP 生命周期与 Agent scope 绑定。配置变更
  不会热迁移已有 Agent 的 MCP，需要新会话或重载。
- 注册表/配置可指向项目外 exe，安全性由用户控制；只应对信任的项目与注册表启用。
- 实现与验证记录见 [0108](0108-dsh-instance-registry-mcp-router.md)；文档见
  `docs/agent-hooks.md`、`docs/cli.md`、`docs/quickstart.md`、`docs/mcp.md`。
