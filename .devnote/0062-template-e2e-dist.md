# 0062 · dev-workflow 模板 E2E + 分发打包

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0062",
  "title": "dev-workflow 模板 E2E + 分发打包",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已通过（`v2.1.1-alpha`）

## 模板内嵌

- 模板源文件移到 `cmd/truss/templates/dev-workflow/truss.project/{project.json.tmpl,workflow.dag.json}`，
  `project_init.go` 用 `go:embed` 内嵌（`project.json.tmpl` 的 `{{name}}` 运行时替换）；
  `cmd/truss/templates/dev-workflow/README.md` 为模板说明。模板随 `truss.exe` 单文件分发，无需外部文件。

## 模板级 E2E（`.scripts/e2e_template_workflow.py`）

真实链路：临时 Go module（含未格式化的 `bad.go` + `internal/repocheck` 测试）→
`truss project init` → `truss project check`（OK）→ 真宿主 `POST /v1/project/run`：

- `check`（project-check）OK；
- `fix` changed `["bad.go","internal/repocheck/repocheck_test.go","main.go"]`；
- `test`（go test ./...）OK；
- `doc-sync`（go test ./internal/repocheck）OK；
- 验收后 `bad.go` 已被 gofmt（`func F() {`）。`workflow.Run` 返回 200，runId `20261218-145807-6ea7`。

## 分发打包

`dist/v2.1.1-alpha/`（dist 被 gitignore，不入库）包含：

- `truss.exe`（12,192,256 B，内嵌模板）；
- `LICENSE`、`NOTICE`、`THIRD_PARTY_NOTICES.md`；
- `templates/dev-workflow/truss.project/{project.json,workflow.dag.json}`（`project.json` 用 `my-project` 占位示例）+ `README.md`。

`dist/v2.1.1-alpha.zip`（4,916,962 B）为对应的 zip。构建脚本 `.scripts/build_template_dist.py`（本地，不入库）。
注意：dist 不是正式 release（当前仍 `-alpha`）；只做模板分发验证。

全量 **349 pass（274 顶层 + 75 子测试，1 skip）**，release 12,192,256 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
