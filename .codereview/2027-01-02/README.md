# 0116 开发模式批次（v2-23～v2-27）独立 CR 评审记录

- 日期：2027-01-02
- 评审者：`cr-review-0116`（独立 CR reviewer，非实现者；不改实现、不写 `round.json`/`RESULT.md`/ledger）
- 评审版本：`v2.7.12-alpha`
- 评审基线：`f6e81ff91adcf37812d80b6be5c22fada12939d0`（tag `v2.7.12-alpha` 指向的提交；annotated tag 对象 `5a45ea05a23105af04919cce0886faa27c800dad` 未移动）
- 评审 HEAD：`ff66288694f384dea2472340116d6bbff7fcb037`（父 `e29d9b9ff637d437c6ac7f5cb31f306071bcaa82`，DCO `Signed-off-by: Hang Jiayu (TimeOoout) <TimeOoout@outlook.com>` 正确）
- diff 范围：`f6e81ff..ff66288`（76 个文件，+15898/−268；含 `e29d9b9` 的 0116 定稿与 `ff66288` 的实现）
- 设计规格：`.devnote/0116-development-modes.md`（accepted；重点 §1、§3、§4.1–§4.10、§五、§六、§七、§八）
- 本轮评审状态：**open / 待修复与验收**。本目录只含本 README（原始评审记录）；`round.json`/`RESULT.md`/ledger 由 verifier/lead 在修复与验收后补。

## 结论摘要

**P0 0；P1 1；P2 3；P3 6。**

| 编号（临时） | 级别 | 标题 | 结论 |
|---|---|---|---|
| CR-397 | P1 | accepted CR 的 `headCommit` 接受 `HEAD`/分支等符号引用，基线随引用漂移，两道门禁永久放行后续提交 | 必须修复（或明确收紧记录口径） |
| CR-398 | P2 | 门禁 glob 与 `arch-check`/文档语义不一致（`?` 被当字面量；`//`、尾 `/` 合法性相反） | 修复后验收 |
| CR-399 | P2 | governance 的 `governance.forbidTrussRuntime` 配置在默认 workflow 下不执行（GOV-002 失效） | 修复或明确补节点流程后验收 |
| CR-400 | P2 | `truss plugin new -force` 缺少 symlink/junction 防护，可写到目标目录之外 | 修复后验收 |
| CR-401 | P3 | `decision-gate` 不校验最新 accepted CR 记录有效性，无效 CR 仍前移其基线（`review-gate` 会兜底） | 记录/建议对齐 |
| CR-402 | P3 | 未评审窗口内“新增且直接已完成”的里程碑不触发 milestone 触发（本仓库 v2-23～v2-27 即未计入） | 规格口径边界，待 lead 决策 |
| CR-403 | P3 | 测试缺口：新规则 `truss explain` 无自动化测试；缺符号 `headCommit`、`?` glob、plugin symlink、governance GOV-002 默认执行回归用例；`plugin new` 未生成测试骨架（0116 承诺） | 后续补齐 |
| CR-404 | P3 | `plugin-check` warning 噪声：`DOC-001` 对分组常量误报、`SIZE-001` 扫描 `site/` 生成物（229 条 warning，非阻塞） | 可接受但建议收敛 |
| CR-405 | P3 | 卫生/验证证据：部分改动文件未更新 `// truss:` 头；共享宿主 `bin\truss.exe` 构建早于 HEAD 且缺最终 embedded 脚手架，default workflow 结果来自旧构建 | 验收前重建复跑 |
| CR-406 | P3 | 预设/dogfooding 覆盖建议：`importRules` 未覆盖跨插件直接 import；Truss 自身 `decisionPaths` 未含 gate 实现、`go.mod/go.sum` 不在敏感路径 | 改进建议，非阻塞 |

**验收建议：修复后验收**（CR-397 必须修；CR-398/399/400 建议本轮修复；P3 记录/backlog 或按 lead 决策）。若 lead/verifier 判定某条 P2 属于可接受设计边界，请在 CR 处置中写明理由，不要静默关闭。

> 说明：0116 的总体架构、模式声明/AGENTS 托管块、`architecture.json` 严格解析、`arch-check`、`plugin-check`、`embed.json` 校验、CLI 安全写入主路径、default workflow 集成与文档同步整体实现质量较高；本轮没有发现 P0，也未发现“缺验收/未修 P0–P2 的 CR 被 `review-gate` 放行”的普通路径（这些路径有测试且逻辑正确）。主要风险集中在 **CR 基线的 `headCommit` 取值校验**、**两套 glob 实现漂移**、**governance 检查接线** 与 **plugin 脚手架写入安全**。

## 评审方法

1. 读取设计规格 0116 全文，逐节对照实现与文档；读取 `f6e81ff..ff66288` 全量 diff 文件清单，重点精读：
   - `twc/project/{architecture.go,project.go,check.go}` 与 `architecture_test.go`、`architecture_integration_test.go`；
   - `internal/services/processgate/*`（git 基线、触发器、CR 记录、decision/review gate）及测试夹具与用例；
   - `internal/services/archcheck`、`plugincheck`、`modecheck` 全部实现与测试；
   - `internal/services/projecttemplates`、`cmd/truss/{project_mode,project_init,newproject,plugin_new,agents_assets,help}.go`；
   - `internal/app/runhost_adapter.go`、`truss.project/{project.json,architecture.json,workflows/default.json}`、`AGENTS.md`、`docs/development-modes.md`、`docs/twc-schemas.md`、`docs/cli.md`、`docs/quickstart.md`、`docs/project-templates.md`、`docs/architecture.md`、`docs/mcp.md`、`README.md`、`.devnote/0116` 实施记录、`ROADMAP.md`。
2. 以 default workflow 作为整体验证（不手工重放全部已编排检查）；对可疑点只跑小而精准的当前源码探针（临时 Go 模块/临时目录，评审结束已删除或位于仓库外）。
3. 运行 CLI 端到端 smoke（`quickstart`/`new project --mode`/`project init -mode`/`project mode`/`plugin new`/`plugin new -force`/`explain`）。
4. 核对仓库卫生（`git diff --check`、`git status`、tag、DCO、`// truss:` 文件头、工作树污染）。

## 实际运行的验证命令与结果摘要

### 仓库卫生

- `git diff --check f6e81ff..ff66288` → 无输出（exit 0）。
- `git status --porcelain` → 评审开始时干净；评审结束清理探针后仅本轮 `.codereview/2027-01-02/README.md` 为未跟踪记录（预期）。
- `git rev-parse v2.7.12-alpha` → `5a45ea05…`（tag 对象）；`git cat-file -p v2.7.12-alpha` → `object f6e81ff91adcf37812d80b6be5c22fada12939d0`、`tag v2.7.12-alpha`；**tag 未移动**。
- `git show --format=... ff66288` → 作者/提交者 `Hang Jiayu (TimeOoout) <TimeOoout@outlook.com>`，正文含 `Signed-off-by`，父提交 `e29d9b9`，符合 DCO 与实现基线约定。

### default workflow（共享宿主 `127.0.0.1:7788`，`-data .truss`）

- 命令：`bin\truss.exe run -workflow default -addr 127.0.0.1:7788 -data .truss .`
- 本次运行 `20270102-105359-131f` 结果：
  - `check`、`arch-check`、`plugin-check`、`test`、`vet`、`cross-build`、`doc-sync`、`records-validate`、`index-check`、`decision-gate`、`cr-ledger-check` 全部 **ok**；
  - `review-gate` **failed**：`REV-001`，“共 77 个文件 / 16166 行，排除 excludePaths 后 66 个文件 / 15185 行”，HEAD `ff66288`、基线 `f6e81ff`（来源 `baselineRef`）、最近 accepted CR `2026-12-31`（head `43afcb4`）→ 与 lead 所述设计预期一致，不是缺陷。
  - `decision-gate` 输出：`triggered=true`，`baseline=f6e81ff`（baselineRef），`latestAcceptedCR=2026-12-31/43afcb4`，`candidateDevnotes=[.devnote/0116-development-modes.md accepted]`，`modeChange=governance→framework`，`activeRoundId=20270102T100636-08dc8c5c`，`counts=77/16166`（`reviewFiles=66`、`reviewLines=15185`、`excludedFiles=11`）；`triggers` 为 `decisionPath×8 + developmentModeChanged×1`，`completedMilestones` 为空（**无 milestoneCompleted**，见 CR-402）。
  - `test` 节点运行的是当前工作树源码的 `go test ./...`（`cmd/truss`、`internal/services/{archcheck,modecheck,plugincheck,processgate,projecttemplates}`、`twc/project` 等全部 ok）；`vet`、`cross-build`（GOOS=linux）、`doc-sync`（repocheck）同样基于当前源码通过。
- **重要验证限制**：共享宿主使用的 `bin\truss.exe` 文件时间 `2027-01-02 18:40:17`，早于 HEAD 提交时间 `18:48:31`；该二进制缺少 HEAD 的最终 embedded 脚手架（见 CR-405）。因此上述 builtin 节点（check/arch-check/plugin-check/decision-gate/review-gate/records-validate/index-check/cr-ledger-check）来自旧构建，**不能单独作为 HEAD 宿主代码的最终验收证据**；本轮另用当前源码探针补齐（下）。

### 当前源码内置检查/门禁探针（仓库外临时 Go 模块，import 当前 HEAD 包）

直接调用当前 HEAD 源码的 `project.CheckProjectDir` / `archcheck.Check` / `plugincheck.Check` / `modecheck.Check` / `processgate.Builtins()`（对真实 Truss 仓库，`DataDir=<repo>/.truss`）：

- `project-check`：`ok=true`，0 violations（另 `go run ./cmd/truss project check .` 输出 `project check: OK（…，6 个文件）`）。
- `arch-check`：`ok=true`，`filesScanned=1407`，0 violations。
- `plugin-check`：`ok=true`，`errors=0`，`warnings=229`，`manifests=3`，`goFiles=280`，`sourceFiles=664`。
- `mode-boundary`：`mode=framework`，`status=skipped`，`skipped=true`。
- `decision-gate`：通过，`triggered=true`，`baseline=f6e81ff`（`baselineRef`）。
- `review-gate`：`REV-001`，`baseline=f6e81ff`，`triggered=true`（当时探针临时文件存在，`unreviewedFiles=79`、`reviewFiles=66`、`reviewLines=15185`；清理后与 default run 的 77/66 一致）。

### 针对可疑点的探针（当前源码；探针目录已清理）

- **探针 1（CR-397，P1）**：临时 git 仓库，framework 模式；根提交 `14227b4`；修改 `internal/a.go` 后提交 `h1=c0f4b5a`；写 `.codereview/2027-01-02/round.json`（`status=accepted`、`baseCommit=root`、`headCommit="HEAD"`、`acceptance`/`reviewer`/`verifier` 齐全）。结果：`archcheck ok`、`project check ok`；`decision-gate PASS triggered=false baseline=c0f4b5a source=latestAcceptedCR`；`review-gate PASS triggered=false baseline=c0f4b5a`。随后再提交敏感改动 `h2=d33fe0a`，重跑：`decision-gate PASS`、`review-gate PASS`，`baseline=d33fe0a`、`unreviewedFiles=0`。`git rev-parse --verify HEAD^{commit}` 返回 `c0f4b5a…`。
- **探针 2（CR-398，P2）**：`sensitivePaths`/`decisionPaths` 使用 `["truss.project/architecture.json","internal/?.go"]`；修改 `internal/a.go`。结果：`archcheck ok`、`project check ok`；`decision-gate PASS triggered=false`、`review-gate PASS triggered=false`（base 根提交 `44a4e2e`，`reviewFiles=1`、`reviewLines=2`）——`?` 在 arch-check/文档有效，但门禁未命中。
- **探针 3（CR-401，P3）**：`status=accepted` 但 `acceptance=null` 的 CR，`headCommit=h1=746e84e`，改动 `internal/a.go`；`decision-gate PASS triggered=false baseline=746e84e source=latestAcceptedCR`；`review-gate FAIL REV-002`（明确指出缺 acceptance/evidence）。即默认 workflow 仍会阻断，但 decision-gate 单独可被无效 CR 误导。
- **AGENTS 托管块探针（当前源码 `projecttemplates`）**：根 `AGENTS.md` 与 `ManagedAgentsBlock(ComposeAgents(base, framework, "truss"))` 的托管块内容一致（`UpsertAgentsBlock` 幂等返回 true，块外自定义内容保留）；块外 CRLF→LF 归一化；仅 begin、重复 begin、end 在 begin 前、标记夹在行内 4 类畸形均被拒绝且不改写；无标记文件在末尾追加并保留原文；`UpsertAgentsBlock` 对根文件二次执行幂等。
- **governance GOV-002 探针（CR-399，P2）**：`truss new project --mode governance <tmp>` 的 default workflow 仅有 `project-check` 节点；写入 `{"schemaVersion":"twc/v1","governance":{"forbidTrussRuntime":true}}` 与 `host/main.go`（`import _ "github.com/TimeOoout/truss/sdk"`）后：`project check` OK；`truss run -workflow default`（run `20270102-105822-50e9`）**通过**；手工给 workflow 增加 `mode-boundary` 节点后重跑（run `20270102-105822-2e96`）失败并报 `GOV-002 host/main.go: 第 3 行 …`。另验证 governance 的 `importRules` 由 `project-check` 以 `ARCH-001` 强制执行（`example.com/forbidden/**` 报错）——即只有 GOV-002 缺默认执行路径。
- **plugin new `-force` 链接探针（CR-400，P2）**：创建 victim 目录（`plugin.json` 内容 `VICTIM-ORIGINAL`、`keep.txt`），用 `cmd /c mklink /J` 建 junction `target -> victim`，执行 `truss.exe plugin new -force -name probe target`。结果：victim 的 `plugin.json` 被覆盖为生成的清单，`plugin.py`、`README.md` 写入 victim；`keep.txt` 保留。说明 `-force` 沿链接写到了目标目录之外。
- **CLI smoke（当前源码 `go run ./cmd/truss` 与 stale `bin\truss.exe` 对比）**：
  - 当前源码 `new project --mode embedded <tmp>` → 生成 `truss.project/embed.json`、default workflow 含 `mode-boundary`（`newproject_test` 覆盖）。
  - `bin\truss.exe`（18:40 构建）同命令 → **不生成 `embed.json`**，default workflow 只有 `project-check`；因此该二进制不能代表 HEAD 的 v2-27 收口。
  - `truss project mode framework <embedded 项目>` → 更新 project.json/AGENTS、写 architecture.json 预设，提示需补 `arch-check/decision-gate/review-gate`（不重写已有 workflow），`project check` 报 MODE-003；`project mode governance` 保留 architecture.json 并提示手工同步，`project check` OK（符合设计“只提示、不静默改 workflow”）。
  - `truss explain <ID>`：`MODE-001/002/003`、`ARCH-000/001/002`、`DEC-001/002`、`REV-001/002`、`SCHEMA-001/002`、`DOC-001`、`SIZE-001`、`EMBED-001/002/003`、`GOV-001/002` 共 19 个 ID 全部 exit 0 且输出“规则 <ID>”。
- **临时源码宿主复跑尝试（未完成）**：用当前源码构建临时 exe，起在 `127.0.0.1:7799` + 独立临时 dataDir，安装 dev-workflow/cr-ledger/site-workflow 后运行 default workflow；`check`/`arch-check`/`plugin-check` ok，`test` 节点因本机 Python 插件运行时调用超时（约 121s，`context deadline exceeded`）失败；该问题属于本机临时宿主环境（插件运行时未就绪），**不是** HEAD 代码缺陷，已停止并清理临时宿主/数据目录，未触碰共享宿主与仓库 `.truss`。因此 HEAD 的 builtin 节点已完成当前源码探针验证，但未完成“当前源码宿主 + 全节点”的第二次 default workflow 运行（见“未验证项”）。

## 检查清单（按规格逐项）

| 检查项 | 结果 |
|---|---|
| `developmentMode` 三值、`EffectiveDevelopmentMode()`、缺省 governance、MODE-001、旧项目兼容 | 通过（`project.go:35-60,119-134,303-310`；测试覆盖） |
| `quickstart/new project --mode`、`project init -mode`、`project mode` 写 mode/AGENTS/预设、`--agents` 原样复制、块外保留、畸形块拒绝、回滚安全 | 通过（`project_mode.go`、`projecttemplates.go`、`newproject.go`、`project_init.go`；探针/单测/CLI smoke） |
| AGENTS base+overlay 组合与托管块幂等、块外逐字节保留（除换行归一化） | 通过（`projecttemplates.go:202-324`；探针） |
| framework 预设 `architecture.json`（sourceRoots/layers/importRules/sensitivePaths/decisionPaths/guards） | 通过（`projecttemplates.go:65-110`；Truss 自身配置见下） |
| `architecture.json` v1 严格解析、未知字段拒绝、默认值、阈值正值、`truss.project/architecture.json` 自保护、MODE-002/003 | 通过（`twc/project/architecture.go`、测试 `TestCheckProjectDirFramework*`） |
| glob/Windows 路径/`?`/`**`/`..` 拒绝 | arch-check 通过；**与 processgate 不一致 → CR-398** |
| ARCH-001（Go import，跳过 `_test.go`，`from`/`forbid` 前缀或 glob）与 ARCH-002（layer 重叠/未归属） | 通过（`architecture.go:795-995`；测试） |
| `arch-check` builtin 输出/失败文本/规则 ID/修复建议 | 通过（`archcheck/builtins.go`；`explain`） |
| 基线算法：`baselineRef` 与最新 accepted CR 取较新、祖先校验、根提交、多根/无 git 失败、不清退 | 通过（`gitbase.go:270-420`；`baseline_test.go`）；**headCommit 符号引用问题 → CR-397** |
| 未评审改动：diff（含暂存/未暂存）+ 未跟踪（忽略项排除）、重命名旧/新、行数、二进制、excludePaths | 通过（`gitbase.go:430-712`；`gitbase_test.go`、`reviewgate_test.go`） |
| review-gate 触发：sensitivePaths、阈值（>10/>500 默认）、里程碑、模式变化；always 校验最新 accepted CR；REV-001/002 文本 | 通过（`reviewgate.go`、`triggers.go`；测试 + 探针）；**glob → CR-398，里程碑 → CR-402** |
| accepted CR 校验：status/acceptance/outcome/date/evidence/reviewer/verifier/base-head 祖先/head 祖先/P0–P2 fixed/roundId=目录 | 通过（`crrecords.go:166-255`）；**符号 headCommit → CR-397** |
| decision-gate：触发（decisionPaths/里程碑/模式）、active write round 关联/devnote 文件关联、accepted/meta/四节、里程碑覆盖、DEC-001/002 文本 | 通过（`decisiongate.go`、`triggers.go`；`decisiongate_test.go`）；**无效 accepted CR 基线 → CR-401** |
| plugin-check：扫描范围、SCHEMA-001/002、DOC-001、SIZE-001、第一方 manifest、BOM、跳过目录、warning-only 成功、pluginDirs 输入 | 通过（`plugincheck/*`；`plugincheck_test.go`、第一方 manifest 测试）；**warning 误报/噪声 → CR-404** |
| `truss plugin new`：manifest/schema/自检、名称清洗、publisher/version 校验、非空目录、`-force` 覆盖 3 文件保留其它、生成物合规 | 功能通过（`plugin_new.go`；`plugin_new_test.go`）；**路径安全 → CR-400，测试骨架 → CR-403** |
| mode-boundary：EMBED-001（含 `_test.go`，跳过隐藏/vendor/dist/truss.project/testdata）、EMBED-002 严格 v1（含 null/未知字段/类型/port 范围/lifecycle）、GOV-001/002、framework skip、MODE-001/P-000 上下文 | 通过（`modecheck/*`；`embedded_test.go`/`governance_test.go`）；**GOV-002 默认接线 → CR-399** |
| `project mode` 幂等与提示、embedded/framework 预设一致性、project init 保留模板节点 | 通过（`project_mode_test.go`、`project_init_test.go`、`projecttemplates_test.go`） |
| Truss dogfooding：`developmentMode=framework`、AGENTS 托管块、architecture.json、default workflow 节点顺序与依赖、`cr-ledger-check` 保留 | 通过（`truss.project/*`、`AGENTS.md`；default workflow 11 节点 ok） |
| 文档/规则表/版本头/explain/ROADMAP/devnote 记录 | 基本一致（`docs/twc-schemas.md` 规则表、`development-modes.md`、`cli.md`、`quickstart.md`、`project-templates.md`、`README.md`、`mcp.md`、`architecture.md`）；**部分 `// truss:` 头/文档小差异、`plugin new` 测试承诺 → CR-403/CR-405** |
| 测试充分性（正/负路径、边界、集成、失败语义、无假阳性） | 覆盖广（`processgate`/`twc/project`/`modecheck`/`plugincheck`/`cmd/truss` 大量临时 git/临时目录集成测试）；**四个新发现均无回归用例 → CR-403** |

## 逐项发现

### CR-397（P1）accepted CR 的 `headCommit` 接受符号引用/分支名，基线随引用漂移，双门禁永久放行后续提交

- **位置**：
  - `internal/services/processgate/gitbase.go:170-187`（`resolveCommit` 接受任意 `git rev-parse --verify <spec>^{commit}` 可解析的 rev，包括 `HEAD`、分支、tag、`HEAD~1`）；
  - `internal/services/processgate/gitbase.go:319-355`（最新 accepted CR 的 `headCommit` 走 `resolveCommit`）；
  - `internal/services/processgate/crrecords.go:200-244`（`validateAcceptedCR` 只要求 `headCommit` 可解析且为 HEAD 祖先）；
  - `docs/development-modes.md:132`、`.devnote/0116:488`（规格写“能在 git 中解析且为祖先”）。
- **证据/复现**（当前 HEAD 源码探针，临时 git 仓库，已清理）：
  - `architecture.json`：`mode=framework`，`sensitivePaths`/`decisionPaths` 含 `internal/**`，`guards` 默认阈值；
  - 基线根提交 `14227b4`；提交敏感改动 `internal/a.go` 得 `h1=c0f4b5a`；
  - 写 `.codereview/2027-01-02/round.json`：`status=accepted`、`baseCommit=14227b4`、`headCommit="HEAD"`、`acceptance.outcome=accepted`、`date/evidence`、`reviewer/verifier` 非空、`findings=[]`；
  - 调用当前源码 `processgate` builtin：`decision-gate PASS`、`review-gate PASS`，`baseline=c0f4b5a`（`source=latestAcceptedCR`）、`triggered=false`；
  - 再提交一个敏感改动 `h2=d33fe0a`，重跑：两个 gate 仍 **PASS**，`baseline=d33fe0a`、`unreviewedFiles=0`。
  - 机制：`resolveCommit("HEAD")` 每次运行都返回“当时的 HEAD”，而 `validateAcceptedCR` 也把 `HEAD` 解析为当前 HEAD（是自身祖先）而放行；于是基线永远等于当前 HEAD，已提交的未评审改动从 `baseline..工作树` 中消失。
- **影响**：一份写成 `"headCommit": "HEAD"`（或分支名，如 `"main"`，后续分支前进）的 accepted CR 会静默把两道门禁变成 no-op；即使该记录来自真实评审，也会让评审后新提交的敏感改动绕过独立 CR 与 devnote 要求。这是门禁核心语义（“未评审改动 = 固定基线..工作树”）的失效。
- **说明**：0116 §4.8 的字面是“`headCommit` 能在 git 中解析”，实现按字面通过；但规格同时要求“`headCommit` 是当前 HEAD 祖先”“CR 验收后其 headCommit 成为新基线”“基线前移”，语义上 `headCommit` 必须是评审通过的**固定提交**，而非会移动的符号引用。建议按 P1 修复；若 lead 认为应维持字面口径，至少应在规格/文档中明确“符号引用会使基线随分支移动”，并在 review-gate 报 `REV-002` 或给出 warning。
- **建议修复**：
  1. 在 `validateAcceptedCR` 与 `resolveBaseline` 中要求 `headCommit`/`baseCommit` 为 commit hash（允许 7–40 位十六进制短 SHA，与现有测试“短 SHA 可接受”一致），用 `^[0-9a-fA-F]{7,40}$` 校验后再 `rev-parse --verify <sha>^{commit}`；拒绝 `HEAD`、分支、tag、`~`/`^` 表达式，报 `REV-002` 并提示填实际评审通过的 SHA。
  2. 或至少对 `headCommit` 采用上述严格校验，`guards.review.baselineRef` 仍允许 tag/commit（规格明确 baselineRef 可写 tag）。
  3. 增加回归测试：`headCommit="HEAD"`/分支名/`HEAD~0` 均 `REV-002`；短 SHA 仍通过；分支前进后基线不移动。
- **反例覆盖确认**：普通缺陷路径（缺 acceptance、outcome≠accepted、缺 date/evidence、缺 reviewer/verifier、P0–P2 非 fixed、base/head 不可解析或非祖先、roundId≠目录、缺 disposition/evidence）已有测试并实测正确（`TestReviewGateCRValidationREV002` 等），不在本 finding 范围。

### CR-398（P2）门禁 glob 与 `arch-check`/文档语义不一致：`?` 被当字面量；`//`、尾 `/` 合法性相反

- **位置**：
  - `internal/services/processgate/architecture.go:238-266`（`matchGlobSegment` 只处理 `*`，`?` 按普通字符比较）；
  - `internal/services/processgate/architecture.go:175-205`（`compileGlob` 拒绝空路径段 `//`、结尾 `/`）；
  - 对照：`twc/project/architecture.go:323-333`、`399-425`（支持 `?`，`**` 任意深度，`*` 单段）；`:265-294`（`normalizeArchPattern` 清理空段与 `.` 段，因此 `docs//a`、`docs/` 被接受并归一化）；
  - 对照：`internal/services/modecheck/scan.go:400-427`（同样支持 `?`）；
  - 文档：`docs/twc-schemas.md:126` 明确写“`?` 单字符”；`docs/development-modes.md:89` 只写 `*`/`**`（两文档本身不一致）。
- **证据/复现**（探针 2）：
  - `truss.project/architecture.json`：`sensitivePaths=["truss.project/architecture.json","internal/?.go"]`，`decisionPaths` 同；
  - 基线提交 `44a4e2e` 后修改 `internal/a.go`；
  - `arch-check` OK（`?` 被接受为合法模式）、`project check` OK；
  - `decision-gate PASS triggered=false`、`review-gate PASS triggered=false`（`baseline=44a4e2e`，`reviewFiles=1`、`reviewLines=2`）。
  - 预期：`internal/?.go` 命中 `internal/a.go`，应触发 `sensitivePath`/`decisionPath` 的 REV/DEC 条件。实际两门禁均视为未触发 → 敏感/决策路径可被带 `?` 的模式静默漏掉。
  - 反向不一致：`sensitivePaths`/`decisionPaths`/`excludePaths` 写 `docs//a` 或 `docs/` 时 `arch-check`/`project check` 接受（归一化），但 `decision-gate`/`review-gate` 的 `loadGateConfig` 返回 `REV-002`（`compileGlob` 报空路径段），形成“project check 通过、default workflow 在门禁处配置错误”的割裂。
- **影响**：`?` 是 `docs/twc-schemas.md` 承诺、`arch-check`/`modecheck` 实现的 glob 语义；门禁侧未实现，用户按文档配置敏感/决策路径时可漏检。`//`/尾 `/` 则是体验/一致性问题（不会放行，但会在门禁处以 REV-002 失败）。
- **建议**：
  - 首选统一 glob 实现：让 `processgate` 复用（或复制并测试）`twc/project` 的 `MatchGlob`/`normalizeArchPattern` 语义（支持 `?`、清理空段/`.`、拒绝绝对路径/盘符/`..`）；这样 `excludePaths` 的 `?`/`//` 也一致。
  - 若决定不支持 `?`：同步从 `docs/twc-schemas.md` 删除、让 `arch-check` 报 `ARCH-000`、更新 `docs/development-modes.md` 与测试，不能一边接受一边不执行。
  - 增加测试：`?` 命中/不命中、`**` 零段、`//`/尾 `/` 在 `arch-check` 与 `processgate` 下的相同结果（或统一报错）。
- **备注**：`**`、`*`、Windows `\`、`./`、`..` 拒绝等两者一致部分已由 `glob_test.go`、`architecture_test.go` 覆盖。

### CR-399（P2）governance 的 `governance.forbidTrussRuntime` 在默认 workflow 下不执行（GOV-002 配置失效）

- **位置**：
  - `internal/services/modecheck/governance.go:104-143`、`:204-229`（GOV-002 只在 `mode-boundary` 中执行）；
  - `internal/services/projecttemplates/projecttemplates.go:23-30`（`DefaultWorkflowJSON` 仅 `project-check`）、`:153-164`（`DefaultWorkflowJSONForMode` 对 governance 返回最小 workflow）；
  - `cmd/truss/project_mode.go:194-207`（仅 framework/embedded 处理 workflow）、`:351-357`（`modeWorkflowBuiltins` 对 governance 返回 framework 列表但不会在 governance 调用）、`:450-455`（后续提示只提 framework/embedded）；
  - `docs/development-modes.md:94`、`:161`（文档说可在 architecture.json 配置 `forbidTrussRuntime` 用于 GOV-002；§6 只说 mode-boundary 执行 GOVERN 边界检查，未说需把节点加入 workflow）；`docs/twc-schemas.md:214`。
- **证据/复现**（已运行）：
  1. `truss new project --mode governance <tmp>` → `truss.project/workflows/default.json` 的 nodes 仅 `project-check:project-check`。
  2. 写 `truss.project/architecture.json`：`{"schemaVersion":"twc/v1","governance":{"forbidTrussRuntime":true}}`；写 `host/main.go`：`import _ "github.com/TimeOoout/truss/sdk"`。
  3. `truss project check <tmp>` → `project check: OK（…，3 个文件）`。
  4. `truss run -workflow default ... <tmp>`（run `20270102-105822-50e9`）→ **成功**（仅 `project-check`）。
  5. 手工给 default.json 加 `{"id":"mode-boundary","builtin":"mode-boundary","after":["project-check"]}` 后重跑（run `20270102-105822-2e96`）→ 失败：`GOV-002 host/main.go: 第 3 行 import "github.com/TimeOoout/truss/sdk" …`。
  6. 对照：governance 的 `importRules` 由 `project-check` 以 `ARCH-001` 强制（`example.com/forbidden/**` 报错），所以不是所有自定义规则都失效，而是 **GOV-002 单独缺默认执行路径**。
- **影响**：governance 用户在 architecture.json 按文档开启 `forbidTrussRuntime` 后运行 default workflow 得到“通过”，误以为边界已守住；生产代码引入 Truss SDK/运行时不会被阻断。设计 §五“如配置了 GOV-002 或对应 forbid 规则则强制检查”未兑现。实现记录称“governance 保持最小 default workflow（mode-boundary 可显式加入）”，但用户文档、`project mode`/`new project` 提示均未告知必须加节点。
- **建议**（任选其一并补测试/文档）：
  1. 把 `mode-boundary` 加入 governance 新项目预设的 default workflow（无配置时它直接通过，成本低）；或
  2. 在 `project-check` builtin（或 governance 分支的 CheckProjectDir）里当 architecture 存在 `governance.forbidTrussRuntime=true` 或自定义 `importRules` 时执行 modecheck；或
  3. 至少在 `project check` 中提示“已开启 governance.forbidTrussRuntime，但 default workflow 缺 mode-boundary 节点（GOV-002 不会运行）”，并在 `truss project mode`/`new project` 输出与 `docs/development-modes.md` 写明需手工加节点；同时保留手动添加节点的方式。
  - 增加测试：governance 项目仅配置 `forbidTrussRuntime` + 默认 workflow 时，default workflow 必须失败（GOV-002）；当前 `TestGovernanceForbidTrussRuntime` 只直接调用 `modecheck.Check`，未覆盖默认 workflow 接线。

### CR-400（P2）`truss plugin new -force` 缺少 symlink/junction 防护，可写到目标目录之外

- **位置**：
  - `cmd/truss/plugin_new.go:166-193`（`generatePluginSkeleton` 直接 `os.WriteFile(filepath.Join(opts.Dir, f.name))`，无逐组件 Lstat/链接检查）；
  - `cmd/truss/plugin_new.go:197-219`（`preparePluginNewTarget` 用 `os.Stat` 跟随链接；`-force` 时允许非空目录）；
  - 对照现有安全策略：`cmd/truss/newproject.go:127-164`（`safeWriteNewFile` 逐组件 Lstat，拒绝 symlink/junction 与非普通文件）、`:166-238`（`safeWriteExistingTree`/`safeReadExistingFile`/`safeRemoveIfSafe`）；`cmd/truss/project_mode.go:215-248`（项目模式写入走该策略）。
- **证据/复现**（已运行，Windows junction）：
  1. 建 `victim/`：`plugin.json` 内容 `VICTIM-ORIGINAL`，`keep.txt`；
  2. `cmd /c mklink /J target victim`；
  3. `truss.exe plugin new -force -name probe target`；
  4. 结果：输出“已生成 Python 插件骨架 …/target”；`victim/plugin.json` 内容变为生成清单（`"name": "probe"`），`victim/plugin.py`、`victim/README.md` 被新建，`victim/keep.txt` 保留。即 `-force` 沿 junction 写到目标目录之外。
  - 同理，若目标目录内已有 `plugin.json`/`plugin.py`/`README.md` 是指向目录外文件的符号链接，`os.WriteFile` 会跟随链接覆盖目标文件（Windows 创建文件符号链接需权限/开发者模式；junction 已实证）。
- **影响**：在不受信任的仓库/工作区中执行 `plugin new -force` 可被诱导覆盖工作区外文件（数据丢失/越界写），与同批次 `project mode`/`new project` 的 CR-242/CR-284 安全写入策略不一致。
- **建议**：
  - 复用 `safeWriteExistingTree`/`safeWriteNewFile` 写三个生成文件（或抽取共用安全写入 helper），对目标根与每个路径组件做 Lstat，拒绝 `isLinkLike`/非普通文件；对已存在目标文件同样拒绝链接。
  - 保持 `-force` 语义（只覆盖 `plugin.json`/`plugin.py`/`README.md`，保留其它文件），但任何链接组件直接失败并给出明确错误。
  - 增加回归测试：目标目录为 symlink/junction；目标文件为 symlink；无 `-force` 非空拒绝；`-force` 正常目录保留其它文件（现有用例保留）。
- **备注**：`plugin new` 的其他路径/参数校验（名称清洗、publisher 防 `..`、version 解析、非空目录保护、生成物 manifest 自检）实现正确。

### CR-401（P3）`decision-gate` 不校验最新 accepted CR 记录有效性，无效 CR 仍前移其基线

- **位置**：`internal/services/processgate/decisiongate.go:259-289`（`resolveBaseline` 后直接使用基线，未调用 `validateAcceptedCR`）；`internal/services/processgate/gitbase.go:283-355`；`crrecords.go:126-138`（`latestAcceptedCR` 仅按 `status=="accepted"` 选择）；对照 `internal/services/processgate/reviewgate.go:66-82`（review-gate 始终校验最新 accepted CR，返回 `REV-002`）。
- **证据/复现**（探针 3）：`status=accepted`、`acceptance=null` 的 CR，`headCommit=h1=746e84e`，改动 `internal/a.go`；`decision-gate PASS triggered=false baseline=746e84e source=latestAcceptedCR`；`review-gate FAIL REV-002`（指出缺 acceptance/evidence）。默认 framework workflow 同时包含 review-gate，所以整体仍被阻断（这一点是正确的）；但若项目 workflow 只跑 decision-gate（或 governance opt-in 只加 decision-gate），无效 CR 会掩盖决策触发。
- **建议**：在 `resolveBaseline` 中（或在 decision-gate 基线选择前）对 `latestAcceptedCR` 做与 review-gate 相同的有效性校验，无效则 `REV-002` 或忽略该记录；两门禁共享同一基线口径。增加“decision-gate + 无效 accepted CR”测试（本仓库现有 `TestDecisionGateBaselineAdvancesWithAcceptedCR` 只覆盖有效 CR）。
- **级别说明**：非 P2，因为默认 framework workflow 的 review-gate 会兜底阻断；属一致性与纵深防御改进。

### CR-402（P3）未评审窗口内“新增且直接已完成”的里程碑不触发 milestone 条件（本仓库 v2-23～v2-27 即未触发）

- **位置**：`internal/services/processgate/triggers.go:184-196`（`baseStatus, existed := baseStatuses[id]; if !existed || isMilestoneCompleted(baseStatus) { continue }`）。
- **证据**：
  - 基线 `f6e81ff` 的 `ROADMAP.md` **没有** v2-23～v2-27 行（只有 v2-15～v2-22）；`e29d9b9` 新增 v2-23～v2-27 且状态“未开始”；`ff66288` 将其改为“已完成”。
  - 本轮 default workflow run `20270102-105359-131f` 的 `decision-gate` 输出 `triggers` 只有 `decisionPath`（8 项）与 `developmentModeChanged`，**无 `milestoneCompleted`**；`completedMilestones` 为空。当前源码触发逻辑见 `triggers.go:184-196`：`!existed` 时 `continue`；基线 `f6e81ff` 的 ROADMAP 无 v2-23～v2-27 行，因此按当前实现不会产生 milestone 触发（当前源码探针未单独打印 triggers，依据代码与既有 run 输出）。
  - 规格 §4.7 字面：“有里程碑状态从非‘已完成’变为‘已完成’” → 基线不存在该里程碑，不属于“从非已完成变为已完成”，实现按字面正确；但 §4.8/§八“完成里程碑”及 CR 门禁意图（里程碑完成需 devnote/CR 覆盖）在“新增里程碑并直接置为已完成”时失效。
- **建议/决策**：由 lead/verifier 明确口径：
  - 若“新增且已完成”应视为完成里程碑：把 `!existed && completed` 也纳入触发，并要求候选 devnote 的 `milestones` 覆盖；同步 `docs/development-modes.md` 与测试（现有 `decisiongate_test.go`/`reviewgate_test.go` 只测“既有行由未完成→已完成”）。
  - 若维持现状：在规格/文档中明确“仅对基线与工作树中都存在且状态变化的里程碑触发；新增行不计”，避免“完成里程碑未触发”的误解。
- **为何非 P2**：本轮 Truss 的改动同时触及 sensitivePaths、decisionPaths 与模式变化，CR 仍已被 REV-001 强制；且 0116 devnote 已覆盖 v2-23～v2-27。属规格口径边界/覆盖改进。

### CR-403（P3）测试缺口：新规则 `explain` 无自动化测试；四个新发现的路径无回归用例；`plugin new` 未生成测试骨架

- **位置/证据**：
  - 0116 §六（`.devnote/0116:598`）：规则表更新后 `truss explain` 测试必须覆盖 `MODE-001`、`ARCH-001`、`DEC-001`、`REV-001` 等新增 ID；实际 `cmd/truss/docs_test.go` 只测 `P-026`、`NOT-A-RULE` 与 `docs` topic，未覆盖任何新规则 ID（`grep` 测试无 MODE-/ARCH-/DEC-/REV-/EMBED-/GOV- explain 断言）。功能实测 19 个新 ID 均 exit 0（当前 schema 文档解析正确），属测试缺口而非功能缺失。
  - 0116 §4.3/§4.6（`.devnote/0116:376`、`:426`）承诺 `truss plugin new` 生成的骨架“自带测试”；实现只生成 `plugin.json`/`plugin.py`/`README.md`（`plugin_new.go:178-184`），`docs/development-modes.md:155` 也只列这 3 个文件；`.devnote/0116` 实施记录已写“暂未生成自动测试骨架（列入后续补齐）”。属已知设计承诺未兑现，非阻塞。
  - 本次四个新发现均无回归用例：符号 `headCommit`（`reviewgate_test.go`/`baseline_test.go` 只测短 SHA/无效 SHA/非祖先）、`?` glob（`glob_test.go` 无 `?`）、`plugin new` 链接（`plugin_new_test.go` 无 symlink/junction）、governance GOV-002 默认 workflow 执行（`modecheck` 测试只直调 `Check`）。修复时应一并补测。
- **建议**：补 `TestExplainDevelopmentModeRules`（表驱动 19 个 ID）、`plugin new` 生成物最小测试（成功/参数错误/权限或输入失败至少各一）、以及上述修复的回归测试；`plugin new` 测试骨架可作为后续小里程碑或在 `docs/development-modes.md`/CR 中明确降级承诺（当前仅实施记录提及）。

### CR-404（P3）`plugin-check` warning 噪声：`DOC-001` 分组常量误报、`SIZE-001` 扫描 `site/` 生成物

- **位置/证据**（当前源码探针对真实仓库：`warnings=229`，`errors=0`）：
  - `internal/services/plugincheck/godoc.go:138-148`（`docForSpec` 对 `len(specs)>1` 的分组声明要求每个 spec 自带 doc，忽略 `GenDecl.Doc`）；实际误报例：`twc/project/architecture.go:40`（`DefaultReviewMaxFiles`/`DefaultReviewMaxChangedLines` 有组级 doc，`go doc` 可见，却报 `DefaultReviewMaxChangedLines` 缺注释）、`twc/project/project.go:36-38`（`DevelopmentModeFramework/Embedded/Governance` 组级 doc）。与 `golint` 对组注释的宽松口径不同。
  - `internal/services/plugincheck/scan.go:21-30`（`skipDir` 未跳过 `site`）、`size.go:4` 注释称“生成物/文档/静态站点资源不在源码扩展名范围内”，但 `site/assets/javascripts/bundle.a5f9d56c.min.js`、`lunr/wordcut.js`、`workers/search.a7633da7.min.js` 等被报 `SIZE-001`（其中 `wordcut.js` 6708 行/661.6KB）。同时 `twc/project/architecture.go`（995 行/38.2KB，本次新增）与若干测试文件也超线（已知；新增大文件应拆分或在 devnote/CR 说明理由）。
  - `plugincheck` 还扫描 `site/` 下其他 JS 与 `truss-plugins/timeooout-site-workflow/build_site.py`（1233 行）；`dist/`、`vendor/` 等已跳过。
- **影响/边界**：全部为 warning，不阻断；0116 已明确“先提示、补齐后再收紧”。但 229 条里含误报/生成物噪声，会稀释真正需要修的信号。已知限制（200+ warning）可接受，但建议收敛。
- **建议**：`DOC-001` 对单组常量接受 `GenDecl.Doc`（至少当组注释以任一导出名开头时），或明确在规则文档写“分组常量需逐项注释”；`SIZE-001` 跳过 `site/`、`*.min.js` 或明确的生成目录；对本次新增的 `twc/project/architecture.go`（995 行/38KB）与超线测试文件评估拆分或记录理由（当前实施记录未单列 SIZE 理由）。

### CR-405（P3）卫生与验证证据：部分改动文件未更新 `// truss:` 头；共享宿主构建早于 HEAD 且缺最终 embedded 脚手架

- **位置/证据**：
  - `// truss:` 头仍是旧版本（虽满足 repocheck“存在且格式正确”）：`internal/services/projecttemplates/projecttemplates.go`（v2.7.9-alpha）、`template.go`（v2.7.9-alpha）、`cmd/truss/project_init.go`（v2.1.1-alpha）、`cmd/truss/newproject.go`（v2.7.11-alpha）、`cmd/truss/help.go`（v2.7.11-alpha）、`cmd/truss/project.go`（v2.7.5-alpha）、`internal/app/runhost_adapter.go`（v2.5.8-alpha）、`twc/project/project.go`（v2.7.10-alpha）、`cmd/truss/project_mode.go`（v2.7.12-alpha，OK）等；同批次部分文件（`plugin.go`、`devbuiltins/builtins.go`、`contractdocs.go`、`twc/project/check.go`）已更新。`repocheck` 只校验头存在，不校验是否随最新改动更新；属一致性/卫生 nit。
  - **验证宿主过期**：`bin\truss.exe` 文件时间 `2027-01-02 18:40:17`，HEAD `ff66288` 提交时间 `2027-01-02 18:48:31`。实测 stale `bin\truss.exe new project --mode embedded`：不生成 `truss.project/embed.json`，default workflow 仅 `project-check`；当前源码 `go run ./cmd/truss new project --mode embedded`：生成 `embed.json`，default workflow 含 `project-check` + `mode-boundary`（与 HEAD 一致）。因此共享宿主上的 default workflow（11 节点 ok + REV-001）是 18:40 构建上的结果，不能证明 HEAD 的 `modecheck`/embedded 等最终宿主代码；`bin/` 在 `.gitignore:2`（不入库），不影响提交物，但影响验收证据。
  - 评审开始时工作区干净、`git diff --check` 通过、tag 未动、DCO 正确，无临时/无关文件进入提交。
- **建议**：
  - 收口前用当前 HEAD 重新构建 `bin\truss.exe`（或验收脚本指定 exe 路径/哈希），重启宿主后重跑一次 default workflow，记录 run id 与 HEAD 对应关系；`docs/development-modes.md` 的“最后核对”可附验证 run id。
  - 可选：把已改动但功能上有变化的文件 `// truss:` 头统一到 `v2.7.12-alpha`（至少 `projecttemplates.go`、`template.go`、`project_init.go`、`newproject.go`、`help.go`、`runhost_adapter.go`、`twc/project/project.go`）；若项目约定并非“改则升头”，在 CONTRIBUTING/repocheck 注释说明以消除歧义。
  - 对超线新文件（`twc/project/architecture.go` 995 行、`architecture_test.go`、`architecture_integration_test.go`、`reviewgate_test.go`）在 devnote/CR 记录保留理由或拆分。

### CR-406（P3）预设与 dogfooding 覆盖建议（改进/边界，非阻塞）

- **观察**：
  1. **跨插件 import 未由预设规则覆盖**：`cmd/truss/assets/agents/framework.md:8` 与 `AGENTS.md` 要求“插件之间不直接 import，需要协作时走 `sdk.Call`”；`internal/services/projecttemplates/projecttemplates.go:74-80` 的 `FrameworkArchitectureJSON.importRules` 只禁止 `from: ["plugins/**","sdk/**"]` → `forbid: ["github.com/TimeOoout/truss/internal/**"]`。跨插件直接 import（如 `plugins/b` import `plugins/a`）不会被 `ARCH-001` 捕获。0116 §4.2 写“插件之间直接 import 宿主内部/跨插件实现也由规则表达；需要默认禁止跨插件 import 时，在 framework 预设的 importRules 中提供对应条目”，§八验收提及“跨插件直接 import … arch-check 失败”。当前预设未提供该规则，属“按需提供”的口径余地，但 AGENTS 承诺与验收文字会让人期待它被检查。
     - 建议：在预设/文档中二选一：增加跨插件规则（如 `from: ["plugins/a/**"] forbid: ["github.com/…/plugins/b/**"]` 的生成示例或通用规则）或在 `docs/development-modes.md` 明确“跨插件 import 由 review 发现、不默认机器检查”，并同步 AGENTS 措辞。
  2. **Truss 自身 `decisionPaths` 未覆盖 gate 实现**：`truss.project/architecture.json:45-53` 覆盖 arch/workflows/sdk/internal/contract/twc/`cmd/truss/hook*.go`/`internal/adapters/httpapi/local_auth*.go`；`internal/services/processgate/**`、`internal/app/runhost_adapter.go`、`cmd/truss/project_mode.go` 等 0116 门禁核心实现只在 `sensitivePaths`（→ CR），不在 `decisionPaths`（→ devnote）。更改门禁语义理应留下决策记录；建议将这些路径纳入 `decisionPaths`（改动本身会走 DEC/REV 门禁）。
  3. **Truss 自身 `sensitivePaths` 未含 `go.mod`/`go.sum`**：新增/调整依赖只改这两个文件（文件数/行数通常低于阈值，且不命中其它敏感路径）时可绕过 `review-gate`；建议纳入 `sensitivePaths`（必要时含 `Makefile`、其他 `scripts/**`）。`docs/`、`ROADMAP.md` 等按设计排除于阈值统计，属可接受边界。
  4. **dogfooding 有效性总体判断**：Truss 的 `architecture.json` 已覆盖 `AGENTS.md`、`cmd/truss/**`、`internal/**`、`twc/**`、`sdk/**`、`truss-plugins/**`、`truss.project/{architecture.json,project.json,workflows/**}`、`.github/workflows/**`、`scripts/release.ps1`；default workflow 保留 `project-check`、`arch-check`、`plugin-check`、`test`、`vet`、`cross-build`、`doc-sync`、`records-validate`、`index-check`、`decision-gate`、`cr-ledger-check`、`review-gate`、`cr`、`cr-fix`、`consolidate`，顺序合理；`MODE-003` 可阻止删除 3 个必需 builtin；`architecture.json` 自身在 `sensitivePaths`/`decisionPaths` 中，调参必触发门禁。整体构成有效门禁；上述 2/3 是加固建议。

## 已知限制评估（逐条回应 lead 列出的限制）

1. **`truss plugin new` 暂未生成自动测试骨架**：与 0116 §4.3/§4.6 的承诺不一致（§4.3 明确“生成的骨架自带测试”），但用户文档 `docs/development-modes.md:155` 只承诺 `plugin.json`/`plugin.py`/`README.md` 3 个文件，实施记录也注明“列入后续补齐”。**评估**：非阻塞功能缺陷，不建议按 P0–P2 处理；归入 **CR-403（P3）**，作为后续补齐/承诺对齐项。若 lead 要求本轮严格按 0116 §4.3 验收，则需要补生成 `test_plugin.py`（至少覆盖 echo 成功/缺失 message 错误）并更新 README 与测试。
2. **200+ 条 `DOC-001`/`SIZE-001` warning 非阻塞**：属实（当前源码 229 warning / 0 error）。其中含 **误报/噪声**（CR-404：分组常量 group doc、`site/` 生成物）；其余多为既有代码缺 doc/大文件（含本次新增 `architecture.go` 995 行）。**评估**：作为 warning 可接受、不阻塞验收；但建议把 `DOC-001` 误报修掉/明确口径、`SIZE-001` 跳过生成物，否则信号被稀释。属 P3。
3. **`EMBED-003`/embed-smoke 依赖尚未落地的 0100**：实现未伪造运行期验收；`docs/twc-schemas.md:130`、`docs/development-modes.md:160`、实施记录均明确未启用；`mode-boundary` 只交付 EMBED-001/002 静态部分。**评估**：符合设计诚实边界，不列缺陷。
4. **governance/embedded 检查对 Python/JS import 边界未覆盖**：`modecheck/scan.go` 只解析 Go import；0116 §4.1 明确“v1 的静态 import 检查覆盖 Go；Python/JS/wasm 的 import 边界按语言适配在 v2-26 补齐。在补齐前，这些语言不伪装成已扫描全部 import”。`docs/development-modes.md:91` 已写明 v1 只扫 Go；**评估**：可接受的设计边界/已知限制，不列缺陷，建议在 release note/文档保持该声明。注意实现记录写“Python/JS 未覆盖”但当前 `modecheck` 也没有对非 Go 文件“声称已扫描”的提示（仅文档说明），可在错误/输出中标注扫描语言范围以减少误解。
5. **`project mode` 不自动重写已有 workflow（只提示需补节点），但补 framework architecture.json / embedded embed.json 预设**：与 0116 §1.2（“只做机械写文件，不静默改 workflow”）一致；实测 framework/embedded 提示清晰，`project check` 在缺节点时以 MODE-003 失败；`project init -mode` 与 `new project --mode` 才补齐节点（`EnsureModeScaffold`），符合“新建/初始化生成可立即通过的项目”。**评估**：可接受的设计边界，不列缺陷；唯一例外是 governance 的 `forbidTrussRuntime` 无任何提示/默认执行（CR-399）。

## 其他可接受的设计边界（不列缺陷）

- 门禁要求项目根 == git 仓库根；非 git/空仓库/多根提交报 `REV-002` 并给修复指引（`gitbase.go:96-135,137-167,390-417`；`docs/development-modes.md:104-105` 已写明）。`quickstart`/`project init` 不自动 `git init`/commit，符合 0116 §4.9 与 §十。
- 门禁只验证记录/范围/基线/状态，不能证明 reviewer 独立性、评审质量或 finding 完整性；fake accepted CR 是 0116 §4.9 声明的“诚实边界”，本轮不将其作为缺陷（CR-397 是记录字段可被符号引用误导的确定性问题，超出该边界）。
- `latestAcceptedCR` 按 `status=accepted` 的 `roundId` 日期前缀/`date`/目录排序，选中后完整校验、不静默回退旧轮（`crrecords.go:107-138`、`baseline_test.go` 覆盖同日两轮与无效 head 不回退）；`roundId` 与目录不一致会 `REV-002`（`crrecords.go:172-176`）。这部分实现正确。
- 基线 `guards.review.baselineRef` 可写 commit/tag（规格允许）；`baselineRef` 与 accepted CR head 取后代较新者、分叉/非祖先/不可解析报 `REV-002`；`excludePaths` 只影响阈值不豁免敏感路径；`sensitivePaths`/`decisionPaths` 检测使用完整改动列表（含 `.devnote`/`.codereview` 等排除项）。实现与测试均符合。
- `review-gate` 即使未触发也校验最新 accepted CR 记录有效性（比规格更严，实施记录已声明口径），避免缺验收/未修 P0–P2 被静默放过；这是合理加强，不视为缺陷。
- ARCH-001 跳过 `_test.go`、v1 只扫 Go；plugin-check 第一方 manifest 0 error；embed.json 严格 v1 对未知字段/null/类型/port 范围/lifecycle 的校验与测试充分。
- `truss project mode`/`new project`/`project init -mode` 对 project.json/AGENTS/预设写入使用安全读写 helper，畸形 AGENTS 拒绝、写入失败回滚（单测覆盖 malformed AGENTS 不部分写）；`plugin mode` 不修改已有 architecture.json 的 mode 并给出提示（`TestProjectModeDoesNotOverwriteMismatchedArchitecture`）。这些主路径实现正确（`plugin new` 除外，见 CR-400）。

## 未验证项与后续

1. **未完成“当前源码重新构建并重启宿主后的 default workflow 全量复跑”**：共享宿主 `bin\truss.exe` 为 18:40 旧构建（缺 HEAD 最终 embedded 脚手架，见 CR-405）；我用当前源码起的临时宿主在 `test` 节点因本机 Python 插件运行时调用超时（环境问题）未跑完，已清理。当前 HEAD 的验证由：default run 的 `test`/`vet`/`cross-build`/`doc-sync`（当前源码） + 当前源码 `project check`/archcheck/plugincheck/processgate 探针 + CLI `go run` smoke 覆盖；**建议 lead/verifier 在修复后重建 `bin\truss.exe`、重启宿主并复跑 default workflow，作为最终验收证据**。
2. 未在 Linux/macOS 实机运行；仅有 `GOOS=linux go build` 与跨平台单测。Windows 路径/junction 行为本轮实测于 Windows。
3. 未逐条审阅第一方插件全部 schema/manifest（`plugin-check` 229 warnings 为机器输出；抽样确认 group-doc/site 生成物误报）；未逐行审阅 76 个文件中的全部文档/测试（重点模块与风险路径已精读）。
4. 未验证 `EMBED-003`/embed-smoke、`export-check`/plugin-contract（依赖 0100/导出能力，本批未实现，符合设计）。
5. 未注入真实磁盘满/权限失败验证 `project mode` 写入回滚的每个失败分支；未在多 session 真并发下复验 `activeWriteRoundID` 与 run 关联（代码读取 dataDir 当前 active write round，与 0116 §4.7 字面一致）。
6. 未验证 Python/JS import 边界（已知限制，v1 仅 Go）。

## 结论与建议

- **建议结论：修复后验收**。
- 必须处理：
  - **CR-397（P1）**：限制 accepted CR 的 `baseCommit`/`headCommit` 为 commit hash（允许短 SHA，拒绝 `HEAD`/分支/tag/rev 表达式），修 `validateAcceptedCR` 与 `resolveBaseline`，补回归测试。这是本轮唯一会静默让门禁失效的确定性问题。
  - **CR-398（P2）**：统一 `processgate` 与 `twc/project`/文档的 glob 语义（`?`、`//`、尾 `/`）；至少不能 arch-check 接受而门禁不执行。
  - **CR-399（P2）**：让 governance 的 `forbidTrussRuntime` 在默认 workflow 中生效（接入 `mode-boundary` 或 `project-check`），或至少在 CLI/`project check`/文档明确必须手工加节点并给出提示。
  - **CR-400（P2）**：`plugin new` 复用安全写入 helper，拒绝 symlink/junction 路径组件；补回归测试。
- P3 建议：CR-401 统一 decision-gate 对无效 accepted CR 的校验；CR-402 明确里程碑口径；CR-403 补 explain/四条回归/plugin new 测试骨架（或明确降级承诺）；CR-404 收敛 warning 噪声；CR-405 重建宿主复跑并统一 `// truss:` 头；CR-406 评估跨插件 import 规则、Truss 自身 `decisionPaths`/`sensitivePaths` 加固。
- 若 lead/verifier 选择将某条 P2 降为可接受边界（例如把 CR-399 视为“governance 必须显式加 mode-boundary”），请在 `round.json` 的 disposition/`RESULT.md` 中写明理由，并同步更新用户文档与提示，避免“配置了却不生效”的静默预期；CR-397 不建议降级。

## 附：本轮临时 ID 对照（最终编号由 lead/verifier 定）

- CR-397（P1）→ `headCommit` 符号引用/基线漂移
- CR-398（P2）→ processgate glob 不一致（`?`、`//`、尾 `/`）
- CR-399（P2）→ governance `forbidTrussRuntime` 默认不执行
- CR-400（P2）→ `plugin new -force` 链接写入
- CR-401（P3）→ decision-gate 不校验无效 accepted CR
- CR-402（P3）→ 新增即完成的里程碑不触发
- CR-403（P3）→ 测试缺口（explain / 回归 / plugin new 测试骨架）
- CR-404（P3）→ plugin-check warning 误报/噪声
- CR-405（P3）→ 卫生与验收宿主/构建新鲜度
- CR-406（P3）→ 预设与 dogfooding 加固建议

（本评审未修改任何实现代码/配置/文档；仅写入本 README。临时探针 `_probe*` 已删除，未提交、未动 tag、未写 ledger。）

## 独立验收（2027-01-02 追加）

- 验收者：`cr-verify-0116`（独立 verifier，非实现者）；完整记录见 [01-acceptance-1.md](01-acceptance-1.md)。验收结论：**通过**（P0 0；P1×1、P2×3、P3×6 全部已修并验收；无未决 P0–P2）。
- 核对提交：修复提交 `7f6fd8c83925750ebcb989bb3c6d670580203108`（父 `ff66288`，DCO 已签）；评审基线 `f6e81ff`（`v2.7.12-alpha`，tag 未移动）；实现/文档均在 `7f6fd8c`，本目录与 ledger 为验收/CR 记录改动。
- 验收前 default workflow（HEAD `7f6fd8c`，尚无 accepted round.json）：run `20270102-113208-5f47`，前 11 节点 ok，`review-gate` 按预期 `REV-001`（基线 `f6e81ff` 来源 `baselineRef`；`decision-gate` 已计入 v2-23～v2-27 新增已完成里程碑并由 accepted 0116 覆盖）。
- 验收后 default workflow（accepted round.json + ledger/render 后）：run `20270102-114509-5a52` 与记录 run id 后的最终确认 run `20270102-114642-e6a3` 均 **15 节点全部 ok**；`review-gate` 基线前移到 `7f6fd8c`（`latestAcceptedCR=2027-01-02`）。
- 定向回归与探针：`go test -count=1`（processgate CR-397/398/401/402、plugincheck、projecttemplates、cmd/truss explain/plugin new/governance）通过；`plugin new` junction 目标/祖先均拒绝且 victim 未改动、正常骨架 `test_plugin.py` 5 用例通过；governance default workflow 在 `forbidTrussRuntime=true` + `host/main.go` import SDK 时实测 `GOV-002` 失败、无配置时通过；`plugin-check` 0 error / 174 warning（229→174）；`cr_ledger.py render`/`check` 0 错误。
- 逐条处置：CR-397～CR-406 全部 `fixed`，`round.json` disposition 为“已修，验收通过”，证据为本目录 `01-acceptance-1.md`；ledger 对应该 10 条 `statusText=已修，验收通过`、`acceptanceText=通过`、`acceptanceEvidence=2027-01-02/01-acceptance-1.md`，round `2027-01-02` 置 `closed=true`、状态“验收通过（最终）”。
- 记录与索引：验收记录写入后运行 records `index-build` 重建 `.codereview/README.md` 的 `RECORDS:ROUND-INDEX` 与 ROADMAP `truss-meta`/`RECORDS:ROADMAP-ROUNDS`（`cr_ledger.py render` 负责 CR 台账视图）；`round.json` 仅使用 `devnoteId=0116`，未使用可选 `milestone` 字段（该字段需具体里程碑 ID，如 `v2-27`，填范围串会被 `records-validate` 判悬空外键）。验收记录首轮运行 `20270102-114250-36c9` 曾因上述记录字段/索引问题在 `test` 失败（非实现缺陷），修正记录并重建索引后已重跑通过。
- 非阻塞观察（详见验收记录 §6）：CR-397 的 7–40 位 hex 固定哈希校验仍有“名称恰为 hex 的分支/tag 被 `rev-parse` 解析为引用”的 P3 残余边界（建议后续校验解析结果以原串为前缀）；`truss explain` 会额外列出文档中含该 ID 的 schema 表行（既有展示特性）；`7f6fd8c` 另含 SCHEMA-001/002 口径对齐 + config 覆盖类型检查、工作台 `developmentMode`、插件工具调用预算 120s→600s 等额外修复（已核对，不阻塞）。
- 限制：`EMBED-003`/embed-smoke 依赖 0100 未启用；v1 import 边界仅 Go；plugin-check 174 条 warning 非阻塞；未在 Linux/macOS 实机运行。本追加不改写 reviewer 原文；未修改实现代码/配置/文档。

## 二次验收（2027-01-02 追加）

- 触发：首轮验收记录的 CR-397 残余 P3（同名 hex 分支/tag 仍可被 `rev-parse` 按引用解析）已由 lead 修复并 amend：旧 `7f6fd8c` → 新 HEAD `b2fad2e398c9a74793ed7c34833275c6bbebd3d0`（父 `ff66288`，DCO 保留；仅改 `internal/services/processgate/gitbase.go`、`cr_regressions_test.go`）。详见 [02-acceptance-2.md](02-acceptance-2.md)。
- 核对：`resolveFixedCommit` 要求解析出的完整 SHA 以输入 hex 为前缀，hex 同名分支/tag 被拒；`go test -count=1 -v ./internal/services/processgate -run TestCR397` → PASS（12.219s，含新增 `hex-looking branch name` 子例）。`bin\truss.exe` 19:50:29 重建（SHA256 `BF28F625…`）、宿主 pid 44012 重启。
- default workflow：更新记录前 run `20270102-115134-e0d8` 前 9 节点 ok、`decision-gate` 按预期 `REV-002`（旧 headCommit `7f6fd8c` 非 amend 后 HEAD 祖先）；更新 `round.json`/ledger/index-build/render 后，run **`20270102-115727-136a`** **15 节点全部 ok**（`review-gate`/`decision-gate` 基线 `b2fad2e…`，`latestAcceptedCR=2027-01-02`，`triggered=false`）。
- 二次验收结论：**通过**；CR-397 残余 P3 闭合；CR-397～CR-406 仍全部 `fixed`/验收通过，无新阻塞项。`cr_ledger.py render`/`check` 0 错误。
