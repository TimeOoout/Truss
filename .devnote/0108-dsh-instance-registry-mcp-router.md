# 0108 DSH 实例注册表与按会话 MCP 路由实现（0105 落地）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0108",
  "title": "DSH 实例注册表与按会话 MCP 路由实现（0105 落地）",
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

[0105](0105-dsh-per-project-hook-config.md) 原本覆盖 hook 的每项目 dispatcher；实际使用中
又暴露了 MCP 的同类冲突：DSH profile 的全局 `truss-mcp` row 固定指向 Bot-Lienis 的
`truss.exe` / `.truss`，Truss 仓库会话的 MCP 工具因此全部连到 Bot 实例；反过来 Bot 会话
的 hook 读到 Truss dataDir，看不到 Bot 自己的 round。0105 增补了按会话 MCP 路由与实例
注册表设计，本轮把它和 hook dispatcher、显式覆盖一起落地。

落地时确认两个额外事实：

- Bot 会话的 `cwd` 是 `Bot-Lienis` 根目录，真正的 Truss 项目在 `lienis-assistant/`
  子目录；仅靠向上找 `truss.project/hook.json` 依然定位不到 Bot。
- 当前 DSH `workspace-write` 沙箱禁止 CLI 写用户目录（`~/.truss`），
  因此固定注册目录必须可配置，并让安装命令把该路径同时写进 hook 命令与 router 配置。

## 备选方案

- **把 MCP router 并入现有 hooks bundle**：少一个包，但 hook bridge bundle 已经安装，
  新增 row 需要整包重载；且以后升级 hooks bridge 会牵动 MCP router。拆成独立
  `@local/dsh-truss-session-router`，两包分别安装/更新。采用独立包。
- **只用显式 `hook.json` 路由**：能处理普通项目，但 Bot 类 workspace 根 cwd 需要额外
  配置，新增项目也要手写；采用“实例注册表自动发现 + `hook.json` 显式覆盖”。
- **只用固定用户目录注册表**：正常环境最简单，但当前 DSH 沙箱无法写用户目录，旧
  bridge 也无法获知新 flag。改为默认 `<用户目录>/.truss/instances`，同时支持
  `TRUSS_INSTANCE_DIR` / `-instance-dir`；全局安装把解析后的目录写进 hook 命令与
  router bundle，旧 `--route-by-session` 命令在未显式指定时回退读取
  `<--data>/instances`。本机最初受沙箱限制使用 `Truss/.truss/instances`，随后迁移回
  默认目录 `~/.truss/instances`。
- **MCP 走 `dsh-mcp-manager` / Agent preset / 全局代理**：mcp-manager 是全局平面；
  preset 需要人工切换且改变系统提示/工具前缀；全局代理无法按 Agent 区分。采用
  `dsh-mcp-client` 的 Agent scope（`agent.ctx.plugin`）。
- **`truss serve -daemon` 启动本机宿主**：当前 DSH shell 的作业对象会回收 daemon 子进程；
  live 验证改用 managed background job 跑前台宿主。产品代码不改，记录部署注意。

## 决策

1. **实例注册表（`cmd/truss/instance_registry.go`）**
   - schema `truss.instance/v1`；默认目录 `<用户目录>/.truss/instances`，可被
     `TRUSS_INSTANCE_DIR`、`truss hook --instance-dir`、全局安装的 `-instance-dir`
     覆盖；文件名 `<dataDir-id>.json`。
   - 注册项：`id`、`exe`、`dataDir`、`workspace`、`addr`、`pid`、`version`、
     `updatedAt`。`workspace` 默认取 dataDir 名为 `.truss` 时的父目录。
   - `truss serve` 在 `OnReady` 自动注册；注册持久保留，失败只告警不阻塞宿主启动。
   - 解析时动态读取实例 `<dataDir>/projects/*/root.txt`，忽略 `_old*` 和已失效项目根；
     按“项目内最深根（同项目取最新注册）→ workspace 内唯一项目 → 歧义报错”匹配。
     注册项 exe/dataDir 不可用时明确失败，不静默换实例。
   - 新增 `truss instance list|register|unregister`（REPL 可 dispatch）；旧宿主用
     `register` 补登记。CLI 与宿主通过同一个注册目录解析规则工作。

2. **显式覆盖（`cmd/truss/dsh_project.go` + `hook_install.go`）**
   - `truss hook install --host dsh -dir <项目或工作区> [-project <子项目>]`：
     普通项目写 `truss.project/hook.json`；`-dir` 是 workspace 根时写
     `<workspace>/.truss/hook.json` 并带 `projectDir`。无 `truss.project` 且只有一个
     直接子项目时自动识别；多项目必须 `-project`。
   - schema `truss.hook-project/v1`：`trussExe`（可选）、`projectDir`（工作区配置必填）、
     `dataDir`（必填）、`mcp:{enabled,allowWrite}`（默认 true/true）；相对路径相对路由根
     （项目根或 workspace 根）。重装保留已有 `mcp`；非法配置 fail-closed。
   - 发现优先级：从 cwd 向上，每层 `truss.project/hook.json` 先于 `.truss/hook.json`；
     显式配置先于注册表。`-data` 默认写 `<base>/.truss`，`-exe` 在 base 内写相对路径。
   - `FindProjectRoot` 返回的是 `<root>/truss.project` 目录，安装代码统一取其父目录；
     该语义差异由新增测试覆盖。

3. **Hook dispatcher（`hook_route.go` / `hook.go`）**
   - 新增 `--route-by-project`（全局安装使用）与 `--instance-dir`。dispatcher 读 stdin
     JSON，按 `cwd`/`--dir` 解析显式配置或注册表；命中后以目标 exe 执行
     `hook --host claude-code --route-by-session --data <dataDir> --dir <projectRoot>`，
     转发 stdin/stdout/stderr/退出码。未命中用自身 exe + `--data` 兜底。
   - 子进程环境写 `TRUSS_HOOK_ROUTED=1` 防递归。
   - 旧的 `--route-by-session`（无递归守卫）也走同一隐式路由：未显式 `--instance-dir`
     且 `<--data>/instances/` 存在时把它当注册目录。这样升级前已打开的 DSH 会话无需
     先重启 bridge；DSH 重启后用完整 `--route-by-project` 命令。
   - 路由后仍由原逻辑按 `session_id` 校验 active write round owner。

4. **MCP 会话 router（`cmd/truss/assets/dsh-router/index.js` 内嵌生成）**
   - 独立 bundle `@local/dsh-truss-session-router`（row `truss-dsh-session-router`），
     依赖精确匹配的 `@deepseek-ai/dsh-mcp-client`；`cordis.patch.yml` 配
     `defaultTrussExe`、`registryDir`、`serverName: truss`、`toolLoading: on-demand`、
     `allowWriteByDefault: true`。
   - JS 独立实现与 Go 一致的配置/注册表发现和匹配（cwd 取 `workingDirectory`，回退
     session header）；显式配置 `mcp.enabled=false` 直接跳过，不回落注册表。
   - `agent/created` 时 `agent.ctx.plugin(mcpClient, config)`；`apply` 时给现有 Agent
     补挂；Agent 销毁/插件卸载时清理。子代理各自挂载。
   - 启动 `truss mcp -data <dataDir> [-allow-write]`，不传 `-addr`，由
     `<dataDir>/truss.addr` 解析宿主；MCP 子进程 cwd 为项目根。工具名仍为
     `mcp__truss__*`，但位于各自 Agent scope。
   - 旧全局 `truss-mcp` row 必须停用/移除；新 router 接管 `serverName: truss`。

5. **全局安装与提示**
   - `truss hook install --host dsh` 生成全局 hook settings、hooks bundle、session router
     bundle、`truss-dsh-setup.md`；不修改 DSH profile。默认 DSH 版本回退值更新为
     `0.4.0-rc.1`（Router 要求 DSH >= 0.4.0-rc.1）。
   - 安装提示覆盖：两个 bundle 依赖安装、`plugin_manager install_bundle`、停用旧
     `truss-mcp`、实例注册/补登记、旧 bridge 兼容与重启说明。

6. **测试与文档**
   - 新增 `dsh_project_test.go`、`instance_registry_test.go`、`hook_route_test.go`；
     更新 `hook_install_test.go`（全局安装含 router bundle 与 `--instance-dir`；项目/
     工作区显式配置；多项目 `-project`）、`host_pid_test.go`（OnReady 自动注册与持久化）、
     `newproject_test.go`（embedded docs 新断言）。
   - 更新 `docs/agent-hooks.md`、`docs/cli.md`、`docs/quickstart.md`、`docs/mcp.md`、
     README、`cmd/truss/assets/AGENTS.md.tmpl`、help/REPL 与 ROADMAP；版本推进
     `v2.7.6-alpha → v2.7.7-alpha`（本轮不创建 tag）。

## 后果

- 两个同时运行的会话可各用自己的实例与 dataDir：本机 Truss 会话 MCP 实测
  `status.dataDir` 指向 Truss 实例的 dataDir 且 `plugin_list.source = host`；router 同时为
  Bot 会话启动了 Bot 目录的 `truss.exe` MCP 子进程（与 Truss 的 MCP 进程独立）。
- hook 的双命令路径实测正确：旧 `--route-by-session`（无 `--instance-dir`）和新
  `--route-by-project --instance-dir` 对 Truss cwd 输出 Truss workflows（含当前 write
  round），对 Bot cwd 输出 Bot workflow 清单（`diary-write` 等）。Bot 会话不再因为
  cwd 是 workspace 根而找不到项目。
- 本机最初因 DSH 沙箱不能写用户目录，注册目录暂设在 `Truss/.truss/instances`；随后通过
  单次用户授权的 `danger-full-access` 把两份注册 JSON 写入默认目录
  `~/.truss/instances`，重新生成 hook 设置与 router bundle（
  `--instance-dir` / `registryDir` 均指向默认目录），并重载 `include:truss-dsh-hooks`
  与 `include:truss-dsh-session-router`（均 `application: applied`）。工作区临时注册副本
  已删除；`truss instance list` 不带任何环境变量即可读到两个实例。正常终端安装默认就是
  `~/.truss/instances`，无需额外环境变量。
- 本机 DSH 实装：旧 `include:truss-mcp` 已 `disabled: true`；`@local/dsh-truss-session-router`
  已加入 profile bundles 并 `application: applied`。hook bridge 与 router 均已在默认
  注册目录配置下重载；旧 `--route-by-session` 命令的隐式兼容仍然保留，供其它尚未重载的
  环境使用。
- 运行注意：当前 DSH shell 会回收 `serve -daemon` 子进程；本机宿主 7788 使用 managed
  background job 前台运行。正常终端可使用 `truss serve -daemon`。新宿主若使用自定义注册
  目录，需用同一 `TRUSS_INSTANCE_DIR` 启动，或运行 `truss instance register` 补登记；
  使用默认目录时不需要环境变量。当前后台宿主启动时仍带着早期的自定义
  `TRUSS_INSTANCE_DIR`，若它日后重启可能重新写出工作区副本，但 DSH hook/router 配置已
  指向默认目录，不会使用该副本。
- MCP 路由在 Agent 创建时确定，会话中切换项目/修改配置需新开会话或重载 router；hook
  每个事件重新解析。按 Agent 挂载会增加按 Agent 的 `truss mcp` 进程（含子代理）。
- 注册表/项目覆盖可指向项目外 exe；信任边界由用户控制，只对信任的注册表和项目启用。

## 验证

- `truss run -workflow default .`：run `20261230-054107-67fb` 通过（check / test / vet /
  cross-build / doc-sync / cr / cr-fix / consolidate 全 ok，版本 `v2.7.7-alpha`）。
- `truss run -workflow devnote .`：run `20261230-054146-47cd` 通过
  （records-validate / index-build / recheck）；本记录先写于 devnote 运行前，完成后在
  ROADMAP changelog 同步 run id。
- MCP router 的 Node mock：生成的真实 bundle 在安装 `dsh-mcp-client` 后，
  `router-js-tests: OK`；覆盖实例/显式/workspace 解析、`mcp.enabled=false`、多项目歧义、
  按 Agent 补挂、`agent/created`、卸载清理与 MCP 配置字段。
- Live DSH：当前会话 `mcp__truss__status` 返回 Truss dataDir、`plugin_list` 返回 `source:"host"`；
  `Get-Process` 显示 Truss 与 Bot 各有一个独立 MCP 进程；旧/新 hook 命令对两个 cwd 的
  workflow 输出均正确。
- 默认注册目录迁移后复验：`truss instance list`（不设置 `TRUSS_INSTANCE_DIR`）列出两个实例；
  旧的 `--route-by-session` 与新的 `--route-by-project --instance-dir ~/.truss/instances`
  对 Truss/Bot cwd 均输出正确 workflow；router 重载后 `mcp__truss__status` 仍返回 Truss 的
  dataDir。工作区 `Truss/.truss/instances` 已移除。
- 文档补充：新增内嵌专题 `truss docs dsh-plugin`（`docs/dsh-plugin.md`，MCP `truss://doc/dsh-plugin` 与 `truss://guide/dsh-plugin`），记录 DSH bundle 结构、Cordis 模块/Agent scope 契约、`plugin_manager` 安装与排查，以及 Truss 两个 bundle 的源码与重新生成流程；`truss-dsh-setup.md` 指向该专题。
- 内嵌插件调整：exe 不再内嵌 `site-workflow`（`builtinBundleDirs` 仅保留 `dev-workflow` 与 `cr-ledger`，`truss-plugins/embed.go` 同步收窄）；仓库内 `truss-plugins/timeooout-site-workflow/` 源码保留给 Pages / `page` workflow 构建，`truss build --target=python` 后可单独安装。
- 迁移后 workflow：`truss run -workflow default .` run `20261230-055338-1af2` 通过；
  `truss run -workflow devnote .` run `20261230-055358-97c9` 通过（devnotes 108 /
  journals 118 / index-build changed 0）。
- 相关记录：[0105](0105-dsh-per-project-hook-config.md)、0108；文档与嵌入模板已同步。
