# 第十二轮 CR RESULT（2026-12-20-02 · v2.4.0 第二轮）

对应：[README.md](README.md) · 评审版本 `v2.4.0-beta.1` · 修复状态：全部处理。

| ID | 状态 | 修复 |
|---|---|---|
| CR-220 | 已修 | 新增 `project.ResolveWorkflowForWrite`：0 个 workflow → 默认 `workflows/default.json`；多个且未指定仍报错。`planTWCHTTP` / `applyTWCCandidate` 使用它；保留 `validateTWCCandidate` 的 default 兜底；加回归测试。 |
| CR-221 | 已修 | 演示页去掉 `value="default"`，留空=仅唯一时自动选择；JS 只在非空时带 `workflow` 字段；demo 测试同步。 |
| CR-222 | 已修 | ProjectSpec 注释改为两命名空间分别限额；`CleanRunCache` 跳过 5 分钟内修改的目录（防未注册新 run 被误删）并保留活动 preserve；`runsRoot()==""` 不调用清理。 |
| CR-223 | 已修 | workflow 输入新增 `${project.root}` 解析；`page.json` site-build/site-check 传 `projectRoot` 输入；site-workflow `find_root` 优先使用调用参数 `projectRoot`，再 env/cwd；测试覆盖；`/_main__` guard 保留。 |
| CR-224 | 已修 | planner 非法 workflow id 改报 P-023；请求指定 workflow 时强制覆盖候选 `workflowId`，确保写目标一致。 |
| CR-225 | 已修 | `CheckActivation` 空 path 兜底改为 `workflows#nodes[i].plugin`（不再引用已删除的 workflow.json 文件）。 |
| CR-226 | 已修 | CI Windows job 新增 `TRUSS_TEST_WINDOWS_PYTHON=1` 的 Windows Python standalone E2E step。 |
| CR-227 | 已修 | CI gofmt 覆盖 `truss-plugins`（Go 脚本）；race 追加 `twc/project`、`twc/workspace`、`cmd/truss`。 |
| CR-228 | 已修 | `build_template_dist.py` 无参时从 ROADMAP 当前版本读取；按 `os.name` 选择 `bin/truss.exe`/`bin/truss`；更新 docstring。 |
| CR-229 | 已修 | README 状态句更新：M10/M11/M25/M30 均已完成，剩余以 ROADMAP 为准。 |

## 验证

- `go test -count=1 ./...`：**402 pass**（320 顶层 + 82 子测试；3 个环境 skip），0 fail
- `go vet ./...` 通过；gofmt clean（含 `truss-plugins`）
- 构建 `12,441,088 B`（v2.4.0-beta.1）
- 待独立会话复验；本轮不自行宣告验收通过。

## 最终验收（通过）

- [01-acceptance-1.md](01-acceptance-1.md)：第十二轮修复验收通过，基线 `7a882c6`；CR-220～229 闭合。
- 版本 `v2.4.0-beta.1 → v2.4.0-beta`。
