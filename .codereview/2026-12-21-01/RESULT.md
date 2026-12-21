# 第十三轮 CR RESULT（2026-12-21-01 · v2.5.6-beta.1）

对应：[README.md](README.md) · 评审版本 `v2.5.6-beta.1` · 修复状态：**第一次验收未通过，已按验收意见继续修复；待第二次验收**。

本轮独立评审归档 CR-230～CR-262（P1 5 / P2 18 / P3 10，全部 open）；本文件将随修复逐条更新。

## CI 修复记录

- 2026-12-21：`ensureProjectContext` 对已存在项目上下文不再写 `ctx.Spec`（消除与并发 `forkForProject` 的数据竞争）。
- 2026-12-21：插件工具调用超时从 runtime 默认 30s 调到 2 分钟（CI 冷缓存 `cross-build` 曾 30s deadline exceeded）。
- 2026-12-21：补本轮 RESULT.md，满足默认 workflow 的 `cr-fix` 记录门禁。

## 验证

- 待逐条修复后重新运行完整验证并记录。

## 修复状态

- 本轮 findings 均为 open：待逐条处理；完成后再更新对应 ledger 状态与验收记录，不提前宣称验收通过。

## 第一批修复（2026-12-21）

| ID | 状态 | 修复 |
|---|---|---|
| CR-230 | 已修（待复验） | handleCapability 每请求复制 deps；routed Host 写入本地 d.Host，不再写闭包共享 deps。 |
| CR-231 | 已修（待复验） | 项目 runtime refresh 改为在 projectsMu 下只标记 RuntimeStale；不在锁内等待 runMu/Stop，下一次 run 在项目 RunMu 下重建。 |
| CR-232 | 已修（待复验） | 主 stack stop/stopAll/reapIdle/close/stopPlugin 统一遍历项目 runtime stacks，停止/回收项目 scheduler。 |
| CR-233 | 已修（待复验） | root activeRunIDs 汇总主栈/runtime/fork 的活动 run；maintainRunsCache 统一使用全局 preserve。 |
| CR-234 | 已修（待复验） | 宿主生成 approval.token；审批 actor 由 X-Truss-Approval-Token 派生，admin/project token 默认 agent，不再信任请求体 by；CLI human 通道读取 approval.token。 |
| CR-236 | 已修（待复验） | handleCapability 在解码 body 前把 token 路由到具体 Host，解析不到 host 显式 403，不再回退主 Host。 |
| CR-237 | 已修（待复验） | answerRun 通过 findRunRoot 搜索运行记录实际所在 root 并写入该 run 的 decision 目录。 |
| CR-238 | 已修（待复验） | 项目 context 增加 RunMu；builtin-only 与插件 workflow 都按项目串行。 |
| CR-245 | 已修（待复验） | approval CLI 支持 flag 在位置 id 后（reorderValueFlags）；REPL 把 host flags 注入 approval 子命令之后。 |
| CR-249 | 已修（待复验） | reload 只标记 stale，不下 sched.Stop；新 run 在 pc.RunMu 下获取/重建 runtime，避免拿到已停旧 scheduler。 |
| CR-252 | 已修（待复验） | decision answer 原子 rename + O_EXCL claim；Ask 重置时清理 claim；并发冲突返回错误。 |
| CR-253 | 已修（待复验） | builtin-only 分支调用 maintainRunsCache，共享全局 preserve 的缓存清理。 |

验证：go test ./... 426 pass；go vet ./... 通过；构建 13,099,008 B（v2.5.6-beta.1）。

## 第二批修复（2026-12-21）

| ID | 状态 | 修复 |
|---|---|---|
| CR-235 | 已修（待复验） | 项目 context 增加 spec 指纹(DeepEqual)刷新：pc.RunMu 内更新 Spec/Approvals 配置并标记 RuntimeStale；下次 run 重建 runtime。 |
| CR-239 | 已修（待复验） | MCP approval_list/approval_answer 增可选 project 参数，hostDo 透传 X-Truss-Project 到项目级 ApprovalManager。 |
| CR-241 | 已修（待复验） | 先分配 runID/registerRun 并保存 run 记录，再 sched.Open；Startup hook 的权限申请绑定真实 runId。 |
| CR-248 | 已修（待复验） | REPL project use 不再 os.Chdir；会话级 replCurrentProject 通过 -project 注入 run/approval，pwd 显示当前项目。 |
| CR-251 | 已修（待复验） | template export 插件源码扫描用 ReadDir，匹配时对 publisher/名称做小写归一（空 publisher 用短名）。 |
| CR-254 | 已修（待复验） | getRun 仅对 running/waiting run 按 RunID 过滤 pendingApprovals；项目 root 用 canonical 路径比较。 |
| CR-255 | 已修（待复验） | ApprovalManager 审计事件统一补 reason/scope/approver/decidedBy/decisionReason/usedAt 等字段。 |
| CR-256 | 已修（待复验） | 权限申请 reason 统一限制 16KiB；审批历史超过 512 条时按时间修剪最旧终态记录。 |
| CR-258 | 已修（待复验） | workflow add -force 保存旧 workflow 内容；项目校验或 ROADMAP 更新失败时恢复旧文件。 |
| CR-259 | 已修（待复验） | pluginZipArgs / template export 插件扫描改用 os.ReadDir，不再用把路径当 glob 模式的 filepath.Glob。 |
| CR-260 | 已修（待复验） | REPL 分词支持单/双引号与反斜杠转义，带空格 answer/路径可正确传参。 |
| CR-261 | 已修（待复验） | 多项目 plugin status 聚合按项目 root 排序，并合并 running 优先的确定性状态。 |
| CR-262 | 已修（待复验） | runRoots 从 dataDir/projects/*/root.txt 恢复已登记(registered workspace)项目的 runs 目录，重启后历史仍可查。 |

验证：go test ./... 426 pass；go vet ./... 通过；构建 13,102,080 B（v2.5.6-beta.1）。

## 验收后修复批次（2026-12-21）

第一次验收未通过，B1–B4 逐项处理中。

| ID | 状态 | 修复 |
|---|---|---|
| CR-234 | 已修（待第二次验收） | 人类审批 credential 不再自动读取：CLI 仅在显式环境变量 TRUSS_APPROVAL_TOKEN 时发 X-Truss-Approval-Token；默认 agent actor 不能批准 human-only。 |
| CR-242 | 已修（待第二次验收） | writeNewFiles/workflow add/ROADMAP 改用逐组件 Lstat 的 safeWriteNewFile，拒绝目标树 symlink/junction/非普通文件。 |
| CR-243 | 已修（待第二次验收） | 模板导出只参数化 project.json 的 name 字段和 ROADMAP/AGENTS 首行项目标题，不再 bytes.ReplaceAll 全局替换。 |
| CR-244 | 已修（待第二次验收） | findExistingWorkspace 排除目标自身的 standalone workspace，--force 不再重复登记。 |
| CR-257 | 已修（待第二次验收） | 目录形态模板增加 template.json 1MiB、单文件 16MiB、总量 128MiB、10000 文件上限，并拒绝非普通文件。 |
| CR-263 | 已修（待第二次验收） | projectRuntime 不再持 projectsMu 调用 build/rt.load；只在锁内检查/安装 runtime，消除 registry.mu ↔ projectsMu 锁环。 |
| CR-264 | 已修（待第二次验收） | pluginsNow/stackForPluginToken 跳过 RuntimeStale 项目 runtime，旧 plugin token 不再被路由。 |
| CR-265 | 已修（待第二次验收） | ensureProjectApprovals 刷新 spec/Approvals 并在 projectsMu 下按值取 manager；refreshProjectSpecIfChanged 与 runtime snapshot 同锁。 |
| CR-266 | 已修（待第二次验收） | stopAll 停止全部项目 scheduler 后把 pc.RuntimeStale 标记 true；升级失败后下一 run 重建。 |
| CR-267 | 已修（待第二次验收） | REPL run list/get 不注入 -project；project use 后运行历史可用。 |
| CR-268 | 已修（待第二次验收） | REPL 反斜杠仅在空白、引号、反斜杠前作为转义，Windows 路径保留。 |
| CR-269 | 已修（待第二次验收） | REPL 仅在没有显式目录（或 .）时注入会话 -project；runWorkflowCLI 位置目录优先。 |
| CR-271 | 已修（待第二次验收） | docs/mcp.md、docs/cli.md、devnote 0079 同步 actor/approval token/项目参数契约，移除 by 说明。 |
| CR-272 | 已修（待第二次验收） | approval 512 条修剪覆盖 approved（除 pending 外都可淘汰），防 approved 无界增长。 |
| CR-273 | 已修（待第二次验收） | decision answer 创建 claim 后任一步失败都会 defer 删除 claim。 |
| CR-276 | 已修（待第二次验收） | run_history/plugin 子命令统一用 reorderFlagsFor 支持 flag-after-positional；run get/plugin 操作不再打错默认宿主。 |

验证：go test ./... 426 pass；go vet ./... 通过；构建 13,116,416 B（v2.5.6-beta.1）。

## 验收后修复批次补充

- **CR-270**：stack.close 收集各 scheduler 错误，忽略未找到/ErrStopped 的适用性差异，其余错误用 errors.Join 聚合返回。
- **CR-274**：RESULT 顶部状态改为第一次验收未通过后继续修复；round status 追加验收后修复进度，与 ledger 计数一致。
- **CR-275**：cr_ledger.py check 增加最新轮次必须存在非空 RESULT.md 的结构门禁。

验证：go test ./... 426 pass；go vet ./... 通过；构建 13,117,952 B（v2.5.6-beta.1）。

## 剩余 P2 清零批次

- **CR-240**：GET 中间件允许项目 token 访问 approvals/runs；runs list/get 按项目过滤。hostHTTP 不再 403 自动回退 admin，项目 token 比 admin.token 旧则视为过期；run CLI 使用新鲜项目 token 或 admin。
- **CR-246**：truss stop 在 Kill 前校验 PID 可执行映像（Windows QueryFullProcessImageName / Unix /proc/<pid>/exe 与本 exe 比对），不匹配拒绝停止；清理 truss.addr。
- **CR-247**：app.Config.OnReady 回传真实监听 addr；runHost 写 truss.addr 并让 REPL 等 OnReady 地址；daemon 父进程轮询 truss.addr+health，失败杀子进程并清 PID。
- **CR-250**：template import --force 在 commit 前快照将被覆盖的文件；commit/workspace 写入或校验失败时恢复旧内容并移除新增文件。

验证：go test ./... 426 pass；go vet ./... 通过；构建 13,134,848 B（v2.5.6-beta.1）。

## 回归测试补齐（CR-277）

- `internal/httpapi/cr13_regression_test.go`：CR-230 每请求 Host 路由并发；CR-240 项目 token GET 范围 + runs 过滤。
- `cmd/truss/cr13_regression_test.go`：CR-260/268 REPL 引号与 Windows 路径；CR-267/269 项目注入；CR-276 flag-after-positional；CR-257 模板目录大小上限。
- `internal/capability/approvals_test.go`：审计字段、actor 缺失拒绝、reason 上限、approved 修剪。
- `internal/app/projects_test.go`：root preserve 跨 fork run id。

验证：go test ./... 434 pass（352 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,134,848 B（v2.5.6-beta.1）。

## 第二次验收后修复批次（2026-12-21）

- **CR-278**：projectRuntime 以 RuntimeGen generation 重试构建：build 前记录 gen，完成后若刷新/失效已递增则丢弃并重试；Approvals 从锁内 snapshot 读取。
- **CR-279**：ensureProjectApprovals 仅在 RunMu.TryLock 成功（无 active run）时刷新 ApprovalManager；active run 保留旧 manager；run 重建时按配置同步。
- **CR-280**：runWorkflowCLI 恢复 -project 优先；REPL "." 视为会话项目（注入 -project A），显式其他目录仍覆盖。
- **CR-281**：REPL 分词器去掉反斜杠转义，反斜杠全部字面保留；引号处理空格；UNC/尾反斜杠不再损坏。
- **CR-282**：registerInWorkspace 对已存在且 id/path 都匹配的自条目返回现有 workspace config，支持外层 workspace child --force。
- **CR-283**：workflow add 删除预先 os.MkdirAll，统一由 safeWriteExistingTree 逐组件创建并校验 symlink。
- **CR-284**：template import backup/restore 走 safeReadExistingFile / safeWriteExistingTree / safeRemoveIfSafe，拒绝穿过 symlink/junction 回滚。
- **CR-285**：listenWithFallback 返回 dialListenerAddr（real bound port；unspecified 归一到 127.0.0.1）；OnReady 回传实际端口，port0 可 daemon ready。
- **CR-286**：stopAll 与 stopPlugin 先 invalidateProjectRuntimes（递增 RuntimeGen/stale）再停 scheduler；generation 构建重试防旧 host。
- **CR-287**：stop 改为带 admin token + PID 的 POST /v1/admin/stop，由宿主校验自己 PID 后取消内部 context 优雅退出；不再 Kill 任意 PID，复用进程不能误杀。

验证：go test ./... 434 pass；go vet ./... 通过；daemon start/stop（port 0）smoke 通过；构建 13,144,064 B（v2.5.6-beta.1）。

## 第二次验收后 P3 修复批次（2026-12-21）

- **CR-288**：模板导出结构化参数化 project.json description 与 workspace.json name/description/project id/path（仅当值等于源名），导入后派生名称随目标项目更新。
- **CR-289**：template import 对已有目标一律做文件备份（不只 --force）；记录新建目录并逆序清理空目录；workspace.json 写入失败恢复 old。
- **CR-290**：docs/mcp approval_list 增加 project 参数；CLI help 说明 -by 控制是否附 TRUSS_APPROVAL_TOKEN；MCP approval_answer 移除 By 字段与转发，request body 不再发 by。
- **CR-291**：devnote 0081 明确 /v1/logs admin-only；truss run list/get 根据 cwd/REPL 当前项目优先使用新鲜 project token，CLI 运行历史支持项目 token。

新增回归：listenWithFallback 实际地址可拨号（CR-285）、invalidateProjectRuntimes 递增 generation（CR-286/278）。

验证：go test ./... 436 pass（354 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,149,696 B（v2.5.6-beta.1）。

## CR-292 回归测试补充

- HTTP `TestCR234ApprovalActorFromCredential`：无人类凭据 409、有 `X-Truss-Approval-Token` 200；`by` 不能被冒用。
- app `TestCR235CR265ApprovalSpecRefresh`：approver 配置变化后 ensureProjectApprovals 换新 manager。
- cmd `TestCR281REPLUNCAndTrailingBackslash`：UNC 与尾反斜杠字面保留。
- app `TestListenFallbackReturnsDialableActualAddr`：端口占用 fallback 返回实际可拨号地址。
- app `TestInvalidateProjectRuntimesBumpsGeneration`：runtime generation/stale invalidation。

验证：go test ./... 439 pass（357 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,149,696 B（v2.5.6-beta.1）。

## 第三次验收后修复批次（2026-12-21）

- **CR-293**：新增 Windows reparse-point 检测 isLinkLike，safeWriteNewFile/safeReadExistingFile/safeRemoveIfSafe 与 writeNewFiles 都检查 root 本身；junction 根目录被拒，模板遍历也使用统一检测。
- **CR-294**：startDaemon 仅在已有 daemon/PID/地址健康检查后删除 truss.addr；重复启动不会破坏原 daemon 的 stop 地址文件。新增回归测试验证。
- **CR-295**：模板描述名称参数化仅按开头名称边界替换，不再 strings.ReplaceAll 全场景误伤短名/workspace 单词；新增短名回归测试。
- **CR-296**：REPL workflow list/add 在 replCurrentProject 存在时注入 -dir 当前会话项目，跟随 project use。
- **CR-297**：新增 CR-293 root junction 拒绝、CR-294 重复 daemon 保留 addr、CR-295 短名替换回归测试，覆盖新增 P2/P3 路径。

验证：go test ./... 442 pass（360 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,151,744 B（v2.5.6-beta.1）。

## 第四次验收后修复（CR-294）

- startDaemon 首先检查 truss.addr 指向的健康 daemon（真实地址/fallback），并检查 PID 仍是 truss；已有 daemon 时保留 PID 与 addr 文件并退出。
- 不再在任何启动路径预先删除 truss.addr；只有 PID 已死/非 truss 时才清理 PID 文件。
- 回归测试覆盖相同 -addr 与不同 -addr 重复启动；新地址请求不会破坏原 daemon 的 stop 文件。

验证：go test ./... 442 pass（360 顶层 + 82 子测试，3 个环境 skip）；go vet 通过；构建 13,154,816 B（v2.5.6-beta.1）。
