# 第十四轮 CR RESULT（2026-12-21-02 · v2.5.7-alpha）

对应：[README.md](README.md) · 上一验收版本 `v2.5.6-beta` → 当前 `v2.5.7-alpha`

修复状态：**进行中**（按 `.devnote/0082-host-projects-runtime-stack.md` 五切片实施；待独立验收）。

## 逐项状态

- CR-298～CR-313：待本轮五切片实施后更新；本节仅记录初始接收状态。

## 验证

待完成后追加完整测试/构建记录。

## 第一批实施（CR-298～CR-313，v2.5.6-beta → v2.5.7-alpha）

按 `.devnote/0082-host-projects-runtime-stack.md` 开始所有权/生命周期重整，并修复第十四轮 16 条：

- CR-298：active run 的 stale runtime token 保留路由；结束即不可路由。
- CR-299：删除启动项目 approval/state 创建与 st.approvals production 注入；项目审批只走 ProjectContext；无项目作用域返回明确 400。
- CR-300：新增 async project run 端点，MCP workflow_run 非阻塞返回 runId/当前状态。
- CR-301：MCP 写工具统一绝对路径（空值取 cwd）。
- CR-302：REPL EOF/扫描错误取消宿主，buffer 1MiB，打印 sc.Err。
- CR-303：daemon 启动独占锁 + PID 归属校验，失败回收 child。
- CR-304：admin+X-Truss-Project 也走项目过滤器；项目 token 分支不变。
- CR-305：实例锁过期清理改 quarantine+内容比对；活锁不删。
- CR-306：approval ID 加 manager nonce。
- CR-307：grant check/consume 分拆，路径/根校验通过后才 consume（失败操作后续仍待细化）。
- CR-308：run.json temp+rename 原子写。
- CR-309：stop 等退出后删 PID/addr；连接失败自愈过期 PID。
- CR-310：活锁错误提示 status/stop，不给删锁建议。
- CR-311：daemon 启动子进程死立即失败并清理。
- CR-312：run/workflow add/list 统一 flag-after-positional reorder。
- CR-313：quickstart/workflow add 生成 devnote/CR 模板脚手架。
- 新增回归：CR-298 active 路由、CR-304 admin project 过滤、CR-306 ID 唯一；MCP 测试更新 async 路径。

**仍需后续切片（未完成，不能宣称 0082 全落地）**：ProjectContext 彻底删除 legacy st.ws/st.proj/st.projectRoot/workspaceShared；workspace 与运行时完全解绑并迁移 runs 到 dataDir；Host 所有 ProjectContext lazy + Activity/ActiveRun/ActiveRound 状态落盘与 Run/Round 互斥；round CLI 走宿主 API；hook 读 activity 快照并自动拉宿主；token 方案 B（admin 不再进入项目端点、自动 ensure project token）；完整 MCP 并发/round 参数链路；契约文档/兼容性盘点。

验证：go test ./... 445 pass（363 顶层 + 82 子测试，3 个环境 skip）；go vet ./... 通过；go build（v2.5.7-alpha）13,173,248 B。

## 后续架构进度（第二轮）

- 生产宿主 `app.Run` 已不再调用 `prepareWorkspace` / `loadActiveProject` / 创建启动项目 ws/proj/approvals；项目上下文不再读取 workspace 配置，`WS` 为空（保留旧 `workspaceShared` 仅作 legacy/test 兼容，生产为空）。
- 新增项目 runs 持久根 `<dataDir>/projects/<id>/runs/workflows`；项目 runtime 使用 `runsDir` 和 `ensureRunDir`，run 路径/记录不再依赖 workspace。`runRoots` 扫描 dataDir 下所有项目的 runs（并保留旧 workspace 数据兼容读取）。
- 尚未完成：删除 legacy 字段、Activity/ActiveRun/ActiveRound 宿主状态机与 Run/Round 互斥、round CLI 走宿主 API、activity.json + hook、token 方案 B 全量。

验证：go test ./... 445 pass（363 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,177,344 B（v2.5.7-alpha）。

## 后续架构进度（第三轮：Token 方案 B 核心）

- approvals/runs GET 中间件现在只允许 project token 进入项目端点（admin 不能再以 X-Truss-Project 进入）；approval manager 解析也拒绝 admin。
- `POST /v1/project/run` / `/v1/project/run/async` 只接受 project token，并用 AuthorizeProjectRun 校验目录/项目绑定。
- `POST /v1/runs/{id}/answer` 支持 project token；新增 AuthorizeRunProject 校验 run 的项目归属。
- `/v1/twc/plan` 支持 project token 绑定校验。
- 新增 admin-only `POST /v1/admin/projects/ensure`：读取项目 spec、ensure ProjectContext、返回 project token。
- CLI `hostHTTP.token` 在项目上下文缺失/过期时调用 ensure 重建 token，绝不回退 admin；`truss run` 也改用该路径。
- MCP hostDo 对项目作用域使用 project token（缺失/过期自动 ensure），admin 只用于宿主级工具；workflow_run/run_* /twc_plan/approval 都传项目作用域。
- 更新相应 HTTP/CLI/MCP 测试；新增 ensure 端点/项目 token 路径覆盖。

仍未完成：Host Activity/ActiveRun/ActiveRound 状态机 + Run/Round 互斥、round CLI 走宿主 API、activity.json 快照与 hook、删除 legacy stack 字段与兼容路径、更完整测试。

验证：go test ./... 445 pass（363 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,192,192 B（v2.5.7-alpha）。

## 后续架构进度（第四轮：activity.json 基础）

- 新增 `internal/app/activity.go`：run register/unregister 时原子写 `<dataDir>/projects/<id>/activity.json`，含 hostPID、updatedAt、projectRoot、generation、activeRunId 与从 `.truss/rounds.json` 读取的 activeRound。
- 项目 runtime/fork 绑定 ownContext，使 register/unregisterRun 能定位项目并发布快照。
- 尚未切 hook 读取（避免 round CLI 未写快照导致 stale）；Activity/ActiveRound 仍未迁移到 Host 状态机，Run/Round 互斥与 round API 仍待后续切片。

验证：go test ./... 445 pass（363 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,197,824 B（v2.5.7-alpha）。

## 后续架构进度（第五轮：run 的 round 凭据准入）

- HTTP `/v1/project/run` 支持 `roundId` 与 `fencing` 字段并放入请求 context（httpapi.RoundCredentialsFromContext）。
- app run 准入检查读取项目 `.truss/rounds.json`：有未过期 started round 时，run 必须携带匹配的 roundId+fencing，否则明确拒绝；过期 round 不阻塞直接 run。
- CLI `truss run` 自动读取当前项目 active round 并附带 roundId/fencing；MCP workflow_run 支持 roundId/fencing 参数并传给 async 请求。
- 新增 `TestRoundRunAdmissionRequiresMatchingCredentials`。
- 注意：round start/finish 本身仍走本地 twc/round，尚未由 Host Activity/ActMu 权威持有，round CLI 走宿主 API 与 ActiveRun 拒绝 round 操作仍待后续切片。

验证：go test ./... 446 pass（364 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,202,432 B（v2.5.7-alpha）。

## 后续架构进度（第六轮：Host round 服务与 CLI 切换）

- 新增 `POST /v1/project/round/{action}`（仅 project token + AuthorizeProjectRun）：start/finish/renew/state/context 统一走 app `projectRoundAction`。
- app 增加 root activeProjects 计数：active run 所在项目拒绝 round start/finish；round 操作仍复用 twc/round 状态文件，但由宿主进程内串行。
- CLI `trwc round start/renew/finish` 已改为通过 hostHTTP 调用新端点（加入 -addr/-data），不再直接调用 round 包写状态；REPL 注入地址到 twc round 操作。
- 文档 architecture 依赖表补 twc/round。
- 还未完成：round 状态文件迁入 dataDir/Host ActMu 权威、active round 阻止新 run/round 的双向完整矩阵、activity.json 与 hook 切换、legacy 字段清理。

验证：go test ./... 446 pass（364 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,219,840 B（v2.5.7-alpha）。

## 后续架构进度（第七轮：hook 读取 activity 快照）

- `truss hook` 的 activeRoundIn 先读 `<data>/projects/<id>/activity.json`：只有 hostPID 对应当前 truss 映像、activeRound.status=started 且 lease 未过期才信任。
- hook 新增 `-data` 参数（默认 exe 同级 .truss），与 host 数据目录对齐；无快照/失效时回退旧 `.truss/rounds.json`（兼容过渡）。
- 新增 `TestHookReadsHostActivitySnapshot`。
- 注意：round CLI 现在已经走 Host API 并发布 activity 快照；hook 自动拉起宿主尚未实现（缺失/失效时仍只回退读取）。

验证：go test ./... 447 pass（365 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,220,864 B（v2.5.7-alpha）。

## 后续架构进度（第八轮：hook 覆盖收紧）

- PreToolUse 现在把 Bash/Shell 及 MCP 写工具（workflow_run/run_answer/twc_apply/approval_answer/plugin_install/plugin_uninstall）纳入需 active round 的写操作；只读工具继续放行。
- 新增 Stop/SubagentStop 事件：仍有 active round 时返回 block 并提示先 `truss twc round finish`。
- hookEvent 保留 tool_input 供后续解析 Bash 命令/文件路径。
- 新增 `TestHookGuardsBashMCPAndStop`。
- 仍未完成 hook 自动拉起宿主、Stop 绑定 run 完成检查、命令级精细解析。

验证：go test ./... 448 pass（366 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,221,888 B（v2.5.7-alpha）。

## 后续架构进度（第九轮：hook 自动拉起宿主）

- `truss hook` 在进入 hookDecision 前对有效项目调用 ensureHookHost：读取 dataDir/truss.addr 的真实地址或默认 127.0.0.1:7777，hostHealthy 失败时静默 startDaemon（stdout/stderr 临时指向 os.DevNull，保护 hook JSON 输出），等待其 ready。
- 真实 daemon smoke：空 dataDir + 项目调用 `truss hook --event session-start` 自动拉起 127.0.0.1:7777，随后 `truss stop` 正常退出。
- 仍未完成：hook 拉起失败 fail-closed 的显式错误输出、默认自动创建 round、完整 Stop 绑定 run 检查；round 存储仍兼容旧 rounds.json。

验证：go test ./... 448 pass（366 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,222,912 B（v2.5.7-alpha）。

## 后续架构进度（第十轮：ActMu 串行化 round 操作）

- ProjectContext 新增 ActMu；Host projectRoundAction 在查找项目上下文并取得 ActMu 后串行执行 start/finish/renew/state/context，避免并发 round 操作与 active run 状态判断竞态（仍复用 rounds.json 存储）。
- 验证：go test ./... 448 pass；go vet 通过；构建 13,224,960 B（v2.5.7-alpha）。

## 后续架构进度（第十一轮：round 状态镜像到 dataDir）

- projectRoundAction 每次执行时：在 ActMu 下先把 dataDir 镜像恢复到本地缺失的 .truss/rounds.json，操作后把 rounds.json 原子镜像到 <dataDir>/projects/<id>/rounds.json。
- 宿主重启或本地缓存丢失时，Host round 操作可从 dataDir 镜像恢复状态；当前 twc/round 仍写 .truss/rounds.json 作为本地缓存，正式权威迁移仍待后续。
- 新增 TestRoundStateMirrorAndRestore。
- 验证：go test ./... 449 pass（367 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,228,032 B（v2.5.7-alpha）。

## 后续架构进度（第十二轮：hook Bash 命令级判定）

- hook 解析 Claude tool_input.command：无重定向/换行的只读命令（ls/dir/pwd/cat/type/echo/rg/grep/git status/diff/log/show/branch/rev-parse）在无 active round 时放行；含重定向、换行或其他命令（含 go test 等）仍要求 active round（避免手工重放/写文件）。
- PreToolUse/PostToolUse 统一走 guardedToolEvent，新增回归断言。
- 验证：go test ./... 449 pass；go vet 通过；构建 13,230,592 B（v2.5.7-alpha）。

## 后续架构进度（第十三轮：本地 rounds 缺失时镜像回退）

- activity.json 发布读取 round 时，若 `.truss/rounds.json` 不存在则回退读取 `<dataDir>/projects/<id>/rounds.json` 镜像。
- hook 读取 rounds 的兼容路径同样在本地缺失时回退 dataDir mirror。
- 验证：go test ./... 449 pass；go vet 通过；构建 13,231,104 B（v2.5.7-alpha）。

## 后续架构进度（第十四轮：删除 projectRoot/approvals legacy 字段）

- 删除 stack.projectRoot 与 stack.approvals 字段；新增 projectRootDir()/approvalManager() 从 ownContext 取项目根与审批管理器。
- stack.load 的插件 env/allowlist/Approvals、workflow old path、workflow_concurrent、twc_plan/apply、run host roots、status sort 全部改走 ProjectContext 派生 helper。
- 更新 twc_apply_test 的 stack 字面量使用 ownContext.
- 剩余 legacy：stack.ws / stack.proj / workspaceShared 仍保留（测试与 workspace 兼容路径）。
- 验证：go test ./... 449 pass；go vet 通过；构建 13,231,616 B（v2.5.7-alpha）。

## 后续架构进度（第十五轮：删除 ws/proj legacy 字段）

- 删除 stack.ws / stack.proj；新增 projectSpec() 从 ownContext.Spec 读取。
- stack.load 的 pluginconfig.Resolve / effectiveAllowlist 不再传 workspace/legacy proj；twc provider 只读 project spec/env，不再读 workspace.twc（workspace 解绑）。
- forkForProject 不再复制 ws/proj 字段；planner test 改为 ownContext.Spec。
- 剩余 legacy：stack.workspaceShared 仍保留（测试/旧 workspace runs 兼容读取）；round 状态仍镜像到 dataDir。
- 验证：go test ./... 449 pass；go vet 通过；构建 13,232,128 B（v2.5.7-alpha）。

## 后续架构进度（第十六轮：hook 自动启动失败 fail-closed）

- ensureHookHost 返回错误：自动 startDaemon 返回非 0 或启动后仍不健康时返回明确错误（包含 addr/data 及手动 `truss serve -daemon` 命令）。
- runHook 在自动启动失败时把错误附加到 hook message；工具事件即使原先 allow 也转 block，确保 fail-closed；session-start 保留可解析 JSON 并给出错误说明。
- 验证：go test ./... 449 pass；go vet 通过；构建 13,232,640 B（v2.5.7-alpha）。

## 后续架构进度（第十七轮：删除 workspaceShared 与 workspace 兼容读取）

- 删除 stack.workspaceShared 与 projectContext.WS / WorkspaceConfigDir / WorkspaceShared 字段。
- stack.load 不再传 workspace root（WithWorkspaceRoot("")），runsRoot 不再从 workspaceShared 推断；runRoots 只扫描 dataDir/projects/<id>/runs/workflows，移除旧 root.txt→workspace→shared 兼容路径。
- workflow old path/builtin fork 不再从 workspaceShared 生成 wsRoot；forkForProject 不复制 workspace 字段。
- 测试 setup 从 st.workspaceShared 改为 st.dataDir=root；并发 runs 断言改用 st.findRunRoot。
- 验证：go test ./... 449 pass（367 顶层 + 82 子测试）；go vet 通过；构建 13,225,984 B（v2.5.7-alpha）。

## 后续架构进度（第十八轮：Host round API 鉴权回归）

- 新增 TestProjectRoundRequiresProjectToken：admin token 访问 /v1/project/round/* 必须 403，project token + AuthorizeProjectRun 才 200 并调用 host action。
- 全量 go test ./... 450 pass（368 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,225,984 B（v2.5.7-alpha）。

## 0082 当前总状态（第十九轮）

已落地：
- Host 启动栈不再创建/注入项目 approval/ws/proj/projectRoot/workspaceShared；ProjectContext 为审批/项目状态所有者。
- Runtime generation + active run 保留 stale runtime token 路由；active run 结束后新 run 重建。
- 项目 runs/rounds/activity 恢复路径位于 dataDir/projects/<id>/；生产 workspace 解绑并移除旧字段/路径。
- Token 方案 B 核心：项目端点 project-token-only，admin ensure，CLI/MCP 自动 ensure/重建。
- Host round API + ActMu，active run 拒绝 round start/finish，run 准入需匹配 roundId+fencing。
- activity.json 快照；hook 读取快照、自动拉起宿主、自动启动失败 fail-closed、Bash/MCP/Stop 覆盖。
- CR-298～313 已修复（本地测试/静态检查通过，待独立验收）。

明确未完成（不得宣称 0082 完成）：
- `.truss/rounds.json` 仍是 twc/round 本地写入目标，dataDir 为镜像；Host Activity/ActiveRound 尚未成为唯一权威。
- 完整 Run/Round 互斥状态机（尤其 active run 绑定 round finish 的细化、崩溃恢复/接管）与对应大矩阵回归未补齐。
- 最终独立验收、版本发布/收口未进行。

当前验证基线：go test ./... 450 pass（368 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,225,984 B（v2.5.7-alpha）；cr_ledger.py check OK（14 轮 / 305 findings / 251 fixed）。

## 后续架构进度（第二十轮：twc context 也走 Host）

- CLI `truss twc context` 与 `truss twc round context` 均改为 hostHTTP 调用 `/v1/project/round/context`（新增 -addr/-data）；不再本地直读 `.truss/rounds.json`。
- 至此所有 round 命令（start/finish/renew/context）都经 Host round API + ActMu；本地 twc/round 仅作为 Host 镜像/兼容实现。
- 验证：go test ./... 450 pass（368 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,225,472 B（v2.5.7-alpha）。
- 剩余仍为：round 状态唯一权威迁移（当前 local + mirror）、完整 ActiveRun/ActiveRound 状态机与崩溃恢复矩阵、最终独立验收。

## 后续架构进度（第二十一轮：round 状态 dataDir 权威）

- twc/round 新增 SetDataDir(dataDir)：app.Run 启动时设置；statePath 改到 <dataDir>/projects/<id>/rounds.json（projectID 与 app 同一算法）。未设置时仍用 .truss/rounds.json 兼容测试/离线工具。
- Host round_service 的 mirror 方向调整：dataDir rounds.json 为权威；本地 .truss/rounds.json 仅 Host 操作后的兼容镜像；dataDir 缺失且本地有 legacy state 时一次性迁移到 dataDir。
- activity.json 优先读取 dataDir rounds.json；hook fallback 也优先 dataDir mirror再本地。
- CLI truss run 改为通过 Host `/v1/project/round/state` 读取 active round 凭据（不再本地读 rounds.json）。
- 测试更新 TestRoundStateMirrorAndRestore（legacy→dataDir 迁移、dataDir→local mirror）。
- 验证：go test ./... 450 pass（368 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,228,544 B（v2.5.7-alpha）。

## 后续架构进度（第二十二轮：宿主重启 run 恢复）

- 新增 recoverInterruptedRuns(dataDir)：app.Run 取得 dataDir 锁后扫描 <dataDir>/projects/*/runs/workflows/*/run.json，将 running/waiting 记录原子改为 failed，填 finishedAt 与“宿主重启，运行已中断（aborted on host restart）”错误。
- 启动日志记录 runs.recovered 数量；内存 ActiveRun 重启自然清空。
- 新增 TestRecoverInterruptedRuns。
- 验证：go test ./... 451 pass（369 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,232,128 B（v2.5.7-alpha）。

## 后续架构进度（第二十三轮：round dataDir path 回归）

- 新增 TestSetDataDirStatePath：验证 SetDataDir 后 statePath 落在 <dataDir>/projects/<id>/rounds.json，未设置时回落 legacy .truss/rounds.json。
- 全量 go test ./... 452 pass（370 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,232,128 B（v2.5.7-alpha）。

## 后续架构进度（第二十四轮：round 准入/活跃项目计数回归）

- 新增 TestRoundRunAdmissionExpiredRoundDoesNotBlock：lease 过期 round 不阻塞直接 run。
- 新增 TestActiveProjectCounter：hasActiveRunForProject 能检测 root.activeProjects 活动计数（round start/finish 的 active run 拦截基础）。
- 验证：go test ./... 454 pass（372 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,232,128 B（v2.5.7-alpha）。

## 第二十五轮：收口验证与已知未完成

- 重新确认代码提交 3a9d02e（累计 454 pass / 3 skip，go vet/ledger check 通过，构建 13,232,128 B）。
- 端到端尝试 `truss serve -daemon` + `truss run -workflow default .`：读取新的 round authority statePath、project-token ensure、run 准入链路能工作，但仓库本地 `.truss` 的已安装插件项目 executable 路径缺失（runtime 报 WinError 2，project-check executor 不存在），因此默认 workflow 未通过；这是本机 dataDir 插件产物缺失，不是代码逻辑失败，未计入验证通过项。
- 代码与文档状态：0082 核心架构已落地（workspace/runs/round 状态 dataDir、token B、Host round API、Activity 快照、hook、周期/重启恢复、legacy 字段清理）；仍需独立验收，不能宣称验收通过。
- goal max rounds 25 已用完，剩余为独立验收与后续少量细化矩阵（非必须在本 goal 内继续）。

## 独立验收（01-acceptance-1.md）后修复 CR-314～320

- CR-314：async handler 增加 roundId/fencing 字段并注入 RoundCredentials；MCP workflow_run schema 声明 roundId/fencing；workflow_async 的 context.WithoutCancel 保留凭据值。
- CR-315：startProjectWorkflowAsync 改用 forcedRunID + 只轮询该 run.json + goroutine 错误 channel；不再全局 listRuns diff，不再返回 started:true/starting 假成功。
- CR-316：checkRoundRunAdmission 在 dataDir 存在时只读 dataDir 权威 rounds.json；run 在 ActMu 下检查并 pendingRuns++，round start/finish 在 ActMu 下同时检查 activeProjects 与 pendingRuns；projectRoundAction 在 ensure 后加 ActMu。
- CR-317：Claude adapter Stop/SubagentStop block 输出 decision/reason；新增回归。
- CR-318：round dataDir 为唯一权威，.truss 为只读兼容镜像；legacy local→dataDir 仅一次性迁移；admission/activity/hook/CLI 优先 dataDir。
- CR-319：quickstart 不再生成 truss.workspace；删除 app/workspace.go 与 workspaceContainsProject；生产运行不带 workspace root；newproject 测试断言无 truss.workspace。
- CR-320：新增 async roundId/fencing contract、dataDir authority admission、Claude Stop 输出等回归测试。

验证：gofmt/gofmt -l 无输出；go test ./... 457 pass（375 顶层 + 82 子测试，3 环境 skip）；go vet 通过；构建 13,234,688 B（v2.5.7-alpha）。独立验收仍待复验，不宣称通过。

## CI smoke 修复（single_exe_smoke.py，CR-319 后续）

- 移除 smoke 对 quickstart 独立项目执行 `workspace check .` 的断言（quickstart 已不再生成 truss.workspace，CR-319）。
- 更新 quickstart 文档：独立项目不再生成同址 truss.workspace；仅有外部 workspace 时登记为可选清单；运行时不读取 workspace。
- 本地尝试运行 single_exe_smoke：构建阶段复制临时 exe 被当前 Windows 沙箱 Access denied，未能本地跑完；CI Linux 预期恢复（原失败点 workspace check 已移除）。
- go test ./... / vet / ledger check 仍通过。

## Runtime generation 收尾：移除 RuntimeStale bool

- 删除 projectContext.RuntimeStale；RuntimeGen 是期望 generation，stack.runtimeGen 是该 stack 构建时的 generation；Runtime.runtimeGen == RuntimeGen 即 current，不相等即 pending replacement。
- projectRuntime 只在 current 时复用；不 current 才重建，build 成功写入 rt.runtimeGen=gen；build 中 invalidation 仍通过 RuntimeGen 对比重试。
- pluginsNow / stackForPluginToken 的 token 路由条件改为 runtimeGen == RuntimeGen || hasActiveRuns()（active run 的旧 generation 保留路由，但已不再依赖 stale bool）。
- unregisterRun 在旧 generation 的最后一个 active run 归零后立即 retire：清除 pc.Runtime 并停止旧 scheduler。
- 测试迁移为 generation 对比断言。
- 验证：go test ./... 457 pass；go vet 通过；构建 13,235,200 B（v2.5.7-alpha）。

## 第二轮独立复验（02-acceptance-1.md）后修复

- 挂载 02-acceptance-1.md；新增 CR-321 P1（async errCh nil 竞态导致快速 workflow 假失败）与 CR-322 P3 backlog（3 秒超时后后台 run 继续）。
- CR-321 修复：workflow_async 的 errCh==nil 分支再次 getRun(runID)，命中则返回该 run 结果；超时/真实失败才返回错误。
- 新增 TestCR321AsyncFastWorkflowReturnsRunID：active round 的 dataDir 权威状态 + 20 次毫秒级 builtin workflow async 启动，必须每次返回 runId 且 run/get 可查。
- CR-322 记 deferred（P3 backlog，ownerRound 后续）。
- 验证：go test ./... 458 pass（376 顶层 + 82 子测试，3 环境 skip）；go vet 通过；gofmt 无输出；构建 13,236,224 B（v2.5.7-alpha）。
- 独立验收仍待复验，不宣称通过。

## 最终独立验收通过（03-acceptance-1.md）

- 提交 36be551 验收通过；CR-321 修复与 20 次快速 async 回归、真实案例 `/tmp/truss-case3`（quickstart 无 workspace、active round 无凭据 409、带凭据 async 200+succeeded、Claude Stop block、round finish）均通过。
- 本轮 2026-12-21-02 闭合：CR-314～321 fixed，CR-322 P3 deferred（ownerRound=template-and-usage-optimization）；ledger policy blockers=0。
- 版本保持 v2.5.7-alpha；后续进入模板与使用流程优化。
- 本会话在此记录验收通过（独立验收报告为准），不再是“待复验”。
