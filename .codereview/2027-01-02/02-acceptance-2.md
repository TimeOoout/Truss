# 2027-01-02 二次验收记录 · CR-397 残余加固（headCommit `b2fad2e`）

- 验收对象：首轮验收后由 lead 修复的 CR-397 残余 P3——`resolveFixedCommit` 仅校验 7–40 位 hex 与 `rev-parse`，仍可能把“名称恰为 hex 的分支/tag”按引用解析并随引用漂移。
- 验收者：`cr-verify-0116`（独立 verifier，非实现者；本次未修改实现代码、项目配置、`docs/`、`AGENTS.md` 或 `.devnote`，未 commit/push/tag/round）。
- 评审基线：`f6e81ff91adcf37812d80b6be5c22fada12939d0`（tag `v2.7.12-alpha`，未移动）；实现基线：`ff66288694f384dea2472340116d6bbff7fcb037`。
- 旧修复提交：`7f6fd8c83925750ebcb989bb3c6d670580203108` → **新 HEAD（amend）**：`b2fad2e398c9a74793ed7c34833275c6bbebd3d0`（`fix: harden development-mode gates and plugin scaffolding (CR-397..CR-406)`）。
- 提交事实核对：`git cat-file -p b2fad2e` 显示 **parent = `ff66288694f384dea2472340116d6bbff7fcb037`**（与旧 `7f6fd8c` 相同；task 文字“父仍是 f6e81ff”不准确，`f6e81ff` 是评审 baseCommit/tag，不是直接父提交）；author/committer 均为 `Hang Jiayu (TimeOoout) <TimeOoout@outlook.com>`，提交正文含 DCO `Signed-off-by`；作者时间保持 19:30:15、提交时间 19:50:19。
- 验收日期：2027-01-02
- 结论：**二次验收通过**。CR-397 残余边界已闭合；首轮 CR-397～CR-406 十条结论不变（全部 `fixed`/验收通过），无新阻塞项。

## 1. Diff 与实现核对（`git diff 7f6fd8c..b2fad2e`）

- 变更范围：2 个文件、+13 行，仅 `internal/services/processgate/gitbase.go`（+5）与 `internal/services/processgate/cr_regressions_test.go`（+8）；未触及其他实现/配置/文档；`git show --stat b2fad2e` 为 51 files、+2469/−363（首轮 51 files、+2456/−363 加本次 13 行）；`git diff --check f6e81ff..b2fad2e` 与工作树 `git diff --check` 均 exit 0；`git diff f6e81ff..b2fad2e --name-only` 的文件集合未变，CR-405 头检查结论不变。
- 修复内容（`gitbase.go` `resolveFixedCommit`）：在 `rev-parse --verify <hex>^{commit}` 得到 `out` 后，新增 `if !strings.HasPrefix(strings.ToLower(out), strings.ToLower(raw))` 判断；不满足时返回原因“不是可确认的 7–40 位 hex 固定提交哈希……解析结果 … 与输入 … 不是前缀关系，该 hex 字符串可能命中同名分支/tag”，由调用方报 `REV-002`。这样 hex 同名分支/tag 指向的提交若不以输入 hex 为前缀即被拒绝；真正的短/完整 SHA 仍正常解析。
- 测试（`cr_regressions_test.go`）：`TestCR397SymbolicCommitHashesRejected` 新增子例 `hex-looking branch name`：创建 `deadbee`（若 head 恰以 `deadbee` 开头则用 `beef123`）分支指向 `head` 并写入 `round.HeadCommit`，断言 review-gate 与 decision-gate 均 `REV-002`、错误含“固定提交哈希/7–40 位 hex/不接受 HEAD/分支/tag”；既有 HEAD/分支/`HEAD~0`/`HEAD~1`/`refs/heads/...`/tag 及 baseCommit、长度边界、短 SHA 不漂移、`baselineRef` 仍可用分支引用等用例保持不变。

## 2. 定向验证

- 命令：`go test -count=1 -v ./internal/services/processgate -run 'TestCR397'`（仓库 `.goSDK/go1.27.5`，不走缓存）→ **PASS**，`ok github.com/TimeOoout/truss/internal/services/processgate 12.219s`。
  - `TestCR397SymbolicCommitHashesRejected` 7 个子例全部 PASS（HEAD、branch name、HEAD~0、HEAD parent expression、refs/heads path、tag、hex-looking branch name）；
  - `TestCR397SymbolicBaseCommitRejected` 3 子例、`TestCR397CommitHashLengthBounds` 3 子例、`TestCR397ShortSHAFixedBaselineDoesNotDrift`、`TestCR397BranchHeadCommitDoesNotDriftAfterAdvance`、`TestCR397BaselineRefStillAcceptsBranchRef` 全部 PASS。
- 独立探针复用上轮发现：临时仓库分支 `abc1234` 指向不以 `abc1234` 为前缀的提交；本次未重复该临时探针，改由新增回归子例 `hex-looking branch name`（`deadbee`/`beef123`）覆盖同一分支形态，`TestCR397` 通过；按新前缀校验逻辑，`abc1234` 会因解析结果 `529872c9…` 不以 `abc1234` 开头而返回 `REV-002`。

## 3. 宿主/二进制重建核对

- `bin\truss.exe`：15,293,440 字节、修改时间 2027-01-02 19:50:29、SHA256 `BF28F62588E4EC18305AC1B80B2CC4C00FBA68A703C0AA2AC4D1B7DEB620A304`；`go version -m` 为 go1.27.5、`-trimpath=true`、`CGO_ENABLED=0`。
- 二进制内嵌新错误文案“不是可确认的 7–40 位 hex 固定提交哈希”“前缀关系”均存在（同时保留 `test_plugin.py`、`governance 模式默认 workflow` 等修复标记）。
- 共享宿主：`truss status -addr 127.0.0.1:7788 -data .truss` → `host: ok version: v2.7.12-alpha addr: 127.0.0.1:7788`；进程 pid **44012**（启动 2027-01-02 19:50:32，`E:\TimeOoout\.Projects\Truss\bin\truss.exe`）；三个插件按需 pending、首次调用启动（本次 default 运行后 cr-ledger/dev-workflow 正常执行）。

## 4. default workflow 实测（共享宿主 `127.0.0.1:7788`）

- **更新记录前（round.json 仍指向旧 `7f6fd8c`）**：run **`20270102-115134-e0d8`**（19:51:34–19:54:05）→ 前 9 节点 `ok`（`check`、`arch-check`、`plugin-check`、`test` 144.6s、`vet`、`cross-build`、`doc-sync`、`records-validate`、`index-check`），`decision-gate` **failed `REV-002`**：最新 accepted CR `2027-01-02` 的 `headCommit "7f6fd8c…"` 不是当前 HEAD `b2fad2e` 的祖先（amend 重写后旧提交不在新历史中）。这是记录未更新时的**预期失败**；本次 `test` 节点 144.6s 也再次印证插件工具调用预算 120s→600s 的必要性（旧 120s 会超时）。
- **更新记录后**（`round.json` headCommit → `b2fad2e398c9a74793ed7c34833275c6bbebd3d0`；ledger round baseline/CR-397 verification/evidence/project 字段更新；records `index-build` 重建 ROADMAP `truss-meta.latestCommit` 为 `b2fad2e…`；`cr_ledger.py render/check` 通过；`02-acceptance-2.md` 写入）：
  - run **`20270102-115727-136a`**（19:57:28–19:58:45），**15 个节点全部 `ok`**（`check`、`arch-check`、`plugin-check`、`test`、`vet`、`cross-build`、`doc-sync`、`records-validate`、`index-check`、`decision-gate`、`cr-ledger-check`、`review-gate`、`cr`、`cr-fix`、`consolidate`）；
  - `review-gate`/`decision-gate` 均 `ok`、`triggered=false`，基线 `b2fad2e398c9a74793ed7c34833275c6bbebd3d0`（`baselineSource=latestAcceptedCR`），`latestAcceptedCR=2027-01-02`；计数 `unreviewedFiles=10 / unreviewedLines=963`、`reviewFiles=0 / reviewLines=0`；`test` 节点 71.8s；`records-validate`（rounds=22）、`index-check`（`stale=[]`）、`cr-ledger-check`（rounds=22/findings=398/fixed=345/p3_backlog=21/policy_blockers=0）均 ok。
  - 更正说明：早前 run `20270102-115535-f2cf` 在修正 `acceptanceBaseline` 文案中的占位词前亦 15/15；修正文案并重新 `render` 后重跑得到上述最终 run。该最终运行后仅回填 run id 到本文件、`01-acceptance-1.md`、`RESULT.md`、`README.md`（均在 `.codereview`/排除路径），未再改实现/配置/台账/round.json/ROADMAP；因此 `20270102-115727-136a` 是在最终 gated 记录上的成功运行。

## 5. 台账与索引（二次验收更新后）

- `.codereview/2027-01-02/round.json`：`headCommit` = `b2fad2e398c9a74793ed7c34833275c6bbebd3d0`；`baseCommit` 仍 `f6e81ff…`；status `accepted`、findings 仍 10 条 `fixed`、acceptance 仍完整（evidence `2027-01-02/01-acceptance-1.md`）。
- `.codereview/ledger.json`：round `2027-01-02` baseline 更新为新 HEAD `b2fad2e`（注明 amend 自 `7f6fd8c`）；CR-397 `verification` 增补前缀校验/hex 分支回归/二次验收结论，`evidence` 增加 `2027-01-02/02-acceptance-2.md`（保留 README 与 01）；`project.stageNote`/`acceptanceBaseline`/`readmeStatus` 更新为新 HEAD 与二次验收；其余 findings 保持 `fixed`/`通过`。
- records `index-build`：重建 ROADMAP `truss-meta.latestCommit`（`7f6fd8c…`→`b2fad2e…`）等生成块；`cr_ledger.py render`/`check` → **`CR ledger check OK: rounds=22, findings=398, fixed=345, p3_backlog=21, policy_blockers=0`**（0 错误）。
- `TestRepositoryRecordsValidate` / `TestRepositoryIndexesCurrent` 通过；`git diff --check` 通过。

## 6. 首轮结论复核 / 限制

- 首轮十条结论不变：CR-397 的固定哈希校验因本次前缀校验补齐残余 P3 后完全闭合；CR-398～CR-406 的修复/测试/文档在 `b2fad2e` 中与 `7f6fd8c` 相同，首轮验收证据仍有效（见 [01-acceptance-1.md](01-acceptance-1.md)）。
- 无新增 P0–P2；无未决项。限制沿用首轮：未在 Linux/macOS 实机运行、EMBED-003/embed-smoke 依赖 0100 未启用、v1 import 边界仅 Go、plugin-check 174 条 warning 非阻塞、`truss explain` 额外列出 schema 表的既有展示特性。
- 工作树仅含 CR 记录/台账与生成视图改动（见 `README.md` 末尾二次验收小节）；未改实现/配置/其他文档/`.devnote`；未 commit/push/tag/round。lead 将在 commit C 后运行最终 default workflow 收口。
