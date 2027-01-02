# 后续 CR：Pages 评审版本元数据与 Windows selfcheck 超时修复（2027-01-02-02）

- 日期：2027-01-02
- 评审者：`cr-review-0116`（独立 CR reviewer，非实现者；不改实现、不写 `round.json`/`RESULT.md`/ledger）
- 评审版本：`v2.7.12-alpha`
- 评审基线：`b2fad2e398c9a74793ed7c34833275c6bbebd3d0`（上一 accepted CR `.codereview/2027-01-02/round.json` 的 `headCommit`）
- 评审 HEAD：`b447365b62a27510bdcddad69849289d8ec2fbe8`（父 `633f82bc795e41e9d56ac2d8a0d8185573c81784`，祖父 `b2fad2e`；DCO `Signed-off-by: Hang Jiayu (TimeOoout) <TimeOoout@outlook.com>` 正确）
- 范围：`b2fad2e..b447365`（12 个文件：`633f82b` 的 CR 记录/验收/文档 + `b447365` 的 2 个修复文件）；实现代码改动仅 `b447365` 的两个文件（+4/−1）
- 结论：**未发现 P0–P2（P0 0；P1 0；P2 0；P3 1 条改进建议）。** 两个失败根因均已命中：Pages 的 `评审版本` 元数据补全、Windows 自检的 `truss run` 外层超时 300s→1200s；修复最小且与失败日志对应。本地 Pages 三步全绿，Python 语法/超时常量核对通过。**建议验收**（verifier 收口 `round.json`/`RESULT.md`/ledger 并提交后，再由 CI 复跑确认）。

## 一、失败证据（2027-01-02，修复前 head `633f82b`）

1. **Pages run `53294656041`**：`Build documentation` job 的步骤 `Validate generated Pages artifact`（`python truss-plugins/timeooout-site-workflow/check_site.py`）失败。
   - 根因：新轮 `.codereview/2027-01-02/README.md` 缺少 `评审版本` 字段；`build_site.py:813-825` 的 `_review_version_from_readme` 回退读取 `- 基线：` 行也未命中（旧行是 `- 评审基线：`，正则要求行首 `基线`），返回 `—`；`check_site.py:336-337` 检测到 landing HTML 中 `—` 版本 chip 后报 `code review archive has entries without a review version`。
   - 本地复现（当前 `.venv\Scripts\python.exe`，调用 `build_site._review_version_from_readme`）：`git show 633f82b:.codereview/2027-01-02/README.md` → `'—'`。
2. **CI run `53294655970`**：仅 Windows job `test (windows-latest)` 的步骤 `round + Python workflow self-check (M30)` 失败；GitHub annotation 为 `subprocess.TimeoutExpired: ... 'truss run ... -workflow default .' timed out after 300 seconds`。Ubuntu job 全过。
   - 根因：`repo_workflow_selfcheck.py:116-118` 给 `truss run -workflow default .` 的外层 `subprocess.run(..., timeout=300)` 只有 300s；Windows 冷缓存下 default workflow 的 `test`（`timeoutSeconds=600`）/`vet`/`cross-build`/`doc-sync` 串行实际耗时超过 300s。外层 300s 早于节点级预算触发，导致误报为 selfcheck 超时。

（以上 GitHub run 编号与 annotation 来自 lead 提供的 CI 证据；本机未直接访问 GitHub Actions 服务端，本地复现了 Pages 版本解析失败并验证了修复后的 Pages 流程。）

## 二、修复点（仅 `b447365` 两个文件）

1. **`.codereview/2027-01-02/README.md`**（+1 行，diff 中位于第 5 行）：
   ```markdown
   - 评审版本：`v2.7.12-alpha`
   ```
   位于 `- 评审者：...` 之后、`- 评审基线：...` 之前。与 `build_site.py:813-815` 的正则 `评审(?:时)?版本[^\n：:]{0,16}[：:][^\n`]*`([^`]+)`` 完全匹配；实测新 README 解析为 `'v2.7.12-alpha'`（旧为 `'—'`）。
2. **`truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py`**（+3/−1 行）：
   - 第 115–117 行新增注释：说明 default workflow 的 `test` 节点 `timeoutSeconds=600`、Windows 冷缓存下 `test/vet/cross-build` 串行可能超过旧 300s 外层预算，外层给 20 分钟，节点级超时仍由 workflow 控制；
   - 第 118 行：`timeout=300` → `timeout=1200`（仅此一处外层超时常量；`http_json` 的 `timeout=120` 与 `host.wait(timeout=10)` 未动，语义合理）。

## 三、本地验证（当前 HEAD `b447365`）

### 1. 提交/diff 核对

- `git show b447365 --stat`：仅 `.codereview/2027-01-02/README.md`（+1）与 `truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py`（+3/−1），共 2 文件 +4/−1；提交信息与 DCO 正确。
- `git diff --name-status b2fad2e..b447365`：12 个文件；除 `b447365` 的 2 文件外，其余均为 `633f82b` 的 `.codereview/2027-01-02/{round.json,README.md,RESULT.md,01-acceptance-1.md,02-acceptance-2.md}`、`.codereview/{README.md,STATUS.md,ledger.json}`、`.devnote/0116-development-modes.md`、`README.md`、`ROADMAP.md`（CR 记录/验收/文档），**没有其它实现改动**，也没有 CI workflow 改动。
- 上一 accepted CR：`.codereview/2027-01-02/round.json` `status=accepted`、`baseCommit=f6e81ff…`、`headCommit=b2fad2e…`、10 条 findings 均 `fixed`；`633f82b` 为其验收记录/文档提交；`b447365` 是新的未评审敏感改动（见第五节）。

### 2. Pages 三步（使用仓库 `.venv\Scripts\python.exe`，在仓库根执行；与 `.github/workflows/pages.yml` 对应）

| 步骤 | 命令 | 结果 |
|---|---|---|
| 生成文档源 | `.venv\Scripts\python.exe truss-plugins/timeooout-site-workflow/build_site.py` | **exit 0**；`117 devnotes, 22 reviews, 20 docs; 342 source documents are linked in place`；输出 `.site-src/`（git 忽略） |
| MkDocs 严格构建 | `.venv\Scripts\python.exe -m mkdocs build --strict`（CI 为 `mkdocs build --strict`） | **exit 0**；`Documentation built in 5.20 seconds`；输出 `site/`（git 忽略） |
| 校验产物 | `.venv\Scripts\python.exe truss-plugins/timeooout-site-workflow/check_site.py` | **exit 0**；`site check OK: source_documents=342, rendered_html_pages=323, pages_with_seo_meta=323, local_links_checked=95634, devnote_entries=117, review_rounds=22, docs_pages=20` |

- 运行后 `git status --porcelain` 仍干净（`.site-src/`、`site/` 均被 `.gitignore` 忽略；未改动任何已跟踪文件）。
- 版本解析对照：旧 README（`633f82b`）→ `'—'`；新 README（`b447365`）→ `'v2.7.12-alpha'`；已由 `build_site._review_version_from_readme` 实测。
- 当前 HEAD 已跟踪的 22 轮 CR 归档均能通过 `check_site` 的 `—` 版本检查（review_rounds=22，exit 0）；即不存在其它轮次缺 `评审版本` 的同类问题。

### 3. Python 语法/超时常量/包装器核对

- 语法：用 `.venv` Python `ast.parse` 校验 `repo_workflow_selfcheck.py`、`build_site.py`、`check_site.py` → 全部 AST OK。
- 超时常量：`repo_workflow_selfcheck.py` 中 `timeout=` 仅剩三处：`http_json` 的 `120`（本地 HTTP 调用）、第 118 行 `truss run` 的 `1200`、`host.wait` 的 `10`；已无 `timeout=300`。脚本其余 `subprocess.run`（`go build`、三个 `truss build -target python`）未设置 timeout，不会形成新的 300s 瓶颈。
- Go 包装器 `truss-plugins/timeooout-dev-workflow/scripts/roundselfcheck/main.go:28` 使用 `exec.Command(py, script)` + `cmd.Run()`，**没有**外层 `CommandContext`/超时；因此 Python 侧 1200s 是实际生效的外层预算，不会被上层 300s 再次截断。
- 其它脚本核对：`single_exe_smoke.py` 的 `run(..., timeout=180)` 只作用于 quickstart 的 governance 示例项目（default workflow 仅 `project-check`，`single_exe_smoke.py:117-131` 明确注释），不跑仓库的 framework default workflow，180s 不受本次问题影响；`roundselfcheck/main.go` 无超时；`roundselfcheck` 目录下无其他超时常量。
- default workflow 节点预算（用于评估 1200s 是否合理）：`truss.project/workflows/default.json` 中 `test` 显式 `timeoutSeconds=600`、`cross-build` 显式 `900`；其余未写 `timeoutSeconds` 的节点按 `twc/workflow/workflow.go:137-140` 使用默认 **600s** 上限。节点级超时仍独立生效；本次只放宽外层，使外层不会早于节点预算误杀。

### 4. 当前源码门禁预期（辅助说明，未重放 default workflow）

用当前 HEAD 源码直接调用门禁（临时模块，仓库外；未改仓库/未重放 default workflow）：

- `project-check`：ok（0 violations）；`arch-check`：ok（1439 文件，0 violations）。
- `decision-gate`：**通过**（`triggered=false`，基线 `b2fad2e`，来源 `latestAcceptedCR`；`truss-plugins/**` 不在 `decisionPaths`，`633f82b` 仅文档/记录）→ 本次修复不需要新的 devnote。
- `review-gate`：**REV-001**（`triggered=true`，基线 `b2fad2e`，触发项 `sensitivePath: truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py 命中 truss-plugins/**`；排除后 1 文件 / 4 行，共 12 文件 / 982 行）。这是**设计预期**：`b447365` 是未被上一 accepted CR（head `b2fad2e`）覆盖的敏感改动，必须由本轮 follow-up CR 验收。

### 5. 新 round 目录与 site/ledger 扫描确认

- 已创建 `.codereview/2027-01-02-02/README.md`（本文件），头部含 `- 评审版本：\`v2.7.12-alpha\``，与 `2027-01-02` 一致，满足 `build_site.py:813` / `check_site.py:336` 的版本要求。
- 已用 `build_site._review_version_from_readme` 对**本文件**实测：返回 `'v2.7.12-alpha'`；`_review_title_from_readme` / `_review_summary_from_readme` 可解析出标题与“结论：…”摘要。
- `build_site.py`/`check_site.py` 只处理 **git 跟踪**的 `.codereview/<ref>/README.md`（`build_site.py:310-333,895-905`；`check_site.py:303-309`）。当前本 README 尚未被 `git add`/commit，故本次本地 Pages 运行仍为 `review_rounds=22`；verifier 提交本文件（连同 `round.json`/`RESULT.md` 与 ledger 更新）后，站点与 `cr-ledger` 会扫描到 `2027-01-02-02` 轮，且因已含 `评审版本` 不会再出现 `—`（预期 `review_rounds=23`）。已用解析函数验证元数据，非仅凭肉眼。
- 提醒（中间态）：`cr_ledger.py check` 会校验 `.codereview/` 目录与 `ledger.json` 轮次一致（`cr_ledger.py:298-305`）。本 README 创建后、verifier 更新 ledger 前，若运行 `cr_ledger.py check` 会因新目录尚未进入 ledger 报不一致；这是预期中间态，verifier 收口时需在 `.codereview/ledger.json` 增加 `2027-01-02-02` 轮并 `render`/`check`。

## 四、修复完整性判断

- **Pages**：根因是 `2027-01-02` 轮缺 `评审版本`；补该行后解析为 `v2.7.12-alpha`，三步全绿；其它 21 轮历史归档均已有版本（`check_site` 22 轮通过）；新轮 README 也已带版本。**完整**。
- **Windows CI 超时**：根因是 selfcheck 脚本外层 300s 早于 default workflow 节点预算；改为 1200s（20 分钟）后，按当前 Windows 冷缓存耗时（>300s 但典型应在数分钟内）有约 2–4 倍余量，且节点级 `test=600`/`cross-build=900`/默认 600s 仍受 workflow 控制，不会无限挂起；Go 包装器无额外超时。**对已报告失败完整**。
- **是否只需这两个改动**：`b2fad2e..b447365` 中 `b447365` 确仅这 2 文件；修复点与失败一一对应；无其它 CI/Pages 配置需同步（`pages.yml` 步骤命令未变、`ci.yml` 无需改；`single_exe_smoke.py` 不受影响）。**是**。
- **验收顺序（重要，非缺陷）**：`b447365` 触及 `sensitivePaths`（`truss-plugins/**`），在上一 accepted CR head `b2fad2e` 基线下 `review-gate` 会 `REV-001`。因此：
  1. verifier 在本轮 `.codereview/2027-01-02-02/round.json` 中以 `status=accepted`、`baseCommit=b2fad2e`、`headCommit=b447365`、`acceptance.outcome=accepted`（date/evidence 非空）、`reviewer`/`verifier` 非空、无未修 P0–P2 收口，并补 `RESULT.md`、ledger（`round 2027-01-02-02` + render/check）、STATUS/README/索引（按流程）；
  2. 提交该验收记录后，最新 accepted CR head 前移为 `b447365`，剩余未评审改动仅为 `.codereview/**`、`.devnote/**`、`ROADMAP.md` 等记录/文档（均被 `excludePaths` 排除且不在 `sensitivePaths`）→ `review-gate` 通过（`decision-gate` 不触发）；此时 CI 的 `round + Python workflow self-check (M30)` 才可能在 1200s 预算内跑完并全绿。
  3. 也就是说，**仅推送 `b447365` 时 CI 预计仍会失败于 `review-gate`（REV-001，而非 300s 超时或 Pages）**——这是门禁设计预期，不是本次修复缺陷；需要验收记录提交后的下一个提交/重跑确认 CI 全绿。不要把 `b447365` 单独推送的 CI 结果误判为超时修复无效。

## 五、发现（follow-up）

**P0 0；P1 0；P2 0；P3 1。**

- **CR-407（P3，改进建议，不阻塞；临时编号，最终由 lead/verifier 定）**：selfcheck 外层 `timeout=1200` 是经验预算，未与节点超时之和挂钩。按当前 default workflow 配置，`test` 600s + `vet`（默认 600s）+ `cross-build` 900s + `doc-sync`（默认 600s）的节点预算之和已 ≥ 2700s；若未来冷缓存或慢 runner 使实际耗时落在 1200–2700s 区间，脚本仍会以 `TimeoutExpired` 失败（虽然单节点尚未超时）。
  - 证据/位置：`truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py:118`；`truss.project/workflows/default.json`（`test` 600、`cross-build` 900，其余默认）；`twc/workflow/workflow.go:137-140`（默认 600s）。
  - 建议（任选）：把外层 timeout 提到 1800–2400s，或从环境变量（如 `TRUSS_SELFCHECK_TIMEOUT`）读取并保留 1200s 默认；在注释/`truss-plugins/timeooout-dev-workflow/README.md` 写明外层预算与节点预算的关系。当前修复对已报告的 >300s 失败足够，**不要求本轮阻断验收**。
- 说明：上述 `review-gate` REV-001 是门禁设计预期（见第四节），不列为 finding；`cr_ledger.py check` 在新目录创建后、ledger 更新前的不一致也是收口中间态，不列为 finding。

## 六、未验证项与限制

1. 未直接访问 GitHub Actions 服务端日志/注解；Pages 与 CI 的 run 编号、失败步骤与 `TimeoutExpired` 文本来自 lead 提供的证据。本地已独立复现 Pages 版本解析失败（旧 `'—'`）并验证修复后三步全绿；未在 GitHub Windows runner 上实测 1200s 预算内的实际耗时。
2. 按任务要求**未重放 default workflow**（留给 verifier 收口后执行）；上述门禁结论来自当前源码直接调用 `processgate`/`archcheck`/`project-check` 的小探针（临时模块，已清理），不是完整 workflow run。
3. 未执行 M30 `roundselfcheck` 端到端（会启动宿主/跑 default workflow），仅核对 Python 语法、超时常量、包装器无额外超时与节点预算。
4. 未提交/未 `git add` 本 README；因此本次本地 Pages 运行（`review_rounds=22`）不包含新轮；已用 `build_site` 解析函数验证本 README 的标题/摘要/版本元数据，verifier 提交后预期 `review_rounds=23` 且无 `—`。
5. 未验证 verifier 收口后的 `records-validate`/`index-check`/`cr-ledger check`/`review-gate` 全绿（需写入 `round.json`/`RESULT.md`/ledger 与索引更新后由 verifier 复跑）；本 README 不写 `round.json`/`RESULT.md`/ledger。
6. 未修改 `.codereview/2027-01-02/` 旧轮任何文件（仅审阅其 `b447365` 变更）。

## 附：验证命令清单（实际执行）

```powershell
git show b447365 --stat
git diff --name-status b2fad2e..b447365
git show b447365 -- .codereview/2027-01-02/README.md truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py

# Pages 三步（.venv\Scripts\python.exe，仓库根）
.venv\Scripts\python.exe truss-plugins/timeooout-site-workflow/build_site.py
.venv\Scripts\python.exe -m mkdocs build --strict
.venv\Scripts\python.exe truss-plugins/timeooout-site-workflow/check_site.py

# 版本解析复现/验证（调用 build_site._review_version_from_readme）
.venv\Scripts\python.exe -c "import sys, subprocess; sys.path.insert(0,'truss-plugins/timeooout-site-workflow'); import build_site; old=subprocess.check_output(['git','show','633f82b:.codereview/2027-01-02/README.md'],text=True,encoding='utf-8'); new=open('.codereview/2027-01-02/README.md',encoding='utf-8').read(); print(repr(build_site._review_version_from_readme(old)), repr(build_site._review_version_from_readme(new)))"
# → '—' 'v2.7.12-alpha'

# Python 语法
.venv\Scripts\python.exe -c "import ast; [ast.parse(open(p,encoding='utf-8').read(), filename=p) for p in ['truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py','truss-plugins/timeooout-site-workflow/build_site.py','truss-plugins/timeooout-site-workflow/check_site.py']]; print('AST OK')"

# 当前源码门禁探针（仓库外临时模块）：project-check/arch-check/decision-gate/review-gate
# 结果：project-check ok；arch-check ok(1439 files)；decision-gate 通过(triggered=false, baseline b2fad2e)；
# review-gate REV-001(triggered=true, sensitivePath truss-plugins/.../repo_workflow_selfcheck.py, baseline b2fad2e)
```

（本评审仅写入本 README；未改实现、未 commit/push/tag/round；临时探针位于仓库外且已清理。）
