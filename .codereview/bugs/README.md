# 历史台账（只读快照）

本目录是迁移前的手工缺陷台账快照，保留当时记录与追溯原文，**不再维护**。

- 当前 CR 状态以 [ledger.json](../ledger.json)、[STATUS.md](../STATUS.md) 和 [BACKLOG.md](../BACKLOG.md) 为准。
- 查某一条：`python truss-plugins/timeooout-dev-workflow/scripts/cr_ledger.py show CR-xxx`；也可在 `.codereview` 中按编号 grep 后只打开命中的原文。
- 旧表的状态和等级可能已经过时，或与 ledger 冲突。例如 `2026-12-20.md` 仍把 CR-210～219 记为未修，但它们在 ledger 中已修；冲突时一律以 ledger 为准，不要据旧表改状态。
- 本目录不参与 `cr_ledger.py render` / `check`，不要在这里新增或维护 CR 记录。
