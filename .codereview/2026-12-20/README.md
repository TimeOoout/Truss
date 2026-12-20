# Truss Code Review · 2026-12-20（第十一轮 / v2.4.0 第一轮 CR）

> 返回评审索引：[.codereview/README.md](../README.md)

- **评审日期**：2026-12-20
- **评审版本**：`v2.4.0-beta.1`（`v2.4.0-alpha → v2.4.0-beta.1`，ROADMAP §0.2）
- **基线**：代码基线 `154599e`；归档时 HEAD `cd79a22`（仅版本/评审目录改动）
- **TWC round**：`20261220T092718-d8b06535`（workflow `default`，node `check`）
- **测试基线（本机实测）**：`go test ./...` 390 pass（310 顶层 + 80 子测试）+ 4 skip；
  `go vet` / `gofmt` 无输出；`truss project check .` OK（3 文件）
  - ROADMAP 顶部写 391 pass / 3 skip；本机多 skip 的 1 条是 `runtime.TestPythonRuntimeCall`
    （本机 PATH 没有可用 Python），少 1 个 pass 与它对应（见 [04-evidence.md](04-evidence.md)）。
- **范围**：自上一轮 CR 闭合（`1e7f0a3`，`v2.3.0-beta`）到 `154599e` 的全部改动（110 文件 / +5624 −218）：
  - M11 收尾：Linux Python standalone 归档 / uv E2E / Windows standalone 默认、python 归档解压符号链接与顶层归一；
  - MkDocs 文档站（`mkdocs.yml`、`overrides/`、`build_site.py` / `check_site.py` / `site_sources.py`）；
  - M21 多 workflow（`workflows/<id>.json`、选择入口、`twc_apply`/`twc_plan` 适配）；
  - **v2.4.0 破坏性布局**：移除 `workflow.dag.json`、`runs/rounds/<id>` 与 `runs/workflows/<id>` 分命名空间；
  - `truss-plugins/` 顶层插件源码目录改名 + `timeooout-` 发布者前缀 + `tools/` 清空并入插件；
  - `page` 流 + `site-workflow` Python 插件；AGENTS 工作流约定；ROADMAP 威胁模型。
- **方法**：只读阅读 + `go vet` / `gofmt` / `go test` / `go test -json` 统计 + `bin/truss.exe` 真机 CLI 探针（临时目录，已删）；
  不修改源码。
- **未做**：`-race`（本机 CGO 关闭）、真实 MkDocs 构建 / Python E2E（需网络与托管 Python）、浏览器交互、M30 多会话实测。

---

## 结论摘要

**P0 无；P1 无；P2 3 条；P3 7 条。**

这一轮的主体是"把默认 workflow 从特殊路径里搬出来"（多 workflow + runs 命名空间 + 目录改名）。
TWC 内核、gate、能力网关、调度器、runtime 都没有改动；多 workflow 的解析/校验/歧义报错本身写得干净，
单元测试也跟上了。问题集中在**改完布局以后，仍假设"只有一个 workflow / 路径默认"的调用方没有跟着改**：

1. **CR-210（P2）演示页的「运行工作流」坏了**：`templates/demo-web/index.html` 仍只 POST `{dir}`，
   不带 `workflow`。本仓库现在有 `workflows/default.json` + `workflows/page.json` → `ResolveWorkflow` 报
   "存在多个 workflow（default, page），请用 workflow 参数指定"。页面没有任何 workflow 选择入口。
2. **CR-211（P2）`site-workflow` 的仓库根定位依赖进程 cwd**：`plugin.py:find_root()` 从 cwd / 插件安装路径
   向上找 `truss.project`，不接收 workflow 传入的项目根。宿主 `-data` 不在仓库里时（自检用临时 data dir、
   或用户 `-data <其它目录>`），page 流的 `site-build` 找不到 `mkdocs.yml` → 失败。
3. **CR-212（P2）planner 写回固定 `workflows/default.json`**：`planner.Candidate` 没有 workflow id；
   `twc_plan.go` 和 `twc_apply.go` 仍按旧的单 workflow 思路硬编码 default.json。
   对 workflow 叫 `page.json`（或别的 id）的项目 apply → 新建 `default.json`、**原 workflow 不更新**，
   之后项目变成多 workflow，`truss run .` 还要显式选择。

其余 P3：CLI/MCP 帮助说"省略时 default 或唯一"但实际没有 default 回退；workflow id 违规复用
P-020/P-021（docs 里是别的含义）；激活诊断 path 仍写不存在的 `workflow.json#...`；三处 `runs/<id>` 旧注释；
`twc-schemas §6` / `positioning.md` 的过时"尚未实现"；模板 workflow 校验比运行时宽；测试缺口。

---

## P0

无。

## P1

无。

## P2

| ID | 问题 | 位置 |
|---|---|---|
| [CR-210](01-multi-workflow-and-entrypoints.md#cr-210) | 演示页 `/v1/project/run` 不带 workflow → 多 workflow 项目（含本仓库）必报"存在多个 workflow" | [templates/demo-web/index.html](../../templates/demo-web/index.html#L624-L629) |
| [CR-211](02-site-flow-python-and-plugin-dirs.md#cr-211) | site-workflow `find_root()` 靠 cwd/安装路径找 `truss.project`，`-data` 在仓库外时 page 流 site-build 失败 | [truss-plugins/timeooout-site-workflow/plugin.py](../../truss-plugins/timeooout-site-workflow/plugin.py#L19-L28) |
| [CR-212](01-multi-workflow-and-entrypoints.md#cr-212) | `twc plan`/`apply` 硬编码 `workflows/default.json`（Candidate 无 workflow id）→ 非 default 命名的 workflow 不被更新 | [internal/app/twc_apply.go](../../internal/app/twc_apply.go#L88-L117)、[twc_plan.go](../../internal/app/twc_plan.go#L86-L93) |

## P3

| ID | 问题 | 位置 |
|---|---|---|
| [CR-213](01-multi-workflow-and-entrypoints.md#cr-213) | CLI/MCP 帮助写"省略时 default 或唯一"，实际无 default 回退（devnote 0074 明确移除 default 特殊含义） | [cmd/truss/run.go](../../cmd/truss/run.go#L29)、[twc_round.go](../../cmd/truss/twc_round.go#L26) |
| [CR-214](01-multi-workflow-and-entrypoints.md#cr-214) | workflow id 非法/重复复用 P-020/P-021（docs 归属 planner/gap/template）；规则表未列；非法时同时多报 P-000"缺少 workflow" | [twc/project/workflows.go](../../twc/project/workflows.go#L47-L53) |
| [CR-215](01-multi-workflow-and-entrypoints.md#cr-215) | `CheckActivation` 的诊断 path 仍是不存在的 `workflow.json#nodes[i].plugin`；多 workflow 无法区分归属 | [twc/project/activate.go](../../twc/project/activate.go#L69-L73) |
| [CR-216](01-multi-workflow-and-entrypoints.md#cr-216) | 三处注释仍写 `runs/<run-id>/`（实际 `runs/workflows/<run-id>/`） | [twc/workflow/workflow.go](../../twc/workflow/workflow.go#L47)、[capability.go](../../internal/capability/capability.go#L147) |
| [CR-217](03-docs-tests.md#cr-217) | `docs/twc-schemas.md §6` 仍把 planner 入口/写回、事件总线/wasm/Python 列为"后续"；`docs/positioning.md` 仍写 M20/M21/M22/M30 尚未实现 | [twc-schemas.md](../../docs/twc-schemas.md#L168)、[positioning.md](../../docs/positioning.md#L69-L72) |
| [CR-218](01-multi-workflow-and-entrypoints.md#cr-218) | 模板的 workflow 校验比运行时宽：递归找 `workflows/**/*.json` 即算有、不校验 id；init 成功但 `project check` 失败 | [cmd/truss/project_templates.go](../../cmd/truss/project_templates.go#L150-L162) |
| [CR-219](03-docs-tests.md#cr-219) | 测试缺口：多 workflow 仅 1 条命名选择用例；无 ambiguous 入口、demo 页、非默认 data dir 的 page 流、apply 非 default 命名、嵌套模板 workflow 的用例 | 见 03 |

---

## 已知边界（不重复报）

- ROADMAP §0「CR 验收威胁模型」：同用户恶意插件/进程、供应链投毒等不是闭合阻塞项；
  exec/Python 继承宿主环境变量、pip 构建钩子以宿主权限执行等弱隔离限制按既有声明保持。
- `failurePolicy: retry` / `slots` / `workspace` 槽位只校验不消费 → 归 M25（上一轮 CR-102 已记）。
- `TwcContext`/planner 的其它已知边界同上一轮 RESULT。
- `.devnote` 历史记录里的 `workflow.dag.json` / `tools/...` 路径是历史快照，不改（ROADMAP 不要求追溯）。

---

## 文档索引

| 文件 | 内容 |
|---|---|
| [01-multi-workflow-and-entrypoints.md](01-multi-workflow-and-entrypoints.md) | CR-210/212/213/214/215/216/218：多 workflow、runs 命名空间、入口与模板 |
| [02-site-flow-python-and-plugin-dirs.md](02-site-flow-python-and-plugin-dirs.md) | CR-211 + page/site-workflow、Python 归档工具链、`truss-plugins/` 改名的核对 |
| [03-docs-tests.md](03-docs-tests.md) | CR-217/219：文档漂移与测试缺口 |
| [04-evidence.md](04-evidence.md) | 基线、命令、CLI 探针输出 |

## 修订记录

- 2026-12-20：首版，findings CR-210～CR-219（P2×3 / P3×7）。
