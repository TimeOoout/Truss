# ROADMAP — Truss

```truss-meta
{
  "schema": "truss.roadmap/v1",
  "updatedAt": "2027-01-02",
  "currentVersion": "v2.7.12-alpha",
  "latestRound": "2027-01-02-02",
  "latestCommit": "b447365b62a27510bdcddad69849289d8ec2fbe8"
}
```

> 本文件是 Truss 的进度、路线与验收基线的唯一事实来源。任何“做到哪了”的问题，以这里为准。
> 更改状态前先改本文件，再改代码。

<!-- BEGIN CR-LEDGER:ROADMAP-TOP -->
- 当前版本：**v2.7.12-alpha**
- 版本名：**Still_Here**
- 发布阶段：**alpha**（v2.7.12-alpha（PATCH +1）：工作台 0117 体验升级——本机回环免登录（工作台与插件 UI 独立直开、短名 302 规范 URL、Sec-Fetch-Site/Origin 与转发头校验；-require-local-auth 强制登录、daemon 与顶层 truss 透传）、Workflow 用途 description 字段与页面展示、Logs 左右分栏（中英文解释词典、2000 条内存窗口 + 200 非 HTTP/100 HTTP 采样、默认隐藏 http.request、asset token 全事件展示层脱敏）、Hooks 分组导航/宽编辑区/UTF-8 字节计数；Workflow runs 页面性能修复（snapshot runs 改轻量摘要，200 条约 920,776→85,233 字节、整份 snapshot 931,055→93,739 字节；默认 50 条 + Load more、展开按需加载/缓存/重试、摘要未变跳过整页重绘）；仓库 default workflow 新增 records-validate、index-check（只检查不写入）与 cr-ledger-check 门禁，cr-ledger 插件升级 1.0.1，docs 版本头/记录 schema/gofmt/插件版本一致性纳入本地门禁；并修复 review 发现（CSRF/会话恢复、no-store、过期 ticket 回退等）。v2-19 已完成；v2 阶段继续 v2-20～v2-22（共享缓存 / 组件包 / 文件访问审计，延后推进）。2027-01-02 在 v2.7.12-alpha 后完成 0116 开发模式批次（v2-23～v2-27：三种开发模式与 AGENTS 托管块、architecture.json/arch-check、decision-gate/review-gate、plugin-check/plugin new、embedded/governance mode-boundary 与 Truss framework dogfooding）；独立 CR 2027-01-02（CR-397～CR-406，P1×1/P2×3/P3×6）由修复提交 b2fad2e（CR-397 二次加固，amend 自 7f6fd8c）修复并验收通过；首轮验收 default workflow 15 节点全通过（20270102-114509-5a52、20270102-114642-e6a3），二次验收在更新 headCommit 为 b2fad2e 后 default workflow 15 节点全通过（run 见 02-acceptance-2.md；更新前 run 20270102-115134-e0d8 按预期 REV-002，详见 .codereview/2027-01-02/01-acceptance-1.md 与 02-acceptance-2.md）；已知边界：EMBED-003/embed-smoke 依赖 0100 未启用、v1 import 边界仅 Go、plugin-check 174 条 warning（0 error）非阻塞；2027-01-02 follow-up CR round `2027-01-02-02`（base `b2fad2e` → head `b447365`，父 `633f82b`）修复 Pages 评审版本元数据（`2027-01-02` README 增 `评审版本：v2.7.12-alpha`）与 Windows M30 selfcheck 外层超时（`repo_workflow_selfcheck.py` 300→1200s，节点预算 test 600s/cross-build 900s/默认 600s 仍生效）；无 P0–P2、1 条 P3 外层预算改进建议（仅记录在 RESULT，不登记 backlog/不新增 finding 编号）；default workflow 最终 15 节点全通过（20270102-130007-fec9，审批/最终确认记录见 `.codereview/2027-01-02-02/RESULT.md`）。）
- 最后核对：2027-01-02
- 验收基线：v2.7.12-alpha 后 0116 开发模式批次（v2-23～v2-27）独立 CR 2027-01-02 验收通过：首轮验收 HEAD `7f6fd8c`、二次验收 HEAD `b2fad2e`（CR-397 残余加固 amend；评审基线 `f6e81ff`，实现基线 `ff66288`）；定向 `go test -count=1`（processgate CR-397/398/401/402、plugincheck、projecttemplates、cmd/truss explain/plugin new/governance）及二次验收 `go test -count=1 -v ./internal/services/processgate -run TestCR397`（含 hex-looking branch 子例）通过；首轮 `bin\truss.exe`（19:28 重建；验收运行 20270102-114509-5a52、20270102-114642-e6a3）与二次验收 `bin\truss.exe`（19:50 重建，SHA256 BF28F625…，宿主 pid 44012）上 default workflow 15 节点全通过；二次验收更新记录前 run 20270102-115134-e0d8 因旧 headCommit 非 amend 后 HEAD 祖先在 decision-gate 按预期 REV-002，更新 headCommit 后 15/15 通过（run 见 02-acceptance-2.md）；CLI 探针（plugin new junction 拒绝 + test_plugin.py 5 用例、governance default workflow GOV-002 拒绝、explain 19 规则）通过；`cr_ledger.py render`/`check` 0 错误（rounds=22, findings=398, fixed=345, p3_backlog=21, policy_blockers=0）；已知边界：EMBED-003/embed-smoke 依赖 0100 未启用、v1 import 边界仅 Go、plugin-check 174 条 warning 非阻塞；2027-01-02 follow-up CR `2027-01-02-02` 验收通过：base `b2fad2e` → head `b447365`（`633f82b` 的 CR 记录 + `b447365` 2 文件修复）；核对 `b447365` 仅改 `.codereview/2027-01-02/README.md` 评审版本与 `repo_workflow_selfcheck.py` timeout 300→1200s；本地 Pages 三步（build_site.py / mkdocs build --strict / check_site.py）全绿（review_rounds=22，source_documents=342，local_links_checked=95634）；旧 README 版本 `—` → 新 `v2.7.12-alpha`；AST OK；嵌套 timeout 仅 120/1200/10 且无 300；default workflow 15/15 通过（20270102-130007-fec9；review-gate 基线 `b447365`、`latestAcceptedCR=2027-01-02-02`）；`cr_ledger.py check` rounds=23/findings=398/fixed=345/p3_backlog=21/policy_blockers=0；P3 外层预算（1200s < 节点预算之和 ≥2700s）作为后续改进建议记录，不登记 backlog、不新增 finding 编号。
<!-- END CR-LEDGER:ROADMAP-TOP -->

- 阶段：**v2 受控协作与工作台**（v2.7 版本段已验收收口）
- 当前目标：`v2.7.12-alpha` 后的开发模式批次（`v2-23`～`v2-27`）已实现并通过独立 CR `2027-01-02` 验收（[0116](.devnote/0116-development-modes.md)：模式声明/AGENTS/CLI、`architecture.json`/`arch-check`、决策记录与大改 CR 门禁、插件规范/脚手架、embedded/governance 边界与 Truss framework dogfooding；CR-397～CR-406 全部修复，修复提交 `b2fad2e`；follow-up CR `2027-01-02-02` 修复 Pages 与 Windows CI，提交 `b447365`）；`v2-20`～`v2-22`（共享缓存 / 组件包 / 文件访问审计）保持延后，v2 全部完成后再进入 v3（TWC L2/L2.5）。

## 0.1 文档规则

- 进度只写本文件；README / docs 不重复维护“已完成”清单。
- 架构、语义、路线取舍先写 `.devnote/`；CR findings 与验收写 `.codereview/`，事实源是 `.codereview/ledger.json`。
- 文件头版本只记最后实质编辑该文件的版本，不随发版批量升版；编码 / 文件头 / 测试约定见 [CONVENTIONS.md](CONVENTIONS.md)。
- **未规划的想法只进 [docs/notes.md](docs/notes.md)，不写进本文件**；写进本文件的条目必须已经进入阶段目标或里程碑。
- agent 开工 / 收工与 workflow 选择见 [AGENTS.md](AGENTS.md)。

## 0.2 版本与流程

- **版本规则**：`alpha` / `beta.N` / `beta` / `rc.N` / `rc` / `release`；阶段内修复与小更新按 `PATCH +1`；版本号与阶段名不自动对应。
- **当前版本链**：`v2.7.0-beta`（v2.7 版本段发布）→ `v2.7.1-alpha`（0101 控制台）→ `v2.7.2-alpha`（收口修复）→ `v2.7.3-alpha`（验收后补丁 + release 自动化）→ `v2.7.4-alpha`（009–014 反馈与 hook 文档）→ `v2.7.5-alpha`（017/018 反馈、MCP 文档与项目注册管理）→ `v2.7.6-alpha`（016 插件发现：MCP/HTTP/CLI 对齐）→ `v2.7.7-alpha`（DSH 实例注册表与按会话 hook/MCP 路由）→ `v2.7.8-alpha`（dsh-plugin 内嵌指南与移除内嵌 site-workflow）→ `v2.7.9-alpha`（实例注册表 019/020 修复）→ `v2.7.10-alpha`（0088/0111–0114 收口、DSH 路由旧兼容清理、文档与工作台/插件 UI 修复）→ `v2.7.11-alpha`（原生 DSH hook 插件与子会话 write round 继承、旧 bundle 重载指引、devnote 0116 归档与 CI 修复）→ `v2.7.12-alpha`（当前：工作台 0117 本机免登录与体验升级、Workflow runs 性能修复、记录/台账门禁与 cr-ledger 1.0.1）。
- **开工 / 收工**：按 [AGENTS.md](AGENTS.md) 选择 workflow；`truss twc context -workflow <id> -node <入口>` → `truss twc round start ...` → 修改 → `truss run -workflow <id> .` → `truss twc round finish ...`。
- **质量门禁**：`gofmt` 无输出、`go vet ./...`、`go test ./...`、`GOOS=linux go build ./...` 全通过；Windows + Linux CI；default workflow、`truss roadmap check` 与 `cr_ledger.py check` 通过。

### 0.2.1 阶段与版本不是一回事

- **阶段**是能力规划坐标：`v1` 地基、`v2` 受控协作与工作台、`v3` 规划、`v4` 产品化；它们是规划代号，不是 semver，**和版本号没有自动对应关系**。
- **版本**是发布坐标：`v2.7.0-beta`、`v2.7.1-alpha`、`v2.7.2-alpha` 等；同一个阶段可以发布多个版本。
- 当前**阶段**是 v2，当前**版本**是 v2.7.12-alpha；`v2.7` 收口 ≠ v2 阶段完成。

### 0.2.2 新阶段边界

只有出现**新的用户可见能力类别**、**对外契约扩展**或**跨多个切片的阶段交付**，才在 ROADMAP 显式声明新阶段并 `MINOR +1`；否则按 `PATCH +1`。当前声明的阶段是 **v2**（v2.7 版本段已验收收口，继续 v2 后续增强）。

## 路线速览

| 阶段（规划，不是版本号） | 目标 | 状态 |
|---|---|---|
| **v1 地基** | 插件可信安装、能力边界与可运行：Gate/Repair、能力网关、exec/wasm/Python 运行时 | 已完成（rc 收尾，未发 release） |
| **v2 受控协作与工作台** | TWC L1、项目与工作流、多插件调用、MCP、插件 Web UI、本地工作台 / 受控控制台 | **当前阶段**；v2.7 已验收收口，继续 v2 增强 |
| **v3 规划** | TWC L2/L2.5：模板化 DAG 合成、受约束缺口展开 | 未开始 |
| **v4 产品化** | 来源可信、分发 / 云编译、学习型代价模型 | 未开始 |

### 当前断点

- **v2.7 已验收收口**：里程碑 `v2-15`～`v2-18`；第十九轮 CR-375～CR-383 于 2026-12-28 验收通过，记录见 [01-acceptance-1.md](.codereview/2026-12-25/01-acceptance-1.md)；当前版本 `v2.7.12-alpha`。
- **v2 尚未结束**：`v2-19` 已完成（0087/0088/0103 均 accepted）；`v2-23`～`v2-27` 三种开发模式已实现并通过独立 CR `2027-01-02` 验收（0116 accepted，framework 含决策记录与大改 CR 门禁）；`v2-20`～`v2-22`（共享缓存 / 组件包 / 文件访问审计）保持延后，之后才进入 v3（`v3-01`～`v3-03`）。
- **当前补丁批次**：`v2.7.12-alpha` 发布工作台 0117 体验升级（本机回环免登录与插件 UI 独立直开、Workflow 用途说明、Logs 双栏与中英文解释、Hooks 分组宽编辑区）与 Workflow runs 性能修复（轻量摘要、首屏 50 条、详情按需加载、摘要未变跳过重绘），仓库 default workflow 增加 records-validate/index-check/cr-ledger-check 门禁（cr-ledger 1.0.1）；`v2.7.11-alpha` 将 DSH hook 桥替换为 Truss 原生插件并支持子会话继承父会话 write round，补齐插件构建/刷新与旧 bundle 重载指引，归档 devnote 0116（draft），修复 CR ledger README 生成物与 `hookinstall` 覆盖率基线；`v2.7.10-alpha` 收口 0088 workflow inputs/RoundJournal、0111–0114 架构健康批次与全量文档/工作台修复；`v2.7.9-alpha` 为实例注册表 019/020 修复；使用反馈 009–018 留在前序版本（见变更记录）。
- **当前开发批次**：`v2-23`～`v2-27` 已按 [0116](.devnote/0116-development-modes.md)（accepted）实现并通过独立 CR `2027-01-02` 验收（CR-397～CR-406 全部修复；修复提交 `b2fad2e`，首/二次验收记录见 [.codereview/2027-01-02/](.codereview/2027-01-02/RESULT.md)）：模式声明与脚手架、framework 架构规则、决策记录与大改 CR 门禁、插件规范与脚手架、embedded/governance 专属检查与 Truss dogfooding；开发模式优先于延后的 `v2-20`～`v2-22`。
- **未规划想法**（不构成本文件路线）：临时、尚未排期的条目只记在 [docs/notes.md](docs/notes.md)。

## 里程碑

> 编号规则：`<阶段前缀>-<两位序号>`；`v1`、`v2`、`v3`、`v4` 是**规划阶段**，不是版本号。同一阶段内只追加、不复用、不跨阶段重排。`v2.7` 是 v2 阶段内的版本段，其交付拆为 `v2-15`～`v2-18`，不单独开一套编号。
> 状态取值：`已完成` / `进行中` / `未开始` / `延后`。

### v2 —— 当前阶段（未完成）

| 里程碑 | 归属 | 状态 | 成果 / 验收 |
|---|---|---|---|
| v2-15 | v2.7 | 已完成 | 插件 Web UI：manifest `ui`、单端口壳页 + sandbox iframe + CSP、ticket→cookie、调用记录（0096） |
| v2-16 | v2.7 | 已完成 | Round 生命周期与 access：锁迁 dataDir、惰性 round、read/write access（0097、0098） |
| v2-17 | v2.7 | 已完成 | 只读工作台：登录会话、Origin / CSRF、双语看板（0099） |
| v2-18 | v2.7 | 已完成 | 工作台受控控制台：审批 / 停止 run、Rounds / Runs、插件管理、Hooks、Goals、SSE（0101） |
| v2-19 | v2 后续 | 已完成 | 项目与工作流：TWC 项目、WorkflowDAG、runs 与项目激活；0088 workflow inputs / RoundJournal 收尾（0087/0088/0103 均 accepted） |
| v2-20 | v2 后续 | 延后 | 共享缓存；v2.7 收口后继续推进 |
| v2-21 | v2 后续 | 延后 | 组件包；v2.7 收口后继续推进 |
| v2-22 | v2 后续 | 延后 | 文件访问审计；exec 边界仍为目录约定 + SDK 上报，v2.7 收口后继续推进 |
| v2-23 | v2 后续 | 已完成 | 开发模式声明与脚手架（0116 切片 0）：`developmentMode`、`MODE-001`、AGENTS base+overlay 托管块、`quickstart/new project/project init --mode`、`truss project mode`；旧项目缺省 governance |
| v2-24 | v2 后续 | 已完成 | framework 架构规则（0116 切片 1）：`architecture.json` v1、`arch-check`（`ARCH-*`）、`MODE-002/003`、default workflow 接入与 `truss explain` |
| v2-25 | v2 后续 | 已完成 | framework 决策与大改 CR 门禁（0116 切片 2）：`decision-gate`/`review-gate`、`DEC-*`/`REV-*`、git 基线与独立 CR 验收、AGENTS/default workflow 集成 |
| v2-26 | v2 后续 | 已完成 | framework 插件规范与脚手架（0116 切片 3）：`SCHEMA-*`/`DOC-*`/`SIZE-*`、`truss plugin new`、第一方插件合规；export/plugin-contract 待导出能力落地 |
| v2-27 | v2 后续 | 已完成 | embedded/governance 专属检查与收口（0116 切片 4）：`EMBED-*`/`GOV-*`、模式切换检查、Truss dogfooding；embed-smoke 依赖 0100 |

**v2.7 收口 ≠ v2 结束**：`v2-15`～`v2-18` 是 v2.7 版本段的交付；`v2-19` 已收尾，`v2-23`～`v2-27`（0116 三种开发模式，framework 含决策/CR 门禁）已实现并通过独立 CR `2027-01-02` 验收，`v2-20`～`v2-22`（共享缓存 / 组件包 / 文件访问审计）保留延后，之后才进入 v3。
v2.7 版本段验收：第十九轮 CR-375～CR-383 于 2026-12-28 验收通过、本轮闭合；全量测试、vet、Linux build、default workflow 与真实浏览器 smoke 通过。

### 尚未开始：v3 与 v4

| 里程碑 | 归属 | 状态 | 目标 / 验收 |
|---|---|---|---|
| v3-01 | v3 | 未开始 | TWC L2：模板选择 + 有限澄清 + 候选 DAG + Gate 回流 + benchmark |
| v3-02 | v3 | 未开始 | TWC L2.5：组合已有插件，必要时受约束合成；预算与白名单 |
| v3-03 | v3 | 未开始 | LLM 语义检查与确认 UX：只出建议，不替换确定性判定 |
| v4-01 | v4 | 未开始 | 本地签名 / 来源标记；先于插件市场 |
| v4-02 | v4 | 未开始 | 云编译；依赖账号 / 服务端，独立产品面 |
| v4-03 | v4 | 未开始 | 发布者签名与插件市场；签名先行，市场 / 支付押后 |
| v4-04 | v4 | 未开始 | 学习型代价模型；只调参数与建议，不替代 Gate |

v3 验收指标：benchmark 任务集、首次过 Gate 率、修复轮数、澄清问题数、缺口展开成功率与预算合规率。

<details>
<summary>已完成里程碑（v1 地基与 v2 基础能力）</summary>

### v1 —— 地基（v1-01～v1-10）

| 里程碑 | 归属 | 状态 | 结果 |
|---|---|---|---|
| v1-01 | v1 | 已完成 | 算法内核（manifest / graph / gate / repair）：依赖图、Gate 与 Repair 确定性检查 |
| v1-02 | v1 | 已完成 | HTTP 接口与演示页：本地 HTTP、嵌入页、结构化诊断 |
| v1-03 | v1 | 已完成 | exec 运行时：子进程 + 本机 HTTP |
| v1-04 | v1 | 已完成 | 调度器：Kahn 分层并发、失败回滚、逆序停止 |
| v1-05 | v1 | 已完成 | 注册表与安装流程：原子索引、哈希核对、zip 安全安装 |
| v1-06 | v1 | 已完成 | 日志与崩溃转储：轮转日志、启动快照、崩溃现场 |
| v1-07 | v1 | 已完成 | exec 目录隔离：工作目录 + 数据目录约定（非强制隔离） |
| v1-08 | v1 | 已完成 | Go SDK 与 `truss build`：SDK、exec/wasm/python 打包、工具链下载 |
| v1-09 | v1 | 已完成 | 能力网关与授权：路径前缀读写授权、SDK 桥、审计 |
| v1-10 | v1 | 已完成 | v1 验收：rc 收尾，未发 release |

### v2 —— 基础能力（v2-01～v2-14）

| 里程碑 | 归属 | 状态 | 结果 |
|---|---|---|---|
| v2-01 | v2 基线 | 已完成 | wasm 运行时：wazero / WASI、能力桥、Call / 总线 |
| v2-02 | v2 基线 | 已完成 | Python SDK：解释器 / venv、标准库 SDK、构建打包 |
| v2-03 | v2 基线 | 已完成 | MCP 接入：治理面与 round / twc 工具 |
| v2-04 | v2 基线 | 已完成 | 工作区：`truss.workspace/` 与离线校验；运行时部分已由 0082 解绑 |
| v2-05 | v2 基线 | 已完成 | 跨插件调用：`sdk.Call`、事件总线、TWC planner 入口 |
| v2-06 | v2 基线 | 已完成 | 插件配置：项目级 config 合并与 SDK 交付 |
| v2-07 | v2 基线 | 已完成 | TWC L1：schema、`project check`、自举 |
| v2-08 | v2 基线 | 已完成 | dev-workflow 模板：自举开发流与项目模板 |
| v2-09 | v2 基线 | 已完成 | 多会话检查点协议：round / lease / fencing / context pack |
| v2-10 | v2 基线 | 已完成 | 单 exe 项目起步：new / quickstart / template / `roadmap check` |
| v2-11 | v2 基线 | 已完成 | 权限申请与审批：capability approval 通道 |
| v2-12 | v2 基线 | 已完成 | 交互 REPL 与后台宿主：REPL、daemon |
| v2-13 | v2 基线 | 已完成 | 多项目共享宿主：项目隔离与串行 run |
| v2-14 | v2 基线 | 已完成 | 多项目并发 run：项目级 runtime、跨项目并发 |

</details>

## Workflows

| workflow | 用途 | 链路 |
|---|---|---|
| [default](truss.project/workflows/default.json) | 日常改动、发布前门禁 | project-check → go-test → go-vet → cross-build → doc-sync → records-validate → index-check → cr-ledger check → cr → cr-fix → consolidate |
| [cr](truss.project/workflows/cr.json) | CR 评审 / 验收（含 human decision） | project-check → review → records-validate → human-accept → cr-result → index-build → doc-sync → recheck |
| [devnote](truss.project/workflows/devnote.json) | 决策记录 | project-check → write-devnote → records-validate → index-build → recheck |
| [page](truss.project/workflows/page.json) | 主页 / 站点生成与校验 | project-check → doc-sync → site-build → site-check |

## 决策

决策理由与备选方案在 `.devnote/`；新决策用 `devnote` workflow 记录。以下索引由 `index-build` 自动生成，按日期倒序。

<details>
<summary>展开决策索引（自动生成）</summary>

<!-- BEGIN RECORDS:ROADMAP-DECISIONS -->
| devnoteId | date | title | status | roundId | crIds | milestones |
|---|---|---|---|---|---|---|
| [0117](.devnote/0117-workbench-local-access-and-ux.md) | 2027-01-02 | 工作台体验升级：本机免登录、插件 UI 独立访问、Workflow 用途说明、Logs 双栏与 Hooks 编辑区 | accepted | 20270102T081030-3128787a | — | — |
| [0116](.devnote/0116-development-modes.md) | 2027-01-02 | 三种开发范式与 framework 模式 agent 自动开发约束 | accepted | 20270102T095830-2eb019b4 | — | v2-23, v2-24, v2-25, v2-26, v2-27 |
| [0115](.devnote/0115-native-dsh-hook-plugin.md) | 2027-01-02 | Truss 原生 DSH hook 插件与子会话 write round 继承 | accepted | 20270102T060829-8bed812b | — | — |
| [0114](.devnote/0114-maintainability-baseline.md) | 2026-12-30 | 可维护性基线：测试覆盖、热点文件与文档事实源校验（架构健康 03） | accepted |  | — | — |
| [0113](.devnote/0113-dsh-routing-single-source.md) | 2026-12-30 | DSH 路由单一事实源与注册表概念收敛（架构健康 02） | accepted |  | — | — |
| [0112](.devnote/0112-cmd-boundary-and-layering.md) | 2026-12-30 | cmd/truss 边界治理与分层门禁扩展（架构健康 01） | accepted |  | — | — |
| [0111](.devnote/0111-hook-install-session-start-only.md) | 2026-12-30 | Hook 安装不再注册 UserPromptSubmit：会话级注入替代每 step 重复注入 | accepted | 20261230T094850-d23fd574 | — | — |
| [0110](.devnote/0110-instance-registry-019-020-fixes.md) | 2026-12-30 | 实例注册表 019/020 修复：可观测注册失败、实时核对与写入回退 | accepted | 20261230T072149-8fde4390 | — | — |
| [0109](.devnote/0109-embedded-dsh-plugin-guide-and-drop-builtin-site-workflow.md) | 2026-12-30 | 内嵌 DSH 插件指南与移除内嵌 site-workflow（v2.7.8-alpha 补丁） | accepted | 20261230T062126-10ff34b3 | — | — |
| [0108](.devnote/0108-dsh-instance-registry-mcp-router.md) | 2026-12-30 | DSH 实例注册表与按会话 MCP 路由实现（0105 落地） | accepted | 20261230T051707-bab80c50 | — | — |
| [0105](.devnote/0105-dsh-per-project-hook-config.md) | 2026-12-30 | DSH hook 与 MCP：实例注册表、按项目覆盖与按会话路由 | accepted | 20261230T051707-bab80c50 | — | — |
| [0107](.devnote/0107-mcp-plugin-discovery-016.md) | 2026-12-29 | 016 插件发现：MCP plugin_list/plugin_describe 与 HTTP/CLI 对齐 | accepted | 20261229T144939-9265a29c | — | — |
| [0106](.devnote/0106-feedback-017-018-ui-asset-token-and-project-registry.md) | 2026-12-29 | 017–018 反馈：插件 UI 资源令牌、项目注册管理与 MCP 文档入口 | accepted | 20261229T144011-97acaa06 | — | — |
| [0104](.devnote/0104-plugin-runtime-state-feedback.md) | 2026-12-29 | 009–014 反馈：插件运行时、数据目录与注册表恢复 | accepted |  | — | — |
| [0103](.devnote/0103-roadmap-milestone-numbering.md) | 2026-12-27 | 里程碑编号：阶段前缀独立序号；v2.7 归入 v2 阶段 | accepted |  | — | v2-19 |
| [0102](.devnote/0102-wasm-host-network.md) | 2026-12-27 | wasm 宿主联网能力（net.out）与 SDK HTTP 代理 | draft |  | — | — |
| [0101](.devnote/0101-workbench-control-p.md) | 2026-12-25 | 工作台从只读看板升级为受控控制台 | accepted |  | — | — |
| [0100](.devnote/0100-portable-embedding-.md) | 2026-12-24 | 便携嵌入形态、项目插件分发与 Truss 开发包 | accepted |  | — | — |
| [0099](.devnote/0099-workbench-and-workb.md) | 2026-12-24 | 工作台页面与工作台登录会话（替代 demo 页） | accepted |  | — | — |
| [0098](.devnote/0098-lazy-round-and-acce.md) | 2026-12-24 | Round 惰性启动、access 模式与活跃写提示 | accepted |  | — | — |
| [0097](.devnote/0097-round-lock-in-datad.md) | 2026-12-24 | rounds.lock 迁入 dataDir，移除项目 .truss 目录 | accepted |  | — | — |
| [0096](.devnote/0096-plugin-web-ui.md) | 2026-12-24 | 插件 Web UI：包内静态页、真实实例路由、单端口沙箱与调用记录 | accepted |  | — | — |
| [0095](.devnote/0095-dsh-multi-session-hook.md) | 2026-12-24 | 多会话独立 DSH Hook：全局单桥与会话路由 | accepted |  | — | — |
| [0094](.devnote/0094-internal-layer-grouping.md) | 2026-12-23 | internal 按层分组目录方案 | accepted |  | — | — |
| [0093](.devnote/0093-refactor-wiring-reg.md) | 2026-12-23 | 重构接线丢失防护与真实依赖测试 | accepted |  | — | — |
| [0092](.devnote/0092-app-split-and-host-layering.md) | 2026-12-22 | internal/app 拆分与宿主分层收口 | accepted |  | — | — |
| [0091](.devnote/0091-architecture-maintenance.md) | 2026-12-22 | 架构维护与周期收口（功能—收口—功能） | accepted |  | — | — |
| [0090](.devnote/0090-auto-context-pack.md) | 2026-12-22 | 自动生成短项目上下文包 | draft |  | — | — |
| [0089](.devnote/0089-standalone-plugin-direct-call.md) | 2026-12-22 | Standalone 插件直调契约 | draft |  | — | v2-05 |
| [0088](.devnote/0088-workflow-io-and-round-journal.md) | 2026-12-22 | Workflow IO 字段清理与 Round 决策动作日志 | accepted |  | — | v2-19 |
| [0087](.devnote/0087-records-contract-and-workflow-order.md) | 2026-12-22 | 记录契约与标准 Workflow 顺序 | accepted | 20261222T040108-9255f865 | — | v2-19 |
| [0086](.devnote/0086-dsh-hook-bridge.md) | 2026-12-22 | DSH Hook Bridge 接入与安装命令修正 | accepted |  | — | — |
| [0085](.devnote/0085-builtin-workflows-and-hook-install.md) | 2026-12-22 | 内置 devnote/cr 门禁与 Hook 安装 | accepted |  | — | — |
| [0084](.devnote/0084-agent-goal-loop-and-outbound.md) | 2026-12-21 | 按 Workflow 反复驱动 Agent：Hook 目标循环（A，当前）与 Truss Outbound 编排（B，v3） | accepted |  | — | — |
| [0083](.devnote/0083-same-project-concurrency-draft.md) | 2026-12-21 | 同项目并发 run/round（v2+ 草案） | draft |  | — | — |
| [0082](.devnote/0082-host-projects-runtime-stack.md) | 2026-12-21 | Host / ProjectContext / RuntimeStack 目标架构与所有权重整（设计稿） | accepted |  | — | — |
| [0081](.devnote/0081-multi-project-host.md) | 2026-12-21 | 多项目共享宿主（全局插件服务）与并发 run | accepted |  | — | — |
| [0080](.devnote/0080-repl-and-daemon.md) | 2026-12-21 | 交互 REPL 与后台宿主（`truss serve -daemon` / `truss stop`） | accepted |  | — | — |
| [0079](.devnote/0079-runtime-permission-approval.md) | 2026-12-20 | 插件运行时权限申请与 agent/human 审批通道 | accepted |  | — | — |
| [0078](.devnote/0078-single-exe-bootstrap.md) | 2026-12-20 | 单 exe 项目起步（release 收口）：语言无关 starter、ROADMAP SSOT、可选 workflow 与模板导入导出 | accepted |  | — | — |
| [0077](.devnote/0077-m14-closeout-hooks-decisions.md) | 2026-12-20 | 收口到对外 release：M14 范围、agent hook 与 workflow decision | accepted |  | — | — |
| [0076](.devnote/0076-cr-ledger.md) | 2026-12-20 | CR 台账单一事实源与冷热分层 | accepted |  | — | — |
| [0075](.devnote/0075-runs-cache.md) | 2026-12-20 | runs 缓存上限 runsCacheMaxBytes 与旧 runs 归档 | accepted |  | — | — |
| [0074](.devnote/0074-breaking-m4-layout.md) | 2026-12-20 | v2.4.0-alpha 破坏性布局：移除 workflow.dag.json、runs 命名空间 | accepted |  | — | — |
| [0073](.devnote/0073-multi-workflow.md) | 2026-12-20 | 一个 project 多条 workflow | accepted |  | — | — |
| [0072](.devnote/0072-wasi-handle-fs-quota.md) | 2026-12-19 | WASI 句柄式只读 FS 与资源配额 | accepted |  | — | — |
| [0071](.devnote/0071-round-protocol-slice.md) | 2026-12-19 | M30 第一片：project 级 stateVersion + round start/finish | accepted |  | — | — |
| [0070](.devnote/0070-cr-127-130-131.md) | 2026-12-19 | CR-127/130/131 收尾（全部剩余项闭合） | accepted |  | — | — |
| [0069](.devnote/0069-cr-remaining-fixes-2.md) | 2026-12-19 | 第七轮 CR 剩余项清理（二） | accepted |  | — | — |
| [0068](.devnote/0068-cr-remaining-fixes.md) | 2026-12-19 | 第七轮 CR 剩余项清理（非 P1） | accepted |  | — | — |
| [0067](.devnote/0067-demo-web-hosted.md) | 2026-12-19 | demo-web 同源托管（/demo/）并删除旧内嵌页 | accepted |  | — | — |
| [0066](.devnote/0066-demo-page-token.md) | 2026-12-19 | 演示页不再内嵌 admin token + 独立 demo-web 模板骨架 | accepted |  | — | — |
| [0065](.devnote/0065-pre-review-fixes.md) | 2026-12-18 | 预审 findings 修复（CR 由另一会话开启） | accepted |  | — | — |
| [0064](.devnote/0064-pluggable-templates.md) | 2026-12-18 | 可选模板接口（内置 + 外部目录模板） | accepted |  | — | — |
| [0063](.devnote/0063-consolidate-design.md) | 2026-12-18 | consolidate 节点设计考虑（未实现） | draft |  | — | — |
| [0062](.devnote/0062-template-e2e-dist.md) | 2026-12-18 | dev-workflow 模板 E2E + 分发打包 | accepted |  | — | — |
| [0061](.devnote/0061-m25-fix-template.md) | 2026-12-18 | M25 切片：fix builtin（gofmt）+ `truss project init` dev-workflow 模板 | accepted |  | — | — |
| [0060](.devnote/0060-go-toolchain-path-verified.md) | 2026-12-18 | 新 Go toolchain 路径实测 + 版本升到 v2.1.1-alpha | accepted |  | — | — |
| [0059](.devnote/0059-go-toolchain-path-and-venv.md) | 2026-12-18 | Go toolchain 路径对齐 Python + M11 venv / 依赖自检 | accepted |  | — | — |
| [0058](.devnote/0058-default-toolchain-path.md) | 2026-12-18 | 项目路径默认 toolchain 自动下载实测 | accepted |  | — | — |
| [0057](.devnote/0057-python-download-verified.md) | 2026-12-18 | Python 自动下载实测通过 + 嵌入式解释器 sys.path 修复 | accepted |  | — | — |
| [0056](.devnote/0056-python-build-target.md) | 2026-12-18 | `truss build --target=python` + Python E2E | accepted |  | — | — |
| [0055](.devnote/0055-python-e2e.md) | 2026-12-18 | Python SDK 真宿主 E2E + Python zip 附加脚本安装 | accepted |  | — | — |
| [0054](.devnote/0054-wasm-cli-e2e.md) | 2026-12-18 | wasm CLI 端到端冒烟通过 | accepted |  | — | — |
| [0053](.devnote/0053-sdk-parity.md) | 2026-12-18 | SDK 完整化一轮：wasm 深度/Startup/DataDir/Stat/List + Python Call/总线/FS | accepted |  | — | — |
| [0052](.devnote/0052-wasm-bus-and-sdk-inventory.md) | 2026-12-18 | wasm 事件总线桥 + SDK 能力清单 | accepted |  | — | — |
| [0051](.devnote/0051-wasm-call-bridge.md) | 2026-12-18 | wasm 的 sdk.Call 能力桥（plugin.call） | accepted |  | — | — |
| [0050](.devnote/0050-wasm-capability-bridge.md) | 2026-12-18 | wasm 能力桥第一版（ReadFile / WriteFile） | accepted |  | — | — |
| [0049](.devnote/0049-wasm-runtime-first-slice.md) | 2026-12-18 | wasm 运行时 / SDK wasip1 第一版（M10） | accepted |  | — | — |
| [0048](.devnote/0048-license-dco-wazero.md) | 2026-12-18 | Apache-2.0、DCO 与 wazero 依赖引入 | accepted |  | — | — |
| [0047](.devnote/0047-python-toolchain-download.md) | 2026-12-18 | Python 解释器自动下载进 toolchain（Windows/amd64 第一版） | accepted |  | — | — |
| [0046](.devnote/0046-python-mode.md) | 2026-12-18 | Python SDK / 执行模式第一版（M11）；wasm 待依赖决策 | accepted |  | — | — |
| [0045](.devnote/0045-m22-closeout.md) | 2026-12-18 | M22 收尾：CR 残留清理与 handler 测试 | accepted |  | — | — |
| [0044](.devnote/0044-twc-candidate-activation.md) | 2026-12-18 | TWC planner 候选校验接入激活检查（P-018） | accepted |  | — | — |
| [0043](.devnote/0043-twc-provider-config.md) | 2026-12-18 | TWC planner provider 的 workspace / 项目级配置 | accepted |  | — | — |
| [0042](.devnote/0042-sdk-event-bus.md) | 2026-12-18 | SDK 事件总线（Publish / Subscribe） | accepted |  | — | — |
| [0041](.devnote/0041-twc-cli-apply.md) | 2026-12-18 | TWC planner 的 CLI 入口、provider 默认值与候选写回 | accepted |  | — | — |
| [0040](.devnote/0040-planner-http.md) | 2026-12-18 | TWC planner 宿主 HTTP 入口（v2.1.0-alpha） | accepted |  | — | — |
| [0039](.devnote/0039-planner-host-adapter.md) | 2026-12-18 | TWC Planner 宿主适配：TwcPlan → L1 校验 → 反馈重试 | accepted |  | — | — |
| [0038](.devnote/0038-plugin-call-and-planner.md) | 2026-12-18 | M22 第一步：`plugin.call` 宿主代理 + TWC Planner 契约骨架 | accepted |  | — | — |
| [0037](.devnote/0037-twc-core-and-sdk-modes.md) | 2026-12-18 | TWC 内核归位 `twc/`；native 插件与 SDK 执行模式（修订上一轮设计） | accepted |  | — | — |
| [0036](.devnote/0036-self-bootstrap-trial.md) | 2026-12-18 | 单会话自举试跑（M25 起点） | accepted |  | — | — |
| [0035](.devnote/0035-permissions-concurrency.md) | 2026-12-18 | permissions 运行时生效与并发多 run | accepted |  | — | — |
| [0034](.devnote/0034-workflow-runs-cli.md) | 2026-12-18 | 工作流 CLI / 页面入口与运行历史 | accepted |  | — | — |
| [0033](.devnote/0033-docsync-builtin.md) | 2026-12-18 | doc-sync builtin：确定性的文档一致性检查 | accepted |  | — | — |
| [0032](.devnote/0032-mcp-readonly.md) | 2026-12-18 | MCP 只读治理面（M24 / M14 第一步） | accepted |  | — | — |
| [0031](.devnote/0031-project-run-roots.md) | 2026-12-18 | project: / run: 逻辑根（M21） | accepted |  | — | — |
| [0030](.devnote/0030-close-idle-activate.md) | 2026-12-18 | 关闭 / 空闲回收 / 项目激活闭包检查 | accepted |  | — | — |
| [0029](.devnote/0029-on-demand-open.md) | 2026-12-18 | M21 续：按需打开插件 = 启动硬依赖闭包 | accepted |  | — | — |
| [0028](.devnote/0028-activation-deps.md) | 2026-12-18 | M21 续：安装容忍缺依赖，启动做激活检查 | accepted |  | — | — |
| [0027](.devnote/0027-workflow-engine.md) | 2026-12-18 | M21 第一片：工作流执行引擎与运行目录 | accepted |  | — | — |
| [0026](.devnote/0026-plugin-config.md) | 2026-12-18 | M23 插件配置：声明、优先级合并与 SDK 交付 | accepted |  | — | — |
| [0025](.devnote/0025-workspace-runtime.md) | 2026-12-18 | M20 运行时切片：默认工作区、共享区与 workspace: 逻辑根 | accepted |  | — | — |
| [0024](.devnote/0024-workspace-config.md) | 2026-12-18 | 工作区配置：WorkspaceSpec 与 workspace check | accepted |  | — | — |
| [0023](.devnote/0023-self-bootstrap.md) | 2026-12-18 | TWC 自举：Truss 仓库成为第一个 truss.project | accepted |  | — | — |
| [0022](.devnote/0022-twc-l1-schemas.md) | 2026-12-18 | TWC L1 首批：twc/v1 schema 与 project check | accepted |  | — | — |
| [0021](.devnote/0021-process-tree-kill.md) | 2026-12-18 | B6 · 进程树终止 | accepted |  | — | — |
| [0019](.devnote/0019-multi-session-state.md) | 2026-12-18 | 多会话协作协议：自描述目录、上下文包与轮次确认 | accepted |  | — | — |
| [0020](.devnote/0020-audit-2026-12-17.md) | 2026-12-17 | 审计 2026-12-17 的处理与质量门禁 | accepted |  | — | — |
| [0018](.devnote/0018-twc-dev-workflow.md) | 2026-12-17 | 用 TWC 治理 Truss 自身的开发流程（dogfooding workflow） | accepted |  | — | — |
| [0017](.devnote/0017-twc-composer.md) | 2026-12-17 | TWC（Truss Workflow Composer）：项目规格与工作流合成前端 | accepted |  | — | — |
| [0016](.devnote/0016-plugin-call.md) | 2026-12-15 | `plugin.call`：协作的两种写法 | accepted |  | — | — |
| [0015](.devnote/0015-collaboration-runtime.md) | 2026-12-15 | 多插件协作运行时与工作区 | accepted |  | — | — |
| [0014](.devnote/0014-reachability.md) | 2026-12-13 | 防御的可达性原则 | accepted |  | — | — |
| [0013](.devnote/0013-M8接线方案.md) | 2026-12-12 | M8 接线方案：把调度器与能力网关接进 app | accepted |  | — | — |
| [0012](.devnote/0012-术语拆分.md) | 2026-12-12 | 术语拆分：作者身份与运行形态 | accepted |  | — | — |
| [0011](.devnote/0011-工具链策略.md) | 2026-12-12 | 工具链策略：内置哈希、失败关闭 | accepted |  | — | — |
| [0010](.devnote/0010-SDK形态与构建目标.md) | 2026-12-12 | SDK 形态与构建目标 | accepted |  | — | — |
| [0009](.devnote/0009-External文件访问边界.md) | 2026-12-12 | External 插件的文件访问：隔离优先于监控 | accepted |  | — | — |
| [0008](.devnote/0008-文档治理.md) | 2026-12-12 | 文档治理：ROADMAP 是唯一进度源 | accepted |  | — | — |
| [0007](.devnote/0007-调度器设计.md) | 2026-12-12 | 调度器：分层并发与失败回滚 | accepted |  | — | — |
| [0006](.devnote/0006-External运行时加固.md) | 2026-12-11 | External 运行时的加固边界 | accepted |  | — | — |
| [0005](.devnote/0005-observed来源与可信度.md) | 2026-12-11 | observed 的来源与可信度 | accepted |  | — | — |
| [0004](.devnote/0004-依赖强度与降级策略.md) | 2026-12-11 | 依赖强度与降级策略：Kind 是权威 | accepted |  | — | — |
| [0003](.devnote/0003-弃用Gin改用标准库.md) | 2026-12-10 | 弃用 Gin，改用标准库 net/http | accepted |  | — | — |
| [0002](.devnote/0002-共享缓存.md) | 2026-12-10 | 共享缓存 | accepted |  | — | — |
| [0001](.devnote/0001-插件形态与生产链路.md) | 2026-12-10 | 插件形态、UI 承载与编译链路 | accepted |  | — | — |
<!-- END RECORDS:ROADMAP-DECISIONS -->

</details>

## CR / 验收

- 事实源：`.codereview/ledger.json`；热层状态见 [.codereview/STATUS.md](.codereview/STATUS.md)，查单条用 `python truss-plugins/timeooout-cr-ledger/cr_ledger.py show CR-xxx`。
- 最近验收：**2026-12-25** 轮（CR-375～CR-383）已于 2026-12-28 验收通过并闭合，记录见 [01-acceptance-1.md](.codereview/2026-12-25/01-acceptance-1.md)；无待验收轮。
- 验收边界：只检查正常使用可触发的错误、安全边界、数据完整性与文档失真；不承诺抵御拥有本机用户权限的恶意插件 / 依赖、同用户恶意进程或供应链投毒。

<details>
<summary>展开历史 CR 轮次表（自动生成）</summary>

<!-- BEGIN RECORDS:ROADMAP-ROUNDS -->
| roundId | date | resultStatus | crIds | devnoteIds | runId/evidence | roadmapChanges |
|---|---|---|---|---|---|---|
| 2027-01-02-02 | 2027-01-02 | accepted | — | — | 2027-01-02-02/01-acceptance-1.md | — |
| 2027-01-02 | 2027-01-02 | accepted | CR-397, CR-398, CR-399, CR-400, CR-401, CR-402, CR-403, CR-404, CR-405, CR-406 | 0116 | 2027-01-02/01-acceptance-1.md | — |
| 2026-12-31 | 2026-12-31 | accepted | CR-384, CR-385, CR-386, CR-387, CR-388, CR-389, CR-390, CR-391, CR-392, CR-393, CR-394, CR-395, CR-396 | — | 2026-12-31/01-acceptance-1.md | — |
| 2026-12-25 | 2026-12-25 | accepted | CR-375, CR-376, CR-377, CR-378, CR-379, CR-380, CR-381, CR-382, CR-383 | 0101 | 2026-12-25/01-acceptance-1.md | — |
| 2026-12-24 | 2026-12-24 | accepted | CR-371, CR-372, CR-373, CR-374 | — | 2026-12-24/01-acceptance-1.md | — |
| 2026-12-23-02 | 2026-12-23 | accepted | CR-361, CR-362, CR-363, CR-364, CR-365, CR-366, CR-367, CR-368, CR-369, CR-370 | — | ledger acceptance | — |
| 2026-12-23 | 2026-12-23 | accepted | CR-355, CR-356, CR-357, CR-358, CR-359, CR-360 | — | ledger acceptance | — |
| 2026-12-22-02 | 2026-12-22 | open | CR-334, CR-335, CR-336, CR-337, CR-338, CR-339, CR-340, CR-341, CR-342, CR-343, CR-344, CR-345, CR-346, CR-347, CR-348, CR-349, CR-350, CR-351, CR-352, CR-353, CR-354 | — | — | — |
| 2026-12-22-01 | 2026-12-22 | accepted | CR-323, CR-324, CR-325, CR-326, CR-327, CR-328, CR-329, CR-330, CR-331, CR-332, CR-333 | — | ledger acceptance | — |
| 2026-12-21-02 | 2026-12-21 | accepted | CR-298, CR-299, CR-300, CR-301, CR-302, CR-303, CR-304, CR-305, CR-306, CR-307, CR-308, CR-309, CR-310, CR-311, CR-312, CR-313, CR-314, CR-315, CR-316, CR-317, CR-318, CR-319, CR-320, CR-321, CR-322 | — | ledger acceptance | — |
| 2026-12-21-01 | 2026-12-21 | accepted | CR-230, CR-231, CR-232, CR-233, CR-234, CR-235, CR-236, CR-237, CR-238, CR-239, CR-240, CR-241, CR-242, CR-243, CR-244, CR-245, CR-246, CR-247, CR-248, CR-249, CR-250, CR-251, CR-252, CR-253, CR-254, CR-255, CR-256, CR-257, CR-258, CR-259, CR-260, CR-261, CR-262, CR-263, CR-264, CR-265, CR-266, CR-267, CR-268, CR-269, CR-270, CR-271, CR-272, CR-273, CR-274, CR-275, CR-276, CR-277, CR-278, CR-279, CR-280, CR-281, CR-282, CR-283, CR-284, CR-285, CR-286, CR-287, CR-288, CR-289, CR-290, CR-291, CR-292, CR-293, CR-294, CR-295, CR-296, CR-297 | — | ledger acceptance | — |
| 2026-12-20-02 | 2026-12-20 | accepted | CR-220, CR-221, CR-222, CR-223, CR-224, CR-225, CR-226, CR-227, CR-228, CR-229 | — | ledger acceptance | — |
| 2026-12-20 | 2026-12-20 | accepted | CR-210, CR-211, CR-212, CR-213, CR-214, CR-215, CR-216, CR-217, CR-218, CR-219 | — | ledger acceptance | — |
| 2026-12-19-03 | 2026-12-19 | accepted | CR-198, CR-199, CR-200, CR-201, CR-202, CR-203, CR-204, CR-205, CR-206, CR-207, CR-208, CR-209 | — | ledger acceptance | — |
| 2026-12-19-02 | 2026-12-19 | accepted | CR-160, CR-161, CR-162, CR-163, CR-164, CR-165, CR-166, CR-167, CR-168, CR-169, CR-170, CR-171, CR-172, CR-173, CR-174, CR-175, CR-176, CR-177, CR-178, CR-179, CR-180, CR-181, CR-182, CR-183, CR-184, CR-185, CR-186, CR-187, CR-188, CR-189, CR-190, CR-191, CR-192, CR-193, CR-194, CR-195, CR-196, CR-197 | — | ledger acceptance | — |
| 2026-12-19-01 | 2026-12-19 | accepted | CR-147, CR-148, CR-149, CR-150, CR-151, CR-152, CR-153, CR-154, CR-155, CR-156, CR-157, CR-158, CR-159 | — | ledger acceptance | — |
| 2026-12-18-02 | 2026-12-18 | accepted | CR-119, CR-120, CR-121, CR-122, CR-123, CR-124, CR-125, CR-126, CR-127, CR-128, CR-129, CR-130, CR-131, CR-132, CR-133, CR-134, CR-135, CR-136, CR-137, CR-138, CR-139, CR-140, CR-141, CR-142, CR-143, CR-144, CR-145, CR-146 | — | ledger acceptance | — |
| 2026-12-18 | 2026-12-18 | accepted | CR-097, CR-098, CR-099, CR-100, CR-101, CR-102, CR-103, CR-104, CR-105, CR-106, CR-107, CR-108, CR-109, CR-110 | — | ledger acceptance | — |
| 2026-12-13-04 | 2026-12-13 | accepted | CR-063, CR-064, CR-065, CR-066, CR-067, CR-068, CR-069, CR-070, CR-071, CR-072, CR-073, CR-074, CR-075, CR-076, CR-077, CR-078, CR-079, CR-080, CR-081, CR-082, CR-083, CR-084, CR-085, CR-086, CR-087, CR-088, CR-089, CR-090, CR-091, CR-092, CR-093, CR-094, CR-095, CR-096 | — | ledger acceptance | — |
| 2026-12-13-03 | 2026-12-13 | accepted | CR-051, CR-052, CR-053, CR-054, CR-055, CR-056, CR-057, CR-058, CR-059, CR-060, CR-061, CR-062 | — | ledger acceptance | — |
| 2026-12-13-02 | 2026-12-13 | accepted | CR-041, CR-042, CR-043, CR-044, CR-045, CR-046, CR-047, CR-048, CR-049, CR-050 | — | ledger acceptance | — |
| 2026-12-13 | 2026-12-13 | accepted | CR-024, CR-025, CR-026, CR-027, CR-028, CR-029, CR-030, CR-031, CR-032, CR-033, CR-034, CR-035, CR-036, CR-037, CR-038, CR-039, CR-040 | — | ledger acceptance | — |
| 2026-12-11 | 2026-12-11 | accepted | CR-001, CR-002, CR-003, CR-004, CR-005, CR-006, CR-007, CR-008, CR-009, CR-010, CR-011, CR-012, CR-013, CR-014, CR-015, CR-016, CR-017, CR-018, CR-019, CR-020, CR-021, CR-022, CR-023 | — | ledger acceptance | — |
<!-- END RECORDS:ROADMAP-ROUNDS -->

</details>

## 文档入口

- 使用：[README.md](README.md)、[docs/quickstart.md](docs/quickstart.md)、[docs/cli.md](docs/cli.md)
- 扩展：[docs/manifest.md](docs/manifest.md)、[docs/sdk-capabilities.md](docs/sdk-capabilities.md)、[docs/plugin-ui.md](docs/plugin-ui.md)、[docs/workbench.md](docs/workbench.md)
- 结构与契约：[docs/architecture.md](docs/architecture.md)、[docs/twc-schemas.md](docs/twc-schemas.md)
- 记录：[.devnote/README.md](.devnote/README.md)、[.codereview/README.md](.codereview/README.md)、[.codereview/STATUS.md](.codereview/STATUS.md)
- 随笔（未规划想法）：[docs/notes.md](docs/notes.md)

## 边界（明确不做 / 延后）

| 内容 | 结论 | 原因 |
|---|---|---|
| 旧 M16 官方 UI（Wails 桌面外壳） | 不做 | v2.7 本地 Web 工作台已覆盖当前本地运维面；需要桌面封装时另行立项 |
| 代码热替换 | 延后 | 与调度器启停语义冲突，收益低 |
| 增量拓扑更新 | 延后 | 全量重建在现有规模足够快 |
| 任意资源粒度的策略引擎 | 不做 | 能力授权只做到路径前缀 + 读写分离 |
| exec 插件实时文件阻断 | 不做 | 需要内核驱动；采用目录约定 + SDK 审计 |
| 工具链打包进单 exe | 不做 | 体积与维护成本；工具链按需管理与校验 |
| Truss Server（云端多租户 + 无头 Agent） | 延后到 v3 之后 | 需要 wasm-only、租户隔离、远程调度，是独立产品面 |
| 云编译 / 插件市场 / 支付 / 多用户 | 不属于当前阶段 | 见 v4；多用户与市场暂不做 |

## 变更记录

| 日期 | 变更 |
|---|---|
| 2027-01-02 | 修复 Pages 与 Windows CI（follow-up CR round `2027-01-02-02`，修复提交 `b447365`）：Pages run `53294656041` 在 `Validate generated Pages artifact` 失败，根因 `2027-01-02` CR README 缺 `评审版本` 字段导致站点归档版本解析为 `—`；补 `评审版本：v2.7.12-alpha` 后本地 `build_site.py` / `mkdocs build --strict` / `check_site.py`（23 轮）全通过。CI run `53294655970` 仅 Windows job 的 `round + Python workflow self-check (M30)` 失败，GitHub annotation 为 `truss run ... -workflow default .` 超出 300s；将 `repo_workflow_selfcheck.py` 的外层 timeout 提高到 1200s（default workflow 节点预算不变：test 600s、cross-build 900s）。独立验收 default workflow run `20270102-130007-fec9` 15/15 通过；`cr_ledger.py check` 23 rounds / 398 findings / 0 policy blockers；P3 外层预算可再提高或环境变量化的建议记录在 `.codereview/2027-01-02-02/RESULT.md`。版本保持 `v2.7.12-alpha`，tag 未移动。 |
| 2027-01-02 | 0116 开发模式批次独立 CR 收口（round `2027-01-02`，CR-397～CR-406，P1×1/P2×3/P3×6 全部修复）：CR 记录 `baseCommit`/`headCommit` 强制 7–40 位 hex 固定提交哈希并校验解析前缀（拒绝 `HEAD`/分支/tag/hex 同名引用漂移），decision/review 两门禁共用 accepted CR 有效性校验；processgate glob 复用 `twc/project`（`?`、`//`/尾 `/`、`**` 零段一致）；governance 默认 workflow 接入 `mode-boundary`（GOV-002 生效）；`truss plugin new` 防 symlink/junction 越界写并生成 `test_plugin.py`（5 用例）；新增且完成的里程碑触发、19 规则 explain 与四组回归测试、DOC/SIZE warning 收敛（229→174）；SCHEMA-001/002 对齐原规格（字段/描述/结构 vs 项目 config 覆盖类型）；工作台 snapshot 暴露 `developmentMode`；Truss `architecture.json` 将 `go.mod`/`go.sum` 与 gate/builtin 实现纳入敏感/决策路径；插件工具调用预算与 test 节点 600s 对齐。验证：独立验收 default workflow run `20270102-115727-136a` 15/15 节点全部通过（修复提交 `b2fad2e`，评审基线 `f6e81ff`；首/二次验收见 [.codereview/2027-01-02/](.codereview/2027-01-02/RESULT.md)）；`cr_ledger.py check` rounds=22/findings=398/policy_blockers=0；版本保持 `v2.7.12-alpha`，tag 未移动。 |
| 2027-01-02 | 开发模式 v2-23～v2-27 实现并进入 CR 收口（0116 accepted）：新增 `developmentMode` 与 `MODE-001`；AGENTS base+框架/embedded/governance overlay 托管块、`quickstart/new project/project init --mode`、`truss project mode`；`architecture.json` v1 与 `arch-check`（`ARCH-000/001/002`、`MODE-002/003`）；`decision-gate`/`review-gate`（`DEC-001/002`、`REV-001/002`）：敏感路径/里程碑/模式切换须 accepted devnote，默认 >10 文件或 >500 行大改须 accepted 独立 CR（基线取最近 accepted CR 与 `baselineRef` 较新者）；`plugin-check`（`SCHEMA-001/002`、`DOC-001`、`SIZE-001`）与 `truss plugin new`；`mode-boundary`（`EMBED-001/002`、`GOV-001/002`）；Truss 仓库切换 `framework` 并接入 `architecture.json` 与门禁节点，AGENTS 迁移到托管块。验证：default workflow run `20270102-104030-77b6` 前 11 节点（check/arch-check/plugin-check/test/vet/cross-build/doc-sync/records-validate/index-check/decision-gate/cr-ledger-check）全 ok，`review-gate` 按预期以 `REV-001` 等待独立 CR 验收；CR 验收后重跑 default workflow 收口。 |
| 2027-01-02 | 开发模式设计定稿（0116 accepted）：将 [0116](.devnote/0116-development-modes.md) 扩展为可执行落地规格（`developmentMode`、AGENTS 公共底座+模式 overlay/托管块、`architecture.json` v1、`arch-check`、`MODE`/`ARCH`/`SCHEMA`/`DOC`/`SIZE`/`EMBED`/`GOV` 规则）；framework 强约束新增 `decision-gate`（`DEC-*`：触及决策敏感路径/里程碑完成/模式切换须有 accepted devnote）与 `review-gate`（`REV-*`：未评审改动超过默认 10 文件或 500 行、或触及敏感路径/里程碑/模式切换后须有 accepted 独立 CR，基线为最近 accepted CR 的 headCommit 或根提交）；新增里程碑 `v2-23`～`v2-27`（模式声明与脚手架 → framework 架构规则 → 决策与大改 CR 门禁 → 插件规范与脚手架 → embedded/governance 专属检查与收口），`v2-20`～`v2-22` 保持延后；`truss run -workflow default .` run `20270102-100258-bcf9` 通过（11 节点全 ok）；`.devnote/README.md` 与 ROADMAP 索引由 `index-build` 重建。 |
| 2027-01-02 | 版本推进 `v2.7.11-alpha → v2.7.12-alpha`（PATCH +1，随后创建并推送 tag `v2.7.12-alpha` 触发 prerelease）：工作台 0117 体验升级（本机回环免登录与插件 UI 独立直开、严格模式 `-require-local-auth`、Workflow `description` 用途说明、Logs 双栏与中英文解释/2000 条窗口/采样/脱敏、Hooks 分组宽编辑区/UTF-8 字节计数）；Workflow runs 性能修复（snapshot `runs[]` 轻量摘要，200 条约 920,776→85,233 字节、snapshot 931,055→93,739 字节；首屏 50 条 + Load more、详情按需加载/缓存/重试、摘要未变跳过整页重绘）；仓库 default workflow 增加 records-validate/index-check/cr-ledger-check 门禁，cr-ledger 升级 1.0.1；同步文档、E2E 与台账。验证：`truss run -workflow default .` run `20270102-093708-97a8` 通过（11 节点全 ok）；Edge headless E2E 本机免登录/插件 UI/Logs/Hooks/Workflow/runs（首屏 50 行、0 详情预取、展开按需加载、摘要未变跳重绘、Load more 50→100）通过；发布由 tag `v2.7.12-alpha` 触发 Release workflow 构建并校验 exe/zip/SHA256SUMS。 |
| 2027-01-02 | 工作台 Workflow runs 页面性能修复（用户实测打开卡顿）：`GET /v1/workbench/snapshot` 的 `runs[]` 改为轻量摘要（`runId`/`roundId`/`projectRoot`/`status`/`startedAt`/`finishedAt`/`error`/`pendingDecision`），不再内嵌 `result`/`inputs`/`pendingApprovals` 与步骤输出，完整记录仍由 `GET /v1/runs/{id}` 按需读取；实测 200 条 run 的 JSON 从 920,776 字节降至 85,233 字节，整份 snapshot 从 931,055 字节降至 93,739 字节（约 -90%）。前端 Workflow runs 默认只渲染最近 50 条摘要并可 Load more（每次 +50，分页外的已打开/Overview 跳转的 run 保持可见），展开时才加载并缓存详情（含失败重试；摘要变化时失效重载），原始 JSON 仅在详情加载后显示；SSE/轮询在 run 摘要签名未变化时只更新顶栏信号、跳过整页重绘，展开与滚动状态保留。`truss run -workflow default .` run `20270102-092953-14af` 通过（11 节点全 ok，含新增摘要/UI 测试）；真实 Edge E2E 实测首屏 50 行且 0 个详情请求/预渲染、展开仅 1 次详情请求并显示 11 个步骤与原始 JSON、3.3 秒自动刷新期间表格节点未替换而时间戳更新、Load more 后 100 行且保留展开。本条为 tag `v2.7.11-alpha` @ `3fa1fd7` 之后 post-release 改动，不升版本、不移动 tag。 |
| 2027-01-02 | 工作台体验升级（devnote [0117](.devnote/0117-workbench-local-access-and-ux.md)）：本机回环免登录（工作台直接进入、插件 UI 独立直开，短名 302 到规范 URL；`-require-local-auth` 强制登录，`-daemon` 与顶层 `truss` 透传；`Sec-Fetch-Site`/同源 `Origin`、扩展转发头、`no-store`、过期 `#ticket` 回退）；Workflow 新增可选 `description`（仓库四条流与内置模板补齐，snapshot/页面展示）；Logs 左右分栏 + 中英文解释词典 + 2000 条内存窗口（工作台采样 200 非 HTTP + 100 HTTP、默认隐藏 `http.request`、asset token 全事件展示层脱敏）；Hooks 分组导航 + 宽编辑器 + UTF-8 字节计数 + dirty 确认；review 修复（会话 401/403 single-flight 恢复、短名、Host 大小写等）；同步用户文档、E2E 脚本与 README。`truss run -workflow default .` run `20270102-090513-09e4` 通过（11 节点全 ok）；浏览器 E2E：本机免登录（含插件 UI 直开）与严格模式 token 登录均通过（Edge headless）。本条为 tag `v2.7.11-alpha` @ `3fa1fd7` 之后 post-release 改动，不升版本、不移动 tag。 |
| 2027-01-02 | 记录索引只检查模式：新增 builtin `index-check`（`index-build` 的只检查不写入模式，在内存重建 `.devnote/README.md`、`.codereview/README.md` 与 ROADMAP 的 `truss-meta`/决策索引/轮次表后逐项比对，过期即失败且不写盘）；default workflow 接入为 records-validate → index-check → cr-ledger-check（共 11 节点）；`index-build` 仍用于 devnote/cr workflow 的写入重建；新增 `TestIndexCheckDetectsStaleWithoutWriting`、`TestRepositoryIndexesCurrent` 与 runhost check kind 映射测试；同步 AGENTS/README/architecture/positioning/quickstart/twc-schemas 与 ledger 状态。本条同样为 tag `v2.7.11-alpha`（@ `3fa1fd7`）之后的 post-release 改动，不升版本、不移动 tag。`index-build` 重建时顺手修正了既有过期索引：`.codereview/README.md`/ROADMAP 轮次表的最新轮状态 `closed→accepted`、ROADMAP `latestCommit` `12ea99e→43afcb4`。`truss run -workflow default .` run `20270102-075256-efd9` 通过（11 节点全 ok）。 |
| 2027-01-02 | 自动化与文档防漂移（tag `v2.7.11-alpha` @ `3fa1fd7` 之后的 post-release 改动，不升版本、不移动 tag）：default workflow 新增 `records-validate`（builtin）与 `cr-ledger-check`（cr-ledger 插件 `check`），链更新为 check → test → vet → cross-build → doc-sync → records-validate → cr-ledger-check → cr → cr-fix → consolidate；修订 devnote 0116 补齐 `## 备选方案`/`## 决策`/`## 后果` 以满足 `truss.devnote/v1`；10 份 `docs/*.md` 补 `对应版本` 头，`sdk-capabilities` 统一格式、`licenses` 更新标题与现状；`TestDocsVersion` 改为动态扫描 `README`/`CONVENTIONS`/`docs/*.md` 全量，新增 `TestGoFilesGofmt`、`TestRepoProjectPluginVersionsMatchSources`、`TestRepositoryRecordsValidate`；`cr-ledger` 插件 `1.0.0 → 1.0.1`（宿主旧安装副本导致默认门禁误报 README stale），重建并重装，`project.json` 与插件 README 同步；同步 ledger `stageNote`/`readmeStatus`/`acceptanceBaseline`（区分已发布 tag 与 main post-release 改动），`.github/release-notes/v2.7.11-alpha.md` 保持与 tag 一致。`truss run -workflow default .` run `20270102-072344-3874` 通过（10 节点全 ok）；记录收尾后复验 run `20270102-072411-d054`、`20270102-072442-bfe5` 通过。 |
| 2027-01-02 | 文档同步与发布 tag 对齐：修正 README/architecture 的 `hookinstall` 描述（旧 bridge → DSH 原生 hook 插件 + router bundle）、`dsh-plugin` 旧 bundle 升级说明、`agent-hooks`/`quickstart`/devnote 0115/`v2.7.11-alpha` release note 的 `finish`/`renew` 协议约定与当前 fencing-only 服务端校验差异；将 `docs/positioning.md` 与 `docs/rc-checklist.md` 同步到 `v2.7.11-alpha`（补充 DSH 原生 hook 可选验证清单）；将 `v2.7.11-alpha` tag 对齐到本次最新提交并重新触发 Release workflow 重建发布资产；release note 变更同时触发 Release Notes 同步。`truss run -workflow default .` run `20270102-070352-5117` 通过。 |
| 2027-01-02 | 版本推进 `v2.7.10-alpha → v2.7.11-alpha`（PATCH +1，随后创建并推送 tag `v2.7.11-alpha` 触发 prerelease）：原生 DSH hook 插件替换官方 Claude Code 桥并支持子会话 write round 继承；setup prompt/docs 增加构建/刷新与旧 bundle `remove_bundle→install_bundle` 重载指引；归档 devnote 0116（draft）；修复 README CR-LEDGER 生成物与 `hookinstall` 覆盖率基线（45.7%→49.3%）；同步 release notes `.github/release-notes/v2.7.11-alpha.md`。`truss run -workflow default .` run `20270102-064537-6a3e` 通过；tag 推送由 Release workflow 构建公开。 |
| 2027-01-02 | 归档 devnote [0116](.devnote/0116-development-modes.md)《三种开发范式与 framework 模式 agent 自动开发约束》（原本地草稿 0001 按仓库最大编号重编，保留 `draft` 状态，同步 `.devnote/README.md` 与 ROADMAP 决策索引；正文语义未改）；`cr_ledger.py render` 修复 README 生成块漂移（README-HEADER 中手动改动的核对日期回退为 ledger 的 `checked=2027-01-01`），`cr_ledger.py check` 恢复通过；为 `internal/services/hookinstall` 补 `BridgeVersion` 运行时/回退路径、空 hook/router bundle 脚本错误路径测试，包覆盖率 `45.7% → 49.3%`（高于基线 45.8%）。`truss run -workflow default .` run `20270102-063538-e8ab` 通过；未升版本、不打 tag。 |
| 2027-01-02 | DSH 原生 hook 升级/重载指引补充（实测 DSH 0.4.0-rc.2）：记录旧 bundle 行模块名仍为 `@deepseek-ai/dsh-hooks-claude-code` 时 `install_bundle` 返回 `already-installed`、`set_plugin` 返回 `unaddressable`，需 `remove_bundle` → `install_bundle` 仅重装 hook bundle，再以 `list_plugins` 确认 `include:truss-dsh-hooks` 指向 `@local/dsh-truss-hooks-bundle` 且 `fiberPhase=active`；`application=restart-required` 时提醒用户重启 DSH，SessionStart 仅在新会话触发。同步 setup prompt、`docs/agent-hooks.md`、`docs/dsh-plugin.md`、devnote 0115 与安装测试断言，并重建 `bin/truss.exe`、刷新本机 `truss-dsh-setup.md`。`truss run -workflow default .` run `20270102-062824-275e` 通过；未升版本、不打 tag。 |
| 2027-01-02 | Truss 原生 DSH hook 插件替换官方 Claude Code 桥：新增 `cmd/truss/assets/dsh-hooks/index.js`（`//go:embed` 进 exe，`writeDshHookBundle` 生成无 npm 依赖的原生 Cordis 插件 bundle）并保留包名 `@local/dsh-truss-hooks-bundle` / 行 `truss-dsh-hooks` 覆盖升级；`truss hook install --host dsh` 改为生成原生插件、删除旧 `truss-claude-settings.json`，setup prompt 增加“如何构建 / 刷新插件（给 agent）”；原生插件监听 `agent/created`、`tools/pre-execute`、`tools/post-execute`、`agent/turn-stopping`、`subagent/start`，从 `agent.session.header.parentSession/origin` 读取血缘，`truss hook` 新增 `eventInheritsRound`（仅 `origin=subagent` 且 owner 在祖先链时继承编辑权限，不能 finish/renew，不触发 Goal/Stop）、`sessionStartInheritedRound` 模板（17 个 key）与 `round start` 提示；`BridgeVersion` 回退更新为 `0.4.0-rc.2`；工作台 Hooks 页改探测原生 bundle；同步文档、devnote 0115、CI 原生 hook JS 测试与 `AGENTS.md.tmpl`。`truss run -workflow default .` run `20270102-062523-88f8` 通过；未升版本、不打 tag。 |
| 2027-01-01 | CR-394 验收后补充：为 `pluginconfig` 声明类型/required 校验边界补测试（nil 清单、空白项目覆盖、非法/尾随 JSON、null/未知类型默认值、非法默认值），包覆盖率 `85.9% → 98.6%`，修复 CI 覆盖率基线违规（`pluginconfig 85.9% < 基线 86.9%`）；**未下调基线**。`truss run -workflow default .` run `20270101-065918-1acf` 通过；未升版本、不打 tag。 |
| 2027-01-01 | 第二十轮 CR 修复（CR-384～CR-396，P1×1/P2×7/P3×5）：DSH `hook install --host dsh -dir` 不再向上改外层 `truss.project/hook.json`（`env.ps1` 的 `GOTMPDIR` 移出仓库）；G-006 只认 `requires` 并与 repair 对齐；`build` 不再把 manifest warning 当失败；`onFailure: skip` 失败节点保留 `failed`、run 记 `succeeded_with_skips`（journal/工作台/Goal 一致）；`${node.output}` 要求 `after` 可达上游；空 decision answer 在写 claim 前拒绝（HTTP 400 / CLI exit 2）；run 准入校验 workflow 与 active round 一致；Goal 启动恢复对账 `RecoverActive` 并移除 `waiting_human`；read round 支持显式 finish/release 且空 owner 幂等；`pluginconfig` 校验声明 type/required；CR-142 过时 backlog 核销；删除 `handleDemo` 与 graph 未用函数、拆分 P-020→P-034/P-035；同步 docs 与回归测试。`truss run -workflow default .` run `20270101-064644-08f2` 通过、记录收尾后复验 run `20270101-064836-a16a` 通过；`cr_ledger.py check` OK（rounds=21 findings=388 fixed=335 policy_blockers=0）；round 20 状态为已修待独立复验；未升版本、不打 tag。 |
| 2026-12-30 | 版本推进 `v2.7.9-alpha → v2.7.10-alpha`（PATCH +1，随后创建并推送 tag `v2.7.10-alpha` 触发 prerelease）：收口 0088 workflow inputs/RoundJournal 与 0111–0114 架构健康批次（hook 安装去重、cmd/truss 边界治理、DSH 路由单一事实源与旧兼容清理、覆盖率基线与热点拆分）；全量用户文档对齐；`ScanPluginRefs` 读取 `sdk.Call` 第二参数修复；工作台 JSON 详情内部滚动保持、插件 UI 顶部黑栏移除；新增 `phaseTargets` 阶段目标告警并在 0114 记录偏低包与补测计划；release notes 置顶 DSH 升级步骤（必须重新 `truss hook install --host dsh` 并重载/重启）。`truss run -workflow default .` run `20261230-140626-a0bb` 通过；`cr_ledger.py check`、`roadmap check`、文档链接扫描通过；发布由 tag 触发 Release workflow。 |
| 2026-12-30 | 工作台 / 插件 UI 体验修复：workbench 在 2 秒快照重绘时保存并恢复 JSON/输出 `<pre>` 与 `.table-wrap` 的内部 `scrollTop`（同时继续保留 `details` 展开态、`window.scrollY`，输入/选择期间暂停重绘）；插件 UI 壳页移除 “Truss 插件 UI” 顶部黑栏与黑色背景，改为白色全高 iframe，`#status` 仅在出错时作为浮层提示显示；补 JS/壳页回归测试。`truss run -workflow default .` run `20261230-135116-1988` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 全量文档审查与对齐：过一遍 `README.md`、`AGENTS.md`、`CONVENTIONS.md`、`CONTRIBUTING.md`、`docs/*.md` 与独立插件/模板/e2e/PR 文档；修正 DSH 路由（无 `addr`/stale 不路由、`--route-by-session` 隐式回退移除）、CR 流程与 ledger 单一事实源、0088 inputs/RoundJournal、workspace 离线口径、服务/包布局、工作台/插件 UI 与 `/demo/` 重定向、dataDir 与 publisher 路径、manifest M-023/M-UI 与 TWC P-030..P-033、SDK wasm 细节；重写 demo/rc-checklist/licenses/refs、更新定位与 quickstart、`THIRD_PARTY_NOTICES.md`（Python standalone / x/sys 直接依赖）、`docs/notes.md`；同步 `.codereview/ledger.json` 的 `stageNote/readmeStatus` 并 `cr_ledger.py render/check`；顺手修复 `ScanPluginRefs` 读取 `sdk.Call` 第二个参数（插件名）的 bug 并补测试、更新相关代码注释/版本头。`truss run -workflow default .` run `20261230-133727-d28e` 通过，`cr_ledger.py check` OK；未升版本、不打 tag。 |
| 2026-12-30 | 文档对齐：`docs/positioning.md` 从 v2.0.0-alpha 更新到 v2.7.9-alpha——补插件 Web UI / 只读工作台 / 受控控制台、0088 workflow inputs/RoundJournal、0113 DSH 路由与 stale 过滤；修正 `truss.workspace/` 仅离线检查/自描述的运行时口径；v4 移除已交付的 UI；“不做官方 UI”改为“不做旧 M16 Wails 桌面外壳/云端 IDE”。`docs/notes.md` 移除已完成的旧口径候选。`truss run -workflow default .` run `20261230-131946-0e60` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0088 收尾（v2-19 完成）：`ValidateJournal` 补 ID 格式/`checks.kind` 枚举/`violations` 非负/decision `actor`/`options`/`rationale`/handoff `next`/`openQuestions`/active 不得带 `finishedAt` 等校验；新增 `twc/round/journal_validate_test.go` 表驱动失败用例与 `records-validate` 跨文件失败用例（终态 run 缺 action、run action/roundId 不一致、run 绑定缺失、未终态 run、run.json 缺失、artifact 缺失/交叉引用、悬空 action 引用）；核对纯计算插件 standalone ↔ workflow `inputs` 对照测试；更新 `AGENTS.md` 与 `docs/quickstart.md`；devnote 0088 标 accepted 并刷新索引；ROADMAP `v2-19` 标为已完成。`truss run -workflow default .` run `20261230-131550-c218` 通过，`devnote` run `20261230-131612-22f1` 成功；未升版本、不打 tag。 |
| 2026-12-30 | 0113 后续（移除旧兼容）：无 `addr` 注册记录不再参与路由（Go `instanceEntryStale`、JS `resolveRegistryRouteFromEntries`/`resolveSessionRouteAsync`；fixture 可路由注册项补 `addr`/`pid`/`version` 与健康响应并新增 `registry-no-addr-skips`，共 28 用例）；删除 `--route-by-session` 隐式回退（`hook.go` 旧分支与 `<--data>/instances` 探测、`cmd/truss` 包装、`dshroute.MaybeRouteHookBySession` 及旧测试），该 flag 仅保留 `session_id` 的 active round owner 校验；`hook install --host dsh` 提示与 docs 同步。`truss run -workflow default .` run `20261230-124024-536a` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0113 完成：新增 `truss.dsh-route/v1` 共享 fixture（`internal/services/dshroute/testdata/dsh-route/cases.json`，27 个用例），Go `contract_test.go` 与 Node `cmd/truss/assets/dsh-router/router.test.mjs` 读取同一份用例，CI 增加 Node 契约测试步骤；实现 stale 路由过滤（`instanceregistry.EntryStale`、Go `ResolveInstanceRoute` 核对带 `addr` 的 `/healthz`、JS 实际挂载走 `resolveSessionRouteAsync` 预检，无 `addr` 旧记录保持兼容）；显式 `hook.json` 写了 `trussExe` 但文件不存在时 fail-closed；`docs/architecture.md`、`docs/agent-hooks.md`、`docs/cli.md`、`docs/dsh-plugin.md` 同步；devnote 0113 标 accepted 并刷新索引。`truss run -workflow default .` run `20261230-122636-996d` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0114 完成：同包拆分 `internal/platform/scheduler/scheduler.go`（call/lifecycle/layers）、`internal/contract/manifest/manifest.go`（validate）与 `internal/services/hookinstall/hookinstall.go`（dsh_bundle/dsh_project_config）三个热点文件，拆分后无超过 800 行/25 KB 的非测试 Go 源码；新增 `scripts/coverage_baseline.py` + `scripts/coverage-baseline.json`（42 个包；核心 `gate`/`graph`/`repair` 80%、`plugincatalog` 90%，其余按实测 -2 个百分点）并接入 CI Linux 校验；CI 新增 scheduler/host 各 `-count=20` 重复 smoke 与 `roadmap check`；0112/0114 devnote 状态改为 accepted 并刷新索引。`truss run -workflow default .` run `20261230-115656-2518` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0112 后续项：为 `internal/storage/projectstore`、`internal/services/{projectcatalog,instanceregistry,dshroute,hookinstall,projecttemplates}` 新增直接单测，覆盖注册文件路径/数据保留、离线摘要/ID 解析、注册表读写/健康检查、路由配置优先级/路径校验/dispatcher、hook 事件清理/安装、骨架生成与 commit 文件系统 helper；`truss run -workflow default .` run `20261230-113942-ab03` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0112 最终（template.go）：模板归档 export/import 编排下沉 `internal/services/projecttemplates/template.go`（文件系统 helper 通过 `Deps` 注入，workspace/commit/project-name helper 内聚服务）；`cmd/truss/template.go` 仅保留命令分派与 helper 装配；`docs/architecture.md`/README/0112 进度同步。`truss run -workflow default .` run `20261230-111210-b2d1` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0112 后续（dispatcher）：`cmd/truss/hook_route.go` 的 dispatcher/子进程调用计划下沉 `internal/services/dshroute/dispatcher.go`（`HookChildInvocation`/`HookChildEnv`/`RunHookChildProcess`、`ResolveHookRoute`、`RunProjectHookDispatcher`、`MaybeRouteHookBySession`；进程执行通过 `ForwardFunc` 注入）；CLI 仅保留 `hookEvent` glue 与 `runHookChild` 可替换入口。`docs/architecture.md` 包表/taxonomy 与 0112 进度同步。`truss run -workflow default .` run `20261230-110729-272a` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0112 slice 4b（draft）：新增 `internal/services/projecttemplates`（默认 project/workspace 字节、治理模板、`NewProjectFiles` 骨架组装、ROADMAP workflow 行渲染）；`cmd/truss/newproject.go`/`roadmap.go` 改用服务，内嵌资产与安全写入仍留在 CLI；包表/README/0112 进度同步。`truss run -workflow default .` run `20261230-110343-5658` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0112 slice 4a（draft）：新增 `internal/services/hookinstall`（Claude Code/DSH 设置合并、bridge/router bundle 与安装提示生成、DSH 项目路由配置）；`cmd/truss/hook_install.go` 只保留 `runHookInstall` 与薄包装，router JS 资产仍内嵌 CLI 并传参；layering 登记 `hookinstall->dshroute`/`instanceregistry`；包表、README、0112 进度同步。`truss run -workflow default .` run `20261230-110127-54b3` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0112 slice 3（路由部分，draft）：新增 `internal/services/dshroute`——`truss.hook-project/v1` 解析/发现/显式优先级、实例候选匹配、workspace 歧义与路径校验；`cmd/truss/dsh_project.go` 变薄为包装，`cmd/truss/instance_registry.go` 路由匹配改调服务；`hook_route.go` dispatcher/子进程胶水暂留 CLI；`docs/architecture.md` 包表/taxonomy、README 包列表与 0112 进度同步。`truss run -workflow default .` run `20261230-105911-46a9` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0112 slice 2（draft）：实例注册表下沉——新增 `internal/services/instanceregistry`（`truss.instance/v1` 读写、健康核对、实例视图、项目根发现/候选排序）；`cmd/truss/instance_registry.go` 保留 CLI 兼容包装，路由候选匹配暂留 CLI（slice 3 迁 `dshroute`）；`docs/architecture.md` 包表/taxonomy 与 README 包列表同步。`truss run -workflow default .` run `20261230-105517-f9e9` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0112 slice 1（draft）：项目注册文件下沉——新增 `internal/storage/projectstore`（注册读写/列表/移除/`ProjectIDFor`，唯一实现）与 `internal/services/projectcatalog`（`ProjectSummary` 离线摘要/`ResolveProjectIDArg`）；`internal/host` 保留兼容包装并改用共享实现；`cmd/truss/project_registry.go` 改用新服务，`cmd/truss` 不再 import `internal/host`，门禁债务基线清空；`docs/architecture.md` 包表/依赖表与 README 包列表更新。`truss run -workflow default .` run `20261230-105302-66f0` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 0112 slice 0 + 0113 taxonomy（draft）：新增 `cmd/truss` import 边界门禁（`internal/support/repocheck/cmd_boundary_test.go`）——允许 `internal/app`、`internal/adapters/mcp`、`internal/{contract,services,storage,platform,support}/*`、`twc/*`、`sdk/*`、`truss-plugins`、`templates`；禁止 `internal/adapters/httpapi` 与未登记 internal 顶层包；迁移债务基线暂只登记 `internal/host`（slice 1 后移除）。`docs/architecture.md` 新增 §4.3 注册/目录概念 taxonomy（现状/目标/命名/失败语义；明确 stale 记录不参与路由尚待实现）；同步 0112/0113 实施进度。`truss run -workflow default .` run `20261230-104806-c86a` 通过；未升版本、不打 tag。 |
| 2026-12-30 | 可维护性基线首批实施（0114 draft）：修复 ROADMAP `truss-meta` 漂移（`updatedAt` 2026-12-25 → 2026-12-30，`latestRound`/`latestCommit` 保持最近 CR 轮次 2026-12-25 / 083e8f5）；`index-build` 的 `updatedAt` 改为取最近 CR 轮次与最新变更记录日期的较大值，不再回退；`truss roadmap check` 新增校验——`updatedAt` 合法且不早于最新 changelog、`currentVersion` 与 `- 当前版本`/README `CR-LEDGER:README-VERSION`/ledger `project.version` 一致、`latestRound` 存在于 ledger、`latestCommit` 为 7–40 位十六进制且在非 shallow git 仓库可解析；`docs/architecture.md` 修正 workspace“首次启动自动创建”矛盾和过时的“不能声称”表述；新增 `records`/`contractdocs` 直接单测、ROADMAP 元数据测试与 architecture 漂移守卫；CI test job checkout 改为 `fetch-depth: 0`；`truss run -workflow default .` run `20261230-104311-971a` 通过；未升版本、不打 tag。 |
| 2026-12-30 | Hook 安装去重（devnote 0111）：Claude Code 与 DSH 的 `truss hook install` 统一只注册 `SessionStart`、`PreToolUse`、`PostToolUse`、`Stop`、`SubagentStop` 五类事件，不再安装 `UserPromptSubmit`；安装时清理旧的 Truss `UserPromptSubmit` 条目并保留用户自定义 hook。原因：DSH bridge 把该事件接在 `agent/pre-step`，每个 LLM step 触发，同一段约 314 字符的说明重复注入（实测 149 个用户轮次 763 次调用/765 段，平均 5.13 次/轮、最高 52 次/轮）；静态指引由 SessionStart + AGENTS.md 覆盖，写保护仍由 PreToolUse/Stop 保证。更新 `docs/agent-hooks.md`、`docs/quickstart.md` 与安装器测试；`truss run -workflow default .` run `20261230-095003-cf3a` 通过，`truss run -workflow devnote .` run `20261230-095046-cd33` 通过（devnotes 111 / index-build changed 2）；不升版本、不打 tag。 |
| 2026-12-30 | 版本推进 `v2.7.8-alpha → v2.7.9-alpha`（PATCH +1，随后创建并推送 tag `v2.7.9-alpha` 触发 prerelease）：修复实例注册表反馈 019/020（devnote 0110）——(019) `OnReady` 改为日志打开后执行并返回 error，宿主写注册失败除 stderr 外写入宿主日志 `host.ready.failed`（`events.jsonl` / `framework.log`）；`/healthz` 增加 `pid`；`truss instance list` 实时向 `addr/healthz` 取 `version`/`pid`，输出 `liveVersion`/`livePID`/`pidAlive`/`stale`/`staleReason` 并标记过期记录（pid/版本不一致、pid 不在、addr 无应答）；新增 `processAlive`（Windows `OpenProcess`+`GetExitCodeProcess`、Unix `signal 0`）；(020) `writeInstanceRegistration` 在 `CreateTemp`/`rename` 被拒时回退直接覆盖目标 JSON（无 BOM UTF-8），失败信息提示 `-instance-dir`/`TRUSS_INSTANCE_DIR`；文档 `docs/agent-hooks.md` / `docs/cli.md` 补充注册失败发现、实时核对、回退与 BOM 提醒。新增测试：stale 实时核对、processAlive、`/healthz` pid、OnReady 失败写宿主日志、注册写回退；`truss run -workflow default .` run `20261230-082128-1ccd` 通过（版本 `v2.7.9-alpha`），`truss run -workflow devnote .` run `20261230-082157-d19c` 通过（devnotes 110 / journals 121 / index-build changed 2）；`cr_ledger.py check` 通过；`v2.7.8-alpha` Release 已成功（CI/Release success、3 个资产）；随后创建并推送 tag `v2.7.9-alpha` 触发 prerelease；首轮 Release 因 `TestServeHTTPGracefulShutdown` 慢 runner 超时失败，修复测试（禁用 keep-alive、等待上限 10s）后重推 tag。 |
| 2026-12-30 | 版本推进 `v2.7.7-alpha → v2.7.8-alpha`（PATCH +1，随后创建并推送 tag `v2.7.8-alpha` 触发 prerelease）：修复 v2.7.7-alpha 发布的 CI/Release 失败——(1) exe 不再内嵌 site-workflow（`--builtin` 仅 dev-workflow / cr-ledger），但自检脚本 `repo_workflow_selfcheck.py` 误删了它的源码构建项，导致 project.json 引用的 github.com/timeooout/site-workflow@1.1.8 未安装（P-018）；已恢复为从 `truss-plugins/timeooout-site-workflow` 源码构建并安装，内嵌列表仍不含它；(2) 补齐 cr_ledger 与 ROADMAP 版本块同步并提交推送 main/tag。新增内嵌专题 `truss docs dsh-plugin`（`docs/dsh-plugin.md`；MCP `truss://doc/dsh-plugin` 与 `truss://guide/dsh-plugin`；`truss-dsh-setup.md`/help/README/quickstart/AGENTS 模板指向它），覆盖 DSH bundle 结构、Cordis 模块/Agent scope 契约、`plugin_manager` 安装与排查；release notes 与 ROADMAP/devnote 0108 清理本机路径、实例 ID、PID 与具体项目名；`truss run -workflow default .` run `20261230-071140-fd28` 通过（版本 `v2.7.7-alpha`），`cr_ledger.py check` 通过；`v2.7.8-alpha` CI 与 Release 均 success（3 个资产）。 |
| 2026-12-30 | 版本推进 `v2.7.6-alpha → v2.7.7-alpha`（PATCH +1，随后创建并推送 tag `v2.7.7-alpha` 触发 prerelease）：落地 DSH 按项目/会话路由（devnote 0105/0108）——新增用户级实例注册表（默认 `~/.truss/instances`，`TRUSS_INSTANCE_DIR` / `-instance-dir` 可覆盖；宿主 `OnReady` 自动注册；`truss instance list/register/unregister`；按 `<dataDir>/projects/*/root.txt` 动态发现，支持项目内最深根、workspace 单项目映射、同项目取最新注册、歧义 fail-closed）；`hook --route-by-project` dispatcher（显式 `truss.project/hook.json` / 工作区 `.truss/hook.json` 优先于注册表，旧 `--route-by-session` 隐式兼容，转发目标 exe/dataDir/projectDir 与退出码，未命中用兜底 dataDir）；`truss hook install --host dsh` 生成 hook settings（含 `--instance-dir`）、hooks bridge bundle 与独立 `@local/dsh-truss-session-router` bundle（按 DSH Agent scope 挂载 `truss mcp`，默认 on-demand / `-allow-write`，项目 `mcp.enabled/allowWrite` 可控；需停用旧全局 `truss-mcp` row）；更新 docs/agent-hooks、docs/cli、docs/quickstart、docs/mcp、README 与 AGENTS 模板；新增 `dsh_project_test.go`、`instance_registry_test.go`、`hook_route_test.go`，更新 hook install / host PID / embedded docs 测试；生成 router bundle 并通过 Node mock（`router-js-tests: OK`）；DSH 实装：停用旧全局 `truss-mcp` 并启用 `@local/dsh-truss-session-router`；各会话的 `mcp__truss__status.dataDir` 指向各自实例，router 为两个会话启动独立 MCP 进程，旧/新 hook 命令对两个 cwd 分别输出正确 workflow；`truss run -workflow default .` run `20261230-054107-67fb` 通过（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate 全 ok，版本 `v2.7.7-alpha`），`truss run -workflow devnote .` run `20261230-054146-47cd` 通过（devnotes 108 / journals 117 / index-build changed 2）。最初因 DSH sandbox 不能写用户目录，先用工作区下的临时注册目录验证；随后把注册文件迁移到默认目录 `~/.truss/instances`，重生成 hook 设置/router 配置并重载两个 DSH 插件，临时注册副本已删除；`truss instance list` 无环境变量直接列出两个实例，旧/新 hook 命令和 MCP 均按默认注册目录工作；迁移后复验 `truss run -workflow default .` run `20261230-055338-1af2`、`truss run -workflow devnote .` run `20261230-055358-97c9`（devnotes 108 / journals 118 / index-build changed 0）均通过。随后新增内嵌专题 `truss docs dsh-plugin`（`docs/dsh-plugin.md`；MCP `truss://doc/dsh-plugin` 与 `truss://guide/dsh-plugin`；`truss-dsh-setup.md` 指向它），覆盖 DSH bundle 结构、Cordis 模块/Agent scope 契约、`plugin_manager` 安装与排查；exe 移除内嵌 `site-workflow`（`--builtin` 仅保留 `dev-workflow` / `cr-ledger`，仓库 `truss-plugins/timeooout-site-workflow/` 源码保留给 Pages / `page` 流程）；同步帮助、README、quickstart、CONTRIBUTING、自检脚本与测试；`truss run -workflow default .` run `20261230-071140-fd28` 通过（版本 `v2.7.7-alpha`）；tag `v2.7.7-alpha` 随发布更新重新指向包含本次改动的提交。 |
| 2026-12-29 | 版本推进 `v2.7.5-alpha → v2.7.6-alpha`（PATCH +1；随后创建 tag 触发 Release）：完成使用反馈 016——新增 `internal/services/plugincatalog` 共享发现模型（列表摘要、工具 schema 详情、选择器解析）；MCP 默认只读新增 `plugin_list` / `plugin_describe`（宿主优先含实时状态，离线回退 `index.json` 且 `status.state:"unknown"`，结果带 `source`）；HTTP `GET /v1/plugins` 扩展 `plugin`/`nodeId`/`status`/`tools` 摘要并新增 `GET /v1/plugins/describe?plugin=...` 与 `GET /v1/plugins/{id}/describe`；CLI 新增 `truss plugin describe <selector>`，`truss plugin list` 自动展示新字段；`__truss_event` 从可调用工具中排除；`plugin_call` 仍只在 `-allow-write`。同步 `docs/mcp.md`（默认 15 / 合计 29 工具 + 发现说明）、`docs/cli.md`、`docs/quickstart.md`、`docs/architecture.md` 与 README 包结构；新增 devnote 0107；015/016 原文补归档到 `.issues/feedback-2026-12-29/`；`truss run -workflow default .` run `20261229-150021-e7c3` 通过（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate 全 ok），`truss run -workflow devnote .` run `20261229-150044-5b19` 通过（records 107 / journals 115 / index-build changed 2），`cr_ledger.py check` 通过。随后 `v2.7.6-alpha` tag 触发 Release；新增 `.github/release-notes/v2.7.6-alpha.md` 与 `release-notes-sync.yml`，发布说明列明自 `v2.7.4-alpha` 以来的新增功能、修复 bug、兼容性与验证（tag 的 workflow 构建产物已上传）。 |
| 2026-12-29 | 版本推进 `v2.7.4-alpha → v2.7.5-alpha`（PATCH +1，本轮不创建 tag / Release）：实施使用反馈 017/018——插件 UI 会话级 asset token 修复 sandbox iframe 相对 CSS/JS 401，`docs/plugin-ui.md` 补 503 `starting` 重试、`/api/call` 两层返回与 `/api/instances` 形状；MCP 文档资源入口（补齐 guide + `truss://doc/<topic>` 覆盖全部 contractdocs 专题）与 `docs/mcp.md` 工具清单对齐（同步 015，新增 docs 同步测试）；`truss project list/remove` 与 admin `GET/DELETE /v1/admin/projects`（只注销注册、保留源码与 rounds/runs/插件数据、活动 run 返回 409）；前台宿主就绪后写 `truss.pid`/`truss.addr`，`truss stop` 对前台/daemon 均可用，并补 admin stop 文档；新增 devnote 0106；`truss run -workflow default .` run `20261229-144204-a594` 通过（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate 全 ok），`truss run -workflow devnote .` run `20261229-144226-e348` 通过（records 106 / journals 114 / index-build）；`cr_ledger.py check` 通过；016 的 `plugin_list` / `plugin_describe` 仍未实现。 |
| 2026-12-29 | 版本推进 `v2.7.3-alpha → v2.7.4-alpha`（PATCH +1，tag 驱动 prerelease）：实施使用反馈 009–014（009 归项目侧不改 Truss；010 统一权限错误提示与宿主启动 dataDir 预检；011 注册表 index 缺失/为空时从 `.plugin` 自动重扫恢复并补 pending 说明；012 Truss 自有 dataDir 权限自保与 Windows 保护 DACL/Low 标签；013 Windows 隐藏插件主进程/Python 探活/venv 控制台；014 构建源 `args` → `declared.runtime.args`）；插件 UI 主动提示与 README/AGENTS 模板/docs 内嵌文档更新（含 hook 职责、DSH 多实例限制与 0105 未实现说明）；DSH 全局 hook 切到 Truss 自有 exe/dataDir；新增 devnote 0104/0105；`truss run -workflow default .` run `20261229-063033-baeb` 通过；`cr_ledger.py check` 通过；tag `v2.7.4-alpha` 已创建并推送，GitHub Release 自动标为 prerelease；本地 `scripts/release.ps1` 在 go1.27.5 下重建 `Still_Here-v2.7.4-alpha-truss.exe` `14,296,576` B（SHA-256 `dba849bc585cff206b05b29847b218cf83beb76bcdcea53eebc3c1ae43573296`）、`v2.7.4-alpha.zip` `5,738,548` B（SHA-256 `59015219cb283c11cdcd91cd93ee80d5b95ee9ec077a450f90103136630a732b`）；反馈 009–014 原文补归档到 `.issues/feedback-2026-12-28/`，0104/0105 的“尚未实施”与归档路径滞后已修正；`release.ps1` 增加与 CI 固定 Go 1.27.5 的版本校验。 |
| 2026-12-28 | 版本推进 `v2.7.2-alpha → v2.7.3-alpha`（PATCH +1）：纳入第十九轮验收闭合、工作台概览最近运行 / 日志可读性、使用反馈 001–008 修复与反馈归档；新增 tag 驱动的 `.github/workflows/release.yml` 与 `scripts/release.ps1`（版本一致性 → go vet/test → single-exe smoke → Windows exe → 模板 bundle → `SHA256SUMS.txt` → GitHub Release）；重建 `Still_Here-v2.7.3-alpha-truss.exe` `14,207,488` B（SHA-256 `40366CE8A6C6B0105D8A2C37875D5A9FDE7161C6EF3D79C9C7DAEB81BF3EE35D`）、`v2.7.3-alpha.zip`（确定性打包，校验和见发布资产 `SHA256SUMS.txt`）；`.gitattributes` 统一文本为 LF，本地与 CI 构建一致；`truss version` / `/healthz` 返回 `v2.7.3-alpha`；default workflow `20261228-155332-9b62` 通过；tag `v2.7.3-alpha` 创建并触发自动 Release。 |
| 2026-12-28 | 第十九轮 CR-375～CR-383 验收闭合（见 [01-acceptance-1.md](.codereview/2026-12-25/01-acceptance-1.md)）；工作台可用性：概览直接显示最近运行并可点入 Runs 详情，日志改为条目式（级别 / 事件 / 时间 / 内联字段摘要 + 原始 JSON 折叠）；修复使用反馈 001–008：补充构建源 `plugin.json` 与 `truss_sdk.py` 自动注入文档、standalone `project:` 逻辑根边界、`plugin install --replace` 同版本重装、project token 落盘失败回退内存 token 与权限提示、`inputs-file` / 构建源 `plugin.json` 的 UTF-8 BOM、`open`/`close`/`uninstall` 接受 UUID / `publisher/name` / 唯一短名、workflow input `nameRE` 报错与文档；新增回归。重建 exe `14,210,048` B（SHA-256 `37619410A810E178F5F6130AF61AD99BD1B6DE7BE3A0B482D3894789A64BA11E`）；default workflow `20261228-151702-ed89`、page workflow `20261228-151721-e7df` 通过。 |
| 2026-12-27 | ROADMAP 二次整理：`0.1` / `0.2` 前移到开头，新增 `0.2.1 阶段与版本不是一回事`；v2.7 交付拆为 `v2-15`～`v2-18` 归入 v2 阶段里程碑，v2 后续（`v2-19` 项目与工作流 + `v2-20`～`v2-22` 增强）明确保留，**v2.7 收口 ≠ v2 结束**；里程碑改为**阶段前缀**独立编号（`v1-xx` / `v2-xx` / `v3-xx` / `v4-xx`），旧 `Mxx` 对照见文末；未规划想法移入 [docs/notes.md](docs/notes.md)（新增 `truss docs notes`）；同步 devnote 外键、records 多表解析与站点里程碑解析（site-workflow 1.1.8）；新增 0103 决策记录。重建 exe `14,184,960` B（SHA-256 `81BAAC8A832748C81BBC12367ABFE5F57E7613C6527964E3771A5C86831BB7FD`）；full test/vet、Linux build、`truss roadmap check`、records-validate、cr_ledger check、default workflow `20261227-120457-51bd`、page workflow `20261227-120515-c82b` 通过。 |
| 2026-12-27 | ROADMAP 重构：删去重复流程 / 规则、旧技术债与逐条历史长表；新增路线速览、当前断点、精简里程碑，决策索引与轮次表折叠展示；精简 ledger 状态摘要并同步 README；新增仓库 ROADMAP 结构回归；full test/vet、Linux build、`truss roadmap check`、records-validate、cr_ledger check 与 default workflow `20261227-114243-aaea` 通过。 |
| 2026-12-27 | 版本推进 `v2.7.1-alpha → v2.7.2-alpha`（PATCH +1）：纳入 publisher/name 同名插件身份、工作台刷新保留详情、插件 UI CSP/docs/hashchange 修复与 0102 网络设计草案；重建 exe `14,181,888` B（SHA-256 `D26B…7AC9`）；full test/vet、Linux build、default workflow `20261227-092733-da85` 通过。 |
| 2026-12-25 | 版本推进 `v2.7.0-beta → v2.7.1-alpha`（PATCH +1）：0101 工作台受控控制台、第十九轮 CR 修复与追加修复；full test/vet、Linux build 通过。 |
| 2026-12-25 | 发布 `v2.7.0-beta`：0096–0099 插件 Web UI / 工作台阶段交付，第十八轮 CR 验收通过；tag `v2.7.0-beta`。 |
| 更早 | 逐条历史见 `git log -- ROADMAP.md`；2026-12-25 之前的验收回执、run id 与体积记录保留在 git 提交中。 |

## 附：旧里程碑编号对照

<details>
<summary>展开旧 Mxx → 新阶段前缀编号（历史代码注释 / 评审记录用）</summary>

| 旧编号 | 新编号 |
|---|---|
| M0 | v1-01 |
| M1 | v1-02 |
| M2 | v1-03 |
| M3 | v1-04 |
| M4 | v1-05 |
| M5 | v1-06 |
| M6 | v1-07 |
| M7 | v1-08 |
| M8 | v1-09 |
| M9 | v1-10 |
| M10 | v2-01 |
| M11 | v2-02 |
| M12 | v2-20 |
| M13 | v2-21 |
| M14 | v2-03 |
| M15 | v2-22 |
| M16 | —（已放弃） |
| M17 | v4-02 |
| M18 | v4-03 |
| M19 | v4-04 |
| M20 | v2-04 |
| M21 | v2-19 |
| M22 | v2-05 |
| M23 | v2-06 |
| M24 | v2-07 |
| M25 | v2-08 |
| M26 | v3-01 |
| M27 | v3-02 |
| M28 | v3-03 |
| M29 | v4-01 |
| M30 | v2-09 |
| M31 | v2-10 |
| M32 | v2-11 |
| M33 | v2-12 |
| M34 | v2-13 |
| M35 | v2-14 |
| 0096 | v2-15 |
| 0097 / 0098 | v2-16 |
| 0099 | v2-17 |
| 0101 | v2-18 |

</details>
