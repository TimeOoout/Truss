# 0033 · doc-sync builtin：确定性的文档一致性检查

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0033",
  "title": "doc-sync builtin：确定性的文档一致性检查",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（已实现于 `v2.0.0-alpha`）

- `doc-sync` builtin 现在可执行：在 `env.ProjectRoot` 运行 `go test ./internal/repocheck`，
  覆盖文件头、文档头版本格式、README 包清单、architecture 依赖表、仓库自身 project/workspace 自举检查；
- **不自动改写文档**：只产出可审阅的校验结果（stdout/JSON `ok` + output）；涉及改写的文档同步留人工确认；
- `go-test` / `go-vet` / `cross-build` / `doc-sync` 的 go 可执行文件查找：优先 PATH 的 go；
  没有时回退到 `runtime.GOROOT()/bin/go`（测试/托管 SDK 环境可用）；
- 仓库 `truss.project/workflow.dag.json` 的五个节点（project-check → go-test → go-vet → cross-build → doc-sync）均有 builtin 实现；
- 新增 `TestDocSyncBuiltin`（在仓库根真实跑 repocheck）。

已知限制：doc-sync 目前是**检查**而非“生成 docs diff”；生成型同步等后续 dev-workflow 模板（M25）补全。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
