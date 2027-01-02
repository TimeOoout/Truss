# 2027-01-02 独立验收记录 · 第二十一轮（0116 开发模式批次，CR-397～CR-406）

- 验收对象：`v2.7.12-alpha`（`f6e81ff91adcf37812d80b6be5c22fada12939d0`）之后的 0116 开发模式批次（v2-23～v2-27）
- 评审基线：`f6e81ff91adcf37812d80b6be5c22fada12939d0`（tag `v2.7.12-alpha` 指向的提交；annotated tag 对象未移动）
- 实现基线：`ff66288694f384dea2472340116d6bbff7fcb037`（独立 reviewer `cr-review-0116` 评审的 HEAD）
- 修复提交（验收 HEAD）：`7f6fd8c83925750ebcb989bb3c6d670580203108`（`fix: harden development-mode gates and plugin scaffolding (CR-397..CR-406)`，父 `ff66288`，DCO `Signed-off-by: Hang Jiayu (TimeOoout) <TimeOoout@outlook.com>` 正确）
- 评审者：`cr-review-0116`（独立 reviewer，非实现者）；原始记录：[README.md](README.md)（append-only；本次仅在文末追加“独立验收”小节，不改写原文）
- 验收者：`cr-verify-0116`（独立 verifier，非实现者；本次未修改实现代码、项目配置、`docs/`、`AGENTS.md` 或 `.devnote`，仅写入/更新 CR 记录、台账及其 render/index-build 生成视图；未 commit/push/tag/round）
- 验收日期：2027-01-02
- 结论：**验收通过**。P0 0；P1×1、P2×3、P3×6 共 10 条全部 `fixed` 并通过独立验收；无未决 P0–P2，无本轮遗留 backlog。
- 记录与台账：`round.json`（accepted）、`RESULT.md`、`.codereview/ledger.json`（round `2027-01-02` `closed=true`、`legacy=false`；findings 证据含本文件）；`cr_ledger.py render` / `check` 通过。

## 1. 独立核对范围与方法

- 核对提交：`git show --stat 7f6fd8c` → 51 个文件、+2456/−363；作者/提交者 `Hang Jiayu (TimeOoout) <TimeOoout@outlook.com>`；提交正文含 DCO `Signed-off-by`；父提交 `ff66288`。
- 核对总 diff：`git diff --stat f6e81ff..7f6fd8c` → 83 个文件、+18015/−292（含 `ff66288` 的 0116 实现与 `7f6fd8c` 的修复）；逐项精读 CR-397～CR-406 涉及的 `processgate`、`projecttemplates`、`plugin_new`、`project_mode`、`plugincheck`、`pluginruntime`、`architecture.json`、default workflow、docs/AGENTS/devnote 与新增测试。
- 仓库卫生：`git diff --check f6e81ff..7f6fd8c` 与工作树 `git diff --check` 均无输出（exit 0）；tag `v2.7.12-alpha` 仍指向 `f6e81ff`；未发现临时/无关文件进入修复提交。
- 验收时提交/工作树：HEAD `7f6fd8c`；工作树改动仅为 CR 记录/台账与生成视图——`.codereview/{README.md,STATUS.md,ledger.json}`、未跟踪的 `.codereview/2027-01-02/`，以及由 `cr_ledger.py render` 与 records `index-build` 自动更新的根 `README.md`/`ROADMAP.md` 生成块；无实现/配置/`.devnote` 改动。探针产生的 `truss.workspace/workspace.json` 副作用已恢复，未污染实现/配置。实现/文档均在 `7f6fd8c`。
- CR-405 头检查：`git diff --name-only f6e81ff..7f6fd8c -- '*.go'` 中所有非测试文件（含 `internal/host/pluginruntime.go`、`internal/app/runhost_adapter.go`、`cmd/truss/{help,newproject,project_init,project_mode,plugin_new}.go`、`internal/services/projecttemplates/{template,projecttemplates}.go`、`twc/project/project.go` 等）的 `// truss:` 头均为 `v2.7.12-alpha`；未发现遗漏。
- AGENTS 托管块核对：根 `AGENTS.md` 恰有一对 `<!-- truss:agents:begin -->`/`end`，托管块正文与 `cmd/truss/assets/agents/base.md` + `framework.md`（`{{name}}`=`truss`）组合结果逐字节一致（6996 字符），块外自定义内容保留。
- 宿主/二进制：`bin\truss.exe` 15,292,416 字节、修改时间 2027-01-02 19:28:37、SHA256 `23661EF03514C705778CF0A37D812C22BB303DFA708B75C1E292CF7274728520`；`go version -m` 显示 go1.27.5、`-trimpath=true`、`CGO_ENABLED=0`、windows/amd64；二进制内含修复后才有的 `test_plugin.py`、`governance 模式默认 workflow`、`不是固定提交哈希`、junction 拒绝提示等标记。共享宿主 pid `45608`（启动 19:28:41）运行同一 `bin\truss.exe`，`truss status` 报告 `host: ok version: v2.7.12-alpha addr: 127.0.0.1:7788`，已装插件 `cr-ledger@1.0.1`、`dev-workflow@1.0.1`、`site-workflow@1.1.8` 均 running。
  - 说明：二进制时间（19:28:37）早于修复提交时间（19:30:15，提交在 lead 首次验收运行之后创建），无法用 VCS 元数据绑定 commit（构建带 `-trimpath`，无 vcs.revision）；本次以“修复源码独有的嵌入内容 + 本验收在 HEAD `7f6fd8c` 下实际运行结果”作为证据。lead 在 19:30 前运行的 `20270102-112846-8f15` 的 HEAD 是 `ff66288`，不计入本验收证据。

## 2. default workflow 实测（共享宿主 `127.0.0.1:7788`，`-data .truss`）

命令：`bin\truss.exe run -workflow default -addr 127.0.0.1:7788 -data .truss .`（工作目录 `E:\TimeOoout\.Projects\Truss`）。default workflow 共 15 个节点（`check → arch-check → plugin-check → test → vet → cross-build → doc-sync → records-validate → index-check → decision-gate → cr-ledger-check → review-gate → cr/cr-fix/consolidate`）。

### 2.1 验收前状态（HEAD 已是 `7f6fd8c`，尚无 accepted round.json）

- run **`20270102-113208-5f47`**（2027-01-02 19:32:08–19:33:24，round `20270102T110734-6f21acb5`）：
  - 前 11 节点全部 `ok`：`check`、`arch-check`（`filesScanned=1411`）、`plugin-check`（0 error / 174 warning）、`test`（69.6s，`go test ./...` 当前源码通过）、`vet`、`cross-build`、`doc-sync`、`records-validate`、`index-check`、`decision-gate`、`cr-ledger-check`；
  - `review-gate` 按预期失败：`REV-001`，“共 89 个文件 / 18855 行，排除 excludePaths 后 72 个文件 / 17310 行”，HEAD `7f6fd8c`、基线 `f6e81ff`（来源 `baselineRef`）、最近 accepted CR `2026-12-31`（head `43afcb4`）；
  - `decision-gate` 通过且 `triggered=true`：`decisionPath`（48 项）+ `milestoneCompleted`（`v2-23`～`v2-27`，均为“本次新增 → 已完成”）+ `developmentModeChanged`（governance→framework）；候选 devnote `.devnote/0116-development-modes.md` 为 accepted 且 `milestones` 覆盖 v2-23～v2-27。这同时实测了 **CR-402** 修复生效且未误伤 0116 的既有决策记录。
- 结论：验收前仅因“本轮 CR 尚未 accepted”被 `review-gate` 预期阻断，其余节点正常。

### 2.2 验收后状态（写入 accepted `round.json`、更新 ledger 并 render/check 后）

- **过程记录（验收记录自身问题，非实现缺陷）**：验收记录首轮写入后的运行 `20270102-114250-36c9` 在 `test` 节点失败：`TestRepositoryRecordsValidate` 报 `round 2027-01-02 finding CR-397 悬空 milestone 外键: v2-23～v2-27`，`TestRepositoryIndexesCurrent` 报 `.codereview/README.md`、`ROADMAP.md` 索引过期。原因是 verifier 在 `round.json` 可选字段 `milestone` 填了范围串（该字段外键须为具体里程碑 ID，如 `v2-27`），且新增 accepted 轮后尚未运行 records `index-build`。修正方式（只改验收记录/生成索引，未改实现）：10 条 findings 移除 `milestone` 可选字段、保留 `devnoteId=0116`；调用 `recordsbuiltins.RunRecordsBuiltin("index-build", repo)` 重建 `.codereview/README.md` 的 `RECORDS:ROUND-INDEX`、ROADMAP `truss-meta`（`latestRound=2027-01-02`、`latestCommit=7f6fd8c8…`）与 `RECORDS:ROADMAP-ROUNDS`。随后 `TestRepositoryRecordsValidate`、`TestRepositoryIndexesCurrent`、`cr_ledger.py check` 均通过（`git diff` 确认 ROADMAP/`.codereview/README.md` 仅记录索引变化）。
- 首次验收通过运行：run **`20270102-114509-5a52`**，**15 个节点全部 `ok`**（`check`、`arch-check`、`plugin-check`、`test`、`vet`、`cross-build`、`doc-sync`、`records-validate`、`index-check`、`decision-gate`、`cr-ledger-check`、`review-gate`、`cr`、`cr-fix`、`consolidate`）。
  - `review-gate` 通过：基线前移到 `7f6fd8c`（`baselineSource=latestAcceptedCR`，`latestAcceptedCR=2027-01-02`），`triggered=false`；`decision-gate` 通过且对 `.codereview` 改动不触发。两门禁计数 `unreviewedFiles=9 / unreviewedLines=891`、`reviewFiles=0 / reviewLines=0`（全部为排除路径下的 CR 记录/README/STATUS/ledger）；`test` 节点 71.1s 通过；`records-validate`（rounds=22）、`index-check`（`stale=[]`）、`cr-ledger-check`（rounds=22/findings=398/fixed=345/p3_backlog=21/policy_blockers=0）均 ok。
- 记录 run A id 后最终确认运行：run **`20270102-114642-e6a3`**（19:46:42–19:47:58），**15 个节点全部 `ok`**；`review-gate` 基线 `7f6fd8c`（`latestAcceptedCR`）、`latestAcceptedCR=2027-01-02`、`triggered=false`，`decision-gate` 同样 `triggered=false`，两门禁计数仍为 `unreviewedFiles=9 / unreviewedLines=891`、`reviewFiles=0 / reviewLines=0`；`records-validate`/`index-check`/`cr-ledger-check` 均 ok。
- 说明：验收后运行之间仅回填 run id 文档/台账文字并重新 `render`（生成视图），未改任何实现、配置或 `.devnote`；`.codereview`/docs/ROADMAP/README 均按 `excludePaths` 排除，基线仍固定为 `7f6fd8c`。回填 run B id 后再次 `cr_ledger.py check` 通过；最终 commit C 与收口 default workflow 由 lead 执行。

## 3. 定向验证（小而精准，不重放整条编排）

### 3.1 Go 定向回归（`go test -count=1`，使用仓库 `.goSDK/go1.27.5`，未走缓存）

- `go test -count=1 ./internal/services/processgate -run 'TestCR397|TestCR398|TestCR401|TestCR402'` → **ok**（20.081s）。命中 9 个用例：
  `TestCR397SymbolicCommitHashesRejected`（HEAD/分支/`HEAD~0`/`HEAD~1`/`refs/heads/...`/tag 六子例，review-gate 与 decision-gate 均 `REV-002`）、`TestCR397SymbolicBaseCommitRejected`、`TestCR397CommitHashLengthBounds`（6/41 位/非 hex 拒绝）、`TestCR397ShortSHAFixedBaselineDoesNotDrift`（7 位短 SHA 解析为固定提交；分支前进后基线仍为 h1；两门禁一致）、`TestCR397BranchHeadCommitDoesNotDriftAfterAdvance`、`TestCR397BaselineRefStillAcceptsBranchRef`（`guards.review.baselineRef` 仍可用分支/tag 引用）、`TestCR398GlobFieldsAligned`（`?` 命中/不命中、`**` 零段、`//`/`.`/尾 `/` 清理、三字段一致）、`TestCR401DecisionGateRejectsInvalidAcceptedCR`（acceptance=null/outcome rejected/P1 unfixed/符号 head/base 均 `REV-002`）、`TestCR402NewlyAddedCompletedMilestone`（新增已完成触发、devnote.milestones 覆盖、`requireOnMilestone=false` 关闭）。
- `go test -count=1 ./internal/services/plugincheck -run 'TestSchema001|TestSchema002|TestDoc001|TestSize001|TestFirstParty'` → **ok**（0.653s）。13 个用例，含 `TestDoc001ExportedSymbols`、`TestSize001ThresholdsAndExemptions`、`TestFirstPartyPluginManifestsPassSchema` 及 6 个 SCHEMA-002 config 覆盖用例。
- `go test -count=1 ./internal/services/projecttemplates -run 'TestGovernance|TestNewProject'` → **ok**（0.472s）。6 个用例，含 `TestNewProjectDefaultWorkflowHasDescription`（governance 预设含 project-check + mode-boundary，`DefaultWorkflowJSON` 保持最小兼容）、`TestNewProjectFilesGovernanceAndCustomAgents`、`TestGovernanceDefaultWorkflowIncludesModeBoundary`。
- `go test -count=1 ./cmd/truss -run 'TestExplainDevelopmentModeRules|TestPluginNew|TestProjectModeGovernance|TestProjectInitGovernance|TestQuickstartAndNewProjectModes|TestNewProjectFromExternalTemplateWithMode'` → **ok**（0.820s）。13 个用例，含 `TestPluginNewRejectsLinkedTargetDirectory`/`RejectsLinkedAncestor`/`RejectsLinkedTargetFile`/`RejectsNonRegularTargetFile`（junction/符号链接拒绝且不部分写入）、`TestPluginNewGeneratesPassingSkeleton`（生成 4 文件并在环境有 Python 时实际运行 `test_plugin.py`）、`TestExplainDevelopmentModeRules`（19 个规则 ID 全部 exit 0 且含“规则 &lt;ID&gt;”与正文）、`TestProjectInitGovernanceModeScaffoldsModeBoundary`、`TestProjectModeGovernanceWorkflowHintsAndPreservesConfig`（只提示、保留既有 workflow/architecture/embed）。

### 3.2 CLI 探针（`bin\truss.exe`，即验收宿主同版本二进制）

- **CR-400**：`cmd /c mklink /J target victim`（victim 的 `plugin.json`=`VICTIM-ORIGINAL`、`keep.txt`）后执行 `truss plugin new -force -name probe target` → exit 1，“拒绝写入：目标目录或其祖先包含符号链接/junction: …/target-link”；victim 的 `plugin.json` 仍为 `VICTIM-ORIGINAL`，无 `plugin.py`/`test_plugin.py`/`README.md`。祖先为 junction 的目标 `linked-parent/nested/new-plugin` → exit 1，victim 下未创建 `nested`。普通目录 `plugin new` → exit 0，生成 `plugin.json,plugin.py,README.md,test_plugin.py`；用 Python 运行 `test_plugin.py` → `Ran 5 tests ... OK`（exit 0）。
- **CR-399**：`truss new project --mode governance .temp/cr-verify-0116-gov-app` → exit 0，default workflow 含 `project-check` + `mode-boundary`；无 governance 配置时 `truss run -workflow default` → run `20270102-113827-bc4d` succeeded（`project-check:ok, mode-boundary:ok`）；写入 `truss.project/architecture.json`=`{"schemaVersion":"twc/v1","governance":{"forbidTrussRuntime":true}}` 与 `host/main.go`（`import _ "github.com/TimeOoout/truss/sdk"`）后：`truss project check` OK（3 个文件），`truss run -workflow default` → run `20270102-113827-481c` failed，`mode-boundary` 报 `GOV-002 host/main.go: 第 3 行 import "github.com/TimeOoout/truss/sdk" 在 governance 模式引入 Truss 运行时/SDK（architecture.json#governance.forbidTrussRuntime=true）`。探针项目已注销并删除源码目录；运行证据保留在忽略目录 `.truss/projects/0a935c6f49fbab65/runs/workflows/`。
- **CR-403**：`truss explain` 对 `MODE-001/002/003`、`ARCH-000/001/002`、`SCHEMA-001/002`、`DOC-001`、`SIZE-001`、`DEC-001/002`、`REV-001/002`、`EMBED-001/002/003`、`GOV-001/002` 共 19 个 ID 全部 exit 0（机器断言见 `TestExplainDevelopmentModeRules`）；`explain REV-002` 显示新口径“git 基线、CR round/验收/P0–P2 记录无效（含 baseCommit/headCommit 非固定提交哈希）”，`explain SCHEMA-002` 显示新口径“项目级 config 覆盖值类型…”。
- **CR-405 相关**：`bin\truss.exe version` → `truss version v2.7.12-alpha`；`truss status -addr 127.0.0.1:7788 -data .truss` → `host: ok version: v2.7.12-alpha`、三个插件 running。二进制内嵌标记与行为均证明其来自修复后源码（见 §1）。

### 3.3 台账与插件检查实测

- 验收前 `cr_ledger.py check` → `CR ledger check OK: rounds=22, findings=398, fixed=345, p3_backlog=21, policy_blockers=0`。
- 更新 ledger（round/findings/project）后 `cr_ledger.py render` 与 `check` → **0 错误**（`rounds=22, findings=398, fixed=345, p3_backlog=21, policy_blockers=0`）；生成视图 `.codereview/README.md`、`.codereview/STATUS.md`、根 `README.md`/`ROADMAP.md` 的生成块由 render 自动更新，未手改生成块。
- 验收运行的 `plugin-check` 实测（built 宿主）：`errors=0`、`warnings=174`（`DOC-001=159`、`SIZE-001=15`）、`manifests=3`、`goFiles=281`、`sourceFiles=631`；相较修复前 reviewer 实测的 229 条 warning，误报与 `site/`/生成物噪声已收敛，真实大源码 warning 保留（`twc/project/architecture.go` 等），非阻塞。
- `arch-check` 实测：`mode=framework`、`architecturePresent=True`、`filesScanned=1411`、0 violation。

## 4. 逐条 CR 验收结论

- **CR-397（P1）通过**：`gitbase.go` 新增 `fixedCommitHashRE`（`^[0-9a-fA-F]{7,40}$`）与 `resolveFixedCommit`；`validateAcceptedCR` 对 `baseCommit`/`headCommit` 均走严格解析，`resolveBaseline` 对最新 accepted CR 的 `headCommit` 同样先校验固定哈希；`baselineRef` 仍走 `resolveCommit` 允许 tag/ref。`HEAD`、分支名、tag、`HEAD~0`、`HEAD~1`、`refs/heads/...` 均 `REV-002`，7 位短 SHA 解析为固定提交且分支前进后基线不漂移；`cr_regressions_test.go` 回归测试全部通过。
- **CR-398（P2）通过**：`processgate/architecture.go` 删除自有 glob 匹配，`compileGlob` 调 `twc/project.ValidateArchPattern`，`matches` 调 `twc/project.MatchGlob`；`?`（Unicode rune）、`**` 零段、`//`/`.`/尾 `/` 清理与 arch-check/文档统一，绝对路径/盘符/`..`/NUL 仍拒绝；`glob_test.go`/`architecture_test.go`/`cr_regressions_test.go` 覆盖且通过。
- **CR-399（P2）通过**：新增 `GovernanceDefaultWorkflowJSON`（`project-check` → `mode-boundary`），`DefaultWorkflowJSONForMode` 对 governance 返回它；new project/quickstart、`project init -mode governance` 与外部模板导入均补齐（保留模板节点/description）；`project mode governance` 不重写已有 workflow，缺节点只提示；docs/AGENTS governance overlay 同步；回归测试与 §3.2 CLI 实测通过（配置 `forbidTrussRuntime` 后 default workflow 报 `GOV-002`）。
- **CR-400（P2）通过**：`plugin_new.go` 写入前逐级 Lstat 目标目录及祖先后代路径（拒绝 symlink/junction/非目录祖先），`checkPluginNewTargetFiles` 预检全部 4 个目标文件（仅普通文件可覆盖），再经 `safeWriteNewFile` 逐组件写入；任何链接在写第一个文件前失败；`-force` 只覆盖 `plugin.json`/`plugin.py`/`test_plugin.py`/`README.md`；`plugin_new_test.go` 覆盖 junction 目标、祖先 junction、目录型目标文件、symlink 目标文件与非普通文件；§3.2 独立探针通过。
- **CR-401（P3）通过**：新增共享 `validateLatestAcceptedCR`，`decision-gate` 与 `review-gate` 在选用最新 accepted CR 基线前均校验完整记录（acceptance/outcome/date/evidence、reviewer/verifier、固定 SHA 与祖先关系、P0–P2 fixed）；无效记录 `REV-002`，`rep.Problems` 给出具体问题，不使用也不回退旧轮；`TestCR401DecisionGateRejectsInvalidAcceptedCR` 通过。
- **CR-402（P3）通过**：`detectCompletedMilestones` 将“基线中不存在、当前为已完成”的新增里程碑计入（`From=""`），仍受 `requireOnMilestone` 控制；`decision-gate` 要求 accepted devnote 的 `milestones` 覆盖；验收前 run `20270102-113208-5f47` 实测 `v2-23`～`v2-27` 触发 `milestoneCompleted` 并由 accepted 0116 覆盖，`TestCR402NewlyAddedCompletedMilestone` 通过。
- **CR-403（P3）通过**：`docs_test.go` 新增 19 个规则 ID 的表驱动 explain 测试；CR-397/398/399/400 均有回归用例（见 §3.1）；`plugin new` 生成 `test_plugin.py`（标准库 unittest + stub `truss_sdk`，覆盖 echo 成功/缺失/空白/非字符串/非对象、manifest 一致性与 main 注册，共 5 用例），仓库测试实际调用 Python 运行，§3.2 独立运行通过；`docs/development-modes.md`/`docs/cli.md`/README 与生成物列表同步。
- **CR-404（P3）通过**：`godoc.go` 接受 GenDecl 组级 doc 与组内共享注释（完全无注释仍报 DOC-001）；`skipDir` 跳过 `site`，`size.go` 跳过 `*.min.*`、`*.bundle.*` 与带 `Code generated ... DO NOT EDIT.` 标记文件；`plugincheck_test.go` 增补相应用例；§3.3 实测 warning 229→174、errors=0，真实大源码 warning 保留。
- **CR-405（P3）通过**：修复提交更新了本轮改动文件的 `// truss:` 头至 `v2.7.12-alpha`（§1 核对）；`bin\truss.exe` 已用修复源码重建（嵌入内容与行为见 §1）、共享宿主重启后，HEAD `7f6fd8c` 下本验收的验收通过运行 `20270102-114509-5a52` 与最终确认运行 `20270102-114642-e6a3` 均 15 节点全部 `ok`（§2.2）；`docs/architecture.md` 依赖表同步（processgate 新增 `twc/project`）。附带工具调用预算调整见 §5。
- **CR-406（P3）通过**：Truss `truss.project/architecture.json` 的 `sensitivePaths` 已含 `go.mod`/`go.sum` 与 `AGENTS.md`，`decisionPaths` 已含 `internal/services/{archcheck,modecheck,plugincheck,processgate,projecttemplates}/**`、`internal/app/runhost_adapter.go`、`cmd/truss/project_mode.go`；`docs/development-modes.md` 明确“通用预设只机器检查插件/SDK 不 import 宿主 internal，跨插件 import 由契约测试与 CR/review 把关，需要机器门禁时按实际模块路径配置具体 importRules 条目”，AGENTS framework overlay 同步；`TestExplainDevelopmentModeRules`、arch/plugin 检查与 default workflow 均通过。

## 5. 额外修复 / 范围外变更（`7f6fd8c` 自带，非 CR-397～CR-406 原 finding）

以下改动随修复提交一并进入，已在本次验收中核对，不阻塞验收：

1. **SCHEMA-001/SCHEMA-002 口径对齐 + 项目 config 覆盖类型检查**（`internal/services/plugincheck/config.go` 新增 254 行、`config_test.go`、`manifest.go`/`plugincheck.go` 调整、docs/`devnote`/`plugin new` README 同步）：`SCHEMA-001` 统一管 tool/字段描述与 schema 结构/required，`SCHEMA-002` 改为“项目级 `plugins.<id>.config` 覆盖值类型与插件 `config` 声明不符”（仅校验已声明键、number 仅 JSON 数字、按 publisher/name 或 name 大小写不敏感匹配；未声明键、无 manifest 时跳过，required/对象形状仍由 project check 与 `pluginconfig.Resolve` 兜底）。对齐 0116 §4.6 与既有运行时语义；6 个新用例与第一方 manifest 测试通过，default workflow 的 `plugin-check` 0 error。
2. **工作台快照暴露项目 `developmentMode`**（`internal/app/workbench.go`、`workbench_devmode_test.go`）：注册项目与运行时项目的 `projects[]` 增加规范化后的 `developmentMode`，缺省旧项目按 governance；`TestWorkbenchSnapshotProjectDevelopmentMode` 通过（随 `go test ./...`）。
3. **插件工具调用预算 2 分钟 → 10 分钟**（`internal/host/pluginruntime.go:119`，`runtime.WithTimeouts(0, 0, 10*time.Minute)`）：原因说明为重建宿主后冷 Go 缓存下 `go test ./...` 超过旧 120s 上限，导致 default workflow `test` 节点首次插件调用超时（第二次热缓存通过）；现与 `test` 节点 `timeoutSeconds=600` 对齐，UI/CLI/MCP 仍有各自更短调用方 ctx 超时。本验收 `test` 节点在 run `20270102-113208-5f47` 用时 69.6s 通过；未发现断言旧 120s 预算的测试。该改动属 CR-405 验证可靠性的顺带修复，不改变工作流语义。

## 6. 新发现 / 残余风险 / 限制 / 未验证项

未发现阻塞项（P0–P2）或原 finding 未真正修复。以下为非阻塞观察与限制：

1. **CR-397 残余边界（P3，加固建议）**：固定哈希校验允许 7–40 位 hex 字符串，而 Git 的 `rev-parse <spec>^{commit}` 对“名称恰为 7–40 位 hex 的分支/tag”仍会解析为该引用。独立探针：临时仓库分支 `abc1234` 指向 `h1=529872c9…`，`git rev-parse --verify 'abc1234^{commit}'` 返回 `529872c9…`（并非以 `abc1234` 为前缀的提交）；若分支随后前进，基线理论上仍可随引用漂移。本次验收未使用此类引用（实际 headCommit 为完整 40 位 SHA `7f6fd8c8…`，其对象就是该提交），且修复已按 reviewer 建议拒绝 `HEAD`/普通分支/tag/`HEAD~0`/`refs/...`；建议后续在 `resolveFixedCommit` 中对解析结果再做 `strings.HasPrefix(resolved, lower(raw))`（或等价的对象名校验）以彻底消除该边缘。属防御纵深 P3，不阻塞本轮验收。
2. **`truss explain` 展示特性（非阻塞、既有行为）**：`contractdocs.Explain` 会列出 `docs/*.md` 中所有包含该规则 ID 的表格行，因此 `explain MODE-001/MODE-002/ARCH-000/GOV-002/SCHEMA-002` 会先额外输出 schema 字段表的行（如 `SCHEMA-002` 先输出 `规则: plugins / 级别: map / 含义: 否`），随后输出真正的规则行；exit 0、正确规则仍完整输出。该行为在修复前已存在（多个规则 ID 在字段表被提及），本次 docs 修改使 `SCHEMA-002` 也多一条；不影响门禁，仅人工查询时略冗余，可后续限定从规则表章节/首列精确匹配。
3. **已知边界（沿用 0116 与 reviewer 评估）**：`EMBED-003`/embed-smoke 依赖尚未落地的 0100，本批未启用（`mode-boundary` 仅 EMBED-001/002 静态部分）；v1 静态 import 边界仅覆盖 Go（Python/JS/wasm 不覆盖，不伪装已扫描）；`outputSchema` 当前与 `inputSchema` 同口径按 error 检查；`plugin-check` 174 条 warning（DOC-001 159 / SIZE-001 15）非阻塞；SCHEMA-002 只检查本地可扫描 manifest 的顶层已声明键，config 对象形状/未声明键/required 仍由 project check 与运行时兜底。
4. **验证限制**：未在 Linux/macOS 实机运行（仅 `GOOS=linux` 交叉构建与跨平台单测；Windows 文件 symlink 用例在无权限环境可能 skip，junction 已在 Windows 实测）；未逐条人工审阅第一方插件全部 schema（由 `plugin-check` 机器检查 + 第一方 manifest 测试）；未验证 `EMBED-003`、`export-check`、plugin-contract（依赖 0100/导出能力）；未注入磁盘满/权限失败做 `project mode` 回滚故障注入；未在多 session 真并发下复验 active write round 关联；未对 19 个 explain 输出逐条人工核对正文（测试断言标题+非空正文，另抽查 REV-002/SCHEMA-002/GOV-002）。
5. **环境限制**：尝试在 `127.0.0.1:7799` 启动独立临时宿主时，宿主的数据目录权限审计拒绝了 DSH 临时目录（继承 ACL/拒绝 ACE），因此治理探针改用共享宿主 `127.0.0.1:7788` + 忽略目录 `.temp/` 项目完成并在事后注销/清理（见 §3.2）；不影响验收结论。
6. **过程记录**：lead 在修复提交前的运行 `20270102-112846-8f15`（HEAD `ff66288`）不计入验收；验收前证据以本文件 run `20270102-113208-5f47`（HEAD `7f6fd8c`）为准。探针未修改实现；`truss.workspace/workspace.json` 的临时副作用已恢复。

## 7. 验收收口与工作树状态

- 新增/修改文件：
  - `.codereview/2027-01-02/round.json`（`status=accepted`，base/head 为完整固定 SHA，10 条 findings `fixed`，`acceptance` 完整）；
  - `.codereview/2027-01-02/01-acceptance-1.md`（本文件）；
  - `.codereview/2027-01-02/README.md`（仅在文末追加“独立验收”小节，reviewer 原文未改）；
  - `.codereview/2027-01-02/RESULT.md`（顶部状态与“验证与验收”更新为最终，原正文保留）；
  - `.codereview/ledger.json`（round `2027-01-02` baseline/status/closed/legacy；CR-397～CR-406 的 `statusText`/`acceptanceText`/`acceptanceEvidence`/`evidence`；`project.stageNote`/`acceptanceBaseline`/`readmeStatus`/`checked`）；
  - 由 `cr_ledger.py render` 自动更新的 `.codereview/README.md`、`.codereview/STATUS.md`、根 `README.md`、`ROADMAP.md` 生成块（未手改生成块）；
  - 由 records `index-build` 自动重建的 `.codereview/README.md` `RECORDS:ROUND-INDEX` 行与 `ROADMAP.md` `truss-meta`/`RECORDS:ROADMAP-ROUNDS`（新增 accepted 轮所需；未手改生成块）。
- `cr_ledger.py render`（changed ...）与 `check` 最终结果见 §2.2/§3.3；工作树中未包含实现/配置/`.devnote` 改动，`git diff --check` 通过；未 commit/push/tag/round。
- `task-30`（独立 CR 评审与验收）在记录完成后标记 complete；最终 commit C、最终 default workflow 收口与 round finish 由 lead 执行。

## 二次验收（2027-01-02 追加）

- 触发：首轮验收记录的 CR-397 残余 P3（同名 hex 分支/tag 仍可被 `rev-parse` 按引用解析）已由 lead 修复并 amend：旧 `7f6fd8c` → 新 HEAD `b2fad2e398c9a74793ed7c34833275c6bbebd3d0`（父 `ff66288`，与旧提交相同；DCO 保留；仅改 `internal/services/processgate/gitbase.go` +5、`cr_regressions_test.go` +8）。完整记录见 [02-acceptance-2.md](02-acceptance-2.md)。
- 核对：`resolveFixedCommit` 要求解析出的完整 SHA 以输入 hex 为前缀，hex 同名分支/tag 被拒；`go test -count=1 -v ./internal/services/processgate -run TestCR397` 全套 PASS（12.219s，含新增 `hex-looking branch name` 子例）；`bin\truss.exe` 19:50:29 重建（SHA256 `BF28F625…`）、宿主 pid 44012 重启，内嵌新错误文案。
- default workflow：更新记录前 run `20270102-115134-e0d8` 前 9 节点 ok、`decision-gate` 按预期 `REV-002`（旧 headCommit `7f6fd8c` 非 amend 后 HEAD 祖先；`test` 144.6s 通过）；将 `round.json` headCommit 更新为 `b2fad2e…` 并更新 ledger/index-build/render 后，run **`20270102-115727-136a`** **15/15 全部 ok**，基线 `b2fad2e…`（`latestAcceptedCR=2027-01-02`），`triggered=false`，台账 `rounds=22/findings=398/fixed=345/p3_backlog=21/policy_blockers=0`。
- 二次验收结论：**通过**；CR-397 残余 P3 闭合，CR-397～CR-406 仍全部 `fixed`/验收通过；无新阻塞项。本文件首轮正文保留，本节仅追加。
