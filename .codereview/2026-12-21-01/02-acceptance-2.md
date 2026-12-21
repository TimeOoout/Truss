# 第十三轮 CR 修复验收（第二次）

> 对应：[01-acceptance-1.md](01-acceptance-1.md)（第一次，不通过）· [RESULT.md](RESULT.md) · [README.md](README.md)
> 被验收提交：`e6edbd8` → **`e5f56e7`**（`efa6f1e`、`796b02a`、`92dfa89`、`e5f56e7`）
> 评审版本：`v2.5.6-beta.1`（版本保持，未去 `.1`）
> 验收基线：`e5f56e7`（开始时工作区干净）
> 方法：逐项核对四个修复提交 diff + gofmt / go vet / `go test ./...` + project/workspace check + `truss run -workflow default .`（runId `20261221-101819-8afc`，全 nodes ok）+ 临时 overlay/CLI 探针（已清理）
> TWC round：`20261221T101434-30ec0b0e`（workflow `default`，node `check`）

## 结论

**不通过（暂缓闭合）。**

第一次验收的 7 个原 P2 与 CR-263 等大多数代码修复确实落地，默认/CR 工作流和 434+ 项测试全部通过；
但复验发现**一个修复批次引入的新 P1 及多条 P2 回归/残余**：

1. **CR-278 [P1]** `projectRuntime` 在锁外 build，完成后无条件 `pc.RuntimeStale=false`；build 期间的
   reload/spec 刷新（以及 stopAll 标记）会被覆盖，新 runtime 带着旧 manifest/token/allowlist 被当成
   fresh。独立 overlay 已实测：构建中调用 `refreshProjectRuntimes` 后，下一 run 得到
   `RuntimeStale=false` 且 runtime 仍使用被撤销的旧权限。同时 `rt.capDeps.Approvals = pc.Approvals`
   仍在锁外读。
2. **CR-279 [P2]** `ensureProjectApprovals` 现在可在 active run 中调用 `refreshProjectSpecIfChanged`：
   仅改 description 也会重建整个 ApprovalManager，旧 manager 里的 pending 审批从 API 消失，
   active run 的 runtime 还持着旧 manager，审批决策找不到、流程卡住。
3. **CR-280 [P2]** `runWorkflowCLI` 把位置参数放到 `-project` 之后，反转了 help 写的“-project 优先”；
   且 REPL `project use A` 后 `run .` 仍把 `.` 当显式目录覆盖会话项目，实际运行 cwd 项目。
4. **CR-281 [P2]** REPL 分词器对 `\\server\share`（UNC）与尾反斜杠仍会吞字符，路径损坏。
5. **CR-282 [P2]** `--force` 仍不能覆盖外层 workspace 里已登记的 child 项目（仍报重复 id/path）。
6. **CR-283 [P2]** `workflow add` 的 `os.MkdirAll` 在安全写校验之前经 junction 在目标外创建目录。
7. **CR-284 [P2]** 模板 import `--force` 的失败回滚仍通过 junction/symlink 写目标外文件。
8. **CR-285 [P2]** `listenWithFallback` 成功时仍返回请求 addr 而非 `ln.Addr()`；`OnReady` 把
   `127.0.0.1:0` / `:port` / `0.0.0.0:port` 原样发布，daemon readiness 对 port 0 8s 假失败并杀子进程。
9. **CR-286 [P2]** `stopAll` 在 Stop 完才标 stale（中途新 run 仍可能拿到已停 scheduler）；
   `stopPlugin` 仍未 invalidate，卸载/reload 失败后旧 token 仍能路由旧 host。
10. **CR-287 [P2]** PID 检查只比可执行映像路径：同路径的另一个 truss 实例（不同 data/port）
    复用 PID 会通过；check→Kill 仍有 PID 复用窗口。
11. **CR-288～CR-292 [P3]**：模板导出后 workspace/description 的派生名称未随目标更新；回滚遗留新目录；
    文档/CLI 契约残余；`/v1/logs` 与 `truss run list/get` 仍不是项目 token 范围；新增测试覆盖仍不足。

按政策，新 P1 与多条 P2 未修，本轮 **不通过、不闭合 CR 轮**。

## 原 CR 的复核结论

**通过（主路径，无新阻塞）**：CR-230、231、232、233、234*、236、237、238、239、241、245、249、251、252、
253、254、255、256、258、259、260*、261、262、263、267、269*、270、271*、272、273、274、275、276。

**部分 / 有残留（对应新 CR）**：

| 原 ID | 复核结果 |
|---|---|
| CR-235 | 顺序路径可刷新；并发 build 丢失刷新/nil runtime 被覆盖见 CR-278；active run 审批被孤立见 CR-279。 |
| CR-240 | approvals/runs 项目 token 已可读、runs 已按项目过滤；但 `/v1/logs` 仍 403，`truss run list/get` 仍只读 admin token（CR-291）。 |
| CR-244 | standalone `--force` 已过；外层 workspace 中已登记 child 仍失败（CR-282）。 |
| CR-246 | 明确误杀无关 exe 已拦住；同 exe 的 PID 复用与 TOCTOU 仍在（CR-287）。 |
| CR-247 | 常规端口占用 fallback 可回传；port 0/wildcard 仍发布请求串，daemon 卡 8s 杀子进程（CR-285）。 |
| CR-248 | `os.Chdir` 已删、显式 `run B` 已可；`project use A; run .` 回到 cwd，`workflow list/add` 也不跟随会话项目（CR-280 等）。 |
| CR-250 | 普通文件内容可回滚；仍遗留新目录/workspace 写失败恢复、回滚穿过链接（CR-284、CR-289）。 |
| CR-264 | 常规 stale token 已拒；build 中 reload 被覆盖、卸载后 stopPlugin 不失效（CR-278、CR-286）。 |
| CR-265 | 顺序审批刷新已过；无锁读、active-run 旧 manager与 build 覆盖（CR-278、CR-279）。 |
| CR-266 | stopAll 最终会标 stale；Stop 与标 stale 的窗口及 stopPlugin 无失效（CR-286）。 |
| CR-268 | 普通 `C:\...` 已保留；UNC 与尾反斜杠仍坏（CR-281）。 |
| CR-271 | 主要文档已改；`approval_list` 的 project 参数、CLI `-by` 说明、MCP 仍接受并转发 `by` 未完全统一（CR-290）。 |
| CR-277 | 确有 8 个新测试（434 pass），但仍未覆盖多数 P0–P2 修复与失败分支（CR-292）。 |

\* CR-234 的人类凭据按 ROADMAP 的威胁模型处理：同用户可读文件/恶意进程不作为闭合阻塞项；CLI 不再默认自动发送 `approval.token`，而须显式 `TRUSS_APPROVAL_TOKEN`，普通 agent 默认通道不能批准 human-only。此接受边界须保留在后续安全说明中。

## 新增 / 验收发现的 CR

### CR-278 [P1] runtime 重建期间并发 reload/spec 刷新被丢失，旧策略/旧 token 作为 fresh runtime 生效；`pc.Approvals` 仍有锁外读

- **Where**：[internal/app/project_runtime.go:17-38](../../internal/app/project_runtime.go#L17-L38)、[internal/app/project_runtime.go:42-60](../../internal/app/project_runtime.go#L42-L60)、[internal/app/projects.go:128-156](../../internal/app/projects.go#L128-L156)、[internal/app/stack.go:559-579](../../internal/app/stack.go#L559-L579)
- **Trigger / impact**：`projectRuntime` 释放 `projectsMu` 后构建，完成后无条件 `pc.Runtime=rt; pc.RuntimeStale=false`。若构建期间有 `refreshProjectRuntimes`/`refreshProjectSpecIfChanged`/`stopAll`，它们只标记当时的旧 `pc.Runtime`（首建时甚至为 nil），标记在安装新 rt 时被覆盖；rt 使用旧 snapshot（旧 permissions/manifest/token/approvals）却标 fresh。`pc.Spec` 已是新 spec，下轮 `DeepEqual` 不再刷新 → 旧策略/旧 token 可长期保留。`buildProjectRuntime` 行 60 `pc.Approvals` 还在锁外读，与刷新写构成数据竞争。
- **Evidence**：临时 overlay 在真实 build 期间调用 refresh + 撤销 permissions；build 完成后 `RuntimeStale=false`、旧 Runtime.proj 仍为旧 permissions。Go 代码锁序可直接看到。
- **Fix direction**：runtime 引入 generation/version：开始 build 时记录 generation，安装时仅当 generation 未变才发布并清 stale，否则丢弃重建；不要在锁外读 `pc`（用 snapshot 的 Approvals 或持锁读）；加“build × reload/spec change”并发测试。

### CR-279 [P2] 仅改 project.json 也会在 active run 中替换整个 ApprovalManager，pending 审批被孤立/丢失

- **Where**：[internal/app/projects.go:128-156](../../internal/app/projects.go#L128-L156)、[internal/app/projects.go:174-204](../../internal/app/projects.go#L174-L204)、[internal/app/workflow_concurrent.go:46](../../internal/app/workflow_concurrent.go#L46)
- **Trigger / impact**：`ensureProjectApprovals` 可在 run 进行中调用 `refreshProjectSpecIfChanged`；DeepEqual 只要 description 等任意字段变化就新建 manager（即使 approvals 配置没变），旧 manager 仍为 active runtime 的 `rt.approvals`，新 manager 被 API 返回。插件在旧 manager 的 pending 从审批 API 消失、decision 找不到；run 继续等旧 manager，永远无法审批。并发时旧 manager 的 `RevokeRun` 也只作用于旧对象，pc.Approvals 已被替换。
- **Evidence**：临时 overlay：仅改 description 后旧 manager 仍 pending，新 manager 0 条；没有测试覆盖 active-run × approval HTTP。
- **Fix direction**：只在 approvals 配置/相关字段实际变化时换 manager，或按 run 分离/迁移 pending；审批刷新与 run start 用同一 pc.RunMu（或带 generation 的原子替换）；加回归测试。

### CR-280 [P2] REPL `project use A; run .` 仍跑 cwd；直接 `-project` 又与位置参数优先级反转（help 仍说 flag 优先）

- **Where**：[cmd/truss/run.go:33](../../cmd/truss/run.go#L33)、[cmd/truss/run.go:42-47](../../cmd/truss/run.go#L42-L47)、[cmd/truss/repl.go:67-72](../../cmd/truss/repl.go#L67-L72)、[cmd/truss/repl.go:99-117](../../cmd/truss/repl.go#L99-L117)、[docs/quickstart.md:64-70](../../docs/quickstart.md#L64-L70)
- **Trigger / impact**：REPL 把 `.` 视为“无显式目录”并注入 `-project A`；随后 `runWorkflowCLI` 先用 `-project` 设 dir，再用位置参数 `.` 覆盖为 cwd，所以文档示例 `project use project-b; run -workflow default .` 实际运行原 cwd 项目。直接 CLI `truss run -project A B` 也发送 B，而 flag 文案写“项目目录（优先于位置参数）”。这是 CR-269 修复引入的优先级回归，可能导致 workflow 改错仓库。
- **Evidence**：临时 HTTP stub 探针：`-project A .` 请求 body `dir=cwd`；`-project A B` body `dir=B`。docs/quickstart 的示例路径正是 `run -workflow default .`。
- **Fix direction**：恢复 `-project` 优先（或更新 help/契约），同时 REPL 对 `.` 不再注入/或让 `.` 映射到会话 root 而非 cwd；分别测 `project use A; run .`、显式 `run B`、`-project A B` 三组合。

### CR-281 [P2] REPL 分词仍损坏 UNC 路径与尾反斜杠

- **Where**：[cmd/truss/repl.go:222-234](../../cmd/truss/repl.go#L222-L234)
- **Trigger / impact**：`project use \\server\share\proj` 被压成 `\server\share\proj`；`run C:\work\proj\ -workflow default` 尾 `\` 把后面的空格当转义，路径与 `-workflow` 拼在一起；`run "C:\work\proj\"` 末尾反斜杠逃逸结束引号。新条件“只转义空白/引号/反斜杠”仍把这些常见 Windows 路径视为转义。独立 Go overlay 已复现。
- **Fix direction**：按平台区分：Windows 非引号内反斜杠保留（或仅 `\\` 作为显式转义），尾反斜杠不吞空格/引号；加 UNC、尾斜杠、引号组合测试。

### CR-282 [P2] `--force` 对已登记在外层 workspace 的 child 项目仍报重复 id/path

- **Where**：[cmd/truss/newproject.go:224-230](../../cmd/truss/newproject.go#L224-L230)、[cmd/truss/newproject.go:482-491](../../cmd/truss/newproject.go#L482-L491)、[cmd/truss/template.go:589-596](../../cmd/truss/template.go#L589-L596)
- **Trigger / impact**：`truss new workspace outer; truss new project outer\child; truss new project --force outer\child`（或 template import --force）时，`registerInWorkspace` 看到自己的 id 和 path 已存在，直接报 `workspace 中已存在项目 id "child"`。CR-244 只排除了目标自身的 standalone workspace，多项目 workspace 的 refresh 路径仍不可用。
- **Evidence**：独立临时 CLI 探针两个命令都 exit 1；standalone 同名场景已 exit 0。
- **Fix direction**：若冲突项正是 `abs` 自己且 id 一致，复用/覆盖该项而不是报错；加 standalone 与 workspace child 的 `--force` 往返测试。

### CR-283 [P2] `workflow add` 在安全检查前用 `MkdirAll` 经 junction 在目标外创建目录

- **Where**：[cmd/truss/newproject.go:657-663](../../cmd/truss/newproject.go#L657-L663)
- **Trigger / impact**：`truss.project` 是指向外部空目录的 junction 时，`runWorkflowCommand` 先 `os.MkdirAll(filepath.Dir(path))`（path 在 junction 外）创建 `workflows/`，之后 `safeWriteExistingTree` 才拒绝。命令虽失败，外部目录已被写；与 CR-242 的“逐组件 Lstat 后再写”边界不一致。
- **Evidence**：临时 junction 探针 exit 1，但外部出现新建的 `workflows\`。
- **Fix direction**：删除 `MkdirAll`，由安全 helper 逐组件创建目录（先 Lstat 检查父链），或安全检查先行；补 junction 无外部写入断言测试。

### CR-284 [P2] template import `--force` 的失败回滚仍穿过 symlink/junction 写目标外文件

- **Where**：[cmd/truss/template.go:633-652](../../cmd/truss/template.go#L633-L652)
- **Trigger / impact**：目标树中 `truss.project/workflows -> 外部目录` 为 junction 时，备份阶段 `os.ReadFile` 跟随链接读外部文件，commit 被 `safeWriteNewFile` 拒绝后 `restoreTarget` 又 `os.WriteFile`/`os.Remove` 走 junction；命令 exit 1，外部文件 mtime 被改写。失败路径违背安全写边界（同类 CR-242）。
- **Fix direction**：备份/恢复也用逐组件 Lstat 的安全读/写/删；链接路径一律拒绝且不触碰目标；加 junction rollback 测试（外部 mtime/content 不变）。

### CR-285 [P2] `listenWithFallback` 在 port 0 / wildcard 绑定下发布非真实地址，daemon readiness 仍假失败

- **Where**：[internal/app/listen.go:73-92](../../internal/app/listen.go#L73-L92)、[internal/app/app.go:93-102](../../internal/app/app.go#L93-L102)、[cmd/truss/host.go:30-36](../../cmd/truss/host.go#L30-L36)、[cmd/truss/serve.go:150-160](../../cmd/truss/serve.go#L150-L160)
- **Trigger / impact**：`net.Listen` 成功后 `listenWithFallback` 返回请求的 `addr`，不是 `ln.Addr().String()`；`OnReady(addr)` 仍发布 `127.0.0.1:0`、`:port`、`0.0.0.0:port`。探针：`listenWithFallback("127.0.0.1:0")` 报告 `127.0.0.1:0`，实际为 `127.0.0.1:58579`；`serve -daemon -addr 127.0.0.1:0` healthy 子进程 8s 后被误杀。
- **Fix direction**：成功分支返回 `ln.Addr().String()`（必要时未指定 host 归一成 loopback），全链路用真实 dial 地址；加 port0/wildcard 测试。

### CR-286 [P2] `stopAll` 在 Stop 之后才标 stale；`stopPlugin` 不 invalidate，失败卸载/reload 旧 token 继续有效

- **Where**：[internal/app/stack.go:559-579](../../internal/app/stack.go#L559-L579)、[internal/app/app.go:482-501](../../internal/app/app.go#L482-L501)、[internal/app/app.go:504-519](../../internal/app/app.go#L504-L519)、[internal/app/project_runtime.go:70-77](../../internal/app/project_runtime.go#L70-L77)
- **Trigger / impact**：`stopAll` 先停全部 scheduler，之后才设置 `RuntimeStale`；这段窗口里新 run 通过 `projectRuntime` 的 `!RuntimeStale` 拿到的可能是已停 scheduler（再 Open 报 `scheduler: 已经停止`）。`stopPlugin` 只停实例，不把 RuntimeStale/ctl 清掉；若随后的 `reg.Uninstall` 或 reload 失败，`pluginsNow`/`stackForPluginToken` 仍认为 runtime fresh，被卸载插件的旧 token 仍路由到旧 host。与 CR-278 的 build 覆盖叠加时更明显。
- **Fix direction**：先把 runtime 移出 fresh 集/递增 generation 再 Stop；stopPlugin 前也失效相应 runtime 或在失败时回滚；所有入口在 lifecycle 操作全程防新 run 进入；补卸载失败与 stop 窗口测试。

### CR-287 [P2] PID 校验只比可执行映像路径：同 exe 的无关 Truss 实例会通过，check 与 Kill 间仍 TOCTOU

- **Where**：[cmd/truss/serve.go:176-188](../../cmd/truss/serve.go#L176-L188)、[cmd/truss/pidcheck_unix.go:14-23](../../cmd/truss/pidcheck_unix.go#L14-L23)、[cmd/truss/pidcheck_windows.go:17-33](../../cmd/truss/pidcheck_windows.go#L17-L33)
- **Trigger / impact**：陈旧 `truss.pid` 被另一个 `truss.exe`（相同二进制路径、不同 `-data`/port）复用时 `processImageMatches` 为 true，`truss stop` 杀掉错误宿主；`processImageMatches(pid)` 与随后 `os.FindProcess(pid).Kill()` 是两次按 PID 查找，仍可在其间复用。校验的映像路径不能证明它是当前 dataDir 的 daemon。
- **Fix direction**：在 pid 文件记录随机实例 token/启动时间/data 指纹，停止前通过本机带 token 的端点确认身份并请求优雅退出；用已校验的进程句柄终止（Windows）或先验证后同步发信号；加同 exe 不同 data 的负样例。

### CR-288 [P3] 模板导出收窄替换后，workspace 与 description 中的派生名称仍保留源项目名

- **Where**：[cmd/truss/template.go:278-299](../../cmd/truss/template.go#L278-L299)、[cmd/truss/newproject.go:246-269](../../cmd/truss/newproject.go#L246-L269)
- **Trigger / impact**：`srcproj` 导出→导入 `copyproj` 后 project/workspace check 通过，但 `project.json.description` 仍写 `srcproj 项目契约…`，standalone 的 `workspace.json` 的 `name`/`description`/`projects[0].id` 仍是 `srcproj`。名称元数据错配，且旧版全局替换本会更新它们。
- **Fix direction**：结构化参数化 `project.json.name/description` 与 `workspace.json` 的 name/description/id/projects path（仅当值确含源名）；或导出时显式生成模板元数据；往返测试断言所有名称字段。

### CR-289 [P3] 模板失败回滚仍遗留新目录；workspace.json 写入失败不恢复旧 workspace

- **Where**：[cmd/truss/template.go:632-680](../../cmd/truss/template.go#L632-L680)
- **Trigger / impact**：`restoreTarget` 只删/写备份 map 里的文件，不删 commit 新建的空目录（如 `.codereview`、`.devnote`、`truss.project/workflows`）；无 `--force` 且目标已存在空目录时没有 backups，workspace 写失败后留下 6 个新文件；写 `workspace.json` 失败分支只 restoreTarget，不恢复 `old`（旧 workspace 可能被截断）。失败命令留下半成品。
- **Fix direction**：记录新建目录/文件并逆序清理；无论 force 与否都做事务备份/回滚；workspace 写失败恢复 old；加三种失败注入测试。

### CR-290 [P3] 审批文档/CLI 说明仍有残余不一致

- **Where**：[docs/mcp.md:27-28](../../docs/mcp.md#L27-L28)、[cmd/truss/approval.go:124-149](../../cmd/truss/approval.go#L124-L149)、[internal/mcp/write_tools.go:206-235](../../internal/mcp/write_tools.go#L206-L235)
- **Trigger / impact**：docs/mcp 的 `approval_list` 行未写实际支持的 `project` 参数；CLI help 仍写 `-by ... 审批者...必须匹配 approvals.approver`，但 `-by` 现在只决定是否附带 `TRUSS_APPROVAL_TOKEN`，actor 由服务端凭据派生；MCP `approval_answer` struct 仍接收并转发 `by`，虽服务端忽略，与文档“by 不再接受”不完全一致。
- **Fix direction**：统一 CLI help/文档/MCP schema（移除 By 字段或说明 deprecated ignored），补 approval_list project 文档。

### CR-291 [P3] CR-240 剩余：`/v1/logs` 仍对项目 token 403，`truss run list/get` 仍固定 admin token

- **Where**：[internal/httpapi/router.go:276-288](../../internal/httpapi/router.go#L276-L288)、[internal/httpapi/cr13_regression_test.go:69-103](../../internal/httpapi/cr13_regression_test.go#L69-L103)、[cmd/truss/run.go:53-69](../../cmd/truss/run.go#L53-L69)、[cmd/truss/run_history.go:21-28](../../cmd/truss/run_history.go#L21-L28)
- **Trigger / impact**：第一次验收的 CR-240 文本包含 `GET /v1/logs` 项目 token 可达性；新测试明确断言其 403，devnote 0081 §1 仍写“run 查询/日志”。`truss run` 主命令已优先项目 token，但 `run list/get` 走独立 `runWorkflowHistory` 仍只读 admin.token；项目 token 范围的 CLI 运行历史仍不可用。
- **Fix direction**：让日志按项目/全局区分并文档化；如坚持 `/v1/logs` admin-only，则更新 devnote 契约并把 `run list/get` 接入项目 token。

### CR-292 [P3] CR-277 新增测试仍只覆盖部分路径，关键回归无测试

- **Where**：[cmd/truss/cr13_regression_test.go:12-56](../../cmd/truss/cr13_regression_test.go#L12-L56)、[internal/httpapi/cr13_regression_test.go:30-103](../../internal/httpapi/cr13_regression_test.go#L30-L103)、[internal/app/projects_test.go:211-223](../../internal/app/projects_test.go#L211-L223)、[internal/capability/approvals_test.go:73-105](../../internal/capability/approvals_test.go#L73-L105)
- **Trigger / impact**：新增 8 个测试（434 pass）比上轮进步，但多数修复仍无回归：CR-234 HTTP actor、CR-235/265 spec refresh、CR-264/266 stale/lifecycle、CR-246/247 daemon/addr、CR-250 rollback、CR-242 junction 失败、CR-244 workspace child、CR-263/278 build×reload、CR-270 close 错误、CR-273 claim 清理。本轮 P1 CR-278 与多条 P2 均在全量测试全绿时仍存在。
- **Fix direction**：每个 P0–P2 补“旧代码会失败、修复后通过”的测试，优先并发 build×reload 及 lifecycle/reload、template rollback、REPL 路径。

## 验证基线（e5f56e7）

```text
go test ./...                                      全包 ok，0 fail（修复说明称 434 pass）
go vet ./...                                       clean
gofmt -l cmd internal twc sdk truss-plugins        无输出
truss project check .                              OK（4 个文件）
truss workspace check .                            OK（5 个文件）
truss run -workflow default .                      全部 ok（check/test/vet/cross-build/doc-sync/cr/cr-fix/consolidate；runId 20261221-101819-8afc）
cr_ledger.py check                                 OK（审计前 269 findings）
```

- 本机 CGO 关闭，`go test -race` 未运行；并发/锁类结论来自锁序与临时 overlay，探针均已清理。
- 两次独立只读复核（运行时 + CLI/模板）另做了 `net.Listen(127.0.0.1:0)`、CLI stub、junction、REPL 输入、build 中 reload 等探针；关键失败已在本文件对应 CR 中写明。

## 阻塞项与验收后动作

**B1（新 P1）**：CR-278——runtime 构建丢失并发 invalidation，旧 policy/token 作为 fresh 生效；先修它和 CR-286 的失效窗口。

**B2（新增 P2）**：CR-279、280、281、282、283、284、285、286、287。含 `project use A; run .` 跑错 cwd、UNC 路径、workspace child `--force`、junction 写外部、port 0 假失败、同 exe PID 误杀等。

**B3（P3 残余）**：CR-288～292；可在修完阻塞后处理，P3 入 BACKLOG 并记 ownerRound 后带账关闭。

**验收后动作**：仍 **不通过、不闭合**；版本保持 `v2.5.6-beta.1`。修完 B1/B2 后发起第三次验收；不修改上一份验收/ RESULT 的既有结论，本文件追加为 `02-acceptance-2.md`。
