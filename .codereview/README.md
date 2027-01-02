# Truss Code Review

本目录按**评审日期**归档 Code Review。一次独立评审 = 一个日期文件夹；根目录只放本文件（分组规则 + 历次评审索引），不放某次评审的详细结论。


## 当前状态 / 怎么读（冷热分层）

- **单一事实源**：`ledger.json`（机读：编号、等级、所属轮次、是否修、验证证据、责任轮次）。本文件的评审索引、根 README 状态与 ROADMAP 顶部状态块、`STATUS.md` 和 `BACKLOG.md` 均由 `cr_ledger.py render` 生成；不要手改生成块。
- **热层（< 1 屏）**：先读 [STATUS.md](STATUS.md)；处理某一轮时只读该轮的 `RESULT.md` 与最新 `acceptance`，不要默认全量读历史评审正文。
- **按编号查单条**：`python truss-plugins/timeooout-cr-ledger/cr_ledger.py show CR-2xx`；或 `grep -rn 'CR-2xx' .codereview` 后只打开命中的原文。
- **旧台账是只读快照**：`bugs/` 目录保留迁移前的手工台账原文供追溯，可能已经过时，不再维护；当前状态以 ledger 为准，查单条用上面的 `show`。
- **验收政策**：P0–P2 或违反已承诺契约的 finding 必须在验收前修复；未修 P3 记入 [BACKLOG.md](BACKLOG.md) 并记录责任轮次（`ownerRound`），允许带账关闭。政策从 `ledger.json.policy.enforceFromRound` 起生效；更早归档为 legacy 迁移。
- **归档正文 append-only**：历史评审 / RESULT / acceptance 全文保留，不因生成状态页而改写。

---

## 目录结构

```text
.codereview/
├── README.md                 ← 本文件：分组规则 + 索引
└── YYYY-MM-DD/               ← 一次评审一个文件夹
    ├── README.md             ← 本次评审入口：结论、P0 清单、阅读顺序
    ├── 00-context.md         ← 可选：评审时的项目理解
    ├── 01-...md
    ├── 02-...md
    └── ...
```

---

## 分组规则

1. **日期口径**：文件夹名用 `YYYY-MM-DD`，取**评审归档日期**（Asia/Shanghai），以该次评审 `README.md` 顶部的“日期”为准。
2. **一次评审一个文件夹**：一次独立评审的全部材料放在同一个日期文件夹内，不散落在根目录。
3. **同一天多次评审**：第一次用 `YYYY-MM-DD`，第二次起用 `YYYY-MM-DD-02`、`YYYY-MM-DD-03`，依此类推；不要在同一天文件夹里再嵌套日期。
4. **同一评审的补充/修订**：留在原文件夹，在 `README.md` 增加 `## 修订记录`，不新建文件夹；只有跨日期的新独立评审才新建日期文件夹。
5. **必须有入口**：每个日期文件夹必须有 `README.md`，包含评审范围、基线、结论摘要、P0 清单、阅读顺序。其他文件用两位数序号命名：`00-context.md`、`01-contract-and-api.md`……
6. **CR ID 全局递增**：`CR-001` 起按发现顺序连续编号，**跨日期、跨轮次都不重置，也不复用**。
   引用时直接写 `CR-063`；已归档的编号即使问题被撤销也保留空号（写"已撤销"而不是删号）。
   - 历史备注：第一轮 `CR-015` 有一处小写 `cr-015` 笔误，按规则 8 不改历史文件。
7. **链接层级**：
   - 日期文件夹内的文档引用仓库根文件：`../../internal/...`；
   - 引用同一评审的文档：直接写 `01-...md`；
   - 跨评审引用：`../YYYY-MM-DD/README.md`；
   - 本根 README 引用日期文件夹：`YYYY-MM-DD/README.md`；引用仓库根：`../README.md`。
8. **归档后不移动/不重命名**：需要勘误时在原 `README.md` 加 `## 勘误`，或按规则新建一次评审；不要悄悄改目录名，避免外部引用失效。
9. **不写本机绝对路径、token、个人信息**：证据命令用相对路径，提交/分享前自己再扫一遍。
10. **根 README 不放长结论**：这里只维护规则和索引，详细 findings 放日期文件夹。

---

## 评审索引

<!-- BEGIN CR-LEDGER:CODEREVIEW-INDEX -->
| 日期 | 主题 | 基线 | 入口 | 状态 |
|---|---|---|---|---|
| 2026-12-11 | 第一轮：API / Repair / Gate / Runtime 全面评审（B 方案：语义评审优先） | `5fb673d` + 工作区 `cmd/truss/main.go` 未提交修改 | [2026-12-11/README.md](2026-12-11/README.md) | 已处理（P0 已修，D2/部分安全项仍开放），见 [RESULT.md](2026-12-11/RESULT.md) |
| 2026-12-13 | 第二轮：Build / Install / Capability / Scheduler 全面评审（版本保持 `v1.0.9-beta.1`） | `14f026d`（工作区干净） | [2026-12-13/README.md](2026-12-13/README.md) | 已处理/部分在第三轮复核 |
| 2026-12-13-02 | 第三轮：第二轮修复复核（安装鉴权 / 能力文件边界 / Gate 观测语义） | `037136f`（工作区干净，`v1.0.9-beta.2`） | [2026-12-13-02/README.md](2026-12-13-02/README.md) | **验收通过（第三次）**：第三轮 CR 闭合，见 [09-acceptance-3.md](2026-12-13-02/09-acceptance-3.md) |
| 2026-12-13-03 | 第四轮：安装/令牌/文件边界/版本同步复核（`v1.0.9-beta.4`） | `ea527e5`（评审开始时工作区干净） | [2026-12-13-03/README.md](2026-12-13-03/README.md) | **验收通过（有条件）**：P1 主路径通过，P2/P3 残留归第五轮，见 [05-acceptance.md](2026-12-13-03/05-acceptance.md) |
| 2026-12-13-04 | 第五轮：第四轮遗留（CR-051/052/053 残留、CR-057~062）+ 执行命令/工具链/build/repair 口径（`v1.0.9-beta.5`） | `19e0f24`（工作区干净） | [2026-12-13-04/README.md](2026-12-13-04/README.md) | **验收通过（第五轮闭合，`v1.0.9-beta`）**：三次验收；P1/P2 闭合、台账按审计更正，见 [10-acceptance-3.md](2026-12-13-04/10-acceptance-3.md) |
| 2026-12-18 | 第一轮 v2：TWC 内核迁移/workspace/workflow/config/MCP/plugin.call/planner 宿主适配全量评审（`v2.0.3-beta.1`） | `fc78c04`（评审开始时工作区干净） | [2026-12-18/README.md](2026-12-18/README.md) | **验收通过（CR 闭合，版本 `v2.0.3-beta`）**：P1 1 / P2 3 实测通过，P3 7 修 / 3 部分接受，见 [06-acceptance.md](2026-12-18/06-acceptance.md) |
| 2026-12-18-02 | v2 第二轮 / 第七轮：wasm 运行时与桥接、Python 运行时/venv、模板与 init、预审修复复核（`v2.1.1-beta.1`） | `4201645`（评审开始时工作区干净） | [2026-12-18-02/README.md](2026-12-18-02/README.md) | **验收通过（第七轮 CR 闭合，`v2.1.1-beta`）**：两次验收；P1 ×3 与 CR-143～146 实测通过，见 [06-acceptance-2.md](2026-12-18-02/06-acceptance-2.md) |
| 2026-12-19-01 | 第八轮：M30 round/lease/fencing/context/handoff、Python dev-workflow 自举与 CI 自检（`v2.2.1-beta.1`） | `513051d`（评审开始时工作区干净） | [2026-12-19-01/README.md](2026-12-19-01/README.md) | **验收通过（第八轮 CR 闭合，`v2.2.1-beta`）**：CR-157 OS 文件锁修复复核通过；CR-155 仍部分 P3；见 [06-acceptance-2.md](2026-12-19-01/06-acceptance-2.md) |
| 2026-12-19-02 | 第九轮：本地归档云端审查，CR-160～197（审查基线 09733e7/c65db46） | `c65db46` | [2026-12-19-02/README.md](2026-12-19-02/README.md) | 已处理（部分接受边界）；报告与 RESULT 见目录内；后续复评见 2026-12-19-03 |
| 2026-12-19-03 | 第十轮复评：CR-198～209（基线 7efeda2；runtime race 大文件、CR-207、回归测试等） | `c378197`（最终验收基线） | [2026-12-19-03/README.md](2026-12-19-03/README.md) | **验收通过（CR 闭合，`v2.3.0-beta`）**：两次验收，最终见 [02-acceptance-2.md](2026-12-19-03/02-acceptance-2.md) |
| 2026-12-20 | 第十一轮 / v2.4.0 第一轮：多 workflow / runs 命名空间 / `truss-plugins/` 改名 / page 流与 site-workflow / M11 Python 收尾（`v2.4.0-beta.1`） | `154599e`（评审开始时工作区干净） | [2026-12-20/README.md](2026-12-20/README.md) | **验收通过**：CR-210～219 复验通过，见 [01-acceptance-1.md](2026-12-20-02/01-acceptance-1.md) |
| 2026-12-20-02 | 第十二轮：v2.4.0 第二轮独立复验与增量评审（CR-220～229） | `52dc3e0` | [2026-12-20-02/README.md](2026-12-20-02/README.md) | **验收通过（CR-220～229 闭合，v2.4.0-beta）**，见 [01-acceptance-1.md](2026-12-20-02/01-acceptance-1.md) |
| 2026-12-21-01 | 第十三轮：v2.5.6-beta.1 M31–M35 功能面与多项目/并发 runtime 独立评审 | `0a626c7`（评审开始时工作区干净） | [2026-12-21-01/README.md](2026-12-21-01/README.md) | **验收通过（第五次 / 最终）**：CR-230～CR-297 共 68 条本轮 finding 全部处理并验收，CR 闭合；见 [05-acceptance-5.md](2026-12-21-01/05-acceptance-5.md) |
| 2026-12-21-02 | 第十四轮：v2.5.6-beta 独立复验 + 增量评审（TRAE） | `5696eb8`（v2.5.6-beta） | [2026-12-21-02/README.md](2026-12-21-02/README.md) | **验收通过（第二轮复验，最终）**：CR-321 已修；CR-322 P3 backlog（ownerRound=template-and-usage-optimization）；CR-314～320 及 0082 核心切片通过，闭合。见 [03-acceptance-1.md](2026-12-21-02/03-acceptance-1.md) |
| 2026-12-22-01 | 第十五轮：0084 Goal 循环独立 CR（CR-323～CR-332） | `bd36554` | [2026-12-22-01/README.md](2026-12-22-01/README.md) | **独立验收通过（最终）**：0084 方案A 切片1–3 通过，阻塞项清零；CR-331 P3 backlog；见 [03-acceptance-1.md](2026-12-22-01/03-acceptance-1.md) |
| 2026-12-22-02 | 0088 RoundJournal 独立验收与复验（CR-334～CR-354 原文补录） | `ca3b31b..d2dbfce`（46 commits） | [2026-12-22-02/README.md](2026-12-22-02/README.md) | **原始验收不通过（历史补录，待复验）**：CR-334～CR-354 已按 ROADMAP 与 .devnote/0088 修复记录标记 fixed；无修复后独立 acceptance 文档。 |
| 2026-12-23 | 第十六轮：0092 拆分后接线与行为回归专项 CR（CR-355～CR-360） | `a9ee5fd` | [2026-12-23/README.md](2026-12-23/README.md) | **验收通过（最终）**：CR-355～CR-359 已修并验收；CR-360 P3 backlog（ownerRound=workspace-permissions-followup）；见 [01-acceptance-1.md](2026-12-23/01-acceptance-1.md) |
| 2026-12-23-02 | 第十七轮：Truss 全仓独立 CR（CR-361～CR-370） | `7cafdfd`（全仓快照） | [2026-12-23-02/README.md](2026-12-23-02/README.md) | **验收通过（最终）**：CR-361～CR-370 已修并验收；见 [01-acceptance-1.md](2026-12-23-02/01-acceptance-1.md) |
| 2026-12-24 | 第十八轮：Truss 全仓独立 CR（CR-371～CR-374） | `b3bb903`（全仓快照） | [2026-12-24/README.md](2026-12-24/README.md) | **验收通过（最终）**：CR-371～CR-374 已修并验收；见 [01-acceptance-1.md](2026-12-24/01-acceptance-1.md) |
| 2026-12-25 | 第十九轮：工作台与周边链路外部独立 CR（CR-375～CR-383） | `c9c1430`（`v2.7.0-beta`） | [2026-12-25/README.md](2026-12-25/README.md) | **验收通过（最终）**：CR-375～CR-383 已修并验收；见 [01-acceptance-1.md](2026-12-25/01-acceptance-1.md) |
| 2026-12-31 | 第二十轮：Truss 全仓独立 CR（CR-384～CR-396） | `12ea99e`（`v2.7.10-alpha`；上一验收基线 `083e8f5`） | [2026-12-31/README.md](2026-12-31/README.md) | **验收通过（最终）**：CR-384～CR-396 已修并验收；见 [01-acceptance-1.md](2026-12-31/01-acceptance-1.md) |
| 2027-01-02 | 第二十一轮：0116 开发模式批次（v2-23～v2-27）独立 CR（CR-397～CR-406） | `f6e81ff`（`v2.7.12-alpha` 评审基线；实现基线 `ff66288`；修复提交 `b2fad2e`，含 CR-397 二次加固，amend 自 `7f6fd8c`） | [2027-01-02/README.md](2027-01-02/README.md) | **验收通过（最终）**：CR-397～CR-406 已修并验收（含 2027-01-02 二次验收 CR-397 加固，headCommit `b2fad2e`）；见 [01-acceptance-1.md](2027-01-02/01-acceptance-1.md)、[02-acceptance-2.md](2027-01-02/02-acceptance-2.md) |
| 2027-01-02-02 | 第二十一轮 follow-up：Pages 评审版本元数据 + Windows M30 selfcheck 300s 超时修复 | `b2fad2e`（上一 accepted CR `2027-01-02` 的 headCommit）→ 修复提交 `b447365`（父 `633f82b`，祖父 `b2fad2e`） | [2027-01-02-02/README.md](2027-01-02-02/README.md) | **验收通过（最终）**：P0/P1/P2 0，P3 1 条后续改进建议（外层预算/节点预算关系，不登记 backlog）；修复 Pages 评审版本元数据与 Windows M30 selfcheck 超时；见 [01-acceptance-1.md](2027-01-02-02/01-acceptance-1.md) |
<!-- END CR-LEDGER:CODEREVIEW-INDEX -->

最近一次评审（2026-12-20，第十一轮）的快速入口：

- [评审入口](2026-12-20/README.md)
- [多 workflow、runs 命名空间与入口](2026-12-20/01-multi-workflow-and-entrypoints.md)
- [page 流 / site-workflow / Python 工具链 / 插件目录改名](2026-12-20/02-site-flow-python-and-plugin-dirs.md)
- [文档一致性与测试缺口](2026-12-20/03-docs-tests.md)
- [第十一轮证据](2026-12-20/04-evidence.md)

上一轮评审（2026-12-19-03，第十轮）的快速入口：

- [评审入口](2026-12-19-03/README.md)
- [RESULT（状态总表）](2026-12-19-03/RESULT.md)
- [第十一轮修复验收（第一次，不通过）](2026-12-19-03/01-acceptance-1.md)
- [第十一轮修复验收（第二次 / 最终，通过）](2026-12-19-03/02-acceptance-2.md)

上一轮（2026-12-19-02，第九轮）的快速入口：

- [评审入口](2026-12-19-02/README.md)
- [RESULT（部分/接受边界）](2026-12-19-02/RESULT.md)

再早一轮（2026-12-19-01，第八轮）的快速入口：

- [评审入口](2026-12-19-01/README.md)
- [M30 round 协议：fencing / stateVersion / MCP / context（CR-147～152、156）](2026-12-19-01/01-round-protocol.md)
- [Python dev-workflow 与 CI 自检（CR-149、153）](2026-12-19-01/02-python-workflow-ci.md)
- [demo token 与 M30 文档（CR-154、155）](2026-12-19-01/03-docs-and-repo.md)
- [第八轮证据](2026-12-19-01/04-evidence.md)
- [第八轮修复验收（不通过，新增 CR-157）](2026-12-19-01/05-acceptance.md)
- [第八轮最终验收（通过，CR 闭合）](2026-12-19-01/06-acceptance-2.md)

上一轮（2026-12-18-02，v2 第二轮 / 第七轮）的快速入口：

- [评审入口](2026-12-18-02/README.md)
- [wasm 运行时与桥接（CR-119～126）](2026-12-18-02/01-wasm-and-bridge.md)
- [Python 运行时、venv 与 build（CR-127～130、134、142）](2026-12-18-02/02-python-runtime.md)
- [模板、workflow、仓库卫生与文档（CR-131～133、135～141）](2026-12-18-02/03-templates-and-repo.md)
- [第七轮证据](2026-12-18-02/04-evidence.md)
- [第七轮修复验收（第一次，通过有条件）](2026-12-18-02/05-acceptance.md)
- [第七轮最终验收（通过，CR 闭合）](2026-12-18-02/06-acceptance-2.md)

上一轮（2026-12-18，v2 第一轮 / 第六轮）的快速入口：

- [评审入口](2026-12-18/README.md)
- [运行时与契约（逻辑根 / 能力派发 / 调度）](2026-12-18/01-runtime-and-contract.md)
- [工作流、插件配置与入口](2026-12-18/02-workflow-config-and-entrypoints.md)
- [安全边界：plugin.call / 白名单 / MCP](2026-12-18/03-security-mcp-plugincall.md)
- [文档与测试](2026-12-18/04-docs-tests.md)
- [第六轮证据](2026-12-18/05-evidence.md)
- [第六轮修复验收（通过）](2026-12-18/06-acceptance.md)

上一轮存档（2026-12-13-04，第五轮）的快速入口：

- [评审入口](2026-12-13-04/README.md)
- [执行命令 / 安装诊断 / 重建生命周期 / 产物权限](2026-12-13-04/01-install-command-and-reload.md)
- [工具链与 `truss build`](2026-12-13-04/02-toolchain-and-build.md)
- [Repair 搜索与实验口径](2026-12-13-04/03-repair-and-experiments.md)
- [身份、鉴权与可观测性](2026-12-13-04/04-identity-auth-observability.md)
- [清单、Gate 与文档一致性](2026-12-13-04/05-manifest-gate-docs.md)
- [第五轮证据](2026-12-13-04/06-evidence.md)
- [第五轮修复验收（第一次，不通过）](2026-12-13-04/07-acceptance.md)
- [第五轮修复验收（第二次，通过有条件）](2026-12-13-04/08-acceptance-2.md)
- [`.codereview/bugs` 台账审计](2026-12-13-04/09-ledger-audit.md)
- [第五轮最终验收（通过，CR 闭合）](2026-12-13-04/10-acceptance-3.md)

上一轮存档：[2026-12-13-03/README.md](2026-12-13-03/README.md)（第四轮）·
[2026-12-13-02/README.md](2026-12-13-02/README.md)（第三轮）·
[2026-12-13/README.md](2026-12-13/README.md)（第二轮）·
第一轮：[2026-12-11/README.md](2026-12-11/README.md) · [处理记录](2026-12-11/RESULT.md)

---

## 新增一次评审的步骤

1. 按“评审归档日期”创建 `YYYY-MM-DD/`（同一天第二次及以后加 `-02`、`-03`）。
2. 复制或新建 `README.md`，写清：
   - 评审日期、基线 commit、工作区状态；
   - 范围与方法（读/跑/没做什么）；
   - 结论摘要、P0 清单、建议修复顺序；
   - 本次评审的 CR 编号作用域说明。
3. 按主题拆分文件，建议最少：
   - `01-contract-and-api.md`：外部契约/输入边界；
   - `02-repair-and-gate.md`：Gate/Repair 语义；
   - `03-runtime.md`：运行时/生命周期；
   - `04-docs-tests-repo.md`：文档/实验/测试/仓库；
   - `05-open-decisions.md`：未决决策（如果有）；
   - `06-evidence.md`：命令与证据。
   可选 `00-context.md` 记录评审时的项目理解。
4. 修正链接层级（见规则 7），跑一遍链接检查。
5. 在本文件的“评审索引”表里加一行；只在根 README 放入口，不复制长结论。

---

## 约定背后的理由

- **按日期分组**：评审结论依赖当时的 commit、文档和实验口径；按日期隔离后，旧结论不会被新代码“追溯性污染”。
- **每组一个 README**：避免根目录无限膨胀，也方便把某一次评审整体交给另一个会话/人。
- **CR 带日期作用域**：不同日期的 CR-001 很可能是不同问题，必须能唯一引用。
- **归档不移动**：外部会话/issue 可能已经引用了路径；勘误比搬目录安全。

## 轮次索引（records）

<!-- BEGIN RECORDS:ROUND-INDEX -->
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
<!-- END RECORDS:ROUND-INDEX -->
