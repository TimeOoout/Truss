# Truss Code Review · 2026-12-22-02（0088 RoundJournal 独立验收 / 复验，CR-334～CR-354 原文补录）

- 验收范围：`ca3b31b..d2dbfce`（共 46 commits）
- 验收结论（原始）：**不通过**；基础检查通过，但存在 P1/P2 问题。
- 后续：CR-346～CR-354 为修复后复验提出的未闭环 / 新问题，均已按 `.devnote/0088-workflow-io-and-round-journal.md` 与 ROADMAP 的修复记录处理。
- 说明：此目录由 2026-12-23 会话依据用户提供的原始验收记录补录；未伪造独立复验通过文件。

## 首次验收：CR-334～CR-345

基础检查通过（gofmt / go vet / go test / go test -race 相关包 / go build / 交叉编译 / records-validate），验收结论不通过。

### CR-334 [P1] finish 写入 journal 前不校验，读取失败时静默清空既有 journal

- `FinishWithHandoff` 允许空 summary，CLI/MCP 也未要求。
- `finishJournal` 在 `ReadJournal` 失败时直接新建空 journal，丢掉已有 `runIds/decisions/actions`；写入前不调用 `ValidateJournal`。
- 调用方忽略 `finishJournal` 返回错误，round 仍返回成功。
- 已复现：空 summary / 空 decision 回答 / 不存在 artifact 会写出无法重新读取或清空历史的 journal。

### CR-335 [P1] MCP `round_journal` 在真实宿主 dataDir 模式下不可用

- MCP 进程内直接 `round.ReadJournal(args.Dir, ...)`，但 journal 实际在 `<dataDir>/projects/<id>/rounds/`。
- 同类问题也存在：MCP `round_start/round_finish` 直接操作本地状态，绕过 host dataDir、active run 互斥与状态镜像。
- 建议统一将 MCP round 读写路由到 host HTTP。

### CR-336 [P2] 0088 要求的 actor / goal / finish 手工 decisions / next[] 未实现

`round start --actor/--goal`、finish 补 `actor/goal/decisions`、`handoff.next` 字符串数组均未落地；`Journal.Actor/Goal/Rationale` 无写入路径。

### CR-337 [P2] lease 已过期的旧 round 仍会被新 run 绑定

run 准入把过期 lease 视为无活动 round，但 `activeRoundID` / `AppendRunEvent` / `AppendDecision` 不检查 status/lease，旧 round 可绑定新 run。

### CR-338 [P2] runs 缓存清理后 journal 校验会永久失败

`maintainRunsCache` 删除旧 run 目录，但 journal 无淘汰/归档，`validateRoundJournals` 要求每个 runId 都有 `run.json`。

### CR-339 [P2] `index-build` 重建的 ROADMAP 决策索引链接全部错误

`devBlock` 生成相对 `.devnote/README.md` 的链接，原样写入根 ROADMAP 后缺少 `.devnote/` 前缀。

### CR-340 [P2] `--inputs-file null` 与 `--input` 组合导致 CLI panic

`json.Unmarshal` 到 map 遇 `null` 得到 nil map，随后 `--input` 写入 panic；`truss plugin call` 与 `truss run` 同问题。

### CR-341 [P2] finish 未按 0088 校验 artifacts 存在性与 roundId 交叉匹配

`finishJournal` 仅登记路径；存在性、devnote/CR round roundId 交叉匹配推迟到 records-validate，finish 会接受缺失 artifact。

### CR-342 [P3] ValidateJournal / ParseRound 校验不完整

时间字段未严格 RFC3339 / 未检查范围；action result 未校验与 run/check/decision 一致；journal 未与 rounds.json 状态一致性校验；`ParseRound` 允许空 schema。

### CR-343 [P3] 旧的 runs/rounds 路径仍有死代码写入/清理

finish 仍尝试写 `runs/rounds/<id>/handoff.json`（错误被忽略），start 仍清理旧 `runs/rounds` 缓存。

### CR-344 [P3] 提交了运行时锁文件

`internal/app/.truss/rounds.lock` 被纳入 git；`.gitignore` 只忽略根目录 `/.truss/`。

### CR-345 [P3] hook install 对已有旧 matcher 不会升级

`installClaudeHooks` 发现已有 Truss hook 命令就跳过；旧 matcher 不会补上 DSH 的 `write|edit|apply_patch`。

## 修复后复验提出的未闭环 / 新问题

### CR-346 [P2] start/finish 的 state 与 journal 双写非原子，journal 写失败后状态已提交

先 save state 再写 journal；journal 写失败后状态已提交。已复现 start 留下 active orphan state、finish 留下 state/journal 不一致且重试无法自愈。

### CR-338 残余 [P2] active round 期间 runs 缓存清理仍会让 records-validate 失败

缓存清理只保护活动 run，不保护 active journal 已登记的旧 run；降级校验只对终态 journal 生效。

### CR-339 残余 [P3] ROADMAP.md 仍未重建，坏链接仍在仓库中

生成器已修改但未重新 index-build / 提交重建后的 ROADMAP。

### CR-344 残余 [P3] 运行时锁文件仍被 git 跟踪

`.gitignore` 已加 `*/.truss/`，但需要 `git rm --cached` 才不再跟踪。

### CR-336 残余 [P3] 手工 decision 分配后的 ID 映射未返回

`FinishResult` 没有 decisions/id 映射或 journal 返回。

### CR-347 [P3] 文档与校验细节漂移

MCP/architecture 等仍描述旧的 `.truss/rounds.json` / `runs/rounds` 检查点；未强制每个终态 run 必须有一条 run action；`RunsCacheMaxBytes` 注释仍提已删除缓存。

### CR-348 [P1] round journal 仍受相对路径和 Host cwd 影响

`projectRoundAction` 的 journal 分支仍 `round.ReadJournal(dir, roundID)`，`ReadJournal` 不向上找 `truss.project`；CLI round 命令也原样发送相对 `-dir`，导致 Host cwd 不同或子目录调用时 403 / 查错 projectID。

### CR-349 [P2] 过期 round 接管时，回滚只恢复 state，不恢复旧 journal

过期接管先写旧 journal 为 expired，再保存新 state/journal；任一步失败只恢复 rounds.json，旧 journal 仍是 expired，造成不一致。

### CR-350 [P2] 终态 run action 写失败只记日志，但 finish 新校验会让 round 无法完成

`registerRun/unregisterRun` 的 `AppendRunEvent` 失败只记日志；终态 action 缺失后 finish 校验永久阻塞且无 retry/reconcile。

### CR-351 [P3] CR-347 的文档/注释清理仍不完整

round.go 文件头与 SetDataDir 注释、round_admission.go 注释、twc_round usage、ROADMAP M30 行仍有旧描述。

### CR-352 [P2] 回滚不会删除“事务开始前不存在”的新 journal

captureSnapshot 对不存在的 journal 仅记 false，不加入 snap.journals；restore 不会删除新写出的 orphan journal。

### CR-353 [P2] 多文件事务仍缺少崩溃恢复/正确写入顺序

Start/Finish 先写 state 再写 journal，且无事务标记/OpenStore recover 入口；进程在两次写之间崩溃会留下 active orphan state 或 state/journal 不一致。

### CR-354 [P3] 文档/注释和测试覆盖仍有残留

projects.go 注释仍称项目目录不写 `.truss`（实际有 rounds.lock）；round_service/twc_round 文件头、`RunRecordsBuiltin` 空 DataDir、`Store.Journal(roundID)` 路径 slug 校验待收口。
