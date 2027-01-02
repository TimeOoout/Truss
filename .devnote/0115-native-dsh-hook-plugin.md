# 0115 Truss 原生 DSH hook 插件与子会话 write round 继承

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0115",
  "title": "Truss 原生 DSH hook 插件与子会话 write round 继承",
  "date": "2027-01-02",
  "status": "accepted",
  "milestones": [],
  "roundId": "20270102T060829-8bed812b",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

DSH 的 Agent Teams 会为每个子会话创建独立 Session（各自的 `session_id`），其 `SessionHeader` 带 `parentSession`、`origin: "subagent"` 与 `delegationDepth`。Truss 的 hook 只认 `round.OwnerSessionID == session_id`，因此父会话开 write round 后，被派去编辑同一项目的子会话会被 `preToolOtherOwner` 拒绝，即使父会话本意就是让子会话在同一个检查点里工作。

旧接入方式（0085/0086）通过官方 `@deepseek-ai/dsh-hooks-claude-code` 桥把 DSH 事件翻译成 Claude Code hooks，再执行 Truss 生成的 `truss-claude-settings.json` 命令。该桥的 `base(agent)` 只发送 `session_id`，`SubagentStart/Stop` 也不带 parent；要拿到血缘只能加旁路文件或改上游。同时 0.4.0-rc.2 的桥仍不提供 parent 字段。

2027-01-02 用户明确要求：重新写一个 Truss 原生 DSH hook 插件替换官方桥；在给 agent 看的安装提示/文档里说明如何构建插件；并从最新 main 重新构建替换 `bin/truss.exe`。

## 备选方案

- **A. 保留官方 Claude Code 桥 + 旁路血缘文件**：在 bundle 里再挂一个插件监听 `agent/created`/`subagent/start` 写 `session-lineage.json`，`truss hook` 读取。能工作，但引入第二份状态、清理/并发/迁移成本，且仍然依赖外部桥与 npm 依赖。
- **B. 只改 `truss hook`，放宽到“同项目任意会话有 active write round 就允许”**：实现最省，但破坏多会话隔离，无关会话可写；不采用。
- **C. 给上游 DSH 桥补 `parent_session_id`/`session_origin` 后等待发布**：长期最干净，但需要等上游版本，且仍保留官方桥依赖；作为后续可选项，不作为当前路径。
- **D. Truss 自己写原生 DSH hook 插件，直接监听从事件并读取 `agent.session.header`**：不依赖外部 npm 桥、无旁路状态、可直接拿到 `parentSession/origin` 与 `subagent/start` 的 `parentSessionId`；构建/安装都收口在 Truss 仓库与 exe 内。采用 D。

## 决策

### 1. 原生插件的位置与分发

- 源码：`cmd/truss/assets/dsh-hooks/index.js`（ESM Cordis 插件，`name = 'truss-dsh-hooks'`，`inject = []`）。通过 `//go:embed assets/dsh-hooks/index.js` 嵌入 `truss.exe`。
- 生成器：`internal/services/hookinstall/dsh_bundle.go` 的 `writeDshHookBundle` 将脚本原样写入 `<data>/dsh-hooks/truss-claude-hooks-bundle/index.js`，并生成 `cordis.patch.yml`（行 `truss-dsh-hooks` → `@local/dsh-truss-hooks-bundle`，config 含 `trussExe/dataDir/instanceDir/defaultTimeoutMs`）、`package.json`、locale 与 icon。
- hook bundle **没有 `dependencies`**，安装时不需要 `pnpm install`；router bundle 仍依赖精确版本的 `@deepseek-ai/dsh-mcp-client`。`BridgeVersion` 默认读 `DSH_INSTALL_DIR/package.json`，回退值从 `0.4.0-rc.1` 更新为 `0.4.0-rc.2`。
- 包名仍为 `@local/dsh-truss-hooks-bundle`、行 id 仍为 `truss-dsh-hooks`，以便覆盖升级旧 bundle；`truss hook install --host dsh` 会删除旧的 `truss-claude-settings.json`，不再生成它，也不再写 Claude Code settings matcher。
- 安装提示 `truss-dsh-setup.md` 新增“如何构建 / 刷新插件（给 agent）”章节：说明源码路径、`go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=<truss version>" -o bin\truss.exe ./cmd/truss`（或 `scripts/release.ps1 -Tag <tag>`）、重新运行 `truss hook install --host dsh`、用 `plugin_manager install_bundle` 覆盖安装并重载 DSH；同时明确 hook bundle 不需要 pnpm，router bundle 才需要。

### 2. 事件映射

| DSH 扩展点 | Truss 事件 | 行为 |
|---|---|---|
| `agent/created` | `session-start` | 传 `source` 与血缘；有 `context` 时 `agent.inject(message)` |
| `tools/pre-execute`（编辑类工具） | `pre-tool` | `block` → `{kind:'deny', reason}`；`next()` 放行 |
| `tools/post-execute`（编辑类工具） | `post-tool` | 把 `message` 作为 `additionalContexts` 附回 `next()` 的结果 |
| `agent/turn-stopping` | `stop` | `block` → `agent.steer(message)`；子会话继承不阻断 |
| `subagent/start` | — | 记录 `info.id → info.parentSessionId`，供多层子会话回溯 |

- 编辑类工具 matcher 暂与旧 Claude Code 安装器一致：`/write|edit|patch|notebook|multiedit/i`。`pwsh`/`Bash`/`shell` 不在此列（与现状一致），避免引入新的误报；这是已知边界，若要覆盖 shell 写入需要单独评估 `guardedToolEvent` 与性能。
- 插件调用 `truss hook --host generic --route-by-project --data <兜底 dataDir> --instance-dir <注册目录>`；dispatcher 仍按 `hook.json` → 实例注册表 → 兜底转发，并带 `--route-by-session`。stdout 的 generic JSON（`decision/context/message`）映射回 DSH 决策。
- 失败策略 fail-open：`trussExe` 缺失、spawn 失败、超时、输出非法 JSON 时只记 warning 并继续 `next()`，不让 Truss 故障卡死 DSH；这与旧桥“hook 失败不阻断工具”的行为一致。
- 事件签名按运行中的 DSH 0.4.0-rc.2 通过 `cordis_inspect` 核对：`agent/created` serial `{agent, source, signal}`；`tools/pre-execute`/`tools/post-execute` waterfall `(exec, next)`；`agent/turn-stopping` serial `{agent, turn, signal}`；`subagent/start` emit `(info)`。

### 3. 血缘与子会话写权限

- 插件从 `agent.session.header.parentSession` 与 `origin` 直接读取血缘；`subagent/start` 的 `parentSessionId` 补充多层映射。祖先链深度上限 16，遇到环即停止。
- 只有 `origin === "subagent"` 才发送 `parent_session_id` 与 `ancestor_session_ids`；`side`、`rewind` 与无血缘 fail-closed。
- `cmd/truss/hook.go` 拆分两个判定：
  - `eventOwnsRound`：精确 owner，继续负责 SessionStart owned 模板、Goal 推进、`stopRoundOpen`、goal stage mismatch 等生命周期逻辑；
  - `eventInheritsRound`：仅当 `--route-by-session`、`session_origin == "subagent"`、`session_id != owner`，且 owner 等于 `parent_session_id` 或位于 `ancestor_session_ids` 时成立。
- `pre-tool` 在精确 owner 或继承成立时放行；只有两者都不成立才按其他 owner 拒绝。Goal 相关检查只对精确 owner 生效；继承会话的 `goal` 置空，避免子会话 Stop 推进/阻断父会话目标。
- 继承只授予编辑权限，不改变 round 的 `OwnerSessionID`、fencing、stateVersion；按协议子会话不应调用 `round finish`/`renew`（当前服务端 `finish`/`renew` 仍只校验 fencing，未按 session 强制 owner-only；硬隔离留待后续），也不能 `round start` 抢占（`round start` 的错误文案补充“若你是父会话的子会话，直接在同一 round 内编辑即可，不要另开”）。
- 多子会话并发不在 hook 层做互斥：同一祖先链下的兄弟子会话都可编辑同一 round，由 Agent Teams 任务板/write scope 协调文件级冲突。

### 4. 模板与提示词

`internal/services/hookconfig` 新增模板 key `sessionStartInheritedRound`（共 17 个），默认文案：

> 你是父会话 `{{owner_session}}` 的子会话，继承其 active write round `{{active_round_id}}`（workflow=`{{active_round_workflow}}` node=`{{active_round_node}}`）；直接在该 round 内编辑即可，不要 round start / finish，也不要抢占其他会话的 round。

继承会话的 SessionStart 跳过 `sessionStartWorkflows`，避免再提示它开新 round；其余 read-rounds/goal 段照常按状态渲染（继承会话 goal 为空）。

## 后果

- **正面**：
  - 子会话继承在 owner 校验层实现，父会话的 round/fencing 语义不变，兼容现有 ledger、Goal 与工作台；
  - 去掉官方桥与 `truss-claude-settings.json`，hook 安装不再需要为 DSH 配置 npm 依赖与 PowerShell 命令，安装失败面更小；
  - 血缘直接从 DSH 内存 header 读取，无旁路文件，子会话/嵌套子会话/兄弟会话的行为可单测；
  - 构建/刷新步骤写进 setup prompt 与 `docs/dsh-plugin.md`，后续 agent 可自行重建插件。
  - 工作台 Hooks 页的安装状态改为检测原生 hook bundle（`bundlePresent`/`bundlePath`），不再误报旧 settings 缺失。
- **成本与风险**：
  - 原生插件必须跟随 DSH 事件契约；DSH 升级后需用 `cordis_inspect` 核对签名并重跑 JS 测试；
  - 插件只覆盖编辑类工具，shell 写入仍不由 hook 拦截；
  - 同时激活的多个子会话可能编辑同一路径，需任务板/write scope 协调；hook 不做并发互斥；
  - 旧 profile 里的 `@local/dsh-truss-hooks-bundle` 行模块名仍是 `@deepseek-ai/dsh-hooks-claude-code`，直接 `install_bundle` 会 `already-installed`、`set_plugin` 会 `unaddressable`；需要 `remove_bundle` → `install_bundle` 重装 hook bundle（只动 hook bundle），再确认 `list_plugins` 中行指向 `@local/dsh-truss-hooks-bundle` 且 `fiberPhase=active`，必要时重启 DSH。安装说明已写入 setup prompt 与 `docs/agent-hooks.md` / `docs/dsh-plugin.md`。

## 验证

- JS：`node cmd/truss/assets/dsh-hooks/hooks.test.mjs` 通过（matcher、root/child/grandchild/sibling/side 血缘、SessionStart 注入与 payload lineage、PreToolUse deny/allow/非 guarded 跳过、PostToolUse additionalContexts、Stop steer、`parseHookOutput`、消息形状）。
- Go：`go test ./internal/services/hookinstall ./internal/services/hookconfig ./twc/round -count=1`、`go test ./cmd/truss -run 'Hook|DSH|Install' -count=1` 通过；新增 `TestHookSubagentInheritsParentWriteRound` 覆盖父/子/孙放行、兄弟/无关/side/无血缘拒绝、子会话 SessionStart 文案与 Stop 不阻断；安装测试验证原生 bundle 无依赖、旧 settings 被删除、prompt 含构建说明。
- 真实 DSH 0.4.0-rc.2（2027-01-02）：重新生成 bundle 后，`plugin_manager list_plugins` 中旧行 `include:truss-dsh-hooks` 为 `moduleName=@deepseek-ai/dsh-hooks-claude-code`、`enabled=false`、`readOnlyReason=unaddressable`；`install_bundle` 返回 `already-installed`，`set_plugin` 返回 `unaddressable`；按 `remove_bundle` → `install_bundle` 后该行变为 `moduleName=@local/dsh-truss-hooks-bundle`、`enabled=true`、`fiberPhase=active`，随后 `apply_patch` 经原生插件 `pre-tool` 放行（有 active write round）。`plugin_manager` 返回 `application=restart-required`，因此仍需提醒用户重启 DSH 让 profile 完全生效。
- 文档：`docs/agent-hooks.md`、`docs/dsh-plugin.md`、`docs/quickstart.md`、`docs/workbench.md`、`docs/cli.md`、`docs/architecture.md`、`README.md` 与 `AGENTS.md.tmpl` 同步；CI 增加原生 hook JS 测试步骤。
- 完整门禁：`truss run -workflow default .`（run id 见 ROADMAP 变更记录）。

## 关联

- 0085（内置 workflow 与 hook install）
- 0086（DSH hook bridge）
- 0105（DSH 每项目 hook 配置）
- 0111（Hook 安装不再注册 UserPromptSubmit）
- 0113（DSH 路由单一事实源与注册表概念收敛）
