# CR ledger Python 插件

把 `.codereview/ledger.json` 的单一事实源渲染为 README / ROADMAP 状态块、评审索引、
`.codereview/STATUS.md` 热层和 `.codereview/BACKLOG.md`，并提供校验与单条查询。
它与 `timeooout-site-workflow` 无关：站点插件的构建/校验不读取 ledger，ledger 插件也不构建站点。

## Tools

- `render`：调用 `cr_ledger.py render`，更新生成块和两个生成页。
- `check`：调用 `cr_ledger.py check`，校验 ledger schema、轮次目录、证据路径、生成结果和新验收政策。
- `show`：输入 `{"id": "CR-220"}`，输出该条状态、基线、验证证据和 grep 提示。

`python truss-plugins/timeooout-cr-ledger/cr_ledger.py render|check|show CR-xxx` 也可直接运行。

## 安装与 ledger 更新

构建：`truss build --target=python --out .truss/.temp truss-plugins/timeooout-cr-ledger`

项目已在 `truss.project/project.json` 声明 `github.com/timeooout/cr-ledger@1.0.0`；构建后把生成的 zip 用 `truss plugin install` 装入宿主，再运行 `render`/`check` 工具（或直接运行下面的 `cr_ledger.py` 命令）。

新增或修复 finding 时改 `.codereview/ledger.json`，再运行 render/check；历史归档原文不改。
当前 `truss.project/workflows/cr.json` 是记录契约流（review → records-validate → human-accept → cr-result → index-build → doc-sync → recheck），**不调用**本插件；不要用 `truss run -workflow cr .` 代替 ledger 的 render/check。
`.codereview/bugs/` 是只读历史快照，见其中的 `ARCHIVE.md`。
