# 2027-01-02 后续 CR 独立验收记录（round `2027-01-02-02`：Pages 评审版本元数据 + Windows M30 selfcheck 超时）

- 验收对象：follow-up 修复 `b447365b62a27510bdcddad69849289d8ec2fbe8`
- 评审基线：`b2fad2e398c9a74793ed7c34833275c6bbebd3d0`（上一 accepted CR `2027-01-02` 的 `headCommit`）
- 提交关系：`b447365` 父提交 `633f82bc795e41e9d56ac2d8a0d8185573c81784`（`docs(cr): accept 2027-01-02 development-mode CR round`，即 `633f82b`），祖父 `b2fad2e`；DCO `Signed-off-by: Hang Jiayu (TimeOoout) <TimeOoout@outlook.com>` 正确；tag `v2.7.12-alpha`（对象 `5a45ea05…`）未移动。
- 范围：`b2fad2e..b447365` 共 12 个文件（`633f82b` 的 CR 记录/验收/文档 10 文件 + `b447365` 的 2 个修复文件）；实现/CI 改动仅 `b447365` 的 `.codereview/2027-01-02/README.md`（+1）与 `truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py`（+3/−1）。
- 评审者：`cr-review-0116`（独立 reviewer，非实现者）；原始记录：[README.md](README.md)（append-only）
- 验收者：`cr-verify-0116`（独立 verifier，非实现者；本次未修改实现代码、CI 配置、其他文档或旧轮 `.codereview/2027-01-02/`，未 commit/push/tag/round）
- 验收日期：2027-01-02
- 结论：**验收通过**。P0 0；P1 0；P2 0；P3 1 条后续改进建议（外层预算/节点预算关系，非阻塞，不登记 ledger/backlog、不新增 finding 编号）。两个失败根因（Pages `评审版本` 元数据缺失、Windows M30 selfcheck 300s 外层超时）均已闭合。

## 1. 提交与 diff 核对

- `git show --stat b447365` → 2 files changed、+4/−1：`.codereview/2027-01-02/README.md` +1、`repo_workflow_selfcheck.py` +3/−1；父 `633f82b`；提交信息 `fix(ci): avoid 300s selfcheck timeout and expose CR review version` 与 DCO 正确。
- `git diff --name-status 633f82b..b447365` → 仅 `M .codereview/2027-01-02/README.md`、`M truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py`。
- `git diff --name-status b2fad2e..b447365` → 12 文件：上述 2 文件 + `633f82b` 的 `.codereview/2027-01-02/{round.json,README.md,RESULT.md,01-acceptance-1.md,02-acceptance-2.md}`、`.codereview/{README.md,STATUS.md,ledger.json}`、`.devnote/0116-development-modes.md`、`README.md`、`ROADMAP.md`；无其它实现/CI workflow 改动。
- `git show b447365 -- .codereview/2027-01-02/README.md truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py` 核对：README 第 5 行新增 `- 评审版本：\`v2.7.12-alpha\``（位于评审者行后、评审基线行前）；selfcheck 第 115–117 行补注释，第 118 行 `timeout=300` → `timeout=1200`。
- 旧轮 `.codereview/2027-01-02/`：`round.json` 仍 `status=accepted`、`baseCommit=f6e81ff…`、`headCommit=b2fad2e…`、10 条 findings 全 `fixed`；本次验收未修改旧轮任何文件（`b447365` 仅追加评审版本行）。`git diff --check` 干净。

## 2. 失败根因与修复完整性

1. **Pages run `53294656041`**（`Validate generated Pages artifact` / `check_site.py`）：
   - 独立复现：`633f82b:.codereview/2027-01-02/README.md` 经 `build_site._review_version_from_readme` 解析为 `'—'`；`check_site.py` 对 `—` 版本会报 `code review archive has entries without a review version`。
   - 修复后：当前 `.codereview/2027-01-02/README.md` 解析为 `'v2.7.12-alpha'`；本轮新 README（`.codereview/2027-01-02-02/README.md`）解析为 `'v2.7.12-alpha'`，标题/摘要亦可解析；历史其它 21 轮均已有版本（本地 `check_site` 22 轮全过）。**完整**。
2. **CI run `53294655970`**（Windows job M30 `round + Python workflow self-check`）：
   - 根因：selfcheck 外层 `subprocess.run(..., timeout=300)` 早于 default workflow 节点预算；Windows 冷缓存下 `test`（600s 上限）/`vet`（默认 600s）/`cross-build`（900s）/`doc-sync`（默认 600s）串行超过 300s 时被外层误杀。
   - 修复后核对：`repo_workflow_selfcheck.py` 的 `timeout=` 仅 `120`（`http_json`）、`1200`（`truss run`）、`10`（`host.wait`），无 `300`；`roundselfcheck/main.go` 仅 `exec.Command(py, script)` + `cmd.Run()`，无外层 `CommandContext`/超时；`test`/`cross-build` 显式 600/900s，其余节点默认 600s，节点级预算仍独立生效。**对已报告失败完整**。
   - 说明：GitHub Actions run 编号、annotation 文本来自 lead 提供的 CI 证据；本机未直接访问 Actions 服务端；未在 Windows runner 实测 1200s 内实际耗时。
3. **是否仅需两处修改**：`b447365` 确仅两文件，改动与失败一一对应；`pages.yml`/`ci.yml` 无需变更；`single_exe_smoke.py` 的 180s 只用于 governance 示例项目（非仓库 default workflow），不受影响。

## 3. 本地 Pages 三步验证（独立执行）

使用 `.venv\Scripts\python.exe`（Python 3.12.14），在仓库根执行（与 `.github/workflows/pages.yml` 一致）：

| 步骤 | 命令 | 结果 |
|---|---|---|
| 生成文档源 | `python truss-plugins/timeooout-site-workflow/build_site.py` | **exit 0**；`117 devnotes, 22 reviews, 20 docs; 342 source documents are linked in place` |
| MkDocs 严格构建 | `python -m mkdocs build --strict` | **exit 0**；`Documentation built in 4.77 seconds` |
| 校验产物 | `python truss-plugins/timeooout-site-workflow/check_site.py` | **exit 0**；`site check OK: source_documents=342, rendered_html_pages=323, pages_with_seo_meta=323, local_links_checked=95634, devnote_entries=117, review_rounds=22, docs_pages=20` |

- 运行后 `git status --porcelain` 仅未跟踪 `.codereview/2027-01-02-02/`（`.site-src/`、`site/` 均被忽略，未改动已跟踪文件）。
- 本地 Pages 只处理 git 跟踪的 `.codereview/<ref>/README.md`；本轮 README 尚未 commit，故 `review_rounds=22`（不含新轮）；已单独验证本轮 README 的版本/标题/摘要，提交后预期 `review_rounds=23` 且新轮不会出现 `—`。

## 4. Python 语法/超时常量/包装器核对

- `ast.parse` 校验 `repo_workflow_selfcheck.py`、`build_site.py`、`check_site.py` → AST OK。
- `repo_workflow_selfcheck.py`：`timeout=` 仅 `120`/`1200`/`10`，无 `300`；`subprocess.run` 其它调用（`go build`、`truss build`）未设 timeout，不会形成新的 300s 瓶颈。
- `roundselfcheck/main.go`：`exec.Command` + `cmd.Run()` 无超时；Python 侧 1200s 为实际外层预算。
- default workflow 节点预算：`test` 600s、`cross-build` 900s、其余默认 600s（`twc/workflow/workflow.go`）。
- P3 建议：外层 1200s 未与节点预算之和（≥2700s）挂钩，慢 runner 实际耗时落在 1200–2700s 时仍可能外层先超时；建议后续提高到 1800–2400s 或支持 `TRUSS_SELFCHECK_TIMEOUT` 环境变量（默认 1200s），并在插件 README 说明预算关系。**本轮不修复**；按 lead 决定仅在 RESULT/验收记录中作为后续改进建议，不登记 `.codereview/ledger.json` findings/`BACKLOG.md`、不新增 finding 编号（reviewer 临时称 CR-407）。

## 5. 门禁预期与 default workflow 实测

- 门禁预期：上一 accepted CR `2027-01-02` head 为 `b2fad2e`；`b447365` 改 `truss-plugins/**`（`sensitivePaths`），在未收口本轮前 `review-gate` 会以 `REV-001` 阻断（reviewer 源码探针已验证）；`decision-gate` 不触发（`truss-plugins/**` 不在 `decisionPaths`，`633f82b` 仅记录/文档）。这是门禁设计预期，不是修复缺陷；仅推送 `b447365` 时 CI 仍可能 `REV-001`，需本轮 accepted 记录提交后重跑确认。
- 本验收未重放“更新前”的 default workflow（避免重复编排检查）；以 reviewer 的源码探针与上述门禁语义为依据，重点验证 accepted 记录更新后的最终状态：
  - 写入 accepted `round.json`（base `b2fad2e`、head `b447365`、findings 空）、`RESULT.md`、本文件，更新 `.codereview/ledger.json`（rounds 追加 `2027-01-02-02`，`closed=true`、`legacy=false`）与 `project` 字段，records `index-build` 重建索引，`cr_ledger.py render`/`check` 通过后：
  - **验收通过运行 `20270102-125446-6b2e`**：**15 个节点全部 `ok`**（`check`、`arch-check`、`plugin-check`、`test` 285.1s、`vet`、`cross-build`、`doc-sync`、`records-validate`、`index-check`、`decision-gate`、`cr-ledger-check`、`review-gate`、`cr`、`cr-fix`、`consolidate`）；counts `9/307`（review `0/0`，均为排除路径下的记录/文档）；`test` 285.1s 已接近旧 300s 外层预算、处于新 1200s 外层与 600s 节点预算内，直观印证本次外层超时修复的必要性；`review-gate`/`decision-gate` 基线 `b447365b62a27510bdcddad69849289d8ec2fbe8`（`baselineSource=latestAcceptedCR`、`latestAcceptedCR=2027-01-02-02`）、`triggered=false`；`records-validate`（rounds=23）、`index-check`（`stale=[]`）、`cr-ledger-check`（rounds=23/findings=398/fixed=345/p3_backlog=21/policy_blockers=0）均 ok。
  - 回填 run id 到 ledger/验收/RESULT 并重新 `cr_ledger.py render` 后，**最终确认运行 `20270102-130007-fec9`**（`test` 70.0s、counts `9/307`、review `0/0`）：**15/15 全部 `ok`**，基线与结论同上；该 run 后仅将 ledger 项目字段与验收/RESULT 的 run id 文案从 R1 更新为最终 R2 并重新 `render`/`check`，未改实现/配置/round.json/记录结构；最终 commit C 后由 lead 运行最终 default workflow 收口。

## 6. 台账与索引状态

- `.codereview/2027-01-02-02/round.json`：`schema=truss.cr-round/v1`、`roundId=2027-01-02-02`、`date=2027-01-02`、`baseCommit=b2fad2e398c9a74793ed7c34833275c6bbebd3d0`、`headCommit=b447365b62a27510bdcddad69849289d8ec2fbe8`、`status=accepted`、`reviewer/verifier` 独立名称、`notesFile=README.md`、`findings=[]`、`acceptance` outcome/date/evidence 完整。
- `.codereview/ledger.json`：rounds 追加 `2027-01-02-02`（`entry=2027-01-02-02/README.md`、`status` 验收通过、`legacy=false`、`closed=true`）；`findings` 保持 398 条（不新增 CR-407）；`project.checked` 保持 `2027-01-02`，`stageNote`/`acceptanceBaseline`/`readmeStatus` 更新为含 follow-up、`b447365`、Pages/CI 修复及 default workflow run id。
- records `index-build` 后 ROADMAP `truss-meta`：`latestRound=2027-01-02-02`、`latestCommit=b447365b62a27510bdcddad69849289d8ec2fbe8`；`.codereview/README.md` 的 `RECORDS:ROUND-INDEX` 与 ROADMAP `RECORDS:ROADMAP-ROUNDS` 增加 `2027-01-02-02` 行（evidence=`2027-01-02-02/01-acceptance-1.md`）。
- `cr_ledger.py render`/`check` → **`CR ledger check OK: rounds=23, findings=398, fixed=345, p3_backlog=21, policy_blockers=0`**（0 错误）；`TestRepositoryRecordsValidate`/`TestRepositoryIndexesCurrent` 通过；`git diff --check` 通过。
- 旧轮 `.codereview/2027-01-02/` 未改；`README.md` 原文（reviewer）未改，新轮目录仅含 reviewer README + 本轮 verifier 的 RESULT/01/round.json。

## 7. 未验证项与限制

1. 未直接访问 GitHub Actions 服务端；Pages/CI run 编号、失败步骤与 `TimeoutExpired` 文本来自 lead 证据；未在 GitHub Windows runner 实测 1200s 内实际耗时。
2. 未执行 M30 `roundselfcheck` 端到端（启动宿主 + 跑 default workflow）；仅核对脚本语法、超时常量、包装器无额外超时与节点预算。
3. 本机 Pages `review_rounds=22`（新轮未 commit）；提交后预期 23，新 README 已带 `评审版本`（独立解析确认）。
4. 未验证推送 `b447365` 后 CI 的最终结果（需本轮 accepted 记录提交后由 CI 复跑；仅推送修复提交时 review-gate 的 REV-001 属预期）。
5. P3 外层预算改进建议未在本轮修复/未登记 ledger/backlog（按 lead 决定）。

## 8. 修改文件与工作树

- 新增：`.codereview/2027-01-02-02/{RESULT.md,01-acceptance-1.md,round.json}`（README.md 为 reviewer 原有，未改）。
- 更新：`.codereview/ledger.json`。
- 生成视图（未手改）：`.codereview/README.md`、`.codereview/STATUS.md`、根 `README.md`、`ROADMAP.md`（`cr_ledger.py render` + records `index-build`）。
- 工作树：HEAD `b447365`；tracked 改动仅上述 `.codereview`/`README.md`/`ROADMAP.md` 与未跟踪 `.codereview/2027-01-02-02/`；无实现/CI/其他文档/`.devnote`/旧轮改动；未 commit/push/tag/round；`git diff --check` 通过。
- 最终 commit C 与 CI 复跑由 lead 执行；`task-36` 在记录完成后标记 complete。
