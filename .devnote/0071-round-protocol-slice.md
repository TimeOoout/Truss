# 0071 · M30 第一片：project 级 stateVersion + round start/finish

> 日期：2026-12-19 · 版本 `v2.2.0-alpha`

- 状态存 `<projectRoot>/.truss/rounds.json`（运行时，不提交；不放进可提交的 `truss.project/`）。
- `twc/round`：`State{stateVersion, round, last}`；同一项目同时只允许一个 active round；`Finish` 校验 round id 与 `baseVersion==stateVersion`（不变则 `stateVersion+1`），原子写（临时文件 + rename）。
- CLI：`truss twc round start -node <id> [-dir]` 输出 round + context（节点、stateVersion、项目/工作流原文）；`finish -round <id> -outcome ok|failed -summary ...`。
- 本片不含：lease/fencing、MCP 工具、run 目录隔离、context pack 裁剪、workflow 节点存在性校验；后续再补。