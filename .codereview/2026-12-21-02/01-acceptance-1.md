# 第十四轮 CR 独立验收（不通过）

- **被验收提交**：`5bd20ae`
- **验收基线**：`5696eb8`（v2.5.6-beta）→ `5bd20ae`（v2.5.7-alpha）
- **方法**：代码/差异审查 + 0082 架构对照 + 真实项目案例 + gofmt/vet/test/race
- **结论**：**不通过（暂缓闭合）**；新增 CR-314～CR-320。

## 通过项

- quickstart → project check → serve → default run → round start → CLI run 基础链路可用
- token 方案 B、activity 快照、dataDir 迁移基本成立
- 既有测试与 `go test -race ./internal/app ./internal/httpapi ./internal/mcp ./cmd/truss` 通过
- 同步 run 在 active round 下缺凭据返回 409、CLI 自动带 round 凭据正常

## 阻塞 findings

- **CR-314 [P1] MCP workflow_run 全链路不可用**
  - `write_tools.go` workflow_run 读取 roundId/fencing 并写入请求 body，但 `project_run_async.go` 请求结构只有 Dir/Workflow 且 `DisallowUnknownFields` → HTTP 400 `unknown field "roundId"`。
  - 即使去掉字段，async handler 也不解析/注入 RoundCredentials；`startProjectWorkflowAsync` 签名只有 dir/workflow，active round 下必被准入拒绝。
  - MCP workflow_run schema 未声明 roundId/fencing。
  - 结论：CR-300 名义 fixed，但实际 MCP workflow_run 链路坏，应重开或记回归。
- **CR-315 [P1] 异步 run 结果不可信，可能串项目/掩盖失败**
  - `workflow_async.go` 通过全局 `listRuns()` diff 找新 run，并发时可能返回其他项目/请求的 run。
  - goroutine `_, _ = s.runProjectWorkflow(...)` 吞掉错误（含 round 准入失败）；3 秒内没发现新 run 返回 `{"started":true,"status":"starting"}`，实测 active round 下 HTTP 200 starting 但 run list 无新增。
- **CR-316 [P1/P2] Run/Round 互斥没有原子保证，准入读兼容镜像**
  - `round_admission.go` 仍读 `projectRoot/.truss/rounds.json`，不是 dataDir 权威；本地镜像缺失/过期/被删时 active round 可绕过。
  - round 侧 `pc.ActMu`；run 入口不拿 ActMu，准入还在 RunMu/project 创建前；`projectRoundAction` 对首次创建项目 actPC==nil 未加 ActMu。并发 round start 与 run start 存在双方通过窗口（违反 I11）。
  - 需把检查+占位统一放 Project 级状态机锁，并加并发测试。
- **CR-317 [P2] Claude Code Stop/SubagentStop 适配器不生效**
  - `hook.go hookOutput` 只处理 PreToolUse/SessionStart/UserPromptSubmit/PostToolUse；Stop 的 decision=block 落到 `{}` exit 0。
  - 现有测试只测 hookDecision，未测 Claude 输出。0082 slice 4 的 hooks install、auto-round、Stop 绑定 run 仍未实现。
- **CR-318 [P2/P3] Host 并非 round 唯一权威，双写镜像漂移面**
  - round 状态仍由 twc/round 文件状态机持有；Host 包装并 mirrorRoundState 回项目 `.truss/rounds.json`；restoreRoundMirror 反向写回且 os.WriteFile 非原子。
  - 两处状态都可成为事实来源，与 0082 宿主唯一权威目标不符，也是 CR-316 读错位置的根源。建议状态收进 ProjectContext/状态文件，只保留只读兼容导出。
- **CR-319 [P3] workspace 解绑不彻底 / quickstart 仍生成 truss.workspace/**
  - 新 quickstart 项目仍生成 demo/truss.workspace/workspace.json。
  - `projects.go workspaceContainsProject`、app/workspace.go、capability workspace: 根等 legacy 仍存在（部分测试/兼容路径）。
- **CR-320 [P3] 测试覆盖缺口**
  - 没有 `/v1/project/run/async` 与 MCP body 的端到端契约测试
  - 没有并发 round start vs run start 互斥测试
  - hook 测试只测 decision，不测 Claude Stop 输出
  - workflow_async 没有结果归属/错误传播测试

## 架构走查摘要

主链路：CLI/MCP/HTTP/hook → Host stack（ProjectContext: Token/Approvals/RunMu/ActMu/Runtime generation；RuntimeStack per project；workflow/builtins/plugins）→ dataDir/projects/<id>/{project.token, rounds.json, activity.json, runs/} + 项目 `.truss/rounds.json` 兼容镜像。

方向正确：生产 runs/rounds 已迁 dataDir，项目 runtime 基本不依赖 workspace；项目审批单一、token B 在案例成立；activity 快照+hook 链路基本落地；同步 CLI 带 round 凭据路径正常。

差距：状态所有权未统一（round 文件+镜像为中心）；互斥不原子读取旧镜像；异步链路没有接入凭据和状态机；Hook 仍是半成品；Git/CI 硬门禁未实现；测试替身与实际契约脱节。

## 真实案例记录

- 临时 `/tmp/truss-case`：quickstart demo（仍含 truss.workspace/workspace.json）→ project check OK → serve -daemon (127.0.0.1:17877) → run default 成功（runId 20261221-143749-bd4f）→ run list OK → round start 成功（round 20261221T143808-a27f71a8，activity.json 已生成）→ 无凭据同步 run HTTP 409 → CLI run 成功。
- `POST /v1/project/run/async` 带 roundId/fencing → HTTP 400 `unknown field "roundId"`（CR-314）。
- 仅 dir/workflow 在 active round 下 → 3 秒后 200 started:true/starting，但 run list 无新增（CR-315）。
- `truss hook --host claude-code --event stop` active round → `{}` exit 0（CR-317）。

## 基线验证

- `gofmt -l cmd internal twc sdk truss-plugins` 无输出
- `go vet ./...` 通过
- `go test ./...` 通过
- `go test -race ./internal/app ./internal/httpapi ./internal/mcp ./cmd/truss` 通过

## 结论与后续

不通过（暂缓闭合）。修复 CR-314～317 后要求：
1. 并发 round start 与 run start 只能一方成功；
2. workflow_run 经真实 MCP 调用返回 runId 且 active round 下能正常执行；
3. 同案例重跑，并额外验证上述两项。
