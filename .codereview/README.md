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
