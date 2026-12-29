# 015 · MCP 文档与代码实际暴露的工具不一致

**场景**：2026-12-29 把 Truss 的 MCP（`truss.exe mcp -allow-write`，v2.7.4-alpha）接到 DSH 后，看实际 `tools/list` 返回的工具清单，再对照 `docs/mcp.md`。

**踩到的**：
- `docs/mcp.md` 的「工具」一节只列了默认的 `project_check` / `check` / `repair` / `status` / `logs` / `twc_context` / `round_state` / `round_start` / `round_finish` / `round_renew`，以及 `-allow-write` 的 `workflow_run` / `run_list` / `run_get` / `run_answer` / `twc_plan` / `twc_apply` / `plugin_install` / `plugin_uninstall` / `plugin_open` / `plugin_close` / `approval_list` / `approval_answer`；
- 实际 `tools/list` 里还出现了文档没提的工具：`plugin_call`（standalone 插件直调）、`goal_status` / `goal_context` / `goal_action`、`round_journal` 等；
- 文档对「哪些工具在默认（只读）模式就能用、哪些必须加 `-allow-write`」也没有逐项说明，只看文档会漏掉 `plugin_call`，进而误以为 MCP 只能做治理、调不了账本/日程这类业务插件。

**期望**：`docs/mcp.md` 的工具清单与代码里 MCP 工具注册表对齐（最好由同一张表生成），并标注每个工具的读写属性和是否需要 `-allow-write`。
