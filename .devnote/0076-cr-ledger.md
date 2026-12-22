# 0076 · CR 台账单一事实源与冷热分层

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0076",
  "title": "CR 台账单一事实源与冷热分层",
  "date": "2026-12-20",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-20
- 状态：已落地
- 对应里程碑：M25

## 背景

CR 状态原先分散在 `.codereview/bugs/*.md`、每轮 `RESULT.md` / acceptance、`.codereview/README.md` 索引、根 README 与 ROADMAP 顶部，靠人工同步。实际已经出现 CR-220～229 只在 RESULT / acceptance 中、旧 bugs 台账未收录，以及 README 状态句与 ROADMAP 多次需要手改的漂移。与此同时，全量评审正文很长，默认把所有轮次读入上下文成本过高。

## 备选方案

- **A. 继续手同步多份 Markdown**：灵活，但把正确性押在记得同步的人/会话上；拒绝。
- **B. 每次从 RESULT / acceptance 反推状态**：不增加存储，但解析人写表格不稳定，仍无机器可校验的唯一事实源；拒绝。
- **C. JSON ledger + 确定性渲染 + 门禁 + 按需查询**（采用）：一个机读文件记录结构化事实，文档只保留生成块；原文继续 append-only，按编号检索。

## 决策

- `.codereview/ledger.json` 为唯一事实源：`project` 状态、`rounds`（日期、主题、基线、入口、验收状态）、`findings`（编号、等级、所属轮、是否修、验证证据、P3 责任轮次）。从现有归档一次性迁移 12 轮 / 221 条（CR-001～110、CR-119～229；111～118 为撤销预留空号），旧轮标记 `legacy: true`，归档正文不重写。
- `truss-plugins/timeooout-cr-ledger/cr_ledger.py render` 生成：README、ROADMAP 的 `CR-LEDGER` 标记块，`.codereview/README.md` 的评审索引，以及热层 `.codereview/STATUS.md` 和 `.codereview/BACKLOG.md`。`check` 校验 ledger、归档目录、引用证据、生成结果和策略；CI 执行 `check`。
- **冷热分层**：热层是 `STATUS.md`（<1 屏）与当前轮 `RESULT.md` / 最新 acceptance；历史正文默认不读入上下文。按编号查询用 `cr_ledger.py show CR-2xx`（返回单条台账 + 证据路径 + grep 提示）或 `grep -rn 'CR-2xx' .codereview`。浏览器/人类仍可查看完整归档。
- **P3 政策**：自 `policy.enforceFromRound`（下一轮）起，新闭合轮次中 P0–P2 或违反已承诺契约的 finding 必须修复；未修 P3 必须登记 `ownerRound` 才能带账关闭，并进入 `BACKLOG.md`。历史归档按 legacy 不追溯重分类。

## 后果

- README / ROADMAP 的状态、评审索引和 backlog 不再手改；漂移会使 `cr_ledger.py check`（CI）失败。
- 默认上下文路径从整轮评审正文缩短为 `STATUS.md` + 当前 RESULT / acceptance；需要细节时按编号读取。
- `bugs/` 旧台账保留为历史快照，不再作为当前状态来源；后续新发现只写入 `ledger.json`。
- 迁移数据来自旧台账 / RESULT / acceptance；历史缺失的等级保留 `null` 或原 `severityLabel`，旧状态保留 `statusText` 以便追溯。

## 2026-12-20 拆分：CR 自动化独立成插件与流

最初把 CR 台账放在 `dev-workflow/scripts/` 并改了 `site-workflow` 的导航/校验，这混用了页面会话与主会话的职责。按用户要求拆回：

- 新插件 `truss-plugins/timeooout-cr-ledger/`（`github.com/timeooout/cr-ledger@1.0.0`）提供 `render` / `check` / `show` tools，脚本随插件打包。
- 新工作流 `truss.project/workflows/cr.json`：`project-check → cr-render → cr-check → doc-sync`；改 ledger 后运行 `truss run -workflow cr .`。
- `timeooout-site-workflow` 恢复为 1.1.0，不再知道 CR 状态页或 `bugs` 只读说明。
- 旧 `.codereview/bugs/README.md` 改名为 `ARCHIVE.md`，避免旧站点生成器把它识别成一轮 review；旧账仍是只读快照。
