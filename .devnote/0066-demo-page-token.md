# 0066 · 演示页不再内嵌 admin token + 独立 demo-web 模板骨架

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0066",
  "title": "演示页不再内嵌 admin token + 独立 demo-web 模板骨架",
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

- `internal/httpapi/web.go`：`pageInfo` 去掉 `Token`；`handleIndex` 不再替换 admin token 占位符，只替换版本/数据目录；
  `GET /` 返回的 HTML 永远不含管理员令牌；页面里的管理员令牌输入框由用户手动粘贴，仅存浏览器 `sessionStorage`。
- `internal/httpapi/router.go`：不再把 `deps.capability.Token` 传给 `handleIndex`。
- `internal/httpapi/web/index.html`：`INJECTED_TOKEN = ""`（服务端不再注入）；页面里的 token 输入/记住逻辑保留。
- 新增 `tests` 回归：`TestIndexPageHasNoInjectedToken`（断言 HTML 不含占位符/令牌且版本、数据目录仍被替换）。
- 新增 `templates/demo-web/`：独立静态演示页（默认只读 health/plugins，token 手动输入存 sessionStorage，不内嵌任何令牌）+ README；
  `tools/build_template_dist.py` 会把 demo-web 一并打进 dist。
- Host 白名单、admin token 本机全权说明等前序加固保留。
- 内联 `GET /` 仍是控制台页面（不含 token）；后续可继续把演示功能迁到模板并移除内嵌页。

全量 **352 pass（277 顶层 + 75 子测试，1 skip）**，release 12,222,464 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
