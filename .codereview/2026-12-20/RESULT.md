# 第十一轮 CR RESULT（v2.4.0 第一轮 · 2026-12-20）

对应：[README.md](README.md) · 评审版本 `v2.4.0-beta.1` · 基线 `154599e`
状态：修复完成，待独立会话复验（本轮不自行宣告验收通过）。

## 修复结果

| ID | 状态 | 修复 |
|---|---|---|
| CR-210 | 已修 | 演示页新增 `runWorkflow` 输入（默认 `default`）；`runProjectFlow` 将 `workflow` 一并 POST `/v1/project/run`；有 test 断言页面 JS/输入存在。 |
| CR-211 | 已修 | 宿主向 exec/wasm 插件环境注入 `TRUSS_PROJECT_ROOT`（栈启动项目根）；`timeooout-site-workflow/plugin.py` `find_root()` 优先使用该环境根，再回退 cwd/安装路径；加 `__main__` guard 便于测试；新增 Python 单元测试（cwd 在临时目录，TRUSS_PROJECT_ROOT 指向带 `truss.project` 的根）。 |
| CR-212 | 已修 | `planner.Request` 增 `workflow` id；`planner.Candidate` 增 `workflowId`；`twc plan` 新增 `-workflow`；`planTWCHTTP` 未指定时按目标项目唯一 workflow 解析，多个时报错；`validateTWCCandidate`/`applyTWCCandidate` 写目标文件，不再硬编码 default.json；新增唯一非 default 的 apply 回归测试。 |
| CR-213 | 已修 | CLI/MCP 的帮助/描述改为“省略时仅在唯一 workflow 时自动选择；多个必须指定”；twc 顶层 usage 补 `-workflow`。 |
| CR-214 | 已修 | workflow id 非法/重复改用独立规则 **P-023/P-024**（docs 规则表补行）；只有确实无 workflow 时才报 P-000“缺少 workflow”；新增非法 id 回归测试。 |
| CR-215 | 已修 | `CheckActivationAt(..., workflowPath)` 让 P-018 path 使用 `workflows/<id>.json#nodes[i].plugin`；`runProjectWorkflow` / `project activate` / planner 校验传实际 workflow path；新增 path 回归测试。 |
| CR-216 | 已修 | 三处旧注释 `runs/<run-id>/` 更新为 `runs/workflows/<run-id>/`（workflow.go 两处、capability.go 一处）。 |
| CR-217 | 已修 | `docs/twc-schemas.md §6` 更新 MCP 工具清单、planner/apply/总线/wasm/Python 已实现状态，仅保留 retry/slots/L2/L2.5 未消费项；`docs/positioning.md` 状态说明改为 v2 已落地 + 剩余范围。 |
| CR-218 | 已修 | 外部模板校验改为复用 `WorkflowRelPath`：只接受 `workflows/` 直接子文件且 id 合法；嵌套/非法 id 模板在 `project init -template`/load 时拒绝；新增两条嵌套/非法名测试。 |
| CR-219 | 已修 | 新增回归测试：demo workflow 输入、`apply` 非 default workflow、非法 workflow id 规则、CheckActivation path、模板嵌套/非法名、site-workflow `TRUSS_PROJECT_ROOT`、多 workflow 省略选择的歧义错误。 |

## 验证

- `go test -count=1 ./...`：**399 pass**（317 顶层 + 82 子测试，3 个环境 skip）；build 12,431,360 B
- `go vet ./...`：通过；gofmt clean
- 独立复验建议：`go run ./plugins/...` 不可用（目录已改名 `truss-plugins/`）；用 `go run ./truss-plugins/timeooout-dev-workflow/scripts/roundselfcheck`（或 `go test ./...`）复跑；`truss project check .`。

已知未覆盖：本地无 CGO，`-race` 由 CI Linux runner 负责；无 MkDocs 依赖时 `.venv` 站点真实 build 仍未在本地执行。
