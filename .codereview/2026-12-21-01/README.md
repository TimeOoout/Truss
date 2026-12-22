# Truss Code Review · 2026-12-21-01（第十三轮 / v2.5.6-beta.1 · 独立评审）

- **评审日期**：2026-12-21
- **评审版本**：`v2.5.6-beta.1`
- **基线**：`0a626c7`（评审开始时工作区干净；源码审查范围回溯到上一轮验收 `8f4e151`，`0a626c7..HEAD` 仅 `.codereview/`/文档改动）
- **范围**：M31–M35 功能面收口增量评审——quickstart / template / roadmap check、M32 权限申请与审批（wasm 桥、runId、审计）、M33 REPL 与后台宿主、M34 多项目共享宿主（全局 data、项目 token/上下文/审批隔离）、M35 项目级 runtime 与跨项目插件 workflow 并发，以及项目 runtime 缓存刷新修复 `0a626c7`。
- **来源**：独立评审（lead agent，含 M31/M32/M33–M34/M35 四个只读子评审交叉复核）
- **验证**：`go test ./...` 全包通过；`go vet ./...` clean；`gofmt -l cmd internal twc sdk truss-plugins` 无输出；`truss project check .` / `truss workspace check .` OK；关键路径用临时 overlay 探针和 CLI 实跑复现（已清理）。本机 CGO 不可用，未运行 `-race`。详见 [05-evidence.md](05-evidence.md)。

## 审查范围

上一轮验收之后，M31–M35 约 11.7k 行新增改动横跨 CLI、模板导入导出、审批管理器、REPL/daemon、
多项目 token/上下文和项目级 runtime。确定性基线检查全部通过；主要风险集中在
**多项目并发下的 HTTP 路由与生命周期**、**审批身份语义与项目级 approval 的接入**，以及
**模板往返的路径/名称边界**。

## 结论摘要

**P0 无；P1 5 条；P2 18 条；P3 10 条。全部为 `open`（未修复），不自行宣称验收通过。**

最需要先处理的是 M35 的隔离/生命周期问题：

1. **CR-230（P1）** `handleCapability` 把 routed Host 写进闭包共享的 `deps`，并发项目请求会发生跨项目 Host 串路由和数据竞争（临时探针 100,000 次请求中 7 次返回另一项目的 host tag）。
2. **CR-231（P1）** `refreshProjectRuntimes` 持有 `projectsMu` 等待 `old.runMu`，而 active run 的插件 HTTP 能力/等待 decision 的回答都要 `projectsMu` —— 锁反转可致安装/卸载与 workflow 长时间或无限死锁。
3. **CR-232（P1）** 项目级 scheduler 没接入宿主 shutdown、`reapIdle`、`close`、`stopAll`/`stopPlugin`：项目插件进程不会随宿主退出/回收，Windows 上卸载/升级还可能因文件锁失败。
4. **CR-233（P1）** runs 缓存清理的 preserve 只看当前 stack 的 activeRuns，同 workspace 其它 runtime/run 的超过 5 分钟的活动 run 目录可能被删。
5. **CR-234（P1）** `approvals.approver` 只校验调用方自报的 `by`，且缺省/CLI 默认直接落入策略角色；`human` only 门禁可被 agent 通过 MCP/CLI 自行满足。

其余 P2 集中在：刷新期间旧 runtime/token 的竞态；项目 `project.json` 改动不刷新旧权限/approval 策略；
跨 workspace 的 decision 回答写错位置；同项目 builtin-only 并发绕过 `runMu`；
MCP/项目 token 读不到也无法操作项目级 approvals；模板名称盲替换/`--force` 回滚/链接边界；
审批 CLI 文档参数顺序与 REPL `approval` 全坏；`truss stop` 可误杀复用 PID；端口 fallback 未传回 REPL/daemon；
REPL `project use` 改进程全局 cwd 等。

## P0

无。

## P1

| ID | 主题 | 位置 |
|---|---|---|
| [CR-230](01-runtime-isolation-and-concurrency.md#cr-230) | `handleCapability` 闭包共享 `deps.Host`，并发跨项目串路由 + data race | `internal/httpapi/capability.go:114-120` |
| [CR-231](01-runtime-isolation-and-concurrency.md#cr-231) | reload 持 `projectsMu` 等 `runMu`，与 active run 的 HTTP/answer 路径锁反转死锁 | `internal/app/project_runtime.go:52-70`、`internal/app/stack.go:130-148` |
| [CR-232](01-runtime-isolation-and-concurrency.md#cr-232) | 项目 runtime 未接入 stop/stopAll/reapIdle/close/stopPlugin | `internal/app/app.go:190,284,462-475`、`internal/app/stack.go:443-514` |
| [CR-233](01-runtime-isolation-and-concurrency.md#cr-233) | runs 缓存 preserve 仅本 stack activeRuns，可删同 workspace 其它活动 run | `internal/app/workflow.go:161-170`、`twc/workspace/cache.go:59-73` |
| [CR-234](02-approvals-and-authorization.md#cr-234) | `approver` 仅校验调用方自报 `by`，缺省自动取策略角色，可绕过 human-only | `internal/capability/approvals.go:160-176` |

## P2

| ID | 主题 | 位置 |
|---|---|---|
| [CR-235](01-runtime-isolation-and-concurrency.md#cr-235) | 项目 context/runtime 缓存不随 `project.json` 刷新（撤销的 permissions/配置/approvals 仍旧生效） | `internal/app/projects.go:63-65`、`internal/app/project_runtime.go:20-22` |
| [CR-236](01-runtime-isolation-and-concurrency.md#cr-236) | token 身份检查与 HostForToken 路由非原子；刷新后旧 token 回退主 host | `internal/httpapi/capability.go:91-120`、`internal/app/project_runtime.go:102-107` |
| [CR-237](01-runtime-isolation-and-concurrency.md#cr-237) | `answerRun` 固定写主 stack runsRoot，独立 workspace 的 decision 永远收不到回答 | `internal/app/workflow_decisions.go:97-119` |
| [CR-238](01-runtime-isolation-and-concurrency.md#cr-238) | builtin-only workflow 绕过项目 `runMu`，同项目 run 并发违反串行契约 | `internal/app/workflow.go:90-99` |
| [CR-239](02-approvals-and-authorization.md#cr-239) | MCP `approval_list`/`approval_answer` 不带项目头，访问不到项目级 ApprovalManager | `internal/mcp/write_tools.go:23-46,203-230` |
| [CR-240](02-approvals-and-authorization.md#cr-240) | 全局 GET 中间件只认 admin token：项目 token 读 approvals/runs/logs 不可达；CLI 403 回退 admin 掩盖 | `internal/httpapi/router.go:273-283`、`cmd/truss/plugin.go:54-91` |
| [CR-241](01-runtime-isolation-and-concurrency.md#cr-241) | 先 Open 插件后 `registerRun`：Startup hook 权限申请绑定空 runId，run 内不匹配且 run 结束不撤销 | `internal/app/workflow.go:134-153` |
| [CR-242](04-bootstrap-and-template.md#cr-242) | template/new `--force` 与 `workflow add` 跟随目标已有 symlink/junction，可写出目标目录 | `cmd/truss/newproject.go:121-135,342-359` |
| [CR-243](04-bootstrap-and-template.md#cr-243) | 导出全局替换项目名为 `{{name}}`，名称是 truss/v1 等固定文本子串时破坏 schema/命令/链接 | `cmd/truss/template.go:263-267,514-518` |
| [CR-244](04-bootstrap-and-template.md#cr-244) | `--force` 对已有 standalone 项目必失败（把自己当外层 workspace 重复登记） | `cmd/truss/newproject.go:143-150,434-443` |
| [CR-245](03-repl-cli-daemon.md#cr-245) | 审批 CLI 文档化的 flag-after-id 顺序必失败；REPL 把 host flags 放子命令前，全部 `approval` 子命令失败 | `cmd/truss/approval.go:20-37`、`cmd/truss/repl.go:56-79,101-102` |
| [CR-246](03-repl-cli-daemon.md#cr-246) | `truss stop` 直接 Kill `truss.pid` 里未校验 PID，陈旧文件/PID 复用可杀无关进程 | `cmd/truss/serve.go:144-167` |
| [CR-247](03-repl-cli-daemon.md#cr-247) | `listenWithFallback` 实际端口不回传 REPL/daemon；REPL 连错地址，daemon 假失败并遗留运行中子进程 | `internal/app/app.go:89-96`、`cmd/truss/host.go:24-37`、`cmd/truss/serve.go:136-139` |
| [CR-248](03-repl-cli-daemon.md#cr-248) | REPL `project use` 用进程全局 `os.Chdir`，并发 HTTP run 会切到同一项目 | `cmd/truss/repl.go:123-139` |
| [CR-249](01-runtime-isolation-and-concurrency.md#cr-249) | 新 run 释放 `projectsMu` 后才锁 `runMu`；刷新可先停旧 sched，run 拿到旧 runtime 后 Open 失败 | `internal/app/workflow.go:94-102`、`internal/app/project_runtime.go:17-29` |
| [CR-250](04-bootstrap-and-template.md#cr-250) | template import `--force` 后置 workspace 校验失败只回滚 workspace.json，目标已覆盖文件不回滚却报“已回滚” | `cmd/truss/template.go:573-591` |
| [CR-251](04-bootstrap-and-template.md#cr-251) | template export 插件源码匹配不归一 publisher 大小写/空 publisher 短名，合法项目导出失败 | `cmd/truss/template.go:147-160,228-251` |
| [CR-252](01-runtime-isolation-and-concurrency.md#cr-252) | decision answer 无串行/claim 且非原子写文件：并发可双 200、轮询可读截断 JSON 导致假失败 | `internal/app/workflow_decisions.go:72-78,97-119` |

## P3

| ID | 主题 | 位置 |
|---|---|---|
| [CR-253](01-runtime-isolation-and-concurrency.md#cr-253) | builtin-only 分支遗漏 `runsCacheMaxBytes` 清理 | `internal/app/workflow.go:90-99,161-171` |
| [CR-254](01-runtime-isolation-and-concurrency.md#cr-254) | `getRun` 把项目全部 pending approvals 附到任意/已完成 run；root 别名可能选错 manager | `internal/app/workflow_runs.go:150-164` |
| [CR-255](02-approvals-and-authorization.md#cr-255) | approval 审计缺 request/decision reason、consume/use 缺 approver、revoke 缺 scope；重启后无法还原 | `internal/capability/approvals.go:73-85,156,202-209,238-241,296-300` |
| [CR-256](02-approvals-and-authorization.md#cr-256) | approval 历史永不删除；wasm 申请理由绕过 HTTP 64KiB 限制，长期内存增长 | `internal/capability/approvals.go:98-105,146-157`、`internal/app/stack.go:299-308` |
| [CR-257](04-bootstrap-and-template.md#cr-257) | 目录形态模板无单文件/总量/manifest 大小限制（zip 分支有） | `cmd/truss/template.go:356-399` |
| [CR-258](04-bootstrap-and-template.md#cr-258) | `workflow add -force` 覆盖后若 ROADMAP 写失败不恢复原 workflow | `cmd/truss/newproject.go:591-619` |
| [CR-259](04-bootstrap-and-template.md#cr-259) | `filepath.Glob` 把用户路径中的 `[ ] * ?` 当通配符，合法目录导出/安装找不到文件 | `cmd/truss/template.go:234`、`cmd/truss/plugin.go:171` |
| [CR-260](03-repl-cli-daemon.md#cr-260) | REPL `strings.Fields` 分词不支持引号/转义，带空格 answer/路径/理由被拆散 | `cmd/truss/repl.go:163-166` |
| [CR-261](01-runtime-isolation-and-concurrency.md#cr-261) | 多项目 plugin status 按 NodeID 直接覆盖，随机 map 顺序使 `/v1/plugins/status` 误报 | `internal/app/stack.go:159-195` |
| [CR-262](03-repl-cli-daemon.md#cr-262) | `runRoots` 只枚举内存 projects + 主 workspace；重启后未再访问项目的独立 workspace 运行历史消失 | `internal/app/workflow_runs.go:62-84` |

## 建议修复顺序

1. **CR-230 → CR-231 → CR-232 → CR-233**：先恢复项目隔离、刷新安全与进程生命周期，避免后续并发/安装测试建立在不安全状态上。
2. **CR-234、CR-239、CR-240、CR-241、CR-235、CR-236、CR-237、CR-238、CR-249**：审批身份/项目路由、decision、同项目串行与刷新竞态。
3. **CR-242、CR-243、CR-244、CR-245、CR-246、CR-247、CR-248、CR-250–CR-252**：写入边界、CLI/REPL/daemon 与回滚；然后清 P3。

## 文档索引

| 文件 | 内容 |
|---|---|
| [01-runtime-isolation-and-concurrency.md](01-runtime-isolation-and-concurrency.md) | M35 项目 runtime、HTTP 隔离、刷新、生命周期、decision/cache/status（CR-230/231/232/233/235/236/237/238/241/249/252/253/254/261） |
| [02-approvals-and-authorization.md](02-approvals-and-authorization.md) | M32/M34 审批身份、项目级 approval 接入、token 权限与审计（CR-234/239/240/255/256） |
| [03-repl-cli-daemon.md](03-repl-cli-daemon.md) | M33/M34 REPL、CLI、daemon、多项目历史（CR-245/246/247/248/260/262） |
| [04-bootstrap-and-template.md](04-bootstrap-and-template.md) | M31 bootstrap/template/roadmap 的路径、渲染与回滚（CR-242/243/244/250/251/257/258/259） |
| [05-evidence.md](05-evidence.md) | 基线、命令、临时复现结果与限制 |

## 已知边界（不重复报）

- 沿用 ROADMAP §0 的 CR 验收威胁模型：同用户恶意进程、恶意插件/依赖、恶意提示词、供应链投毒不作闭合阻塞项；exec/Python 继承宿主环境、pip 构建钩子以宿主权限执行等仍按已披露边界。
- 本机 `-race` 因 CGO 不可用未运行；CR-230/231/236/238/249/252 等并发结论以锁序/调用链和临时非 race 探针为证，修复时须补 race 测试。
- `failurePolicy: retry`、slots、workspace 槽位仅校验不消费等历史 M25/CR-102 已知项不重复记。
- 本轮记录的结构化数据唯一事实源仍是 [../ledger.json](../ledger.json)；本文的 ID/等级/状态以 ledger 为准。

## 修订记录

- 2026-12-21：首版，独立评审完成，记录 CR-230～CR-262（P0 无 / P1 5 / P2 18 / P3 10），全部 `open`；本轮不宣告验收通过。
- 2026-12-21：第一次修复验收归档 [01-acceptance-1.md](01-acceptance-1.md)：**不通过**（19 通过 / 6 部分或未通过 / 8 未修；新增 CR-263～CR-277）。
- 2026-12-21：第二次修复验收归档 [02-acceptance-2.md](02-acceptance-2.md)：**不通过**（新增 CR-278～CR-292：1 P1 / 9 P2 / 5 P3；构建并发失效、REPL/template 等仍有回归）。
- 2026-12-21：第三次修复验收归档 [03-acceptance-3.md](03-acceptance-3.md)：**不通过**（新增 CR-293～CR-297：2 P2 / 3 P3；根 junction 写外部、重复 daemon 删 `truss.addr` 等）。
- 2026-12-21：第四次修复验收归档 [04-acceptance-4.md](04-acceptance-4.md)：**不通过**（CR-293/295/296/297 通过；CR-294 在同址重复启动之外的 fallback/port0/不同 addr 路径仍删运行中 daemon 的 PID/addr）。
- 2026-12-21：第五次修复验收归档 [05-acceptance-5.md](05-acceptance-5.md)：**通过**。第十三轮 CR（CR-230～CR-297，共 68 条）闭合，版本 `v2.5.6-beta.1 → v2.5.6-beta`。

补充一致性（迁移）：
- CR-264
- CR-265
- CR-266
- CR-267
- CR-268
- CR-269
- CR-270
- CR-271
- CR-272
- CR-273
- CR-274
- CR-275
- CR-276
- CR-279
- CR-280
- CR-281
- CR-282
- CR-283
- CR-284
- CR-285
- CR-286
- CR-287
- CR-288
- CR-289
- CR-290
- CR-291
- CR-295
- CR-296
