# MCP 治理面与写工具

`truss mcp` 以 stdio 运行 MCP（JSON-RPC 2.0）。默认只暴露只读治理工具与 round 检查点写；写操作需要显式加 `-allow-write`，并且通过运行中的 Truss 宿主 HTTP 执行（读取 `-data` 下 `admin.token`，连接 `-addr`，默认 `127.0.0.1:7777`）。

```bash
truss mcp -data .truss -addr 127.0.0.1:7777 -allow-write
```

## 工具

默认（只读 + 检查点）：

- `project_check` / `check` / `repair`（dry-run，不写回）
- `status` / `logs` / `twc_context` / `round_state`
- `round_start` / `round_finish` / `round_renew`（经宿主 HTTP + 项目令牌；状态写宿主 dataDir 的 `projects/<projectID>/rounds.json` 生命周期索引与 `rounds/<roundId>.json` RoundJournal，lease 也在该状态中）

`-allow-write` 追加（具名写操作，不提供任意文件/shell 写入）：

| 工具 | 作用 |
|---|---|
| `workflow_run` | 非阻塞启动项目 workflow（POST `/v1/project/run/async`）；参数 `dir` / `workflow` / `roundId` / `fencing` / `inputs` |
| `run_list` / `run_get` | 查询运行历史与状态（含 `pendingDecision`） |
| `run_answer` | 回答等待中的 decision：`{run, node, answer}`（POST `/v1/runs/{id}/answer`） |
| `twc_plan` / `twc_apply` | 调用 TWC planner；`twc_apply` 强制 `apply=true` 写回候选 |
| `plugin_install` | 安装本地插件 zip：`{path}` |
| `plugin_uninstall` / `plugin_open` / `plugin_close` | 插件生命周期（节点 id `name@version`） |
| `approval_list` | 读：列出运行时权限审批（`status` 可选过滤，`project` 可选项目目录） |
| `approval_answer` | 写：审批 pending 申请：`{id, decision:"approve"|"deny", scope:"once"|"run", reason?, project?}`；MCP 通道 actor 自动是 `agent`，不能批准 human-only 请求（`by` 不再接受） |

## 边界

- 未启动宿主 / 没有 `admin.token` 时，写工具返回清晰错误；
- `workflow_run` 走异步端点，返回预分配 runId 与当前状态（`starting` / `running` / `waiting` / `succeeded` / `failed`）。若启动等待窗口超时，仍返回同一个 `runId` 且 `status=starting`：用 `run_get` 轮询它，**不要因超时重试 workflow_run**（重试会新建 run）。遇到 `decision` 节点后用另一个 MCP 客户端、CLI（`truss twc answer`）或直接 `POST /v1/runs/{id}/answer` 回答；
- MCP 只做工具层，不托管会话、不自己开子 agent；`truss hook` 负责把 agent 引到 Truss workflow。
