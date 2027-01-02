# devnote — Truss

记录影响架构、数据模型或兼容性的决策。

## 索引（按时间）

<!-- BEGIN RECORDS:DEVNOTE-INDEX -->
| devnoteId | date | title | status | roundId | crIds | milestones |
|---|---|---|---|---|---|---|
| [0117](0117-workbench-local-access-and-ux.md) | 2027-01-02 | 工作台体验升级：本机免登录、插件 UI 独立访问、Workflow 用途说明、Logs 双栏与 Hooks 编辑区 | accepted | 20270102T081030-3128787a | — | — |
| [0116](0116-development-modes.md) | 2027-01-02 | 三种开发范式与 framework 模式 agent 自动开发约束 | accepted | 20270102T095830-2eb019b4 | — | v2-23, v2-24, v2-25, v2-26, v2-27 |
| [0115](0115-native-dsh-hook-plugin.md) | 2027-01-02 | Truss 原生 DSH hook 插件与子会话 write round 继承 | accepted | 20270102T060829-8bed812b | — | — |
| [0114](0114-maintainability-baseline.md) | 2026-12-30 | 可维护性基线：测试覆盖、热点文件与文档事实源校验（架构健康 03） | accepted |  | — | — |
| [0113](0113-dsh-routing-single-source.md) | 2026-12-30 | DSH 路由单一事实源与注册表概念收敛（架构健康 02） | accepted |  | — | — |
| [0112](0112-cmd-boundary-and-layering.md) | 2026-12-30 | cmd/truss 边界治理与分层门禁扩展（架构健康 01） | accepted |  | — | — |
| [0111](0111-hook-install-session-start-only.md) | 2026-12-30 | Hook 安装不再注册 UserPromptSubmit：会话级注入替代每 step 重复注入 | accepted | 20261230T094850-d23fd574 | — | — |
| [0110](0110-instance-registry-019-020-fixes.md) | 2026-12-30 | 实例注册表 019/020 修复：可观测注册失败、实时核对与写入回退 | accepted | 20261230T072149-8fde4390 | — | — |
| [0109](0109-embedded-dsh-plugin-guide-and-drop-builtin-site-workflow.md) | 2026-12-30 | 内嵌 DSH 插件指南与移除内嵌 site-workflow（v2.7.8-alpha 补丁） | accepted | 20261230T062126-10ff34b3 | — | — |
| [0108](0108-dsh-instance-registry-mcp-router.md) | 2026-12-30 | DSH 实例注册表与按会话 MCP 路由实现（0105 落地） | accepted | 20261230T051707-bab80c50 | — | — |
| [0105](0105-dsh-per-project-hook-config.md) | 2026-12-30 | DSH hook 与 MCP：实例注册表、按项目覆盖与按会话路由 | accepted | 20261230T051707-bab80c50 | — | — |
| [0107](0107-mcp-plugin-discovery-016.md) | 2026-12-29 | 016 插件发现：MCP plugin_list/plugin_describe 与 HTTP/CLI 对齐 | accepted | 20261229T144939-9265a29c | — | — |
| [0106](0106-feedback-017-018-ui-asset-token-and-project-registry.md) | 2026-12-29 | 017–018 反馈：插件 UI 资源令牌、项目注册管理与 MCP 文档入口 | accepted | 20261229T144011-97acaa06 | — | — |
| [0104](0104-plugin-runtime-state-feedback.md) | 2026-12-29 | 009–014 反馈：插件运行时、数据目录与注册表恢复 | accepted |  | — | — |
| [0103](0103-roadmap-milestone-numbering.md) | 2026-12-27 | 里程碑编号：阶段前缀独立序号；v2.7 归入 v2 阶段 | accepted |  | — | v2-19 |
| [0102](0102-wasm-host-network.md) | 2026-12-27 | wasm 宿主联网能力（net.out）与 SDK HTTP 代理 | draft |  | — | — |
| [0101](0101-workbench-control-p.md) | 2026-12-25 | 工作台从只读看板升级为受控控制台 | accepted |  | — | — |
| [0100](0100-portable-embedding-.md) | 2026-12-24 | 便携嵌入形态、项目插件分发与 Truss 开发包 | accepted |  | — | — |
| [0099](0099-workbench-and-workb.md) | 2026-12-24 | 工作台页面与工作台登录会话（替代 demo 页） | accepted |  | — | — |
| [0098](0098-lazy-round-and-acce.md) | 2026-12-24 | Round 惰性启动、access 模式与活跃写提示 | accepted |  | — | — |
| [0097](0097-round-lock-in-datad.md) | 2026-12-24 | rounds.lock 迁入 dataDir，移除项目 .truss 目录 | accepted |  | — | — |
| [0096](0096-plugin-web-ui.md) | 2026-12-24 | 插件 Web UI：包内静态页、真实实例路由、单端口沙箱与调用记录 | accepted |  | — | — |
| [0095](0095-dsh-multi-session-hook.md) | 2026-12-24 | 多会话独立 DSH Hook：全局单桥与会话路由 | accepted |  | — | — |
| [0094](0094-internal-layer-grouping.md) | 2026-12-23 | internal 按层分组目录方案 | accepted |  | — | — |
| [0093](0093-refactor-wiring-reg.md) | 2026-12-23 | 重构接线丢失防护与真实依赖测试 | accepted |  | — | — |
| [0092](0092-app-split-and-host-layering.md) | 2026-12-22 | internal/app 拆分与宿主分层收口 | accepted |  | — | — |
| [0091](0091-architecture-maintenance.md) | 2026-12-22 | 架构维护与周期收口（功能—收口—功能） | accepted |  | — | — |
| [0090](0090-auto-context-pack.md) | 2026-12-22 | 自动生成短项目上下文包 | draft |  | — | — |
| [0089](0089-standalone-plugin-direct-call.md) | 2026-12-22 | Standalone 插件直调契约 | draft |  | — | v2-05 |
| [0088](0088-workflow-io-and-round-journal.md) | 2026-12-22 | Workflow IO 字段清理与 Round 决策动作日志 | accepted |  | — | v2-19 |
| [0087](0087-records-contract-and-workflow-order.md) | 2026-12-22 | 记录契约与标准 Workflow 顺序 | accepted | 20261222T040108-9255f865 | — | v2-19 |
| [0086](0086-dsh-hook-bridge.md) | 2026-12-22 | DSH Hook Bridge 接入与安装命令修正 | accepted |  | — | — |
| [0085](0085-builtin-workflows-and-hook-install.md) | 2026-12-22 | 内置 devnote/cr 门禁与 Hook 安装 | accepted |  | — | — |
| [0084](0084-agent-goal-loop-and-outbound.md) | 2026-12-21 | 按 Workflow 反复驱动 Agent：Hook 目标循环（A，当前）与 Truss Outbound 编排（B，v3） | accepted |  | — | — |
| [0083](0083-same-project-concurrency-draft.md) | 2026-12-21 | 同项目并发 run/round（v2+ 草案） | draft |  | — | — |
| [0082](0082-host-projects-runtime-stack.md) | 2026-12-21 | Host / ProjectContext / RuntimeStack 目标架构与所有权重整（设计稿） | accepted |  | — | — |
| [0081](0081-multi-project-host.md) | 2026-12-21 | 多项目共享宿主（全局插件服务）与并发 run | accepted |  | — | — |
| [0080](0080-repl-and-daemon.md) | 2026-12-21 | 交互 REPL 与后台宿主（`truss serve -daemon` / `truss stop`） | accepted |  | — | — |
| [0079](0079-runtime-permission-approval.md) | 2026-12-20 | 插件运行时权限申请与 agent/human 审批通道 | accepted |  | — | — |
| [0078](0078-single-exe-bootstrap.md) | 2026-12-20 | 单 exe 项目起步（release 收口）：语言无关 starter、ROADMAP SSOT、可选 workflow 与模板导入导出 | accepted |  | — | — |
| [0077](0077-m14-closeout-hooks-decisions.md) | 2026-12-20 | 收口到对外 release：M14 范围、agent hook 与 workflow decision | accepted |  | — | — |
| [0076](0076-cr-ledger.md) | 2026-12-20 | CR 台账单一事实源与冷热分层 | accepted |  | — | — |
| [0075](0075-runs-cache.md) | 2026-12-20 | runs 缓存上限 runsCacheMaxBytes 与旧 runs 归档 | accepted |  | — | — |
| [0074](0074-breaking-m4-layout.md) | 2026-12-20 | v2.4.0-alpha 破坏性布局：移除 workflow.dag.json、runs 命名空间 | accepted |  | — | — |
| [0073](0073-multi-workflow.md) | 2026-12-20 | 一个 project 多条 workflow | accepted |  | — | — |
| [0072](0072-wasi-handle-fs-quota.md) | 2026-12-19 | WASI 句柄式只读 FS 与资源配额 | accepted |  | — | — |
| [0071](0071-round-protocol-slice.md) | 2026-12-19 | M30 第一片：project 级 stateVersion + round start/finish | accepted |  | — | — |
| [0070](0070-cr-127-130-131.md) | 2026-12-19 | CR-127/130/131 收尾（全部剩余项闭合） | accepted |  | — | — |
| [0069](0069-cr-remaining-fixes-2.md) | 2026-12-19 | 第七轮 CR 剩余项清理（二） | accepted |  | — | — |
| [0068](0068-cr-remaining-fixes.md) | 2026-12-19 | 第七轮 CR 剩余项清理（非 P1） | accepted |  | — | — |
| [0067](0067-demo-web-hosted.md) | 2026-12-19 | demo-web 同源托管（/demo/）并删除旧内嵌页 | accepted |  | — | — |
| [0066](0066-demo-page-token.md) | 2026-12-19 | 演示页不再内嵌 admin token + 独立 demo-web 模板骨架 | accepted |  | — | — |
| [0065](0065-pre-review-fixes.md) | 2026-12-18 | 预审 findings 修复（CR 由另一会话开启） | accepted |  | — | — |
| [0064](0064-pluggable-templates.md) | 2026-12-18 | 可选模板接口（内置 + 外部目录模板） | accepted |  | — | — |
| [0063](0063-consolidate-design.md) | 2026-12-18 | consolidate 节点设计考虑（未实现） | draft |  | — | — |
| [0062](0062-template-e2e-dist.md) | 2026-12-18 | dev-workflow 模板 E2E + 分发打包 | accepted |  | — | — |
| [0061](0061-m25-fix-template.md) | 2026-12-18 | M25 切片：fix builtin（gofmt）+ `truss project init` dev-workflow 模板 | accepted |  | — | — |
| [0060](0060-go-toolchain-path-verified.md) | 2026-12-18 | 新 Go toolchain 路径实测 + 版本升到 v2.1.1-alpha | accepted |  | — | — |
| [0059](0059-go-toolchain-path-and-venv.md) | 2026-12-18 | Go toolchain 路径对齐 Python + M11 venv / 依赖自检 | accepted |  | — | — |
| [0058](0058-default-toolchain-path.md) | 2026-12-18 | 项目路径默认 toolchain 自动下载实测 | accepted |  | — | — |
| [0057](0057-python-download-verified.md) | 2026-12-18 | Python 自动下载实测通过 + 嵌入式解释器 sys.path 修复 | accepted |  | — | — |
| [0056](0056-python-build-target.md) | 2026-12-18 | `truss build --target=python` + Python E2E | accepted |  | — | — |
| [0055](0055-python-e2e.md) | 2026-12-18 | Python SDK 真宿主 E2E + Python zip 附加脚本安装 | accepted |  | — | — |
| [0054](0054-wasm-cli-e2e.md) | 2026-12-18 | wasm CLI 端到端冒烟通过 | accepted |  | — | — |
| [0053](0053-sdk-parity.md) | 2026-12-18 | SDK 完整化一轮：wasm 深度/Startup/DataDir/Stat/List + Python Call/总线/FS | accepted |  | — | — |
| [0052](0052-wasm-bus-and-sdk-inventory.md) | 2026-12-18 | wasm 事件总线桥 + SDK 能力清单 | accepted |  | — | — |
| [0051](0051-wasm-call-bridge.md) | 2026-12-18 | wasm 的 sdk.Call 能力桥（plugin.call） | accepted |  | — | — |
| [0050](0050-wasm-capability-bridge.md) | 2026-12-18 | wasm 能力桥第一版（ReadFile / WriteFile） | accepted |  | — | — |
| [0049](0049-wasm-runtime-first-slice.md) | 2026-12-18 | wasm 运行时 / SDK wasip1 第一版（M10） | accepted |  | — | — |
| [0048](0048-license-dco-wazero.md) | 2026-12-18 | Apache-2.0、DCO 与 wazero 依赖引入 | accepted |  | — | — |
| [0047](0047-python-toolchain-download.md) | 2026-12-18 | Python 解释器自动下载进 toolchain（Windows/amd64 第一版） | accepted |  | — | — |
| [0046](0046-python-mode.md) | 2026-12-18 | Python SDK / 执行模式第一版（M11）；wasm 待依赖决策 | accepted |  | — | — |
| [0045](0045-m22-closeout.md) | 2026-12-18 | M22 收尾：CR 残留清理与 handler 测试 | accepted |  | — | — |
| [0044](0044-twc-candidate-activation.md) | 2026-12-18 | TWC planner 候选校验接入激活检查（P-018） | accepted |  | — | — |
| [0043](0043-twc-provider-config.md) | 2026-12-18 | TWC planner provider 的 workspace / 项目级配置 | accepted |  | — | — |
| [0042](0042-sdk-event-bus.md) | 2026-12-18 | SDK 事件总线（Publish / Subscribe） | accepted |  | — | — |
| [0041](0041-twc-cli-apply.md) | 2026-12-18 | TWC planner 的 CLI 入口、provider 默认值与候选写回 | accepted |  | — | — |
| [0040](0040-planner-http.md) | 2026-12-18 | TWC planner 宿主 HTTP 入口（v2.1.0-alpha） | accepted |  | — | — |
| [0039](0039-planner-host-adapter.md) | 2026-12-18 | TWC Planner 宿主适配：TwcPlan → L1 校验 → 反馈重试 | accepted |  | — | — |
| [0038](0038-plugin-call-and-planner.md) | 2026-12-18 | M22 第一步：`plugin.call` 宿主代理 + TWC Planner 契约骨架 | accepted |  | — | — |
| [0037](0037-twc-core-and-sdk-modes.md) | 2026-12-18 | TWC 内核归位 `twc/`；native 插件与 SDK 执行模式（修订上一轮设计） | accepted |  | — | — |
| [0036](0036-self-bootstrap-trial.md) | 2026-12-18 | 单会话自举试跑（M25 起点） | accepted |  | — | — |
| [0035](0035-permissions-concurrency.md) | 2026-12-18 | permissions 运行时生效与并发多 run | accepted |  | — | — |
| [0034](0034-workflow-runs-cli.md) | 2026-12-18 | 工作流 CLI / 页面入口与运行历史 | accepted |  | — | — |
| [0033](0033-docsync-builtin.md) | 2026-12-18 | doc-sync builtin：确定性的文档一致性检查 | accepted |  | — | — |
| [0032](0032-mcp-readonly.md) | 2026-12-18 | MCP 只读治理面（M24 / M14 第一步） | accepted |  | — | — |
| [0031](0031-project-run-roots.md) | 2026-12-18 | project: / run: 逻辑根（M21） | accepted |  | — | — |
| [0030](0030-close-idle-activate.md) | 2026-12-18 | 关闭 / 空闲回收 / 项目激活闭包检查 | accepted |  | — | — |
| [0029](0029-on-demand-open.md) | 2026-12-18 | M21 续：按需打开插件 = 启动硬依赖闭包 | accepted |  | — | — |
| [0028](0028-activation-deps.md) | 2026-12-18 | M21 续：安装容忍缺依赖，启动做激活检查 | accepted |  | — | — |
| [0027](0027-workflow-engine.md) | 2026-12-18 | M21 第一片：工作流执行引擎与运行目录 | accepted |  | — | — |
| [0026](0026-plugin-config.md) | 2026-12-18 | M23 插件配置：声明、优先级合并与 SDK 交付 | accepted |  | — | — |
| [0025](0025-workspace-runtime.md) | 2026-12-18 | M20 运行时切片：默认工作区、共享区与 workspace: 逻辑根 | accepted |  | — | — |
| [0024](0024-workspace-config.md) | 2026-12-18 | 工作区配置：WorkspaceSpec 与 workspace check | accepted |  | — | — |
| [0023](0023-self-bootstrap.md) | 2026-12-18 | TWC 自举：Truss 仓库成为第一个 truss.project | accepted |  | — | — |
| [0022](0022-twc-l1-schemas.md) | 2026-12-18 | TWC L1 首批：twc/v1 schema 与 project check | accepted |  | — | — |
| [0021](0021-process-tree-kill.md) | 2026-12-18 | B6 · 进程树终止 | accepted |  | — | — |
| [0019](0019-multi-session-state.md) | 2026-12-18 | 多会话协作协议：自描述目录、上下文包与轮次确认 | accepted |  | — | — |
| [0020](0020-audit-2026-12-17.md) | 2026-12-17 | 审计 2026-12-17 的处理与质量门禁 | accepted |  | — | — |
| [0018](0018-twc-dev-workflow.md) | 2026-12-17 | 用 TWC 治理 Truss 自身的开发流程（dogfooding workflow） | accepted |  | — | — |
| [0017](0017-twc-composer.md) | 2026-12-17 | TWC（Truss Workflow Composer）：项目规格与工作流合成前端 | accepted |  | — | — |
| [0016](0016-plugin-call.md) | 2026-12-15 | `plugin.call`：协作的两种写法 | accepted |  | — | — |
| [0015](0015-collaboration-runtime.md) | 2026-12-15 | 多插件协作运行时与工作区 | accepted |  | — | — |
| [0014](0014-reachability.md) | 2026-12-13 | 防御的可达性原则 | accepted |  | — | — |
| [0013](0013-M8接线方案.md) | 2026-12-12 | M8 接线方案：把调度器与能力网关接进 app | accepted |  | — | — |
| [0012](0012-术语拆分.md) | 2026-12-12 | 术语拆分：作者身份与运行形态 | accepted |  | — | — |
| [0011](0011-工具链策略.md) | 2026-12-12 | 工具链策略：内置哈希、失败关闭 | accepted |  | — | — |
| [0010](0010-SDK形态与构建目标.md) | 2026-12-12 | SDK 形态与构建目标 | accepted |  | — | — |
| [0009](0009-External文件访问边界.md) | 2026-12-12 | External 插件的文件访问：隔离优先于监控 | accepted |  | — | — |
| [0008](0008-文档治理.md) | 2026-12-12 | 文档治理：ROADMAP 是唯一进度源 | accepted |  | — | — |
| [0007](0007-调度器设计.md) | 2026-12-12 | 调度器：分层并发与失败回滚 | accepted |  | — | — |
| [0006](0006-External运行时加固.md) | 2026-12-11 | External 运行时的加固边界 | accepted |  | — | — |
| [0005](0005-observed来源与可信度.md) | 2026-12-11 | observed 的来源与可信度 | accepted |  | — | — |
| [0004](0004-依赖强度与降级策略.md) | 2026-12-11 | 依赖强度与降级策略：Kind 是权威 | accepted |  | — | — |
| [0003](0003-弃用Gin改用标准库.md) | 2026-12-10 | 弃用 Gin，改用标准库 net/http | accepted |  | — | — |
| [0002](0002-共享缓存.md) | 2026-12-10 | 共享缓存 | accepted |  | — | — |
| [0001](0001-插件形态与生产链路.md) | 2026-12-10 | 插件形态、UI 承载与编译链路 | accepted |  | — | — |
<!-- END RECORDS:DEVNOTE-INDEX -->

## 什么时候不写这里

- CR findings / 修复清单写 .codereview/<roundId>/round.json 与 RESULT.md。
