# DSH 插件与 bundle 编写指南

> 对应版本：v2.7.11-alpha（最后核对 2027-01-02）

本文面向需要**为 DeepSeek Harness（DSH）编写、修改或排查插件**的 agent / 开发者。Truss 自身通过两个本地 DSH bundle 接入 DSH（Truss 原生 hook 插件与按会话 MCP router）；它们的生成器、安装提示与本文对应同一套约定。

> DSH 侧还有随 DSH 安装的 `dsh-doc` skill：涉及 DSH 版本、bundle 模板、Agent preset 或 `plugin_manager` 行为时，优先按它的指引核对运行版本与官方模板。本文只覆盖与 Truss 集成相关的约定，不替代 DSH 自己的文档。

## 1. 基本概念

| 名称 | 含义 |
|---|---|
| profile | 一个 DSH 配置档案（如 `desktop`），有自己的 `package.json`、依赖、`node_modules` 与 `cordis.patch.yml`；同一 profile 下的所有会话共享插件与配置。 |
| bundle | 一个 npm 包，包内 `package.json` 的 `dsh.bundle.patch` 指向一个 Cordis patch 文件。bundle 只是“补丁层”，被选入 profile 后其行会合并进运行配置。 |
| row（行） | Cordis 配置中的一条插件条目：`id`、`name`（模块名或本地包名）、可选的 `config` 与 `disabled`。 |
| plugin（插件模块） | 实际被加载的 ESM 模块；默认导出或导出 `apply(ctx, config)`、`name`、`inject`，也可以是一个函数或带 `apply` 的对象。 |

Truss 的两个 bundle 都由 `truss hook install --host dsh` 在 `<data>/dsh-hooks/` 下生成（默认 `<data>` 为安装版 `truss.exe` 同级 `.truss`）：

- `truss-claude-hooks-bundle/`：包名 `@local/dsh-truss-hooks-bundle`，插入行 `truss-dsh-hooks`，加载 Truss 自带的原生 hook 插件 `index.js`（源码 `cmd/truss/assets/dsh-hooks/index.js`，无 npm 依赖）。它直接监听 DSH 事件并调用 routed `truss hook --host generic`，不依赖 `@deepseek-ai/dsh-hooks-claude-code`，也不生成 `truss-claude-settings.json`。
- `truss-session-router-bundle/`：包名 `@local/dsh-truss-session-router`，插入行 `truss-dsh-session-router`，加载本地 `index.js`，按 Agent 会话 cwd 挂载 Truss MCP。

Truss 不自动修改 DSH profile：它生成 bundle 与安装提示 `truss-dsh-setup.md`，由 DSH agent 核对运行版本、安装依赖并通过 `plugin_manager` 或 **Plugins → Add plugin** 安装。安装提示里同时写了原生 hook 插件的源码位置和重新构建/安装步骤，供 agent 后续维护。

## 2. bundle 目录结构

最小可用的配置型 bundle（只插入一条已有插件的行）：

```text
my-bundle/
├── package.json
└── cordis.patch.yml
```

带自定义代码的 bundle 还需要入口模块、locale 与 icon（供 Plugins 页面展示）：

```text
my-bundle/
├── package.json
├── cordis.patch.yml
├── index.js            # ESM 入口，导出 name / inject / apply
├── locale/en.json
├── locale/zh.json
├── icon.svg
├── node_modules/       # 本地安装的官方依赖（不提交/不随仓库分发）
└── pnpm-lock.yaml      # 建议提交，锁住依赖
```

### package.json

```json
{
  "name": "@local/my-bundle",
  "version": "1.0.0",
  "private": true,
  "type": "module",
  "description": "一句话说明 bundle 做什么",
  "exports": {
    ".": "./index.js",
    "./locale/*.json": "./locale/*.json",
    "./icon": "./icon.svg"
  },
  "files": ["index.js", "cordis.patch.yml", "locale/*.json", "icon.svg"],
  "dsh": { "bundle": { "patch": "./cordis.patch.yml" } },
  "dependencies": {
    "@deepseek-ai/dsh-mcp-client": "0.4.0-rc.2"
  }
}
```

- `dsh.bundle.patch` 必填，指向 bundle 内的 patch 文件；没有它的包会被 `plugin_manager` 判为 `not-bundle`。
- 名称建议用 `@local/...` 私有包名，避免与官方包冲突；profile 的 `dsh.profile.bundles` 记录的是包名，`dependencies` 用 `link:` 绝对路径或 `file:` 指向本地目录。
- 依赖必须**精确锁定**与当前 DSH 运行版本一致的官方 `@deepseek-ai` 包（如 `0.4.0-rc.2`），不要用 `latest` 或宽松范围：DSH 运行时注入的是它自己的那份依赖，版本漂移会导致 peer 不匹配或加载失败。
- 依赖装在 bundle 目录里（`node_modules` 由 pnpm/npm 生成）；pnpm 若报链接/依赖找不到，使用 `pnpm install --config.node-linker=hoisted`。
- `locale/*.json` 形状：`{"meta":{"title":"...","description":"..."}}`；`icon.svg` 是 64×64 左右的简单 SVG。

### cordis.patch.yml

patch 文件是一个 YAML 数组，每一项要么是**覆盖已有行**（按 `id`），要么是 `insert`：插入一组新行。

```yaml
# 覆盖已有行的 config / disabled（按 id 匹配；可用 name 断言模块名）
- id: ui-settings
  config:
    enabled: true

# 插入新行
- insert:
    - id: my-plugin
      name: '@local/my-bundle'
      config:
        serverName: 'my-server'
        enabled: true
```

- `insert` 的每一项是标准 Cordis 行：`id`（profile 内唯一；插件管理器用 `include:<id>` 作 entryId）、`name`（模块名或 bundle 自身包名）、`config`（传给 `apply` 的对象）。
- 行的 `config` 会被目标插件自己的 Schemastery schema 校验；字段名/类型写错会校验失败。安装/修改前先通过 `cordis_inspect` 的 `Config.listConfigs` 查该插件 schema。
- 覆盖项 `disabled: true/false` 控制行是否启用；插件管理器的 toggle 会改写 profile 的 `cordis.patch.yml` 中最后匹配的覆盖项（或追加一项），不要手工维护多份互相矛盾的覆盖。
- `!!js` 表达式（如 `dshHomePath('spills')`）只在 DSH 的 loader 里求值，写普通配置时直接用字符串/数字/布尔值。

## 3. 插件模块契约

一个带代码的 bundle 在 `index.js` 里导出一个 Cordis 插件：

```js
export const name = 'my-plugin'
export const inject = ['tools']

export function apply(ctx, config) {
  // ctx 是 Cordis 上下文：注册工具、监听事件、挂 effect 清理等
  ctx.logger.info(`my-plugin: enabled=${config.enabled !== false}`)
}
```

要点：

- `name`：插件标识，用于日志与 Fiber 记录；建议与 bundle/行 id 对应。
- `inject`：声明依赖的 Cordis 服务。`apply` 运行前这些服务已就绪；缺少依赖时该行会停在等待状态而不是立刻报错。Truss session router 只声明 `inject = ['agents']`（它按需读取 `workingDirectory`、`ctx.logger`）。
- `apply(ctx, config)` 可以是 `async`；在 `apply` 返回/完成后行才算激活。慢操作（如连接 MCP）应在内部处理失败，不要阻塞整个插件树太久；需要阻止启动时再抛错。Truss router 在 `apply` 里返回挂载结果与 `mounts` Map，便于测试检查。
- 注册的监听器、子插件（`ctx.plugin(...)`）与 effect 都随所在 Fiber 销毁自动清理；显式资源（定时器、连接）用 `ctx.effect(() => () => cleanup())` 挂到生命周期上。
- 写文件、读注册表等用 Node 内置模块；注意 DSH 的当前工作目录不一定是你以为的路径，按显式配置/环境变量解析（Truss router 一律用会话 cwd 与注册目录的绝对路径）。
- 需要 Agent 级隔离时：在 `agent/created` 里拿 `agent.ctx`（该 Agent 的私有作用域）挂子插件；不同 Agent 可以各自复用同名 namespace，Agent 销毁时自动 unwind。不要在全局 `ctx` 上挂同一个 `serverName` 的 MCP 客户端——那会在整个 profile 内冲突。

### Truss session router 的关键写法

`cmd/truss/assets/dsh-router/index.js`（由 `truss hook install --host dsh` 写入 `truss-session-router-bundle/index.js`）演示了完整模式：

```js
import * as trussMcpClient from '@deepseek-ai/dsh-mcp-client'
export const name = 'truss-dsh-session-router'
export const inject = ['agents']

export async function applyWith(ctx, rawConfig, mcpPlugin) {
  const mount = async (agent) => {
    const cwd = sessionCwd(ctx, agent) // workingDirectory.get，回退 session header.cwd
    const route = await resolveSessionRouteAsync(cwd, options) // 显式 hook.json → 健康实例注册表
    if (route.skip) return
    const fiber = agent.ctx.plugin(mcpPlugin ?? trussMcpClient, buildMcpConfig(route, options))
    await fiber.await()
  }
  ctx.on('agent/created', async ({ agent }) => { await mount(agent) })
  ctx.on('agent/disposed', ({ agent }) => { /* 清理记录 */ })
  for (const agent of ctx.get('agents')?.list?.() ?? []) await mount(agent) // 激活时补挂现有 Agent
  ctx.effect(() => async () => { /* 卸载时 dispose 所有 fiber */ })
}
```

- `ctx.on('agent/created', ...)` 的初始化监听会被 await，因此 `mount` 完成前 Agent 不会进入下一步；失败要 catch 并日志告警，不能让单个会话的 MCP 连接拖垮 Agent 创建。
- `inject` 里只放 `agents`；`workingDirectory` 通过 `ctx.get('workingDirectory')` 可选读取，未安装该插件时回退到 `agent.session.header.cwd`。
- `resolveSessionRouteAsync` 是实际挂载路径（先核对带 `addr` 实例的 `/healthz`，stale 或无 `addr` 跳过）；同步 `resolveSessionRoute` 仅保留为无健康预检的兼容入口。
- mcp-client 配置是纯数据：`{ transport: 'stdio', serverName, command, args, env, cwd, toolLoading, startupTimeoutMs, failOnStartupError, reconnect, ... }`。要查最新字段用 `cordis_inspect` 的 `Config.listConfigs` 查 `@deepseek-ai/dsh-mcp-client` 的 schema。
- 配置校验（schema、未知字段）出错时 fail-closed：给该会话跳过或报错日志，不要回退到错误实例。

### Truss 原生 hook 插件的关键写法

`cmd/truss/assets/dsh-hooks/index.js`（由 `truss hook install --host dsh` 写入 `truss-claude-hooks-bundle/index.js`）是一个无第三方依赖的 Cordis 插件，可对照学习如何监听根作用域事件、读取 Agent 会话 header 并把宿主事件映射成外部命令结果：

```js
export const name = 'truss-dsh-hooks'
export const inject = []

export function apply(ctx, rawConfig) {
  ctx.on('agent/created', async ({ agent, source, signal }) => {
    // 读取 agent.session.header.parentSession / origin，必要时 agent.inject(userMessage)
  })
  ctx.on('tools/pre-execute', async (exec, next) => {
    // 编辑类工具：调用 routed `truss hook --host generic`；block → { kind: 'deny', reason }
    return next()
  })
  ctx.on('tools/post-execute', async (exec, result, next) => {
    // 附 additionalContexts，或返回 next()
  })
  ctx.on('agent/turn-stopping', async ({ agent, signal }) => { /* 必要时 agent.steer(userMessage) */ })
  ctx.on('subagent/start', (info) => { /* 记录 info.parentSessionId 血缘 */ })
}
```

- 事件与 DSH 0.4.0-rc.2 的运行签名一致：`agent/created` 为 serial `{agent, source, signal}`；`tools/pre-execute` / `tools/post-execute` 为 waterfall `(exec, next)`；`agent/turn-stopping` 为 serial `{agent, turn, signal}`；`subagent/start` 为 emit `(info)`。可用 `cordis_inspect` 的 `Event.listEvents {event}` 核对当前版本。
- 插件只把**编辑类工具**（`/write|edit|patch|notebook|multiedit/i`）转发给 `pre-tool`/`post-tool`；与 Claude Code hook 的 matcher 一致，暂不包含 shell 工具。hook 调用失败、`trussExe` 不可用或输出非法 JSON 时 fail-open（记 warning，不阻断工具），避免 Truss 故障卡死 DSH。
- 输出映射：`session-start` 的 `context` → `agent.inject(message)`；`pre-tool` 的 `block` → `{kind:'deny', reason}`；`post-tool` 的 `message` → `additionalContexts`；`stop` 的 `block` → `agent.steer(message)`。注入消息是冻结的 `{id, role:'user', content:[{type:'text', text}], source:{kind:'truss-hook'}}`。
- 血缘直接取自 `agent.session.header.parentSession` 与 `origin`，`subagent/start` 的 `parentSessionId` 补全多层父子映射（深度上限 16）；只有 `origin === "subagent"` 才把 `parent_session_id` / `ancestor_session_ids` 传给 Truss，`side` / `rewind` 与无血缘 fail-closed。
- 纯逻辑（`attach`、`createLineage`、`parseHookOutput`、`normalizeConfig`、`messageFromText`）通过 `__test` 导出，由 `node cmd/truss/assets/dsh-hooks/hooks.test.mjs` 在不启动 DSH 的情况下覆盖。

## 4. 安装、启停与更新

DSH 通过 `plugin_manager` 工具或 Plugins 页面管理 profile：

| 操作 | `plugin_manager` | 说明 |
|---|---|---|
| 查看插件/行 | `list_plugins`（分页） | 返回 `entryId`、`moduleName`、`enabled`、`fiberPhase`、`readOnlyReason`；只有 `readOnlyReason` 为空的行可启停。 |
| 查看 bundle | `list_bundles` | 返回 profile 的 bundle 选择、行、`enabled`、`installed`、`availability`、错误。 |
| 安装/更新 bundle | `install_bundle { target: "<bundle 目录绝对路径>" }` | 安装并默认启用；新 bundle 追加到 `dsh.profile.bundles` 末尾。安装前核对 DSH 版本与 bundle 依赖一致。 |
| 启停行 | `set_plugin { target: "<entryId>", enabled: true|false }` | 写入 profile 的 `cordis.patch.yml` 覆盖并尝试热应用。 |
| 启停 bundle | `set_bundle { target: "<bundle 包名>", enabled: true|false }` | 只是把 bundle 从 `dsh.profile.bundles` 选出/移除，依赖仍保留。 |
| 移除 bundle | `remove_bundle { target: "<bundle 包名>" }` | 移除依赖与选择；有检查会拒绝移除关键 bundle。 |

- `plugin_manager` 写操作需要 `danger-full-access` 或当次审批；它修改的是**当前 profile**，影响该 profile 的所有会话。
- 修改 bundle 文件（例如重新运行 `truss hook install --host dsh` 生成新的 `index.js`）后，需要让运行中的 DSH 重新加载：`set_plugin` `enabled: true` 对已启用行可能 `changed:false` 但仍 `application: applied` 重新加载；不生效时重载/重启 DSH 或新开会话。Truss 文档里的“重载 hook/router”即此操作。原生 hook 插件的 `agent/created` 注入只在会话创建/恢复时触发，已有会话重载后仍可立即参与 `pre-tool`/`post-tool`/`stop` 校验，但不会自动补发 SessionStart。
- 安装在 `install_bundle` 后若报告依赖未满足/peer 提示，先在该 bundle 目录按 `package.json` 装好官方依赖，再重试 `install_bundle`；不要把第三方依赖混进 bundle。
- 卸载旧 bundle 前确认没有其它行/配置引用它；安装/更新两个当前 bundle，只停用固定实例的 `truss-mcp` 行。旧版 `@local/dsh-truss-hooks-bundle` 曾加载 `@deepseek-ai/dsh-hooks-claude-code` 并读取 `truss-claude-settings.json`；升级时用 `truss hook install --host dsh` 重新生成同包名 bundle（旧 settings 文件会被删除），行模块名变化的实际重装步骤见下一条。若还存在 `@local/dsh-truss-claude-hooks` / `hooks-claude-code-truss` 等旧验证残留，提醒用户先卸载旧 bundle（先取得同意）。
- **同包名、不同行模块名的升级**（0115 实测，DSH 0.4.0-rc.2）：重新生成 bundle 后，直接 `install_bundle` 会返回 `already-installed`；`set_plugin {target:"include:truss-dsh-hooks", enabled:true}` 会返回 `unaddressable`（旧行的模块名 `@deepseek-ai/dsh-hooks-claude-code` 已不在新 bundle patch 中）。此时按顺序调用 `remove_bundle {target:"@local/dsh-truss-hooks-bundle"}` → `install_bundle {target:"<hook bundle 绝对路径>"}`；只移除/重装 hook bundle，不要动 session router。之后 `list_plugins` 应显示 `include:truss-dsh-hooks` 的 `moduleName` 为 `@local/dsh-truss-hooks-bundle`、`enabled:true`、`fiberPhase:"active"`。`plugin_manager` 可能同时返回 `application:"restart-required"`：行可在当前进程 hot-load，但仍应提醒用户重启/重载 DSH 使 profile 配置完全生效；不要手工编辑 profile patch。

## 5. 从零写一个最小 bundle

### 配置型：接入一个 MCP server

1. 建目录，写 `package.json`（`dsh.bundle.patch` 指向 `./cordis.patch.yml`；`dependencies` 不需要，因为 `@deepseek-ai/dsh-mcp-client` 由 DSH 提供/或按版本精确引用）。
2. `cordis.patch.yml`：

```yaml
- insert:
    - id: demo-mcp
      name: '@deepseek-ai/dsh-mcp-client'
      config:
        serverName: demo
        transport: stdio
        command: C:/path/to/server.exe
        args: ['mcp']
        cwd: C:/path/to/project
        toolLoading: on-demand
        startupTimeoutMs: 15000
        failOnStartupError: false
```

3. `plugin_manager install_bundle { target: "C:/path/to/my-bundle" }`；随后 `mcp__demo__load_tools` 或对应工具名可用。
4. 若报 `serverName` 已被占用：profile 里已有同 `serverName` 的全局 MCP 行；改用唯一名称或停用旧行。Truss 的按会话 router 能复用 `truss` 是因为它挂在各自的 Agent scope，而不是全局。

### 代码型：注册工具 / 监听事件

```js
// index.js
export const name = 'demo-guard'
export const inject = ['tools']

export function apply(ctx, config) {
  ctx.on('tools/pre-execute', (exec, next) => {
    if (config.denyTools?.includes(exec.name)) {
      return { kind: 'deny', reason: 'blocked by demo-guard' }
    }
    return next()
  })
}
```

对应 patch：

```yaml
- insert:
    - id: demo-guard
      name: '@local/demo-guard'
      config:
        denyTools: ['dangerous_tool']
```

`tools/pre-execute` 是瀑布事件：返回 `{kind:'deny', reason}` 即拒绝，返回 `next()` 继续；`tools/post-execute` 可做后处理。类似的服务/事件还有 `ctx.tools.register`、`agent/created`、`agent/pre-step` 等，具体签名用 `cordis_inspect` 查 `Event.listEvents` / `Service.listService`。

## 6. 与 Truss 集成：两个 bundle 的源码与重新生成

Truss 自己的 DSH 集成全部由 `truss hook install --host dsh` 生成，源码在仓库里，不需要手工维护 profile 文件：

| 产物 | 源码 / 生成器 |
|---|---|
| 原生 hook 插件 bundle 的 `index.js` | `cmd/truss/assets/dsh-hooks/index.js`（`//go:embed` 进 exe 后由 `cmd/truss/hook_install.go` 传入 `hookinstall.InstallDSHHooks`，`writeDshHookBundle` 原样写出；无 npm 依赖） |
| 原生 hook 插件 bundle 的 `package.json` / `cordis.patch.yml` | `internal/services/hookinstall/dsh_bundle.go` 的 `writeDshHookBundle`（另含 locale / icon；CLI 入口在 `cmd/truss/hook_install.go`） |
| session router bundle 的 `index.js` | `cmd/truss/assets/dsh-router/index.js`（`//go:embed` 进 exe 后由 `cmd/truss/hook_install.go` 传入 `hookinstall.InstallDSHHooks`，生成时原样写出） |
| session router bundle 的 `package.json` / patch | `internal/services/hookinstall/dsh_bundle.go` 的 `writeDshRouterBundle` |
| 安装提示 `truss-dsh-setup.md` | `internal/services/hookinstall/dsh_bundle.go` 的 `dshHookPrompt` |
| 兜底 dataDir / 注册目录 / hook 插件配置 | `internal/services/hookinstall/dsh_bundle.go` 的 `writeDshHookBundle` 与 `InstallDSHHooks`（`trussExe` / `dataDir` / `instanceDir` / `defaultTimeoutMs`） |
| hook 事件/决策映射与子会话血缘 | `cmd/truss/assets/dsh-hooks/index.js`；JS 单测 `cmd/truss/assets/dsh-hooks/hooks.test.mjs`；子会话继承判定在 `cmd/truss/hook.go` |

修改 router 逻辑的流程：

1. 改 `cmd/truss/assets/dsh-router/index.js`（或 `hook_install.go` 的生成器）；路由规则受 `truss.dsh-route/v1` 共享 fixture（`internal/services/dshroute/testdata/dsh-route/cases.json`）约束，需同步 Go `contract_test.go` 与 `router.test.mjs`。
2. 用新 exe 重新运行 `truss hook install --host dsh -exe <新 exe> -data <dataDir> [-instance-dir <注册目录>]`，覆盖生成两个 bundle 与 `truss-dsh-setup.md`。
3. 在 bundle 目录装好官方依赖（`@deepseek-ai/dsh-mcp-client` 等，版本与 DSH 一致）。
4. 用 `plugin_manager install_bundle` 更新 `@local/dsh-truss-session-router`（或 `set_plugin` 重载），按提示停用旧的全局 `truss-mcp` 行。
5. 验证：`node cmd/truss/assets/dsh-router/router.test.mjs` 通过；新开/复用会话的 `mcp__truss__load_tools` 与 `status` 输出应为对应实例的 dataDir（无 `addr` 或带 `addr` 的 stale 实例会被跳过）；hook 用 `truss hook --route-by-project` 对两个 cwd 分别输出正确 workflow。

修改原生 hook 插件逻辑的流程：

1. 改 `cmd/truss/assets/dsh-hooks/index.js`（纯逻辑通过 `__test` 导出），同步 `cmd/truss/assets/dsh-hooks/hooks.test.mjs`；若改子会话继承语义，同时更新 `cmd/truss/hook.go`、`internal/services/hookconfig` 默认模板与 `docs/agent-hooks.md`。
2. 在 Truss 仓库根构建新 exe：`go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=<truss version>" -o bin\truss.exe ./cmd/truss`（或 `scripts/release.ps1 -Tag <tag>`）；随后重新运行 `truss hook install --host dsh -exe <新 exe> -data <dataDir> [-instance-dir <注册目录>]`，覆盖生成两个 bundle 与 `truss-dsh-setup.md`。
3. hook bundle 无 npm 依赖，直接 `plugin_manager install_bundle` 安装 `@local/dsh-truss-hooks-bundle`（包名不变，行 id 仍是 `truss-dsh-hooks`；把 `@deepseek-ai/dsh-hooks-claude-code` 从依赖中移除是预期变化）。若 bundle 已存在且 `install_bundle` 返回 `already-installed`：先尝试 `set_plugin include:truss-dsh-hooks enabled=true`；若返回 `unaddressable`（旧行模块名仍是 `@deepseek-ai/dsh-hooks-claude-code`），按 §4 的顺序 `remove_bundle` → `install_bundle` 重装 hook bundle（不要动 router），然后用 `list_plugins` 确认 `moduleName=@local/dsh-truss-hooks-bundle`、`fiberPhase=active`，并提醒用户重载/重启 DSH。
4. 验证：`node cmd/truss/assets/dsh-hooks/hooks.test.mjs` 通过；新会话收到 `[Truss hook]`；父会话开 write round 后子会话编辑放行、兄弟/无关会话被拒、子会话 Stop 不阻断；可用 `truss hook --event pre-tool --route-by-session` 手工验证判定与模板文案。

相关文档：`truss docs agent-hooks`（路由、实例注册表、`hook.json` 字段与安装流程）、`truss docs dsh-plugin`（本文）、`truss docs mcp`（MCP 工具与资源）。`truss docs` 不带参数列出全部 topic；本文在 MCP 中对应 `truss://doc/dsh-plugin`。

## 7. 排查

- **行没有加载 / 插件不可用**：`plugin_manager list_plugins` 看该 entry 的 `fiberPhase` 与 `readOnlyReason`；`cordis_inspect` 的 `Config.listConfigs` 查行的 schema 与包路径；`list_bundles` 看 bundle 的 `error`。常见原因是依赖版本与 DSH 不一致、peer 依赖未装、`package.json` 缺 `dsh.bundle.patch`。
- **`serverName` 冲突 / 同名工具被遮蔽**：同一 scope 内不能有两个 `serverName` 相同的 mcp-client；Truss 场景先停用旧的全局 `truss-mcp` 行，再启用按会话 router。
- **改了 bundle 不生效**：bundle 目录文件更新后运行中的进程不会自动重读；用 `set_plugin`/`install_bundle` 重载，仍不行则重启 DSH。`package.json`、`cordis.patch.yml` 的修改同理会触发配置重载。
- **原生 hook 不触发 / 子会话没有继承**：先 `plugin_manager list_plugins` 确认 `truss-dsh-hooks` 行处于启用状态，`list_bundles` 查看是否有加载错误；确认 hook bundle 的 `index.js` 已是原生插件（含 `agent/created`、无 `@deepseek-ai/dsh-hooks-claude-code` 依赖）并已重载 DSH。子会话继承要求事件带 `session_origin=subagent` 且 `parent_session_id` / `ancestor_session_ids` 含 round owner；可在父会话开 write round 后，用 `truss hook --event pre-tool --route-by-session` 分别喂入父子会话 payload 验证。若 `agent/created` 已过而只重载了插件，可在新会话复测 SessionStart 注入。
- **权限报错**：DSH shell 沙箱可能禁止写 `<用户目录>` 或 profile；`plugin_manager` 写操作需 `danger-full-access` 或审批。实例注册目录不可写时用 `-instance-dir`/`TRUSS_INSTANCE_DIR` 指向共享可写目录（详见 `truss docs agent-hooks`）。
- **Node/pnpm 版本**：bundle 依赖由 DSH 运行环境的 Node/pnpm 安装；版本以 DSH 实际使用为准，不要依赖系统全局的 node/npm。
- **不要把本机路径写进公开文档/发布说明**：路径、实例 ID、PID、具体项目名属于本机信息；文档只写 `~/.truss/instances`、`<data>/dsh-hooks/` 这类可移植占位。
