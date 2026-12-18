# dev-workflow template

`truss project init [目录]` 会把这里的 `truss.project/` 模板写入目标目录：

- `check`：`project-check`（TWC L1 校验）
- `fix`：`fix` builtin（确定性 gofmt）
- `test`：`go-test`
- `doc-sync`：`doc-sync`（当前为 Truss 的 repocheck；在独立项目可按需替换/删除该节点）

这是随 `truss.exe` 内嵌分发的模板；`dist/<version>/templates/dev-workflow/` 提供独立副本。
可选模板：`truss project init -list`；`-template minimal` 仅 project-check；`-template <目录>` 或 `-templates-dir <根> -template <名>` 使用外部模板。
