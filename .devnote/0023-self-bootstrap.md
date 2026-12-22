# 0023 · TWC 自举：Truss 仓库成为第一个 truss.project

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0023",
  "title": "TWC 自举：Truss 仓库成为第一个 truss.project",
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
> 前置：`.devnote/0017-twc-composer.md` §8（先定 Schema，再用 TWC 自举）、
> `.devnote/0018-twc-dev-workflow.md`、`.devnote/0022-twc-l1-schemas.md`

## 决定

### 1. 仓库根目录入库 `truss.project/`

- `truss.project/project.json`（ProjectSpec）：Truss 自己的项目描述与**可验证的验收条目**
  （go test / go vet / repocheck / 交叉编译 / 文件头规则）；
- `truss.project/workflow.dag.json`（WorkflowDAG）：开发流程
  `project-check → go-test → go-vet → cross-build → doc-sync`，
  每步声明读写的槽位与超时。
- 自检入口：`truss project check .`；同时由 `internal/repocheck` 的 `TestRepoProjectSpec`
  守门——仓库自己的规格检查不过，`go test ./...` 就红。

### 2. WorkflowDAG 增加 `builtin` 节点

0018 要求「确定性规则归 L1，动作归 workflow（内置任务优先，受信插件其次）」。
因此节点改为**二选一**：

- `builtin: "<name>"`：宿主内置任务（当前约定的名字：`project-check` / `go-test` / `go-vet` /
  `cross-build` / `doc-sync`）；
- `plugin + tool`：插件提供的工具（原来那套；跨文件 P-017 只检查这一类）。

规则：两者不能混用；都不写或 builtin 名非法 → P-012。

### 3. 边界：这是规格自举，不是执行器自举

- `project check` 仍然只做 schema + 跨文件引用校验，**不执行** builtin 任务；
  `go test`/`go vet` 等仍由当前流程与 `internal/repocheck` 执行；
- builtin 任务执行器属于 M25（dev-workflow 模板）；
- 规范化检查的执行点目前是 `go test ./internal/repocheck` + `go vet`/`go test`，不是 TWC 执行器。

### 4. 与 0017 §8 的一处更正

0017 §8 自举清单里的「文档头版本与 ROADMAP 一致」**不再成立**：文件/文档头版本记的是
「最后实质编辑该文件的版本」，不随发布追平（2026-12-18 更正，ROADMAP §0.1/§0.2）。
`repocheck` 现在只检查文档头版本格式，不再检查它与当前版本相等。

## 后续

1. M24 剩余：MCP 只读治理面（`project_check` / `check` / `repair`(dry-run) / `status` / `logs` 等工具）；
2. M25：builtin 任务的执行器与 dev-workflow 模板（check → fix → test → doc-sync）。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
