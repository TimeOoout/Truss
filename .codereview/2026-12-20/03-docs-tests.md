# 03 · 文档一致性与测试缺口

> 对应评审：[2026-12-20/README.md](README.md) · 评审版本：`v2.4.0-beta.1` · 基线 `154599e`

---

<a id="cr-217"></a>
## CR-217 [P3] 两份文档的「尚未实现」清单已过期

- **Severity**：P3（文档漂移）
- **Status**：代码阅读
- **Where**：[docs/twc-schemas.md:168](../../docs/twc-schemas.md#L168)、[docs/positioning.md:69-72](../../docs/positioning.md#L69-L72)

### a) `docs/twc-schemas.md` §6 最后一条

```text
- **`failurePolicy: retry` 的 TODO**、planner 宿主入口与写回、SDK 事件总线 / wasm / Python 模式仍在后续里程碑（见 ROADMAP 的 M22/M25/M10/M11）。
```

这一句至少在 v2.1（`twc plan` + `apply`）、v2.2、M10 wasm、M11 Python 落地之后就过时了。
当前代码里：`/v1/twc/plan`、`applyTWCCandidate`、`internal/bus`、wazero wasm、`internal/runtime/python.go`、
`sdk/python` 都在；ROADMAP 也标了 M10/M11/M22/M25 完成。同节上一条又写"MCP project_check 已实现"，
不同段落自相矛盾。只有 `failurePolicy: retry` 那句是真的未消费（上一轮 CR-102）。

### b) `docs/positioning.md` 的状态说明

```text
**状态说明**（避免把规划当已实现）：... 尚未实现：项目运行宿主入口、跨插件调用、多会话协议
（M20 剩余 / M21 剩余 / M22 / M30）与 TWC L2/L2.5。
```

M21 的 `runProject`/HTTP/MCP 入口、M22 的 `sdk.Call`/`plugin.call`、M30 的 `twc round`/lease/fencing
都已完成（本轮我还在用 `twc round start`）。定位文里留这段会让人以为 v2 协作还在规划里。

**建议**：§6 那条改成只列真正未做的（retry/slots 运行时、TWC L2/L2.5、spec.json 等）；
positioning 的状态说明重写为"v2 已落地 …，仍属 v3 的是 TWC L2/L2.5 与 UI/云/市场"。
改文档前按 ROADMAP §0.1 核对事实来源（ROADMAP 里程碑表 / docs/refs）。

---

<a id="cr-219"></a>
## CR-219 [P3] 本轮新路径的测试缺口

- **Severity**：P3（测试）
- **Status**：代码阅读 + `go test -list`
- **Where**：见下

本轮新增的单测集中在内核（`twc/project/workflows_test.go` 5 条、`twc/round`/`twc/workspace` 更新路径断言、
`internal/app/workflow_multi_test.go` 1 条 `TestRunProjectSelectsNamedWorkflow`），这些是好的。
但"入口 → 内核"的拼接处没有覆盖：

| 缺口 | 后果（本轮 finding） | 建议用例 |
|---|---|---|
| `handleProjectRun` / `runProjectWorkflow` 在**多 workflow 项目 + 省略 workflow** 时的行为 | CR-210（演示页就这么发） | httptest：dir 指向带 default+page 的项目、body 无 workflow → 409 且 error 列出可选 id；带 workflow → 对应 DAG 被执行 |
| 演示页 / 前端调用是否传 workflow | CR-210 | 页面 JS 的请求体断言（或 e2e） |
| 多 workflow 的歧义选择经 CLI/MCP 各入口 | CR-213 | `truss twc context` 省略 -workflow 的错误文本；MCP `twc_context`/`round_start` 同 |
| site-workflow 在**非默认 data dir**（临时目录）下运行 page 流 | CR-211 | plugin 的 cwd 设到临时目录，`find_root`/`build_site._repository_root` 的期望行为；或 selfcheck 加 page 流 |
| `twc plan` / `apply` 面对 `workflows/page.json`（唯一、非 default 命名）的项目 | CR-212 | apply 后 `page.json` 改变、没有新增 `default.json`；workflow 文件数不变 |
| 外部模板的 `workflows/` 下有嵌套或非法名文件 | CR-218 | `project init -template` 应拒绝，而不是 init 成功 + check 失败 |
| 非法 workflow id 的规则号 & 是否同时报 P-000 | CR-214 | 断言 RuleID 是新号且不出现"缺少 workflow" |
| `CheckActivation` 违规 path 带 `workflows/<id>.json` 前缀 | CR-215 | `project activate` 两个 workflow 时 path 能区分 |

---

## 测试与门禁实测

- `go vet ./...`：无输出；`gofmt -l cmd internal sdk twc truss-plugins`：无输出；
- `go test ./...`：全部包 ok；`-count=1 -json` 统计 **pass 390（310 顶层 + 80 子）+ skip 4**
  - ROADMAP 顶部写 391 pass（311+80）+ 3 skip。本机多出的一条 skip 是 `internal/runtime.TestPythonRuntimeCall`
    （`python` 不在本机 PATH → skip，因此少 1 个 pass）；其余三条 skip 与 ROADMAP 一致
    （Linux/Windows Python 归档 E2E、symlink 权限）。口径差属环境差异，不是回归。
- `bin/truss.exe project check .`：OK（3 个文件，含 `workflows/default.json` + `workflows/page.json`）。
- `go test ./internal/repocheck` 通过（文件头/文档头/README 包表/依赖表/自举 spec 都过）。
- `-race` 未跑（本机 CGO 关闭，与 ROADMAP 记录一致）。

### 其他文档小项（不单独编号）

- `docs/twc-schemas.md` 的 P-0 规则表没有 workflow id 的规则（见 CR-214）。
- `docs/twc-schemas.md` 的 MCP 工具清单仍只列 5 个（`project_check`/`check`/`repair`/`status`/`logs`），
  实际 `internal/mcp/tools.go` 还有 `twc_context`/`round_start`/`round_finish`/`twc_plan`；
  同一节的"尚未覆盖"没提 round/MCP 新工具（接 CR-217 一起改）。
- `cmd/truss/twc.go` 的顶层 usage 字符串仍是 `twc context -node <节点>`（没列 `-workflow`）——
  但 `-help` 子命令与 `twc_round.go` 已列；属小漂移。
