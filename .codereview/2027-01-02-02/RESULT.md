# 后续 CR 结果：Pages 评审版本元数据 + Windows M30 selfcheck 超时修复（round `2027-01-02-02`）

- 轮次：`2027-01-02-02`
- 评审基线：`b2fad2e398c9a74793ed7c34833275c6bbebd3d0`（上一 accepted CR `2027-01-02` 的 headCommit）
- 评审 HEAD / 修复提交：`b447365b62a27510bdcddad69849289d8ec2fbe8`（父 `633f82b`，祖父 `b2fad2e`；`fix(ci): avoid 300s selfcheck timeout and expose CR review version`，DCO 已签）
- 评审者：`cr-review-0116`（独立 reviewer，非实现者）；原始评审记录：[README.md](README.md)（append-only）
- 验收者：`cr-verify-0116`（独立 verifier，非实现者）；独立验收：[01-acceptance-1.md](01-acceptance-1.md)
- 状态：**验收通过（最终）**（2027-01-02）：P0/P1/P2 0，P3 1 条改进建议（不阻塞、不登记 backlog）；`round.json` 为 `accepted`；ledger round `2027-01-02-02` 已 `closed=true`
- 范围：`b2fad2e..b447365` 共 12 个文件——`633f82b` 的 CR 记录/验收/文档（10 文件）+ `b447365` 的 2 个修复文件（+4/−1）；实现/CI 配置改动仅 `b447365` 两文件，无其它实现或 workflow 配置变更。

## 失败证据与修复

1. **Pages run `53294656041`**：`Build documentation` 的 `Validate generated Pages artifact`（`check_site.py`）失败，报 `code review archive has entries without a review version`。
   - 根因：`.codereview/2027-01-02/README.md` 缺 `评审版本` 字段，`build_site._review_version_from_readme` 回退读取 `- 基线：` 也未命中（旧行是 `- 评审基线：`），返回 `—`；`check_site.py` 检出 landing 页版本 chip 为 `—` 后失败。
   - 修复（`b447365`，+1 行）：README 第 5 行增 `- 评审版本：\`v2.7.12-alpha\``（位于评审者行后、评审基线行前）。
2. **CI run `53294655970`**：仅 Windows job `test (windows-latest)` 的 M30 `round + Python workflow self-check` 失败，annotation 为 `subprocess.TimeoutExpired: ... 'truss run ... -workflow default .' timed out after 300 seconds`；Ubuntu job 全过。
   - 根因：`truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py` 给 `truss run -workflow default .` 的外层 `subprocess.run(..., timeout=300)` 仅 300s，早于 default workflow 节点预算（`test` 600s、`cross-build` 900s、其余默认 600s）；Windows 冷缓存下 `test`/`vet`/`cross-build` 串行超过 300s，被外层误杀。
   - 修复（`b447365`，+3/−1）：外层 `timeout=300` → `timeout=1200`（20 分钟），并补注释说明节点级超时仍由 workflow 控制。
3. 说明：GitHub Actions run 编号、失败步骤与 `TimeoutExpired` 文本来自 lead 提供的 CI 证据；本机未直接访问 GitHub Actions 服务端，但已独立复现 Pages 版本解析失败并验证修复后的 Pages 三步，以及核对超时常量/包装器/节点预算。

## 独立验证（2027-01-02，HEAD `b447365`）

- **提交/diff**：
  - `git show --stat b447365`：2 文件、+4/−1（`.codereview/2027-01-02/README.md` +1；`repo_workflow_selfcheck.py` +3/−1）；父 `633f82b`；DCO 正确。
  - `git diff --name-status 633f82b..b447365`：仅上述两文件；`git diff --name-status b2fad2e..b447365`：12 文件（其余为 `633f82b` 的 `.codereview/2027-01-02/**` 记录/验收、`.codereview/{README,STATUS}.md`、`ledger.json`、`.devnote/0116`、`README.md`、`ROADMAP.md`）；上一 accepted CR `2027-01-02` 仍为 accepted/head `b2fad2e`，旧轮文件未被本次验收修改。
  - `git diff --check`（工作树）干净；tag `v2.7.12-alpha` 未移动。
- **Pages 三步**（`.venv\Scripts\python.exe`，仓库根，对应 `.github/workflows/pages.yml`）：
  - `python truss-plugins/timeooout-site-workflow/build_site.py` → **exit 0**；`117 devnotes, 22 reviews, 20 docs; 342 source documents are linked in place`；
  - `python -m mkdocs build --strict` → **exit 0**；`Documentation built in 4.77 seconds`；
  - `python truss-plugins/timeooout-site-workflow/check_site.py` → **exit 0**；`site check OK: source_documents=342, rendered_html_pages=323, pages_with_seo_meta=323, local_links_checked=95634, devnote_entries=117, review_rounds=22, docs_pages=20`。
  - 运行后 `git status --porcelain` 仍仅未跟踪 `.codereview/2027-01-02-02/`（`.site-src/`、`site/` 均被 `.gitignore` 忽略）。
- **版本元数据**：调用 `build_site._review_version_from_readme`：旧 `633f82b:.codereview/2027-01-02/README.md` → `'—'`；当前 `.codereview/2027-01-02/README.md` → `'v2.7.12-alpha'`；本轮 `.codereview/2027-01-02-02/README.md` → `'v2.7.12-alpha'`，其标题/摘要也可解析（`_review_title_from_readme`/`_review_summary_from_readme`）。
- **Python 语法/超时**：`ast.parse` 校验 `repo_workflow_selfcheck.py`、`build_site.py`、`check_site.py` → AST OK；`repo_workflow_selfcheck.py` 中 `timeout=` 仅 `120`（`http_json`）、`1200`（`truss run`）、`10`（`host.wait`），无 `timeout=300`；`roundselfcheck/main.go` 使用 `exec.Command`+`cmd.Run()`，无外层 `CommandContext`/超时；default workflow `test` 显式 600s、`cross-build` 显式 900s、其余节点按默认 600s。
- **default workflow 实测**（共享宿主 `127.0.0.1:7788`，pid 44012，v2.7.12-alpha；`b447365` 只改 Python selfcheck 脚本与 CR README，未改宿主 Go 代码，二进制无需重建）：
  - 更新 accepted 记录/ledger/索引后：run **`20270102-125446-6b2e`**，**15 节点全部 `ok`**（`test` 节点 285.1s 通过、counts `9/307`（review `0/0`），耗时已接近旧 300s 外层预算、处于新 1200s 外层与 600s 节点预算内）；`review-gate`/`decision-gate` 基线 `b447365b62a27510bdcddad69849289d8ec2fbe8`（`baselineSource=latestAcceptedCR`，`latestAcceptedCR=2027-01-02-02`）、`triggered=false`；`records-validate`（rounds=23）、`index-check`（`stale=[]`）、`cr-ledger-check`（rounds=23/findings=398/fixed=345/p3_backlog=21/policy_blockers=0）均 ok。
  - 回填 run id 并 `cr_ledger.py render` 后最终确认：run **`20270102-130007-fec9`**（`test` 70.0s、counts `9/307`、review `0/0`），**15/15 全部 `ok`**，基线/结论同上；该 run 后仅将 ledger 项目字段与验收/RESULT 中的 run id 文案从 R1 更新为最终 R2 并重新 `render`/`check`，未改实现/配置/round.json/记录结构。
- **台账/索引**：`.codereview/ledger.json` 追加 round `2027-01-02-02`（`entry=2027-01-02-02/README.md`、`status` 验收通过、`legacy=false`、`closed=true`），无新增 findings 编号；`project` 的 `checked/stageNote/acceptanceBaseline/readmeStatus` 已含 follow-up 与 `b447365`、Pages/CI 修复及 default workflow run id。records `index-build` 后 ROADMAP `truss-meta`（`latestRound=2027-01-02-02`、`latestCommit=b447365…`）与 `RECORDS:ROUND-INDEX`/`ROADMAP-ROUNDS` 一致；`cr_ledger.py render`/`check` → **`CR ledger check OK: rounds=23, findings=398, fixed=345, p3_backlog=21, policy_blockers=0`**（0 错误）；`TestRepositoryRecordsValidate`/`TestRepositoryIndexesCurrent` 通过。

## P3 改进建议（后续处理；不登记 ledger/backlog、不新增 finding 编号）

- **外层预算与节点预算的关系**（reviewer 临时称 CR-407，最终不新增编号）：`timeout=1200` 为经验值，未与节点超时之和挂钩。按当前 default workflow 配置，`test` 600s + `vet`（默认 600s）+ `cross-build` 900s + `doc-sync`（默认 600s）的节点预算之和 ≥ 2700s；若慢 runner 实际耗时落在 1200–2700s，外层仍可能先于节点超时失败。建议后续：把外层预算提高到 1800–2400s，或支持环境变量 `TRUSS_SELFCHECK_TIMEOUT`（保留 1200s 默认），并在 `truss-plugins/timeooout-dev-workflow/README.md` 说明外层与节点预算关系。当前修复对已报告的 >300s 失败足够，不阻塞本轮验收；按 lead 决定仅在 RESULT/验收记录中作为后续改进建议，不登记 `.codereview/ledger.json` findings / `BACKLOG.md`。

## 未验证项与限制

1. 未直接访问 GitHub Actions 服务端日志/annotation；Pages/CI run 编号与失败文本来自 lead 证据；未在 GitHub Windows runner 上实测 1200s 内实际耗时。
2. 未执行 M30 `roundselfcheck` 端到端（会起宿主并跑 default workflow）；仅核对脚本语法、超时常量、包装器无额外超时与节点预算。
3. 本机 Pages 只处理 git 跟踪的 `.codereview/<ref>/README.md`：本轮 README 尚未提交，故本地 `review_rounds=22`（不含新轮）；已用解析函数验证本轮 README 的版本/标题/摘要，提交后预期 `review_rounds=23` 且无 `—`。
4. 未验证推送 `b447365` 后 CI 的最终结果；仅推送修复提交时 review-gate 仍可能因未含本轮 accepted 记录而 `REV-001`（设计预期，见 reviewer README §四），需在验收记录提交后由 CI 复跑确认；本验收的 default workflow 已在 accepted 记录下 15/15 通过。
5. 未修改实现代码/CI 配置/旧轮 `.codereview/2027-01-02/`；未 commit/push/tag/round。最终 commit C 与 CI 复跑由 lead 执行。
