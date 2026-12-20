# 第十二轮修复验收（第一次 / 最终）

> 对应：[RESULT.md](RESULT.md)（CR-220～229）· 修复提交：`7a882c6`
> 评审版本 `v2.4.0-beta.1` → 被验收版本 **`v2.4.0-beta.1`**（同版本修复）
> 验收基线：`7a882c6`（工作区干净；上一评审基线 `52dc3e0`）
> 方法：代码核对 + `gofmt` / `go vet` / `go test ./...` + `project check` / `workspace check`

## 结论

**通过。第十二轮 CR（CR-220～229）闭合。**

10 条问题修复到位，复验要点：

- **CR-220**：新增 `ResolveWorkflowForWrite`（0 workflow → `workflows/default.json`，多个未指定仍报错），`planTWCHTTP` / `applyTWCCandidate` 已切换；`TestResolveWorkflowForWriteAllowsFirstWorkflow` 通过。
- **CR-221**：演示页去掉 `value="default"`，JS 仅非空才带 `workflow` 字段；`demo_workflow_test.go` 同步断言。
- **CR-222**：注释改为“两命名空间各自限额”；`CleanRunCache` 增加 5 分钟内目录保护，`runsRoot()==""` 不再触发清理。
- **CR-223**：`buildInput` 支持 `${project.root}`；`page.json` 两节点传 `projectRoot`；插件 `find_root(project_root)` 优先级正确，测试同时验证调用参数覆盖 env。
- **CR-224**：planner 非法 id 改报 P-023；请求指定 workflow 时强制覆盖候选 `workflowId`。
- **CR-225/226/227/228/229**：兜底 path 改为 `workflows#nodes[i].plugin`；CI 增加 Windows Python E2E step、gofmt 覆盖 `truss-plugins`、race 补 `twc/project`/`twc/workspace`/`cmd/truss`；`build_template_dist.py` 自动读 ROADMAP 版本并按平台选二进制名；README 状态句已更新。

## 逐项验收

| ID | 结果 | 证据/说明 |
|---|---|---|
| CR-220 | 通过 | `ResolveWorkflowForWrite` 逻辑正确；`planTWCHTTP`/`applyTWCCandidate` 已使用；新增测试通过 |
| CR-221 | 通过 | `index.html` 输入框默认留空、payload 按需带 `workflow`；测试通过 |
| CR-222 | 通过（有残留） | 注释、`runsRoot()==""` 守卫、5 分钟截止均已实现。残留：devnote 0075 / cache.go 头注释未记录 5 分钟窗口，且无测试专门断言“近期非 preserve 目录不被删” |
| CR-223 | 通过（有缺口） | `${project.root}` 替换 + `page.json` + 插件参数优先均正确；`siteworkflow_root_test.go` 双重断言通过。残留：`buildInput` 的 `${project.root}` 无单测；已安装形态 `site-build` 仍无集成测试 |
| CR-224 | 通过 | `P-023` 与请求强制覆盖 `WorkflowID` 已改；与 `ResolveWorkflowForWrite` 组合行为一致 |
| CR-225 | 通过 | 兜底路径不再指向已删除的 `workflow.json` |
| CR-226 | 通过 | `ci.yml` Windows job 增加 `TRUSS_TEST_WINDOWS_PYTHON=1` step；Linux E2E 保持 |
| CR-227 | 通过 | gofmt 覆盖 `truss-plugins`；race 追加包；本机 `gofmt -l cmd internal twc sdk truss-plugins` 无输出 |
| CR-228 | 通过 | 无参读 ROADMAP 版本、平台 exe 名已实现 |
| CR-229 | 通过 | README 状态句与 ROADMAP 一致 |

## 未修/残留（接受，不阻塞闭合）

- 历史接受边界（reload 全量重开、TOCTOU、env 继承、pip 钩子、客户端 header depth 等）沿用既有记录。
- 本轮新增可记录项（P3，不阻塞）：
  - `buildInput` 对非法绑定的报错仍写“只支持 `${<node>.output}`”，未提 `${project.root}`；
  - `CleanRunCache` 5 分钟窗口未写入 devnote 0075 与函数顶部注释，建议补一条测试；
  - `page` 流已安装插件端到端仍只用 `find_root` 单测覆盖，建议后续在 CI 加一次 page 流程冒烟；
  - `ROADMAP.md` 顶部“新一轮 CR 进行中 / 待评审归档 `.codereview/2026-12-20/`”与 `.codereview/README.md` 中第十一轮/第十二轮“待复验”状态需在本验收归档后更新。

## 基线（7a882c6）

```text
gofmt -l cmd internal twc sdk truss-plugins    无输出
go vet ./...                                   通过
go test ./...                                  全通过（0 fail）
go run ./cmd/truss project check .             OK（3 个文件）
go run ./cmd/truss workspace check .           OK（4 个文件）
```

- 所有检查在干净工作区执行；验收阶段未改源码。
- 注：`-race` 完整范围与 Linux/Windows Python E2E 由 CI 执行（本环境不具备 CGO/网络托管 Python，未重复运行）；上轮复验时同范围 race 已通过，本轮仅新增 `twc/project`、`twc/workspace`、`cmd/truss` 入 race，均为低并发包。

## 验收后动作

- 第十二轮 CR（CR-220～229）闭合；本验收文档已归档到 `.codereview/2026-12-20-02/01-acceptance-1.md`，并同步更新其 `README.md` / `.codereview/README.md` 状态为“验收通过”。
- 更新 `ROADMAP.md` 顶部发布阶段与版本号（按 §0.2：去 `.1`，`v2.4.0-beta.1 → v2.4.0-beta`）。
- 上表 P3 残留可并入下一轮 CR 或新 alpha 周期处理。
