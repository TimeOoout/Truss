# 0061 · M25 切片：fix builtin（gofmt）+ `truss project init` dev-workflow 模板

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0061",
  "title": "M25 切片：fix builtin（gofmt）+ `truss project init` dev-workflow 模板",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已落地（`v2.1.1-alpha`）

## fix builtin

- `builtinTasks()` 注册 `fix`：`runGoFmtFix(projectRoot)`；
- 仅做确定性 **gofmt**：递归找项目根下 `.go` 文件，跳过隐藏目录（.truss/.cache/.goSDK 等）、vendor、node_modules；先 `gofmt -l` 取列表，再 `gofmt -w`；返回 `{"changed":[相对路径...],"checked":n}`；
- 不自动改文档、不跑 LLM、不做 CR；单测 `TestRunGoFmtFix` 验证未格式化文件被改、隐藏目录不改。

## 模板与命令

- 新命令 `truss project init [-force] [项目目录]`（`cmd/truss/project_init.go`）：
  - 在 `<dir>/truss.project/` 写 `project.json`（name 由目录名清洗）与 `workflow.dag.json`；
  - 默认 dev-workflow：`check(project-check) → fix(fix) → test(go-test) → doc-sync(doc-sync)`；
  - 已存在时不覆盖（`-force` 才覆盖）；只写模板不执行；
- 实测：在临时目录 `truss project init` → `truss project check` → `OK（2 个文件）`。

## 仍未做（M25 后续）

- CR / CR-fix / consolidate 节点（LLM/Agent 后端仍未决定，先留待后续）；
- 模板的 package/安装分发（目前是 CLI 内嵌模板字符串）；
- 模板级 E2E（init 模板后经宿主跑完整 workflow，当前只验模板 check + fix 单测）。

全量 **349 pass（274 顶层 + 75 子测试，1 skip）**，release 12,192,768 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
