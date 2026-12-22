# Truss Code Review · 2026-12-21-02（第十四轮 / v2.5.6-beta · 独立复验 + 增量评审）

- **评审日期**：2026-12-21
- **评审版本**：`v2.5.6-beta`
- **范围**：上一轮已评审基线 `7a882c6`（v2.4.0-beta.1）→ 当前 `5696eb8`（v2.5.6-beta），含 M31–M35、第十三轮 CR（CR-230～297）与全部修复，以及新增代码的独立审查。
- **来源**：独立评审（TRAE）
- **结论**：P0 0；P1 0；P2 8；P3 8（CR-298～CR-313）。
- **基线验证**：`gofmt -l cmd internal twc sdk truss-plugins` 无输出；`go vet ./...` 通过；`go test ./...` 全部通过；`cr_ledger.py check` OK；`GOOS=darwin go build ./cmd/truss` 失败。

上一轮闭合（CR-230～297）与 quickstart 上轮修复已复验；新增的 daemon/REPL、多项目共享宿主、审批与 MCP 写工具是本轮风险集中区。

## 发现

### P2

- **CR-298 [P2]** 全局插件 reload 会让正在运行的项目 run 的插件 token 立即失效。
  - 位置：`project_runtime.go:88-110`、`stack.go:436-441`
  - 现象：项目 A 的插件 workflow 运行中，只要全局安装/卸载任意插件触发主栈 reload，`refreshProjectRuntimes` 将所有 `pc.RuntimeStale=true`；`stackForPluginToken` 只扫描 `!RuntimeStale` 的 runtime；旧 scheduler 未 Stop，但后续 `/v1/capability`、permission.request、plugin.call、bus.* 会 403 或找不到 token，run 中途失败。
  - 建议：分开“下次 run 需要重建”与“撤销当前活动 run 的 token”（pendingInvalidate；有 active run 时保留 token 路由，RunMu 确认无 active run 后再替换）。
- **CR-299 [P2]** 启动项目存在两套 ApprovalManager，审批“看得到/批不到”。
  - 位置：`app.go:195-203`、`projects.go:108-112`、`approvals.go:101-106`
  - 现象：宿主在项目 P 启动时创建 `st.approvals`；run 经 `ensureProjectContext` 又创建 `pc.Approvals`。管理员 `GET /v1/approvals` 不带 `X-Truss-Project`（以及 MCP approval_list 不传 project）落到 `st.approvals`，看到空列表或答到错误 manager；且 `st.approvals` 不随 project.json 刷新。
  - 建议：启动项目复用同一 `pc.Approvals`；无 header 时按启动项目根解析到项目 manager，消除双实例。
- **CR-300 [P2]** MCP `workflow_run` 同步阻塞，decision 节点无法在同一 MCP 会话里回答。
  - 位置：`write_tools.go:114`、`write_tools.go:50-53`、`server.go:100`
  - 现象：`workflow_run` 以 wait=true 调 `/v1/project/run`（client.Timeout=0），`mcp.Serve` 单 goroutine 同步处理请求；workflow 遇 decision 暂停后同一 MCP 会话无法处理 run_answer，run 永远 waiting。
  - 建议：`workflow_run` 非阻塞返回 runId/当前节点（agent 轮询 run_get），或让 MCP Serve 并发处理并对输出加锁；前者更契合长任务链外部执行器模式。
- **CR-301 [P2]** MCP 写工具透传相对 dir/project，与 MCP 进程 cwd 语义不一致。
  - 位置：`write_tools.go:113-114`、`:163-164`、`:218`、`:234` 对照 `tools.go:134-138`
  - 现象：读工具在 MCP 本地按 cwd 解析 `.`，但 workflow_run/twc_plan/twc_apply/approval_* 把空或相对路径发给宿主，宿主按自己 cwd 解析；MCP cwd=项目 B、宿主 cwd=项目 A（或安装目录）时会跑错项目或审批落到别的项目。
  - 建议：MCP 侧发送前统一 `filepath.Abs`（空值取 os.Getwd），与 CLI 一致，并加跨 cwd 回归测试。
- **CR-302 [P2]** REPL 在 EOF / 扫描错误时不取消宿主。
  - 位置：`repl.go:242-270`
  - 现象：注释写“quit/exit 或 EOF 会取消宿主 context”，但 `for sc.Scan()` 结束后直接返回，从未 cancel；`sc.Err()` 也被忽略（单行超过默认 64KB）。Ctrl-D 或管道输入结束会留下静默常驻宿主。
  - 建议：`defer cancel()`（或循环结束统一 cancel）、设置 `sc.Buffer`、检查并打印 `sc.Err()`。
- **CR-303 [P2]** 并发执行 `truss serve -daemon` 存在双 PID 竞态，之后 stop 无法停止宿主。
  - 位置：`serve.go:95-160`
  - 现象：两个并发父进程都能在对方写 `truss.pid` 前通过“已有实例”检查，各自 `cmd.Start()` 并无锁覆盖 PID 文件；子进程只有一个拿到 `.lock`，但两者都因另一个宿主健康判 ready。PID 文件指向已退出子进程，stop 报 pid 不匹配，真正宿主仍在跑。
  - 建议：`startDaemon` 用独立启动锁串行化；子进程持有 `.lock` 后再原子写 PID；父进程 ready 前校验 `truss.pid == child.Pid` 且子进程存活，失败时回收子进程。
- **CR-304 [P2]** 项目内 `truss run list/get` 回退 admin token 后忽略项目过滤，泄漏其他项目运行历史。
  - 位置：`run_history.go:33-35`、`plugin.go:37-53`、`runs.go:16-46`
  - 现象：客户端带 projectDir，但项目 token 缺失或过期（宿主重启后常见）时静默回退 admin；服务端 `handleRunList`/`handleRunGet` 只在非 admin 分支按项目 token 过滤，admin 分支忽略 `X-Truss-Project`，项目 A 可列出所有项目 run / 读取 B 的 run id。
  - 建议：admin token 且带 `X-Truss-Project` 时仍走 ListRunsForProject/GetRunForProject；或项目上下文禁止静默回退 admin（明确报错/自动重建项目 token）。
- **CR-305 [P2]** 清理过期 `.lock` 存在检查后删除竞态，可导致两个宿主共用同一 dataDir。
  - 位置：`listen.go:36-48`
  - 现象：都观察到旧 PID 已死 → A Remove 后 O_EXCL 建新锁 → B 仍按旧判断 Remove 掉 A 的新锁并创建成功，两边都认为拿到实例锁，随后并发写 index/runs。
  - 建议：删除前复核锁内容/inode 未变，或用 flock/原子 rename 获取锁并重试；至少删除后 O_EXCL 失败不得二次删除。

### P3

- **CR-306 [P3]** 审批 ID 仅 manager 内唯一，跨项目同秒可碰撞并误批（`approvals.go:196-200`）。建议 ID 加项目标识/随机后缀，决策接口校验归属。
- **CR-307 [P3]** 一次性审批在路径/根校验前被消费，操作失败也吃掉授权（`capability.go:425-442`）。建议拆“检查 grant”与“成功后 consume”，至少把 consume 移到根/路径校验之后。
- **CR-308 [P3]** `run.json` 非原子写入，轮询可能读到半截 JSON（`workflow_runs.go:58-62`）。建议 temp + rename。
- **CR-309 [P3]** `stopHost` 在宿主真正退出前就返回/删文件；崩溃残留 PID 无法自愈（`serve.go:187-225`）。建议等待进程退出/锁释放，连接失败时校验映像并清理残留。
- **CR-310 [P3]** 锁被合法进程占用时仍提示“删除锁文件”（`listen.go:57-59`）。建议按 PID 存活/映像区分提示，存活时提示 status/stop，仅确认过期锁提示删除。
- **CR-311 [P3]** daemon 启动失败固定白等 8 秒且清理不完整（`serve.go:147-155`）。建议 `waitDaemonReady` 监听子进程退出，失败时清理 addr。
- **CR-312 [P3]** 位置参数后置 flag 支持不一致（`repl.go:69-72`、`run.go:28-36`）。`run list/get` 用了 reorderFlagsFor，但 `truss run <dir> -workflow x`、REPL `run /path -workflow x`、`workflow add <id> -force` 仍失败；建议统一接入。
- **CR-313 [P3]** quickstart / workflow add 仍未生成 devnote / CR 模板（`.devnote/_TEMPLATE.md`、`.codereview/_TEMPLATE/{README,RESULT,acceptance}.md`），内建 cr/cr-fix gate 要求目录与 RESULT，用户容易卡门禁；建议脚手架模板并让 decision prompt 指路。

## 提升实用性与易用性的建议

1. 把“起宿主”从门槛变成自动行为：`truss run/status` 发现无宿主时提示并一键启动 daemon；`truss status` 一屏显示 pid/addr/项目列表/活动 run/待审批/下一步提示。首次体验最大摩擦仍是手动开两个终端。
2. 先修 Agent 主通路（CR-298/299/300/301）：非阻塞 workflow_run 返回 runId + 当前节点，让 agent 通过同一 MCP 会话轮询/回答 decision；MCP 路径统一解析 cwd；审批管理器单一化。否则“agent 接管 Truss 工作流”在真实 MCP 客户端上走不通。
3. 加 `truss doctor` 与可操作错误：检查锁/PID/addr/端口/token 权限/项目 token 是否过期，输出一条修复命令；锁冲突、stop 残留、daemon 启动失败提示按 CR-303/309/310/311 改得更可操作。
4. 模板化工作产物（CR-313）：quickstart/workflow add 自动生成 devnote/CR/acceptance 模板，并在内建 workflow decision prompt 里指路；再提供 2–3 个可直接运行的 starter（Go CLI / Python 工具 / 文档站）+ 一次完整 run → decision → answer 示例，让新用户 10 分钟内看到价值。
5. 多项目/REPL 可发现性：`truss project list`、`truss status` 显示项目与 token 状态，REPL 支持 project use/list 补全提示；run list/get 严格按项目上下文过滤（CR-304），并在输出里标明当前使用的是 admin 还是项目 token。
6. 发布工程仍空白：`.github/workflows` 只有 ci.yml/pages.yml，无 Release workflow/资产。单 exe 故事需要 release.yml：tag 触发 → 测试门禁 → 打包 `truss_<ver>_<os>_<arch>.zip`（exe + QUICKSTART + LICENSE/NOTICE + checksums）→ 自动 release notes + starter bundles。
7. 冻结 v2 契约、转入外部验证：本轮 P2 修完、CR-313 补齐后停止扩功能（M12/M13/M15 继续留 v2+），盘点 docs/compatibility.md（CLI/schema/wire/SDK/MCP stable/experimental），发无 -alpha 的 v2.6 稳定版，用 2–3 个真实非本仓库项目跑通并公开数据/示例。
8. 语言与受众策略：当前 README/quickstart 全中文；若面向国际开源社区，补英文 README/quickstart 与 issue/PR 模板；若先做中文社区，就围绕中文生态收敛入口，不要两套都半成品。

## 复验与遗留

- 上轮 quickstart 修复复验：未知子命令 exit 2；`truss quickstart` 输出已含 `plugin install --builtin dev-workflow`、`docs quickstart`、`explain`、`cat AGENTS.md`；`workflow add devnote` 同步 ROADMAP 且 check OK；`docs/quickstart.md` 已更新 bundle 命令。
- 遗留：CR/devnote 模板（CR-313）；README 首屏主路径仍偏源码构建（未改，非阻塞）。

## 后续动作

- 按 `.devnote/0082-host-projects-runtime-stack.md` 五切片实施所有权/invariant 重整（含本报告 CR-298～305、309、311 等）。
- 归档 `.devnote/0083-same-project-concurrency-draft.md` 作为 v2+ 草案，不在本轮实施。

补充一致性（迁移）：
- CR-314
- CR-315
- CR-316
- CR-317
- CR-318
- CR-319
- CR-320
- CR-321
- CR-322
