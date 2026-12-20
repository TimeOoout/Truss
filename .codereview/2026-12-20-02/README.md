# Truss Code Review · 2026-12-20-02（第十二轮 / v2.4.0 第二轮 · 独立复验与增量评审）

- **评审日期**：2026-12-20
- **评审版本**：`v2.4.0-beta.1`
- **范围**：上一轮归档 `154599e` 至当前基线 `52dc3e0`（M11 Python 收尾、多 workflow、v2.4.0 破坏性布局、`truss-plugins/` 改名、page 流与 site-workflow、Windows standalone 默认、runs 缓存清理、CR-210～219 修复）。
- **来源**：用户在另一会话/云端执行的独立复验报告。
- **验证**：gofmt 无输出；`go vet ./...` 通过；`go test ./...` 全通过（24 包）；`project check .` / `workspace check .` OK；未做 `-race`（本机无 CGO）与真实 MkDocs/Python E2E、浏览器交互。

## 结论摘要

P0 无；P1 无；P2 2 条；P3 9 条。CR-210～219 复验基本通过；新问题集中在多 workflow 边界：planner 尚无 workflow 项目回归、演示页预填 default 回归，以及文档/CI/设计边界。

| ID | 级别 | 主题 |
|---|---|---|
| CR-220 | P2 | `twc plan`（CLI/HTTP）无法为尚无 `workflows/*.json` 的项目生成首个 workflow |
| CR-221 | P2 | 演示页 `runWorkflow` 预填 `default`，只含非 default workflow 项目无法直接运行 |
| CR-222 | P3 | runs 缓存：文档/注释矛盾、preserve 快照竞态、空 `runsRoot` 误报 |
| CR-223 | P3 | `TRUSS_PROJECT_ROOT` 是宿主启动根而非当前 run 项目根；page 流未进 CI 集成验证 |
| CR-224 | P3 | planner 非法 workflow id 用 P-020；provider 的 workflowId 与请求未约束一致 |
| CR-225 | P3 | `CheckActivation` 空 path 兜底仍是 `workflow.json#...` |
| CR-226 | P3 | Windows Python standalone E2E 有测试但 CI 未启用 |
| CR-227 | P3 | CI gofmt 未覆盖 truss-plugins Go 脚本；race 未含 project/workspace/CLI |
| CR-228 | P3 | `build_template_dist.py` 默认版本过期且硬编码 `bin/truss.exe` |
| CR-229 | P3 | README 状态句仍写“M10/M11 仍有收尾项” |

详细原报告由用户提供；修复状态见 [RESULT.md](RESULT.md)。

## 修订记录

- 2026-12-20：归档 [第十二轮修复验收（第一次 / 最终）](01-acceptance-1.md)，通过；CR-220～229 闭合，版本去 `.1` 为 `v2.4.0-beta`。
