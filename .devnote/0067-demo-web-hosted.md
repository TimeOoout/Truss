# 0067 · demo-web 同源托管（/demo/）并删除旧内嵌页

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0067",
  "title": "demo-web 同源托管（/demo/）并删除旧内嵌页",
  "date": "2026-12-19",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-19 · 版本 `v2.2.0-alpha`

- 新包 `templates/`（`templates/templates.go`）：`//go:embed demo-web/index.html` 导出 `DemoIndexHTML`，随 exe 分发；
  `templates/demo-web/index.html` 使用原演示控制台页（含 check/repair、插件、构建、/ 工作流、日志；token 输入仍仅存 `sessionStorage`，无内嵌 token）。
- `internal/httpapi/web.go` 重写：`handleDemo(pageInfo)` 只替换版本/数据目录占位符；**不再有 token 占位符/注入**；
- `router.go`：`GET /demo/` 提供演示页，`GET /` 与 `GET /demo` 302 到 `/demo/`；
- 删除旧 `internal/httpapi/web/index.html`（不再单独维护内嵌控制台页）；`web_test.go` 改测 `handleDemo`；
- `tools/build_template_dist.py` 仍会把 `templates/demo-web` 打进 dist；模板 README 更新；
- 已验证：`go test ./...` 353 pass（278 顶层 + 75 子测试，1 skip），repocheck 通过，release 12,225,024 B。

后续：可把 `templates/demo-web` 继续演进成更完整的演示模板（可选受限 demo token、只读模式等）。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
