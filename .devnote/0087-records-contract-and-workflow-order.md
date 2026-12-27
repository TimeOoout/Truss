# 0087 记录契约与标准 Workflow 顺序

- 日期：2026-12-22
- 状态：已定

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0087",
  "title": "记录契约与标准 Workflow 顺序",
  "date": "2026-12-22",
  "status": "accepted",
  "milestones": ["v2-19"],
  "roundId": "20261222T040108-9255f865",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

Truss 目前把同一事实分散写在 ROADMAP、`.devnote/README.md`、`.codereview/<round>/README.md`、RESULT、acceptance 与手写索引表中；工具和人都可能只改其中一处，造成状态漂移。0085/0086 的 devnote 格式还允许按编号阈值豁免旧记录，这与“没有正式发布兼容包袱”冲突。需要先固定一份结构化记录契约和一套统一 workflow 顺序，后续模板、builtin、goal 与站点都只能消费这份契约。

## 备选方案

A：继续自然语言记录，由人和 agent 同时维护所有索引/状态表。没有兼容成本，但重复存储必然漂移，无法做确定性外键校验。

B：以 JSON 结构化记录为唯一事实源：ROADMAP 用 Markdown 顶部 `truss-meta` JSON 和固定派生表，devnote 用顶部 `truss-meta` JSON + 固定四节，CR 轮次以 `.codereview/<roundId>/round.json` 为 canonical；README/RESULT/acceptance 是视图，ROADMAP 索引与表格由 `index-build` 重建，`records-validate` 统一校验唯一 ID、枚举与外键。成本是需要一次性迁移模板与 builtin，但唯一 owner、可验证。

C：新建一个独立数据库/服务保存所有记录。查询更强，但与“文件即项目、可进 git、可独立审阅”的目标冲突，且当前单机范围过重。

## 决策

选择 B。记录契约如下：

- **ROADMAP.md**：顶部 `truss-meta` JSON（schema `truss.roadmap/v1`、updatedAt、currentVersion、latestRound、latestCommit）；里程碑表固定列 `id | title | status(done/doing/planned/deferred) | targetVersion | crIds | devnoteIds | evidence`；决策索引表 `devnoteId | date | title | status | roundId | crIds | milestones`；轮次表 `roundId | date | resultStatus | crIds | devnoteIds | runId/evidence | roadmapChanges`。状态只在 ROADMAP 的里程碑表维护，devnote/CR 只写自身字段与外键；派生表由 `index-build` 重建，不允许 agent 手改。
- **devnote**：顶部 `truss-meta` JSON（schema `truss.devnote/v1`；id 四位且与文件名一致、title、date、status 为 draft/accepted/superseded/rejected、milestones[]、roundId、crIds[]、supersedes[]、supersededBy[]）；正文固定 `背景 / 备选方案 / 决策 / 后果` 四节。所有 devnote 同一标准，不设编号阈值；`supersedes/supersededBy` 供决策演化追溯。
- **CR 轮次**：`.codereview/<roundId>/round.json` 唯一事实源，字段 `roundId/date/baseCommit/headCommit/status(open/accepted/closed)/reviewer/verifier/notesFile`；`findings[]` 固定 `id(CR-xxx)/severity(P0-P3)/title/files[]/status(fixed/deferred/accepted/rejected/wontfix)/disposition/evidence/devnoteId/milestone`；`acceptance` 包含 `acceptedByRole/outcome/evidence/date`（或验收文件路径与哈希）。README/RESULT/acceptance 只作人类可读视图，校验器确认与 JSON 一致；已关闭 round 缺 acceptance/evidence 必须失败。
- **唯一所有者原则**：每条事实只有一个 owner；索引、表格、ROADMAP 当前状态视图从结构化记录派生，不靠人手同步、不重复存状态。`records-validate` 检查重复 ID、悬空外键（CR 引用的 devnote/milestone 不存在）、枚举非法、视图与 JSON 不一致、关闭 round 缺验收证据；`index-build` 从记录重建 devnote README、.codereview README、ROADMAP 决策/轮次表及 latestRound/latestCommit。

标准 workflow 顺序：

1. **devnote**：`project-check → decision(agent: 写 .devnote/NNNN-slug.md，含 truss-meta + 四节) → records-validate → index-build → project-check`。
2. **cr**：`project-check → decision(agent: 写 round.json findings[] + README 说明) → records-validate → decision(human: dispositions 与 acceptance) → cr-result（校验并落定 round 状态） → index-build → doc-sync → project-check`。
3. **每轮统一收尾**（两种 workflow 共用）：`records-validate → index-build → doc-sync → project-check`。不再为每个模板各写一套校验/索引逻辑。

实施顺序：先 schema 与内嵌标准模板；再 `records-validate` / `index-build` 通用 builtin（替换硬编码 devnote-check/devnote-index/cr-format，删除历史阈值）；再重排 devnote/cr 资产并统一 round-close；补 `newProjectFiles → workflow add devnote/cr → validate/index 通过` 与非法/悬空引用失败测试；最后才接 goal dev/test/cr stage 文案与映射。模板、builtin、docs 必须由同一份内嵌模板源驱动，避免 README 缺标题之类不一致。

## 后果

- 现状的 86 条旧 devnote 与多个手写索引需要迁移/重建，迁移必须按标准模板补齐，不能以编号阈值绕过校验。
- ROADMAP 中的派生表与 `.devnote/README.md`、`.codereview/README.md` 不可手改；任何状态修改先改结构化记录再重跑 index-build。
- CR README/RESULT/acceptance 从 canonical 视图生成或校验，三处文字不再各自成为事实源。
- 每轮收尾增加确定性的 validate/index/doc-sync/project-check；任何悬空引用或视图不一致都会阻塞 workflow。
- 后续 goal stage、站点索引和 CR 台账查询统一读取 round.json / devnote meta / ROADMAP meta。
