# 01 · 多 workflow、runs 命名空间与入口

> 对应评审：[2026-12-20/README.md](README.md) · 评审版本：`v2.4.0-beta.1` · 基线 `154599e`

本轮把"一个项目一条 `workflow.dag.json`"改成了 `workflows/<id>.json` 多 workflow，并把
`runs/<id>/` 拆成 `runs/rounds/<id>/`（round）与 `runs/workflows/<id>/`（workflow run）。
`twc/project/workflows.go`、`twc/project/check.go`、`twc/round/round.go`、`twc/workspace/runtime.go`
的改名与选择逻辑本身写得清楚，`twc/project/workflows_test.go` 覆盖了歧义/唯一/legacy 拒绝。

问题在各**入口与工具**：改布局时它们仍按"只有一个 workflow、名字默认 default"的假设工作。

---

<a id="cr-210"></a>
## CR-210 [P2] 演示页的「运行工作流」不再能在多 workflow 项目上工作（本仓库就中招）

- **Severity**：P2（功能回归 / 演示主路径）
- **Status**：代码阅读 + CLI 复现（同一个 `ResolveWorkflow`）
- **Where**：[templates/demo-web/index.html:624-629](../../templates/demo-web/index.html#L624-L629)、[internal/httpapi/project_run.go](../../internal/httpapi/project_run.go#L28-L44)、[twc/project/workflows.go:61-91](../../twc/project/workflows.go#L61-L91)

### 现象

演示页的「运行工作流」仍然只发 `dir`：

```js
// templates/demo-web/index.html:627
const r = await api("/v1/project/run", {
  method: "POST", headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ dir: dir })
});
```

HTTP handler 的 `workflow` 字段在新的 `runProjectWorkflow(ctx, dir, workflowID)` 里传给
`project.ReadWorkflow(pjDir, "")` → `ResolveWorkflow`：

```go
// twc/project/workflows.go:80-90
if len(files) == 1 { return files[0], nil }
...
return WorkflowFile{}, fmt.Errorf("存在多个 workflow（%s），请用 workflow 参数指定", ...)
```

本仓库现在正好有 `workflows/default.json` 与 `workflows/page.json` 两个文件。实测（同一个解析器）：

```text
$ truss twc context -node check
truss twc context: 存在多个 workflow（default, page），请用 workflow 参数指定
```

所以在仓库根打开演示页点「运行」→ 409 `存在多个 workflow…`。页面没有任何 workflow 选择输入；
`/v1/project/run` 的请求结构也没有可选列表接口。CLI `truss run -workflow default .` 能跑，但页面不行。

### 建议

- 演示页加一个 workflow 输入/下拉（可由 `/v1/project/workflows` 或已有 runs 信息提供选项），
  POST 时带 `workflow`；至少在本仓库默认选 `default`；
- 或让服务端提供一个"列出 workflow"的只读接口供页面填充（`ListWorkflowFiles` 已有，包一层即可）；
- 测试：页面（或 `handleProjectRun` + 多 workflow 项目）不带 workflow → 409 的提示里列出可选 id；
  带 workflow → 选中对应 DAG。

---

<a id="cr-212"></a>
## CR-212 [P2] `twc plan` / `twc apply` 仍固定写 `workflows/default.json`

- **Severity**：P2（功能 / 数据完整性）
- **Status**：代码阅读
- **Where**：[internal/app/twc_apply.go:88-117](../../internal/app/twc_apply.go#L88-L117)、[internal/app/twc_plan.go:86-93](../../internal/app/twc_plan.go#L86-L93)、[twc/planner/planner.go:45-50](../../twc/planner/planner.go#L45-L50)

`planner.Candidate` 只有一个 `Workflow json.RawMessage`，没有 workflow id（多 workflow 之后这个契约不够用了）：

```go
type Candidate struct {
	Project    json.RawMessage   `json:"project"`
	Workflow   json.RawMessage   `json:"workflow"`
	GapPlugins []json.RawMessage `json:"gapPlugins,omitempty"`
}
```

两处写回照旧硬编码 default：

```go
// twc_apply.go:89
dagPath := filepath.Join(pjDir, "workflows", "default.json")
...
// twc_plan.go:90-92（validateTWCCandidate 的临时目录里也是 workflows/default.json）
```

后果：

- 项目的 workflow 叫 `page.json`（或 `main.json`）时，`apply` 会**新建 `workflows/default.json`**，
  原来的 workflow 一个字不改 → 用户看到的仍是旧内容；同时项目从 1 个 workflow 变成 2 个，
  之后 `truss run .`（不带 -workflow）从"唯一自动选中"变成"存在多个 workflow"报错。
- 反过来，仓库自己（`default.json` + `page.json`）apply 一个 planner 候选只会覆盖 `default.json`，
  如果候选本意是改 `page` 流，做不到。
- 备份/回滚用的也是这条 `dagPath`（save/restore 都按它来），所以回滚是一致 的——问题在**目标选择**，不是回滚。

### 建议

- `planner.Request` / `Candidate` 增加 `workflow`（id）字段；`/v1/twc/plan` 的 `dir` 旁边接受 workflow id，
  未指定时按 `ResolveWorkflow` 的唯一/歧义规则处理（不要静默写 default）。
- `apply` 前用 `ResolveWorkflow` 得到实际文件路径，并只更新该文件；
- 测试：只有 `workflows/page.json` 的项目 apply 后 `page.json` 改变、没有多出 `default.json`；
  apply 前后 workflow 文件数不变。

---

<a id="cr-213"></a>
## CR-213 [P3] CLI / MCP 的帮助文字说"省略时 default 或唯一"，但实际没有 default 回退

- **Severity**：P3（帮助文本 / 契约）
- **Status**：代码阅读 + 实测
- **Where**：[cmd/truss/run.go:29](../../cmd/truss/run.go#L29)、[cmd/truss/twc_round.go:26,43,106](../../cmd/truss/twc_round.go#L26)、[internal/mcp/tools.go:61-62](../../internal/mcp/tools.go#L61-L62)

`ResolveWorkflow` 对未指定的处理只有两种：恰好 1 个 → 自动选；否则报错。**没有"叫 default 就优先"的逻辑**
（devnote 0074 明确写了："移除 default id 特殊含义：id 就是文件名，文件可叫 default.json"）。
但四处 help/description 仍写"省略时 default 或唯一 workflow"：

```text
cmd/truss/run.go:29       "要执行的 workflow id（省略时用 default 或唯一 workflow）"
cmd/truss/twc_round.go:26 "workflow id（省略时 default 或唯一）"      （三处）
mcp/tools.go:61-62        "workflow 省略时 default 或唯一" / "省略时 default 或唯一"
```

`docs/twc-schemas.md:20` 写的是正确口径（"未指定时仅在只有一个 workflows/*.json 时自动选择它，
多个时必须显式指定"），`AGENTS.md` 也要求显式 `-workflow <id>`。按 help 操作的用户在有 `default.json`+`page.json`
的项目上省略 `-workflow` 会直接得到报错——实测就是上面的 "存在多个 workflow（default, page）"。

**建议**：把四处文案改成"省略时仅在唯一 workflow 时自动选择；多个必须指定"。或用同一常量/函数生成，
避免再次漂移。

---

<a id="cr-214"></a>
## CR-214 [P3] workflow id 的违规复用 P-020 / P-021（docs 里是别的含义），且规则表没写

- **Severity**：P3（诊断契约）
- **Status**：已用 CLI 探针确认
- **Where**：[twc/project/workflows.go:47-53](../../twc/project/workflows.go#L47-L53)、[docs/twc-schemas.md:125-143](../../docs/twc-schemas.md#L125-L143)

```go
if !nameRE.MatchString(id) {
	vs = append(vs, errV("P-020", rel, fmt.Sprintf("workflow id %q 非法…", id)))
	continue
}
if prev, dup := seen[id]; dup {
	vs = append(vs, errV("P-021", rel, fmt.Sprintf("workflow id %q 重复…", id)))
	continue
}
```

但 `docs/twc-schemas.md` 的规则表里：

```text
| P-020 | error | ProjectSpec `twc.planner` 为空/含空白/超过 256 字节 |
| P-020 | error | GapPluginSpec id/description/能力白名单非法 |
| P-021 | error | TemplateContract id/version/compatible 缺失或非法 |
```

同一个规则号在不同文件里含义不同（同一轮里 P-020 已经有两个含义，这里再加第三个），
按 ruleId 做分类/统计会混。文档也没有"workflow id 非法/重复"的规则行。

**实测**（临时目录 `truss.project/workflows/Bad_Name.json`，已删）：

```json
{"ruleId":"P-020","severity":"error","path":"workflows/Bad_Name.json",
 "message":"workflow id \"Bad_Name\" 非法（需匹配 [a-z0-9][a-z0-9._-]*）"}
```

另外：非法 id 的文件被 `ListWorkflowFiles` 剔出 `files` 后，`CheckProjectDir` 还会追加一条
`P-000 缺少 workflow：需要 workflows/<id>.json` 的误导性诊断（明明有一个文件，只是 id 不合法），
本次探针也复现了。

**建议**：给 workflow 校验分配新规则号（例如 P-023/P-024），docs 规则表补行；
只有 `files` 真的为 0 时才报 P-000"缺少 workflow"。

---

<a id="cr-215"></a>
## CR-215 [P3] 激活检查（P-018）的 path 仍写不存在的 `workflow.json#nodes[i].plugin`

- **Severity**：P3（诊断可定位性）
- **Status**：代码阅读
- **Where**：[twc/project/activate.go:69-73](../../twc/project/activate.go#L69-L73)

`twc/project/check.go` 已经用 `rePrefix(vs, wf.Path)` 把 `workflow.json#...` 改写成真实路径
（`workflows/cr.json#nodes[0]...`），但 `CheckActivation` 不走 `rePrefix`，它自己直接写：

```go
add(fmt.Sprintf("workflow.json#nodes[%d].plugin", i), ...)
```

`project activate` 现在会遍历**所有** workflow（`cmd/truss/project.go:99-113`），所有违规的 path 都叫
`workflow.json#nodes[0].plugin`，没有文件名，无法知道是哪条 workflow、也不对应任何真实文件
（项目里并没有 `workflow.json`）。

**建议**：`CheckActivation` 接受 workflow 的显示路径（或调用方 `rePrefix` 一下），
让 P-018 的 path 与 `project check` 同形：`workflows/<id>.json#nodes[i].plugin`。

---

<a id="cr-216"></a>
## CR-216 [P3] 三处注释仍写旧的 `runs/<run-id>/` 路径

- **Severity**：P3（注释漂移）
- **Status**：代码阅读（grep 确认）
- **Where**：[twc/workflow/workflow.go:47](../../twc/workflow/workflow.go#L47)、[twc/workflow/workflow.go:248](../../twc/workflow/workflow.go#L248)、[internal/capability/capability.go:147](../../internal/capability/capability.go#L147)

```go
// twc/workflow/workflow.go:47
WorkspaceRoot string // 工作区根目录；非空时创建 runs/<run-id>/...
// :248
// writeRunFile 把节点输入/输出写入 runs/<run-id>/{input,output}/<node>.json。
// internal/capability/capability.go:147
// runRoot 是当前 run: 逻辑根的物理根（runs/<run-id>/）；由工作流运行期设置。
```

实际已经是 `runs/workflows/<run-id>/`（`twc/workspace/runtime.go:116-122` 与 `docs/architecture.md:116`）。
代码行为是对的（用 `res.RunDir`），只是注释会把读代码的人带到旧目录。

---

<a id="cr-218"></a>
## CR-218 [P3] 模板的 workflow 校验比运行时宽：嵌套路径也算有 workflow，id 不校验

- **Severity**：P3（模板 / 校验一致性）
- **Status**：代码阅读
- **Where**：[cmd/truss/project_templates.go:150-162](../../cmd/truss/project_templates.go#L150-L162)、[twc/project/workflows.go:24-58](../../twc/project/workflows.go#L24-L58)

外部模板加载用 `filepath.WalkDir` **递归**收集 `files`，再按前缀判断：

```go
for rel := range files {
	if strings.HasPrefix(rel, "workflows/") && strings.HasSuffix(rel, ".json") {
		hasWorkflow = true
		break
	}
}
```

而运行时 `ListWorkflowFiles` 只用 `os.ReadDir(workflows/)` 看**直接子文件**、并校验文件名 id 必须匹配
`[a-z0-9][a-z0-9._-]*`。所以：

- 模板里只有 `workflows/sub/x.json`（或 `workflows/Bad Name.json`）→ `truss project init -template <dir>`
  认为"有 workflow"，把文件原样写到 `truss.project/workflows/…` → init 成功；
- 随后 `truss project check` 在 `workflows/` 下找到 0 个合法文件 → `P-000 缺少 workflow`。

**建议**：模板校验复用 `project.ListWorkflowFiles`（把模板目录当作临时 project 调一次）或同样的
扁平 + id 正则规则；补一条"外部模板 workflows/ 下有非法文件 → init 拒绝"的用例。

---

## 已核对通过

- `ListWorkflowFiles` / `ResolveWorkflow` / `ReadWorkflow`：文件名即 id（`nameRE` 全小写 slug，防路径字符），
  按文件名排序、重复/非法给诊断；只读 `workflows/` 直接子文件（无目录穿越面）。
- `CheckProjectDir` 遍历全部 workflow、每条单独解析并把诊断 path 前缀成 `workflows/<id>.json#...`
  （`rePrefix` 新增 workflow.json 分支），`P-017` 带实际 workflow 路径（`TestMultiWorkflowCheckReportsPath`）。
- `twc/round.StartWithWorkflow` / `ContextPackWithWorkflow`：写入 `Round.Workflow` / `Context.Workflow`，
  落到 `runs/rounds/<round-id>/`；`FinishWithHandoff` 的 handoff 同目录。`round_test` 已改成新路径。
- `workspace.NewRunDir` → `runs/workflows/<run-id>/{input,shared,output,tmp}`，`app.runsRoot()` 同源；
  `workflow.Run` 用 `NewRunDir` 的返回值拼 `input/output`（不是硬编码），路径一致。
- `twc_apply` 写回前的 symlink/junction 检查（`ensureNoSymlinkPath`）与备份回滚对新 `workflows/` 子目录仍覆盖：
  `MkdirAll(workflows)` 在写 default.json 前；回滚 `Remove` 新文件。
- `truss run` CLI 的 `-workflow` 透传、`POST /v1/project/run {"workflow":...}` 的解码、
  MCP `twc_context` / `round_start` 的 `workflow` 字段、`truss twc context|round start -workflow` 均已接上。
- 旧 `workflow.dag.json` 不再被任何 Go 代码读取；`project init` 两个内置模板已改为 `workflows/default.json`；
  `project activate` 会遍历全部 workflow。
