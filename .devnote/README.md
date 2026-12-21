# .devnote —— 开发决策记录

记录**为什么这么做**。不是聊天记录，不是文档，不是调试日志（那些在 `.debug/`）。

## 为什么单独一个目录

半年后回看代码，你一定会问「当初为什么不用 X」。聊天记录找不到，代码注释写不下，
`docs/` 又太正式——这里就是给这类问题准备的。

## 每条记录的格式

```markdown
# NNNN 决策标题

- 日期：
- 状态：草案 / 已定 / 已废弃

## 背景
要解决什么问题，约束是什么。

## 备选方案
A / B / C，每个一句优劣。

## 决策
选了什么，以及**为什么**。

## 后果
需要接受什么代价；什么情况下应该重新考虑。
```

## 索引（按时间）

| 日期 | 编号 | 标题 | 状态 | 对应里程碑 |
|---|---|---|---|---|
| 2026-12-22 | [0086](0086-dsh-hook-bridge.md) | DSH Hook Bridge 接入与安装命令修正 | 已定 | v2.5.8-alpha 模板与使用流程优化 |
| 2026-12-22 | [0085](0085-builtin-workflows-and-hook-install.md) | 内置 devnote/cr 门禁与 Hook 安装 | 已定 | v2.5.8-alpha 模板与使用流程优化 |
| 2026-12-21 | [0084](0084-agent-goal-loop-and-outbound.md) | 按 Workflow 反复驱动 Agent：Hook 目标循环（A，当前）与 Truss Outbound 编排（B，v3） | 已定（A 当前，B 留 v3） | v2 模板与使用流程优化；v3 有界编排前置设计 |
| 2026-12-21 | [0083](0083-same-project-concurrency-draft.md) | 同项目并发 run/round（v2+ 草案） | 草案 / 可行性评估 | v2+ |
| 2026-12-21 | [0082](0082-host-projects-runtime-stack.md) | Host / ProjectContext / RuntimeStack 目标架构与所有权重整（设计稿） | 已拍板 | M33–M35 重整；CR-298～305/309/311（宿主生命周期、项目上下文、runtime、token、审批、入口一致性） |
| 2026-12-21 | [0081](0081-multi-project-host.md) | 多项目共享宿主（全局插件服务）与并发 run | 已落地 | M34（多项目共享宿主）、M35（多项目并发 run） |
| 2026-12-21 | [0080](0080-repl-and-daemon.md) | 交互 REPL 与后台宿主（`truss serve -daemon` / `truss stop`） | 已落地 | M33（release 收口） |
| 2026-12-20 | [0079](0079-runtime-permission-approval.md) | 插件运行时权限申请与 agent/human 审批通道 | 已落地 | M32（release 收口 / 权限审批） |
| 2026-12-20 | [0078](0078-single-exe-bootstrap.md) | 单 exe 项目起步（release 收口）：语言无关 starter、ROADMAP SSOT、可选 workflow 与模板导入导出 | 已落地 | M31（v2 release 收口） |
| 2026-12-20 | [0077](0077-m14-closeout-hooks-decisions.md) | 收口到对外 release：M14 范围、agent hook 与 workflow decision | 已定（部分落地） | M14 / M21 |
| 2026-12-20 | [0076](0076-cr-ledger.md) | CR 台账单一事实源与冷热分层 | 已落地 | M25 |
| 2026-12-20 | [0075](0075-runs-cache.md) | runs 缓存上限 runsCacheMaxBytes 与旧 runs 归档 | 已定 | M21 |
| 2026-12-20 | [0074](0074-breaking-m4-layout.md) | v2.4.0-alpha 破坏性布局：移除 workflow.dag.json、runs 命名空间 | 已定 | M21 / M30 |
| 2026-12-20 | [0073](0073-multi-workflow.md) | 一个 project 多条 workflow | 已定 | M21 |
| 2026-12-19 | [0072](0072-wasi-handle-fs-quota.md) | WASI 句柄式只读 FS 与资源配额 | 已落地 | M10 |
| 2026-12-19 | [0071](0071-round-protocol-slice.md) | M30 第一片：project 级 stateVersion + round start/finish | 见正文 | — |
| 2026-12-19 | [0070](0070-cr-127-130-131.md) | CR-127/130/131 收尾（全部剩余项闭合） | 见正文 | — |
| 2026-12-19 | [0069](0069-cr-remaining-fixes-2.md) | 第七轮 CR 剩余项清理（二） | 见正文 | — |
| 2026-12-19 | [0068](0068-cr-remaining-fixes.md) | 第七轮 CR 剩余项清理（非 P1） | 见正文 | — |
| 2026-12-19 | [0067](0067-demo-web-hosted.md) | demo-web 同源托管（/demo/）并删除旧内嵌页 | 见正文 | — |
| 2026-12-19 | [0066](0066-demo-page-token.md) | 演示页不再内嵌 admin token + 独立 demo-web 模板骨架 | 见正文 | — |
| 2026-12-18 | [0065](0065-pre-review-fixes.md) | 预审 findings 修复（CR 由另一会话开启） | 见正文 | — |
| 2026-12-18 | [0064](0064-pluggable-templates.md) | 可选模板接口（内置 + 外部目录模板） | 已落地 | — |
| 2026-12-18 | [0063](0063-consolidate-design.md) | consolidate 节点设计考虑（未实现） | 设计草案 | — |
| 2026-12-18 | [0062](0062-template-e2e-dist.md) | dev-workflow 模板 E2E + 分发打包 | 已通过 | — |
| 2026-12-18 | [0061](0061-m25-fix-template.md) | M25 切片：fix builtin（gofmt）+ `truss project init` dev-workflow 模板 | 已落地 | — |
| 2026-12-18 | [0060](0060-go-toolchain-path-verified.md) | 新 Go toolchain 路径实测 + 版本升到 v2.1.1-alpha | 见正文 | — |
| 2026-12-18 | [0059](0059-go-toolchain-path-and-venv.md) | Go toolchain 路径对齐 Python + M11 venv / 依赖自检 | 已落地 | — |
| 2026-12-18 | [0058](0058-default-toolchain-path.md) | 项目路径默认 toolchain 自动下载实测 | 已通过 | — |
| 2026-12-18 | [0057](0057-python-download-verified.md) | Python 自动下载实测通过 + 嵌入式解释器 sys.path 修复 | 已验证 | — |
| 2026-12-18 | [0056](0056-python-build-target.md) | `truss build --target=python` + Python E2E | 已落地 | — |
| 2026-12-18 | [0055](0055-python-e2e.md) | Python SDK 真宿主 E2E + Python zip 附加脚本安装 | 已通过 | — |
| 2026-12-18 | [0054](0054-wasm-cli-e2e.md) | wasm CLI 端到端冒烟通过 | 已通过 | — |
| 2026-12-18 | [0053](0053-sdk-parity.md) | SDK 完整化一轮：wasm 深度/Startup/DataDir/Stat/List + Python Call/总线/FS | 已落地 | — |
| 2026-12-18 | [0052](0052-wasm-bus-and-sdk-inventory.md) | wasm 事件总线桥 + SDK 能力清单 | 已落地 | — |
| 2026-12-18 | [0051](0051-wasm-call-bridge.md) | wasm 的 sdk.Call 能力桥（plugin.call） | 已落地 | — |
| 2026-12-18 | [0050](0050-wasm-capability-bridge.md) | wasm 能力桥第一版（ReadFile / WriteFile） | 已落地 | — |
| 2026-12-18 | [0049](0049-wasm-runtime-first-slice.md) | wasm 运行时 / SDK wasip1 第一版（M10） | 已落地 | — |
| 2026-12-18 | [0048](0048-license-dco-wazero.md) | Apache-2.0、DCO 与 wazero 依赖引入 | 已定 | — |
| 2026-12-18 | [0047](0047-python-toolchain-download.md) | Python 解释器自动下载进 toolchain（Windows/amd64 第一版） | 已实现 | — |
| 2026-12-18 | [0046](0046-python-mode.md) | Python SDK / 执行模式第一版（M11）；wasm 待依赖决策 | Python 已实现 | — |
| 2026-12-18 | [0045](0045-m22-closeout.md) | M22 收尾：CR 残留清理与 handler 测试 | 已定 | — |
| 2026-12-18 | [0044](0044-twc-candidate-activation.md) | TWC planner 候选校验接入激活检查（P-018） | 已定 | — |
| 2026-12-18 | [0043](0043-twc-provider-config.md) | TWC planner provider 的 workspace / 项目级配置 | 已定 | — |
| 2026-12-18 | [0042](0042-sdk-event-bus.md) | SDK 事件总线（Publish / Subscribe） | 已定 | — |
| 2026-12-18 | [0041](0041-twc-cli-apply.md) | TWC planner 的 CLI 入口、provider 默认值与候选写回 | 已定 | — |
| 2026-12-18 | [0040](0040-planner-http.md) | TWC planner 宿主 HTTP 入口（v2.1.0-alpha） | 已定 | — |
| 2026-12-18 | [0039](0039-planner-host-adapter.md) | TWC Planner 宿主适配：TwcPlan → L1 校验 → 反馈重试 | 已定 | — |
| 2026-12-18 | [0038](0038-plugin-call-and-planner.md) | M22 第一步：`plugin.call` 宿主代理 + TWC Planner 契约骨架 | 已定 | — |
| 2026-12-18 | [0037](0037-twc-core-and-sdk-modes.md) | TWC 内核归位 `twc/`；native 插件与 SDK 执行模式（修订上一轮设计） | 已定 | — |
| 2026-12-18 | [0036](0036-self-bootstrap-trial.md) | 单会话自举试跑（M25 起点） | 试跑通过 | — |
| 2026-12-18 | [0035](0035-permissions-concurrency.md) | permissions 运行时生效与并发多 run | 已定 | — |
| 2026-12-18 | [0034](0034-workflow-runs-cli.md) | 工作流 CLI / 页面入口与运行历史 | 已定 | — |
| 2026-12-18 | [0033](0033-docsync-builtin.md) | doc-sync builtin：确定性的文档一致性检查 | 已定 | — |
| 2026-12-18 | [0032](0032-mcp-readonly.md) | MCP 只读治理面（M24 / M14 第一步） | 已定 | — |
| 2026-12-18 | [0031](0031-project-run-roots.md) | project: / run: 逻辑根（M21） | 已定 | — |
| 2026-12-18 | [0030](0030-close-idle-activate.md) | 关闭 / 空闲回收 / 项目激活闭包检查 | 已定 | — |
| 2026-12-18 | [0029](0029-on-demand-open.md) | M21 续：按需打开插件 = 启动硬依赖闭包 | 已定 | — |
| 2026-12-18 | [0028](0028-activation-deps.md) | M21 续：安装容忍缺依赖，启动做激活检查 | 已定 | — |
| 2026-12-18 | [0027](0027-workflow-engine.md) | M21 第一片：工作流执行引擎与运行目录 | 已定 | — |
| 2026-12-18 | [0026](0026-plugin-config.md) | M23 插件配置：声明、优先级合并与 SDK 交付 | 已定 | — |
| 2026-12-18 | [0025](0025-workspace-runtime.md) | M20 运行时切片：默认工作区、共享区与 workspace: 逻辑根 | 已定 | — |
| 2026-12-18 | [0024](0024-workspace-config.md) | 工作区配置：WorkspaceSpec 与 workspace check | 已定 | — |
| 2026-12-18 | [0023](0023-self-bootstrap.md) | TWC 自举：Truss 仓库成为第一个 truss.project | 已定 | — |
| 2026-12-18 | [0022](0022-twc-l1-schemas.md) | TWC L1 首批：twc/v1 schema 与 project check | 已定 | — |
| 2026-12-18 | [0021](0021-process-tree-kill.md) | B6 · 进程树终止 | 已定 | — |
| 2026-12-18 | [0019](0019-multi-session-state.md) | 多会话协作协议：自描述目录、上下文包与轮次确认 | 已定 | — |
| 2026-12-17 | [0020](0020-audit-2026-12-17.md) | 审计 2026-12-17 的处理与质量门禁 | 已定 | — |
| 2026-12-17 | [0018](0018-twc-dev-workflow.md) | 用 TWC 治理 Truss 自身的开发流程（dogfooding workflow） | 已定 | — |
| 2026-12-17 | [0017](0017-twc-composer.md) | TWC（Truss Workflow Composer）：项目规格与工作流合成前端 | 已定 | — |
| 2026-12-15 | [0016](0016-plugin-call.md) | `plugin.call`：协作的两种写法 | 已定 | — |
| 2026-12-15 | [0015](0015-collaboration-runtime.md) | 多插件协作运行时与工作区 | 已定 | — |
| 2026-12-13 | [0014](0014-reachability.md) | 防御的可达性原则 | 已定 | — |
| 2026-12-12 | [0013](0013-M8接线方案.md) | M8 接线方案：把调度器与能力网关接进 app | 已定 | M8 |
| 2026-12-12 | [0012](0012-术语拆分.md) | 术语拆分：作者身份与运行形态 | 已定 | M8 |
| 2026-12-12 | [0011](0011-工具链策略.md) | 工具链策略：内置哈希、失败关闭 | 已定 | M7 |
| 2026-12-12 | [0010](0010-SDK形态与构建目标.md) | SDK 形态与构建目标 | 已定 | M7 / M10 / M11 |
| 2026-12-12 | [0009](0009-External文件访问边界.md) | External 插件的文件访问：隔离优先于监控 | 已定 | M6（隔离）/ M15（审计）/ M10（WASM 能力） |
| 2026-12-12 | [0008](0008-文档治理.md) | 文档治理：ROADMAP 是唯一进度源 | 已定 | 跨里程碑 |
| 2026-12-12 | [0007](0007-调度器设计.md) | 调度器：分层并发与失败回滚 | 已定 | M3 |
| 2026-12-11 | [0006](0006-External运行时加固.md) | External 运行时的加固边界 | 已定 | M2 |
| 2026-12-11 | [0005](0005-observed来源与可信度.md) | observed 的来源与可信度 | 已定 | M0 / M4 |
| 2026-12-11 | [0004](0004-依赖强度与降级策略.md) | 依赖强度与降级策略：Kind 是权威 | 已定 | M0 |
| 2026-12-10 | [0003](0003-弃用Gin改用标准库.md) | 弃用 Gin，改用标准库 net/http | 已定 | M1 |
| 2026-12-10 | [0002](0002-共享缓存.md) | 共享缓存 | 已定 | M12 |
| 2026-12-10 | [0001](0001-插件形态与生产链路.md) | 插件形态、UI 承载与编译链路 | 已定 | M7 / M11 / M14 |

## 什么时候不写这里

- **CR findings / 每批修复清单**：写 `.codereview/<日期>/RESULT*.md`，不按修复批次开 devnote；
- 纯 bug fix、文档同步、测试补充：写提交说明 / ROADMAP changelog 即可；
- 只有**影响架构、安全边界、数据模型或兼容性的严重 CR / 重大决策**才开 devnote（例如 demo token 移除、wasm 运行时语义、venv 延迟准备/原子切换）。
- 判断标准：需要写清「备选方案 + 为什么没选别的 + 后果」才写这里；只是「修了什么」就不写。
