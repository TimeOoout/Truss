# 0105 DSH hook：每项目独立配置与 dispatcher

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0105",
  "title": "DSH hook：每项目独立配置与 dispatcher",
  "date": "2026-12-29",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

DSH 的 hook bridge 是进程级配置：一个 profile 启动时读取一次全局 settings，所有会话
共用；payload 带 `session_id` 和 `cwd`，当前实现按 session/cwd 路由 round，但所有
被管理项目的 round 状态都落在同一个 `--data` 指定的 dataDir 里。

这与 [0100](0100-portable-embedding-.md) 的便携/嵌入式形态冲突：项目可以各带一份
`truss.exe` 和 `.truss`，固定各自版本，无法共用一个 dataDir（同一 dataDir 只允许
一个宿主）。实际使用中，DSH 全局 hook 当初由 Bot-Lienis 的 Truss 安装，指向
`Bot-Lienis/.truss`；在 Truss 仓库编辑时 hook 看不到 Truss 自己 `.truss` 里的
write round，只能临时在 Bot-Lienis 数据目录下为 Truss 项目开一个“shadow round”，
并因此被 Bot-Lienis 的状态目录权限阻塞。

把全局 hook 指向单一 dataDir 或为每个项目重装全局 hook 都不能同时满足“一个 Truss
管多个项目”和“每个项目自带 Truss”。

## 备选方案

- **A. 单一全局 Truss + 共享 dataDir**：安装和使用最简单，但不支持便携/嵌入式项目
  与逐项目版本固定。
- **B. 每项目各装一份全局 DSH hook**：DSH bridge 进程级配置会互相覆盖，且新增/切换
  项目要重启 DSH；不可行。
- **C. 全局只装一次 dispatcher + 每项目/每实例一份配置（采用）**：
  - C1. 只允许项目目录内的 `trussExe`。否决——测试和混合部署会显式指向项目外实例
    （如 Bot-Lienis 的 `truss.exe`），且信任边界由用户负责。
  - C2. `trussExe` 可选；省略时使用全局 Truss 处理 hook，仅项目 `dataDir` 不同。采用。
- **D. 不改 Truss，用户手工维护全局 hook 配置**：每次切换项目或新增实例都要改六处
  命令并重启 DSH，不可持续。

## 决策

1. **每个项目/Truss 实例一份项目级 hook 配置**：路径 `truss.project/hook.json`，
   schema `truss.hook-project/v1`，字段：
   - `trussExe`（可选）：用于执行 hook 的 Truss 可执行文件，允许项目外绝对路径或
     相对路径；不设“必须在项目目录内”的限制。
   - `dataDir`：该项目使用的 Truss 数据目录。
2. **全局 DSH bridge 只装一次**，命令固定为 dispatcher（如
   `truss.exe hook --host claude-code --route-by-project`），不再绑定单个项目路径或
   固定 dataDir。
3. **项目配置由 `truss hook install --host dsh -dir . [-exe ...] [-data ...]`
   写入/更新**，不再覆盖全局 DSH hook 配置；Claude Code 的 `--host claude-code`
   仍走项目级 `.claude/settings.json`。
4. **dispatcher 按 payload `cwd` 找项目根并读取配置**：
   - 配置了 `trussExe`：用该 exe 执行
     `hook --host claude-code --route-by-session --data <dataDir>`，原样转发
     stdin/stdout 与退出码；
   - 未配置 `trussExe`：由 dispatcher 自身的 Truss 以 `<dataDir>` 处理；
   - 找不到项目配置：回退到 dispatcher 自身 exe 与其默认 dataDir（保持现有无配置
     项目的兼容行为）。
5. **新增项目或修改配置不需要重启 DSH**（每次事件读取配置）；只有首次安装全局
   dispatcher 需要重载/重启 DSH。
6. **hook 语义不变**：仍是宿主在事件上执行 Truss hook 命令，由 Truss 读取 round/规则
   并输出 allow/block 或提示词注入。dispatcher 用项目配置的 `trussExe` 只是显式选择
   “由哪个 Truss 实现来跑 hook 逻辑”，不会启动项目源码、插件或任意程序；未配置
   `trussExe` 时不产生额外 exe 启动。不限制项目外路径的信任边界由用户承担。
7. 支持的形态：单宿主共享 dataDir（多项目指向同一 exe/dataDir）、每项目独立
   exe/dataDir、多个项目共用同一个外部 Truss 实例。

## 后果

- 需要实现：`cmd/truss/hook_install.go` 的 DSH 项目级安装与新格式、`hook.go` 的
  `--route-by-project` dispatcher 与配置读取（项目根查找、`truss.project/hook.json`
  解析、子进程转发）、`docs/agent-hooks.md`、`AGENTS.md.tmpl` 以及相关测试；现有全局
  bridge 安装流程要兼容迁移。
- 已安装旧全局 hook 的 profile 需要重新安装一次 dispatcher bridge 并重载 DSH；旧的
  Bot-Lienis 全局 settings 不应再作为唯一路由来源。项目配置生成/迁移前，本仓库及
  其他项目的 round 仍按旧 dataDir 处理。
- 不再需要为跨 dataDir 编辑临时开 shadow round；0104 中 Bot-Lienis 状态目录权限阻塞
  的根因也随之消失。
- 安全边界：项目配置可指向项目外 exe，这是用户显式选择 hook 实现；不会自动执行项目
  源码。文档需提示用户只对自己信任的项目/配置使用，避免在不受信任项目中放置指向
  任意程序的配置。
- 本设计尚未实现；0104 的 010–014 已随 `v2.7.4-alpha` 落地，本设计留待后续版本。
