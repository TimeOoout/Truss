# 04 · 第十一轮（v2.4.0 第一轮）CR 证据

> 对应评审：[2026-12-20/README.md](README.md) · 评审版本：`v2.4.0-beta.1` · 代码基线 `154599e`

## 1. 基线

```powershell
git rev-parse --short HEAD      # cd79a22（归档时 HEAD；代码基线 154599e）
git status --porcelain          # 干净
..\bin\truss.exe twc context -workflow default -node check
..\bin\truss.exe twc round start -workflow default -node check -dir .
```

- 评审日期：2026-12-20（Asia/Shanghai）
- 评审版本：`v2.4.0-beta.1`（`v2.4.0-alpha → v2.4.0-beta.1`）
- 代码基线：`154599e`；归档时 HEAD：`cd79a22`（只含本轮评审目录/ROADMAP 版本记录）
- 评审范围：`1e7f0a3..154599e`（上一轮 CR 闭合 → 本轮基线）：110 文件 / +5624 −218
  - 61 个代码/脚本/配置类文件变更（`*.go` `*.py` `*.yml` `*.json`），其余为文档/devnote/overrides
- 环境：Windows amd64 / Go 1.27.5 / `CGO_ENABLED=0` / 第三方 Go 依赖 wazero + x/sys（上轮已有）

## 2. TWC round（按 AGENTS.md 第 1 节）

- 选流：仓库 `truss.project/workflows/` 只有 `default.json` 与 `page.json`；page 是主页面的站点流，
  CR 会话选 **`default`**（其 DAG 含 `cr`/`cr-fix`/`consolidate` 记录门禁）；入口节点 `check`。
- `truss twc context -workflow default -node check` 读到 brief/acceptance/nodeSpec（nodeSpec: plugin
  `github.com/timeooout/dev-workflow` / tool `project-check`）。
- `truss twc round start -workflow default -node check -dir .` 返回：

```text
round id      : 20261220T092718-d8b06535
fencingToken  : 16
baseVersion   : 15
workflow/node : default / check
```

round 目录：`runs/rounds/20261220T092718-d8b06535/`（新命名空间，v2.4.0 布局）。
本轮只新增评审文档，不改源码；round finish 的 handoff 见 `runs/rounds/.../handoff.json`（gitignored）。

## 3. 门禁

```text
go vet ./...                             无输出
gofmt -l cmd internal sdk twc truss-plugins   无输出
go test ./...                            全部 ok
go test -count=1 -json ./...              pass 390（310 顶层 + 80 子）+ skip 4
truss project check .                     OK（E:\...\truss.project，3 个文件）
```

- ROADMAP 顶部：`391 pass（311 + 80）+ 3 skip`。本机 `skip 4`：多的一条是
  `github.com/TimeOoout/truss/internal/runtime TestPythonRuntimeCall`（本机 PATH 无可用 Python，
  `PythonOnPath()` 失败 → skip），因此 pass 少 1（390）。其它三条 skip：toolchain 的
  `TestLinuxPythonArchiveReal`（非 Linux/env 未设）、`TestWindowsPythonArchiveReal`（env 未设）、
  capability 的 `TestSymlinkEscapeRejected`（Windows 无权限）——与 ROADMAP 的描述一致。
- `truss project check .` 的 3 个文件 = `project.json` + `workflows/default.json` + `workflows/page.json`。

## 4. 探针：省略 workflow 的解析（CR-210 / CR-213）

```text
$ truss twc context -node check
truss twc context: 存在多个 workflow（default, page），请用 workflow 参数指定
(exit 1)
```

同一个 `ResolveWorkflow` 也被 `runProjectWorkflow` 和 `truss run` 调用。演示页的 JS 发的是
`JSON.stringify({ dir: dir })`，没有 workflow 字段（`templates/demo-web/index.html:627`）。

## 5. 探针：非法 workflow id 的规则号（CR-214）

临时目录（已删除）里建 `truss.project/workflows/Bad_Name.json`，`truss project check -json <dir>`：

```json
{
  "violations": [
    {"ruleId": "P-020", "severity": "error", "path": "workflows/Bad_Name.json",
     "message": "workflow id \"Bad_Name\" 非法（需匹配 [a-z0-9][a-z0-9._-]*）"},
    {"ruleId": "P-000", "severity": "error", "path": "workflows",
     "message": "缺少 workflow：需要 workflows/<id>.json"}
  ],
  "ok": false
}
```

（该次探针里 project.json 因 PowerShell `Set-Content` 带 BOM 还多报了一条 P-000 解析错误，
与结论无关；规则号 P-020 与"缺少 workflow"同时出现本身是代码行为，见 workflows.go:47-49 +
check.go:73-76。）

## 6. 清理

- 临时探针目录 `.temp/cr-probe-p` 已删除；`git status` 干净（只剩本评审目录的文档）。
- 未改任何源码/ROADMAP/CONVENTIONS/docs；`RESULT.md` 待修复阶段写。
- 证据中不包含本机绝对路径或 token。
