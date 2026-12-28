# 2026-12-25 验收记录 · 第十九轮（CR-375～CR-383）

- 被评审基线：`c9c1430`（`v2.7.0-beta`）
- 验收时提交：`083e8f5`（`docs(roadmap): use stage-scoped milestones and split out unplanned notes`）
- 验收日期：2026-12-28
- 验收确认：项目所有者确认 **第十九轮验收闭合**；本记录按该确认归档。
- 结论：**通过（CR-375～CR-383 全部 9 条）**；无遗留给后续轮次的阻塞项。

## 验收范围与证据

- 9 条 finding 的修复内容、根因、回归测试见 [01-fix-report.md](01-fix-report.md) 与 `.codereview/ledger.json`；原始评审保持 append-only，见 [00-review-checklist.md](00-review-checklist.md)、[RESULT.md](RESULT.md)。
- 验收时工作树干净，代码/记录状态与 `083e8f5` 一致；`v2.7.2-alpha` 已在其中包含 CR-375～CR-383 的修复与后续 v2.7 收口工作。
- 全量门禁：`go test ./...`、`go vet ./...`、`GOOS=linux go build ./...` 通过；`truss roadmap check`、`records-validate`、`cr_ledger.py check` 通过。
- 端到端回归：default workflow `20261227-120457-51bd`、page workflow `20261227-120515-c82b` 通过；page workflow 含站点生成与 `check_site`（source_documents=312，links_checked=79084）。
- 重点修复回归（详见修复报告）：SSE 会话撤销/过期复查（CR-375，P2）；hook 短横线事件/`{{host}}`（CR-376/377）；Hooks 草稿预览与 Global/Project 边界（CR-378/379）；hookconfig 尾随 JSON 与路径守卫（CR-380/381）；`truss version` 与 quickstart 首屏（CR-382/383）。

## 逐条验收

- **CR-375（P2）通过**：SSE `send()` 每次检查 cookie 会话；logout / idle / absolute 失效即关流，不滑动续期；admin token 直连不受会话退出影响。
- **CR-376 通过**：短横线/CamelCase/无横线事件统一规范化，`--host claude-code` 输出符合各事件契约；`--tool` 可覆盖工具名。
- **CR-377 通过**：`{{host}}` 在 `--host`、stdin 推断与 generic 默认路径均有值。
- **CR-378 通过**：Hooks 草稿文本、覆盖勾选、插入参数均实时更新预览，且不丢焦点/光标。
- **CR-379 通过**：Global 继承 defaults、Project 继承 global→defaults；保存前确认并只提交显式覆盖项。
- **CR-380 通过**：hookconfig 拒绝尾随 JSON。
- **CR-381 通过**：hookconfig 保存/重置拒绝父路径 symlink/junction 越界。
- **CR-382 通过**：`truss version` / `--version` / `-version` 可用且离线。
- **CR-383 通过**：quickstart 输出、README 与 docs/quickstart 已统一到新流程。

## 收口

- `round.json` → `status=accepted`、`headCommit=083e8f5`，补 `acceptance`；9 条 findings 记 `fixed` / `已修，验收通过`。
- `.codereview/ledger.json` 该轮 `closed=true`、状态改为验收通过；findings 补 `acceptanceText=通过`、`acceptanceEvidence=2026-12-25/01-acceptance-1.md`。
- 本轮无新增 P3 backlog；后续问题另开轮次，不改写本轮原始评审结论。
