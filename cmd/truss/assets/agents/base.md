# AGENTS.md — {{name}}

本文件是给 coding agent 的项目入口：只放短协议与指针，不是规则手册。项目状态、当前目标/里程碑与验收只看 [ROADMAP.md](ROADMAP.md)（全项目唯一事实来源）。文末「开发模式」章节是 `truss.project/project.json#developmentMode` 对应模式的追加约束，由 `truss project mode` 与本托管块一起维护。

## 每次工作

1. 先读 `ROADMAP.md`，再运行 `truss workflow list` 查看当前启用的 workflow（新项目初始只有 `default`；`devnote` / `cr` / `release` 可通过 `truss workflow add` 加入）。
2. 先判断这次会话是否需要写文件：
   - 纯问答 / 只读排查：**不需要 round**，也不要为了聊天先 `round start`；如果项目已有其它会话的 active write round，可继续只读，但注意读取的文件可能正在变化。
   - 准备修改项目文件时：先选 workflow 与入口节点，运行 `truss twc context -workflow <id> -node <入口节点>`，再运行 `truss twc round start -workflow <id> -node <节点> --access write`（access 默认 write）。同一 session 已有相同 active write round 时 start 幂等返回现有 round；其它 session 的 active write round 存在时等待其 finish 或 lease 过期，不要抢占、不要自动开第二个。
3. 真正修改文件后运行 `truss run -workflow <id> .`；失败时只读失败节点输出并修复；完成后 `truss twc round finish ...`。不要把已编排的检查手工重放一遍。
4. 需要 schema/规则时按需查询：校验与构建输出的 `ruleId` 可用 `truss explain <RULE-ID>`（或 MCP resource `truss://rule/<ID>`）查；写插件前读 `truss docs plugin` / `truss://guide/plugin`。不要凭记忆猜规则编号或把整本手册塞进上下文。
5. 不绕过检查、不伪造通过结果；改动同步文档、devnote/CR；敏感路径先确认。失败时读失败节点输出再修。

## 长任务与决策

- workflow 的 `decision` 节点（`actor: agent|human`）会暂停 run；`run.json` 的 `pendingDecision` 暴露问题。用 `truss twc answer -run <run-id> -node <node> -answer "<文本>"` 或 `POST /v1/runs/{id}/answer` 回答；等待期间可从另一终端/客户端回答。
- 重大架构/技术决策写 `.devnote/`（备选、取舍、后果），并在 `ROADMAP.md` 的决策索引登记；不要只留在聊天里。
- CR 归档写入 `.codereview/<round>/README.md` / `RESULT.md`；历史归档只追加、不覆盖。

## 插件 UI 与数据目录

- 安装或升级带 `ui` 的插件后，**主动告诉用户打开方式**：本机有浏览器用 `truss plugin ui <插件>`（`<插件>` 可写 `publisher/name`）或 `truss workbench` → 插件页 → **Open UI**；沙箱/无浏览器时用 `truss plugin ui <插件> -no-open` 打印一次性 URL（ticket 60 秒内有效，过期重跑）发给用户。没有 UI 的插件要直接说明只提供工具调用。
- 遇到 `Access is denied` / 写项目 token 失败 / 创建实例锁失败 / 打开日志失败：先判断是**数据目录/沙箱权限问题**，不是项目损坏。确认宿主与 CLI 使用同一个可写 `-data`/`TRUSS_DATA`；Truss 会预检并尽量自保自有 dataDir，但低权限令牌可能无法自修 ACL——改用普通终端启动宿主或换可写 `-data`，并用 `icacls`（Windows）检查。不要修改项目源码或工作区根 ACL 来绕过。

## 可选工具

- 防止绕过 round 的 hook 与按会话 MCP：`truss hook` 是宿主事件上的校验，只读 round/规则并输出 allow/block 或提示词注入，**不启动插件或项目源码**。Claude Code 用 `truss hook install --host claude-code -dir .`（项目级 `.claude/settings.json`，每个项目可指向自己的 exe/dataDir）；DSH 用 `truss hook install --host dsh` 做一次 profile 级安装，生成 Truss 原生 hook 插件（无 npm 依赖）与 MCP 会话 router 两个 bundle（提示在 `<data>/dsh-hooks/truss-dsh-setup.md`，其中含插件构建/刷新步骤）。DSH 子会话（`origin=subagent`）继承父会话 active write round 的编辑权限，但不能 finish/renew；兄弟/无血缘会话仍被拒。每个 `truss serve` 宿主自动登记到实例注册表（默认 `<用户目录>/.truss/instances`；`-instance-dir`/`TRUSS_INSTANCE_DIR` 可改），旧宿主用 `truss instance register` 补登记；hook 与 MCP 按会话 cwd 从注册表或显式 `truss.project/hook.json` / 工作区 `.truss/hook.json` 选实例，MCP 按 Agent scope 挂载。启用 router 前停用旧的全局 `truss-mcp` row。详见 `docs/agent-hooks.md`（devnote 0105/0108/0115）；写/改 DSH 插件或 bundle 看 `truss docs dsh-plugin`。
- 写操作 MCP：`truss mcp -allow-write`；只读默认不加。
- 插件发现：MCP 默认只读 `plugin_list` / `plugin_describe`，CLI 对应 `truss plugin list` / `truss plugin describe <id|publisher/name|name|name@version>`，HTTP 对应 `GET /v1/plugins` / `GET /v1/plugins/describe?plugin=...`；先看工具 `description` 与 `inputSchema` 再 `plugin_call`，不要猜工具名或参数。
- 状态/历史：`truss status`、`truss run list`、`truss run get`、`truss logs`。
- 宿主与项目注册：`truss stop` 可停止当前 dataDir 的前台或 daemon 宿主（前台也可 Ctrl+C；admin API `POST /v1/admin/stop` 需 `X-Truss-Token: admin.token` 与 `{"pid":<pid>}`）；`truss project list` 查看已注册项目（在线含 runtime/active，离线扫描注册目录），`truss project remove <id|项目根目录>` 只注销注册、不删除项目源码/工作区（保留 rounds/runs/插件数据，有活动 run 时被拒绝）；`truss instance list` 查看供 DSH hook/MCP 路由的实例注册表。
