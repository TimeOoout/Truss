# dev-workflow template

`truss project init [目录]` 会把这里的 `truss.project/` 模板写入目标目录：

- `check`：`project-check`（TWC L1 校验）
- `fix`：`fix` builtin（确定性 gofmt）
- `test`：`go-test`

模板随 `truss.exe` 内嵌分发；`dist/<version>/templates/dev-workflow/` 提供独立副本。
如需文档检查，可自行加节点；`doc-sync` builtin 当前是 Truss 自己的 repocheck（只适用于 Truss 仓库）。

可选模板：`truss project init -list`；`-template minimal` 仅 project-check；`-template <目录>` 或 `-templates-dir <根> -template <名>` 使用外部模板。