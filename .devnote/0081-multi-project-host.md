# 0081 · 多项目共享宿主（全局插件服务）与并发 run

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0081",
  "title": "多项目共享宿主（全局插件服务）与并发 run",
  "date": "2026-12-21",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-21
- 状态：已落地（2026-12-21：M34 多项目串行；M35 项目级 runtime、按插件 token 路由、跨项目插件 workflow 并发）
- 对应里程碑：M34（多项目共享宿主）、M35（多项目并发 run）

## 背景

单 exe release 后，Truss 不应再是“启动目录的项目宿主”。目标是一个用户级/工具目录级的宿主进程服务多个项目：

- 插件安装一次，由所有项目共享（全局 registry/data）
- 每个项目按自己的 `project.json` 引用插件版本与 permissions / approvals
- 从任意项目目录调用 CLI 都能把项目上下文传给同一个宿主
- `.truss` 不落在用户项目里；默认跟随 exe（可 `-data` / `TRUSS_DATA` 覆盖）

## 决策

### 1. 数据目录与 token 分层

- 数据目录优先级：`-data <dir>` > `TRUSS_DATA` > `<exe 所在目录>/.truss`。所有 CLI 子命令、daemon pid/log、REPL 注入使用同一个解析结果。
- **host admin token**（全局，host 生成）：只用于宿主级操作——安装/卸载/升级全局插件、停止/管理宿主。存放在 `<data>/admin.token`。
- **project token**（按项目，host 生成）：标识一个已登记项目；文件位于 `<data>/projects/<project-id>/project.token`，不写入项目目录。用于该项目的 run、run 查询、申请审批/审批回答。`/v1/logs` 是宿主级日志，仍只允许 admin token（CR-291 契约）。一个项目 token 不能审批另一个项目或安装全局插件。
- 项目 id 用规范化项目根路径的稳定 hash；项目移动路径视为新项目（旧记录可手动清理，不自动迁移 token）。
- **run / 插件能力上下文**：插件是全局共享的，但一次插件调用属于一个 project + run。能力请求与 `permission.request` 必须携带/绑定当前 run 上下文；宿主按上下文选择该项目的 allowlist，并让审批 grant 精确匹配 `runId`。第一版串行阶段由宿主单一活动 run 提供上下文；并发阶段改为每个 run 独立凭据（短生命周期 token / run context），不依赖进程 cwd 或全局 host 字段。

### 2. 项目上下文与版本

- 宿主启动不再绑定当前工作目录的项目；`run` 请求/项目选择显式解析项目根目录（`truss.project/`），并加载对应 `truss.workspace`、ProjectSpec、ApprovalManager。
- CLI 一次性命令默认从 cwd 向上找项目，支持 `-project <dir>` 或 `TRUSS_PROJECT`；REPL 有会话级 `project use <dir>`，不修改宿主全局状态。
- 全局插件 store 保留不可变版本；run 严格按该项目 `project.json` 的 exact version 激活；运行时实例/数据以 project + plugin@version 区分，多个项目引用不同版本时不能按 name 串用。
- `permissions` / `approvals` 按项目隔离；`approvals.approver` 取项目自己的配置。approval 记录带 `projectId`，audit 事件也带 `projectId`。

### 3. 串行优先（M34）与并发（M35）

- **M34（先做）**：单宿主进程 + 全局数据/插件 + 项目 token + 显式项目上下文 + 按项目 policy/approval；一个全局 run 互斥锁保证同一时刻最多一个活动 workflow run（可连续服务不同项目）。批准/审批接口按项目 token 或 host admin + 项目选择工作。这样能先验证多项目共享宿主，不引入跨 run 根目录串写。
- **M35（后做）**：去全局 run 锁；每次 run 分配独立 runId/上下文 token；`project:` / `run:` 根与 capability 请求按 run 解析；支持跨项目并行 run、事件/审批互不串项目；补充并发测试。
- **M35 实现修订（2026-12-21）**：没有新增逐请求的 `X-Truss-Run-Token`，而是采用**项目级 runtime stack**：每个项目缓存自己的 scheduler/host/plugin tokens/Policy/approvals/runMu；同一插件在不同项目 runtime 中是独立实例与独立 plugin token。主 HTTP 按插件 token 路由 capability / plugin.call / bus / permission.request 到所属项目 runtime；每个项目内 run 仍串行，因此该 runtime 的唯一活动 runId 就是上下文，跨项目则并发。这样避免要求所有插件 SDK 在单进程内逐调用透传 run token，同时保持项目 permissions/approvals/runId 隔离。后续若要同一项目内并发多个 run，再引入逐 run 凭据。
- 明确不做：系统服务注册、Windows service、跨用户共享宿主；不做进程级守护/自动重启。

## 后果

- 用户每个项目目录保持干净：只剩 `truss.project/`、`truss.workspace/` 等自描述治理文件；`.truss` 与插件/日志/PID 在 exe 同级（或显式 data dir）。
- 多项目需要显式项目上下文和 token，CLI 自动读取 token 文件，不把 token 放 argv/历史。
- 并发仍需后续 M35 单独实现，不能在 M34 里偷偷把多个 run 放入全局 activeRuns；当前 M34 的互斥是可观察的临时边界。

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
