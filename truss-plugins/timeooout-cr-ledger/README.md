# CR ledger Python 插件

把 `.codereview/ledger.json` 的单一事实源渲染为 README / ROADMAP 状态块、评审索引、
`.codereview/STATUS.md` 热层和 `.codereview/BACKLOG.md`，并提供校验与单条查询。
它与 `timeooout-site-workflow` 无关：站点插件的构建/校验不读取 ledger，ledger 插件也不构建站点。

## Tools

- `render`：调用 `cr_ledger.py render`，更新生成块和两个生成页。
- `check`：调用 `cr_ledger.py check`，校验 ledger schema、轮次目录、证据路径、生成结果和新验收政策。
- `show`：输入 `{"id": "CR-220"}`，输出该条状态、基线、验证证据和 grep 提示。

`python truss-plugins/timeooout-cr-ledger/cr_ledger.py render|check|show CR-xxx` 也可直接运行。

## 安装与 CR 流

构建：`truss build --target=python --out .truss/.temp truss-plugins/timeooout-cr-ledger`

项目已在 `truss.project/project.json` 声明 `github.com/timeooout/cr-ledger@1.0.0`，
安装后运行 `truss run -workflow cr .`。该流依次运行
`project-check → cr-ledger-render → cr-ledger-check → doc-sync`。

新增或修复 finding 时改 `.codereview/ledger.json`，再跑 CR 流；历史归档原文不改。
`.codereview/bugs/` 是只读历史快照，见其中的 `ARCHIVE.md`。
