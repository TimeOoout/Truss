# 第二十一轮 CR 结果：0116 开发模式批次（CR-397～CR-406）

- 轮次：`2027-01-02`
- 评审基线：`f6e81ff`（tag `v2.7.12-alpha`，tag 未移动）；实现基线 `ff66288`；修复提交 `7f6fd8c83925750ebcb989bb3c6d670580203108`（`fix: harden development-mode gates and plugin scaffolding (CR-397..CR-406)`，父 `ff66288`，DCO 已签）
- 评审者：`cr-review-0116`（独立 reviewer，非实现者）；验收者：`cr-verify-0116`（独立 verifier，非实现者）
- 原始评审记录：[README.md](README.md)（append-only）；独立验收：[01-acceptance-1.md](01-acceptance-1.md)
- 状态：**验收通过（最终）**（2027-01-02）：CR-397～CR-406 已修并验收；`round.json` 为 `accepted`，ledger round `2027-01-02` 已 `closed=true`

## 结论摘要

P0 0；P1 1；P2 3；P3 6；全部在本轮修复，无未决 P0–P2，无进入 BACKLOG 的未修 P3。

| 编号 | 级别 | 摘要 | 处置 |
|---|---|---|---|
| CR-397 | P1 | accepted CR 的 `headCommit` 接受 `HEAD`/分支等符号引用，基线漂移，门禁被永久绕过 | 已修：CR `baseCommit`/`headCommit` 只接受 7–40 位 hex 固定哈希；两门禁共用严格校验 |
| CR-398 | P2 | 门禁 glob 与 arch-check/文档不一致（`?`、`//`、尾 `/`） | 已修：processgate 复用 `twc/project` 的 glob 语义 |
| CR-399 | P2 | governance 的 `forbidTrussRuntime` 在默认 workflow 不执行（GOV-002 失效） | 已修：governance 预设/初始化补 `mode-boundary`，`project mode` 只提示缺节点 |
| CR-400 | P2 | `plugin new -force` 缺 symlink/junction 防护，可越界写 | 已修：目标目录/祖先/目标文件逐级 Lstat，拒绝链接并预检全部文件 |
| CR-401 | P3 | decision-gate 不校验最新 accepted CR 有效性 | 已修：decision/review 共用 `validateLatestAcceptedCR` |
| CR-402 | P3 | 新增且直接已完成的里程碑不触发 milestone | 已修：基线不存在且当前已完成计入触发，并要求 devnote.milestones 覆盖 |
| CR-403 | P3 | explain 测试缺口、四个新发现无回归用例、plugin new 无测试骨架 | 已修：19 个规则 explain 表驱动测试；四组回归测试；生成 `test_plugin.py`（5 用例） |
| CR-404 | P3 | DOC-001 分组常量误报；SIZE-001 扫描 site 生成物 | 已修：组注释/共享注释可接受；跳过 site、`*.min.*`、`*.bundle.*` 与生成标记文件；warning 229→174 |
| CR-405 | P3 | 部分文件 `// truss:` 头陈旧；共享宿主早于 HEAD | 已修：更新头；最终验收前重建宿主并重跑 default workflow |
| CR-406 | P3 | 跨插件 import 检查、`decisionPaths`/`sensitivePaths` 覆盖不足 | 已修：Truss architecture.json 增补 gate 实现/projecttemplates/runbook 路径与 go.mod/go.sum；docs 说明跨插件 import 由 review/约定把关及自定义 importRules 方式 |

## 逐项修复要点

### CR-397（P1）符号引用 headCommit

- 问题：`resolveCommit` 对 CR 记录也接受 `HEAD`/分支/tag；`headCommit="HEAD"` 每次运行解析为当前 HEAD，`baseline..工作树` 永远为空，两道门禁可被永久绕过。
- 修复：`internal/services/processgate/gitbase.go` 新增 `fixedCommitHashRE` 与 `resolveFixedCommit`（先校验 `^[0-9a-fA-F]{7,40}$` 再 `rev-parse --verify <sha>^{commit}`）；`crrecords.go` 的 `validateAcceptedCR` 与 `gitbase.go` 的 `resolveBaseline` 对 CR `headCommit` 均走严格解析；`baselineRef` 仍允许 commit/tag/ref。
- 测试：`internal/services/processgate/cr_regressions_test.go` 覆盖 `HEAD`/分支/`HEAD~0`/`HEAD~1`/`refs/heads/...`/tag、短 SHA 通过、6/41 位与非 hex 拒绝、分支前进后基线不漂移。

### CR-398（P2）门禁 glob 漂移

- 问题：`?` 在 arch-check 与文档有效但 processgate 当字面量；`//`/尾 `/` 被 arch-check 清理但 processgate 拒绝。
- 修复：`internal/services/processgate/architecture.go` 的 `compileGlob`/`matches` 复用 `twc/project.ValidateArchPattern`/`MatchGlob`；支持 `?`（Unicode rune）、`**` 零段、清理 `//`/`.`/尾 `/`，仍拒绝绝对路径/盘符/`..`/NUL；sensitivePaths/decisionPaths/excludePaths 统一。
- 测试：`glob_test.go`、`architecture_test.go`、`cr_regressions_test.go`（`?` 命中/不命中、Unicode、`**` 零段、`//`/尾 `/` 清理、非法模式、三字段一致性）。

### CR-399（P2）governance GOV-002 未接线

- 问题：governance 新项目 default workflow 仅 `project-check`；配置 `governance.forbidTrussRuntime=true` 后 GOV-002 不运行。
- 修复：`internal/services/projecttemplates` 新增 `GovernanceDefaultWorkflowJSON`（`project-check` → `mode-boundary`），`DefaultWorkflowJSONForMode` 对 governance 返回它；`cmd/truss/project_mode.go` 将 `EnsureModeScaffold` 扩展到 governance，`project mode governance` 缺节点只提示不重写；docs/AGENTS governance overlay 同步。
- 测试：`projecttemplates_test.go` 与 `cmd/truss` 覆盖 governance 新项目 workflow 含 mode-boundary、配置 forbidTrussRuntime 后节点存在、init/外部模板补齐、project mode 提示且保留既有 workflow/architecture/embed。

### CR-400（P2）plugin new 链接越界写

- 问题：`plugin new -force` 用 `os.Stat`/`os.WriteFile` 跟随 junction/symlink，目标目录为 junction 时覆盖到链接目标。
- 修复：`cmd/truss/plugin_new.go` 在写入前检查目标目录及所有已存在祖先（拒绝链接/非目录），预检全部 4 个目标文件（已存在必须是普通文件），再通过 `safeWriteNewFile` 逐组件安全写入；`-force` 仅覆盖 `plugin.json`/`plugin.py`/`test_plugin.py`/`README.md`。
- 测试：`plugin_new_test.go` 覆盖目标目录 junction、祖先 junction、目录型目标文件、symlink 目标文件（Windows 无文件 symlink 权限时 skip），均不写到 victim/不部分写入。

### CR-401/402（P3）门禁一致性

- CR-401：新增共享 `validateLatestAcceptedCR`，decision-gate 与 review-gate 在选用最新 accepted CR 基线前都校验完整记录（acceptance/outcome/date/evidence、reviewer/verifier、固定 SHA/祖先、P0–P2 fixed）；无效 `REV-002`，不静默使用/回退。
- CR-402：`detectCompletedMilestones` 将“基线不存在、当前已完成”的新增里程碑计入（`From=""`），decision-gate 的 devnote.milestones 覆盖要求同步；仍受 `requireOnMilestone` 控制。
- 测试：`cr_regressions_test.go` 覆盖 acceptance=null/outcome 非 accepted/P1 未修/符号 head/base → decision-gate REV-002；新增已完成里程碑触发与 requireOnMilestone=false 关闭。

### CR-403/404（P3）测试与 warning 噪声

- explain：`cmd/truss/docs_test.go` 新增 `TestExplainDevelopmentModeRules`，19 个规则 ID（MODE/ARCH/SCHEMA/DOC/SIZE/DEC/REV/EMBED/GOV）全部 exit 0 且含“规则 <ID>”。
- 测试骨架：`truss plugin new` 生成 `test_plugin.py`（标准库 unittest + stub truss_sdk；echo 成功/缺失/空白/非字符串/非对象、manifest 一致性、main 注册），仓库测试中实际用 Python 运行（无解释器则 skip）。
- DOC-001：`godoc.go` 接受 GenDecl 组注释及组内共享注释，完全无注释仍报错。
- SIZE-001：`scan.go` 跳过 `site`；`size.go` 跳过 `*.min.*`、`*.bundle.*` 与带 `Code generated ... DO NOT EDIT.` 标记的文件；真实大源码 warning 保留。仓库当前 warning 从 229 降至 174，errors=0；`twc/project/architecture.go` 995 行等新增/既有大文件仍以 warning 记录，本批不拆分。

### CR-405/406（P3）卫生与 dogfooding

- 更新本次改动文件 `// truss:` 头为 `v2.7.12-alpha`；`docs/architecture.md` 依赖表同步（processgate 新增 `twc/project`）。
- 最终验收前用 HEAD 源码重建 `bin\truss.exe`、重启共享宿主并运行 default workflow；run id 见 [01-acceptance-1.md](01-acceptance-1.md)。
- Truss `truss.project/architecture.json`：`sensitivePaths` 增加 `go.mod`、`go.sum`；`decisionPaths` 增加 `internal/services/{archcheck,modecheck,plugincheck,processgate,projecttemplates}/**`、`internal/app/runhost_adapter.go`、`cmd/truss/project_mode.go`；AGENTS framework overlay 同步。
- 跨插件 import：docs/development-modes 明确通用预设只机器检查“插件/SDK 不得 import 宿主 internal”，跨插件 import 由契约测试与 CR/review 把关，需要机器门禁时在 `importRules` 配置具体 `from`/`forbid`（泛型预设无法枚举任意模块前缀）。

## 验证与验收

- 修复自检（各实现会话）：`go test -count=1 ./internal/services/processgate`（85.9% coverage）、`./internal/services/plugincheck ./cmd/truss`、`./internal/services/projecttemplates ./cmd/truss`、`./internal/support/repocheck` 均通过；gofmt/go vet 通过。
- 独立验收（`cr-verify-0116`，2027-01-02，完整记录见 [01-acceptance-1.md](01-acceptance-1.md)）：核对 `git show --stat 7f6fd8c` 与 `git diff f6e81ff..7f6fd8c`，逐条复核 CR-397～CR-406 实现、回归测试与 docs/devnote；`git diff --check` 干净，改动 Go 文件 `// truss:` 头均为 v2.7.12-alpha，根 AGENTS 托管块与模板一致。
- 定向验证（不手工重放整条编排）：`go test -count=1` 运行 `./internal/services/processgate -run 'TestCR397|TestCR398|TestCR401|TestCR402'`（9 用例，20.081s）、`./internal/services/plugincheck`（13 用例）、`./internal/services/projecttemplates`（6 用例）、`./cmd/truss`（14 用例，含 explain 19 规则、plugin new junction/符号链接拒绝、governance 初始化/提示）→ 全部通过。
- CLI 探针：`bin\truss.exe plugin new -force` 对 junction 目标/祖先均 exit 1 拒绝且不写 victim，正常骨架生成 4 文件并运行 `test_plugin.py`（5 用例 OK）；`new project --mode governance` 的 default workflow 含 `project-check` + `mode-boundary`，无配置时运行通过（run `20270102-113827-bc4d`），配置 `forbidTrussRuntime=true` + `host/main.go` import SDK 后运行在 `mode-boundary` 报 `GOV-002` 失败（run `20270102-113827-481c`）；`explain` 19 个 ID 均 exit 0；`plugin-check` 实测 0 error / 174 warning（DOC-001 159 / SIZE-001 15，229→174）。
- 台账与索引：更新前后 `cr_ledger.py render`/`check` 均 0 错误（`rounds=22, findings=398, fixed=345, p3_backlog=21, policy_blockers=0`）；CR 台账视图由 render 自动更新；新增 accepted 轮后另运行 records `index-build` 重建 `.codereview/README.md` 的 `RECORDS:ROUND-INDEX`、ROADMAP `truss-meta`（latestRound=`2027-01-02`、latestCommit=`7f6fd8c…`）与 `RECORDS:ROADMAP-ROUNDS`，`TestRepositoryRecordsValidate`/`TestRepositoryIndexesCurrent` 与 `index-check` 通过。
- 记录问题更正（非实现缺陷）：验收记录首轮运行 `20270102-114250-36c9` 在 `test` 节点失败，`TestRepositoryRecordsValidate` 报 `round 2027-01-02 finding CR-397 悬空 milestone 外键: v2-23～v2-27`、`TestRepositoryIndexesCurrent` 报 `.codereview/README.md`/`ROADMAP.md` 索引过期。原因为 verifier 在 `round.json` 可选 `milestone` 字段填入范围串（应为具体里程碑 ID 或省略），且新增 accepted 轮后尚未运行 records `index-build`；已移除 `milestone`（保留 `devnoteId=0116`）并重建索引，随后两项仓库记录测试与 `cr_ledger.py check` 通过，再重跑 default workflow（见下）。
- default workflow 实测（共享宿主 `127.0.0.1:7788`、pid 45608，`bin\truss.exe` 2027-01-02 19:28 由修复源码重建、v2.7.12-alpha）：
  - 验收前（HEAD `7f6fd8c`，尚无 accepted round.json）：run `20270102-113208-5f47`，前 11 节点 ok，`review-gate` 按预期 `REV-001`（基线 `f6e81ff` 来源 `baselineRef`；`decision-gate` 已计入 v2-23～v2-27 新增已完成里程碑并由 accepted 0116 覆盖）。
  - 验收后（accepted `round.json` + ledger/render 后）：run `20270102-114509-5a52`，**15 节点全部 ok**；`review-gate` 基线前移 `7f6fd8c`（`latestAcceptedCR=2027-01-02`）。
  - 记录 run id 后最终态确认：run `20270102-114642-e6a3`，**15 节点全部 ok**（期间仅回填 run id 文本与 render 视图，未改实现/配置/`.devnote`）。
- 验收结论：P0 0；P1×1、P2×3、P3×6 全部 `fixed` 并通过验收；无未决 P0–P2。非阻塞观察：CR-397 对“名称恰为 7–40 位 hex 的分支/tag 被 `rev-parse` 解析为引用”仍有 P3 残余边界（建议后续校验解析结果以原串为前缀）；`truss explain` 会额外列出文档中含该 ID 的 schema 表行（既有展示特性，正确规则仍输出）；`7f6fd8c` 另含 SCHEMA-001/002 口径对齐 + config 覆盖类型检查、工作台 `developmentMode`、插件工具调用预算 120s→600s 等额外修复（已核对，不阻塞）。
- 已知边界：`EMBED-003`/embed-smoke 依赖 0100 未启用；v1 import 边界仅覆盖 Go；`outputSchema` 当前与 `inputSchema` 同口径按 error 检查；plugin-check warning 174 条（0 error）非阻塞；Windows 文件 symlink 用例在无权限环境 skip。

## 二次验收（2027-01-02）

- 首轮验收记录中的 CR-397 残余 P3 已由 lead 修复并 amend 修复提交：`7f6fd8c` → **`b2fad2e398c9a74793ed7c34833275c6bbebd3d0`**（父 `ff66288`，DCO 保留；`git diff 7f6fd8c..b2fad2e` 仅 `processgate/gitbase.go` +5 与 `cr_regressions_test.go` +8）。`resolveFixedCommit` 增加“解析结果以输入 hex 为前缀”校验，拒绝 hex 同名分支/tag；`TestCR397SymbolicCommitHashesRejected` 新增 `hex-looking branch name` 子例。详见 [02-acceptance-2.md](02-acceptance-2.md)。
- 定向验证：`go test -count=1 -v ./internal/services/processgate -run TestCR397` → PASS（12.219s，7 个符号引用子例 + base/长度/短 SHA 不漂移/baselineRef 用例全过）。
- 宿主/二进制：`bin\truss.exe` 19:50:29 重建（SHA256 `BF28F62588E4EC18305AC1B80B2CC4C00FBA68A703C0AA2AC4D1B7DEB620A304`，内嵌新前缀错误文案），共享宿主 pid 44012 重启，`host: ok version: v2.7.12-alpha`。
- default workflow：更新记录前 run `20270102-115134-e0d8` 前 9 节点 ok、`decision-gate` 按预期 `REV-002`（旧 headCommit `7f6fd8c` 非 amend 后 HEAD 祖先；`test` 144.6s 再次印证 600s 工具预算必要性）；更新 `round.json` headCommit 为 `b2fad2e…`、更新 ledger/CR-397 evidence/verification、records `index-build`（ROADMAP latestCommit→`b2fad2e…`）与 `cr_ledger.py render/check` 后，run **`20270102-115727-136a`** **15 节点全部 ok**，两门禁基线 `b2fad2e…`（`latestAcceptedCR=2027-01-02`）、`triggered=false`。
- 二次验收结论：**通过**；CR-397 残余 P3 闭合，P0 0 / P1×1 / P2×3 / P3×6 全部 `fixed` 并验收通过，无新阻塞项。最终 commit C 与收口 default workflow 由 lead 执行。
