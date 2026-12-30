# 0114 可维护性基线：测试覆盖、热点文件与文档事实源校验

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0114",
  "title": "可维护性基线：测试覆盖、热点文件与文档事实源校验（架构健康 03）",
  "date": "2026-12-30",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 归档说明（2026-12-30）：原稿编号 0113，因仓库已有 0111（hook 安装去重）占用，归档时重编为 0114，并同步顺延正文交叉引用；正文内容未改。

## 背景

2026-12-30 架构健康检查（基线 `777f221` / `v2.7.9-alpha`）显示：Truss 的质量门禁总体有效，`gofmt`、`go vet`、全量测试、Linux `-race`、跨平台构建、CR 台账检查都通过；但可维护性有三个可量化短板：**测试覆盖分布不均、热点文件持续膨胀、文档事实源出现漂移**。同时 v2.7.4→v2.7.9 连续 6 个 PATCH 发布暴露出发布链路/并发测试的稳定性成本（`v2.7.8` selfcheck 回归、`v2.7.9` scheduler Stop 竞态与 graceful shutdown 慢 runner 超时）。

### 1. 覆盖率现状（`go test -cover ./internal/... ./twc/... ./cmd/truss ./sdk/...`）

| 包 | 覆盖率 | 判断 |
|---|---:|---|
| `internal/contract/gate` | 84.9% | 良好 |
| `internal/contract/graph` | 85.0% | 良好 |
| `internal/contract/repair` | 86.9% | 良好 |
| `internal/platform/capability` | 80.5% | 良好 |
| `internal/services/plugincatalog` | 96.7% | 良好 |
| `twc/workflow` | 85.3% | 良好 |
| `internal/services/pluginconfig` | 90.3% | 良好 |
| `internal/storage/runstore` | 80.5% | 良好 |
| `internal/storage/registry` | 72.7% | 可接受 |
| `internal/platform/scheduler` | 79.6% | 可接受 |
| `internal/services/roundhost` | **25.2%** | 偏低，round 准入/fencing/finish reconcile 高风险 |
| `internal/platform/pythonenv` | **38.0%** | 偏低，解释器/venv/pip 失败路径复杂 |
| `internal/app` | **47.7%** | 偏低，启动/生命周期/恢复集成路径多 |
| `internal/services/recordsbuiltins` | **53.6%** | 偏低，记录门禁/索引生成易回归 |
| `cmd/truss` | **53.8%** | 偏低，且体量大（见 0112） |
| `internal/contract/manifest` | **55.7%** | 偏低，解析/版本边界应更厚 |
| `internal/adapters/mcp` | **56.4%** | 偏低，工具 schema/错误路径多 |
| `internal/host` | **57.8%** | 偏低，注册/健康/关闭路径多 |
| `internal/contract/records` | **0.0%** | 包内无直接测试（可能被其他包间接覆盖） |
| `internal/support/contractdocs` | **0.0%** | 包内无直接测试 |

> 说明：这是包内语句覆盖率，跨包测试不会计入；`records`/`contractdocs` 的 0% 不等于完全没测到，但缺少直接单测；`sdk/python` 为 Python 源码，无 Go 语句覆盖率。

### 2. 热点文件（非测试 Go 文件）

| 文件 | 大小 | 风险点 |
|---|---:|---|
| `internal/platform/scheduler/scheduler.go` | 29,448 B | 启动/停止/回滚/健康检查/并发状态集中 |
| `internal/contract/manifest/manifest.go` | 29,326 B | 解析、校验、版本解析、诊断集中 |
| `cmd/truss/hook_install.go` | 27,181 B | Claude/DSH 安装资产生成，协议与文件生成耦合 |
| `cmd/truss/newproject.go` | 24,352 B | 项目骨架生成与 CLI 输出耦合 |
| `cmd/truss/hook.go` | 24,335 B | 事件协议、决策、输出、路由入口混合 |
| `internal/adapters/httpapi/plugin_ui.go` | 23,543 B | 插件 UI 会话/资源/代理逻辑 |
| `twc/project/project.go` | 23,399 B | 项目规格解析与检查规则 |
| `internal/storage/registry/registry.go` | 22,613 B | 安装/恢复/索引/zip 解析 |
| `internal/platform/capability/capability.go` | 22,367 B | 策略、路径约束、审批 |
| `twc/round/journal.go` | 22,256 B | RoundJournal 写入/事务/回滚 |

`cmd/truss` 非测试 9,092 行、`internal/adapters/httpapi` 4,041 行、`internal/platform` 6,871 行，均属于继续增长时需要盯住的面。

### 3. 文档事实源漂移

- `ROADMAP.md` 的 `truss-meta` 仍写：
  - `"updatedAt": "2026-12-25"`
  - `"latestRound": "2026-12-25"`
  - `"latestCommit": "083e8f5"`
  - 但 `currentVersion` 已是 `v2.7.9-alpha`，正文与变更记录已更新到 2026-12-30，当前基线是 `777f221`。`truss roadmap check` 没有校验这些字段。
- `docs/architecture.md`：
  - 文件头写 `v2.7.6-alpha`（最后核对 2026-12-29）；
  - 第 136 行写“app 不发现/创建默认工作区”，第 146 行数据布局又写“workspace/ 默认工作区…首次启动自动创建”，直接矛盾；后者是 0082 解绑前的旧描述；
  - 第 17 行“不能声称：多插件协作运行时已可用”与当前 v2.7.9 的运行时/工作台能力表述也容易让读者困惑。
- 文档头版本按约定是“最后实质编辑版本”，不要求批量升级；但**正文事实与当前实现不一致**属于漂移，不能只靠约定解释。

## 备选方案

- **A. 不设门槛，继续靠 review 和发布前手测**：历史已经出现 `v2.7.8` selfcheck 回归和 `v2.7.9` 并发测试失败，说明纯人工不够；不采用。
- **B. 全仓要求 80% 覆盖率 + 所有大文件拆分**：成本高、噪音大，容易为了数字写无效测试；不采用。
- **C. 针对性基线 + 只升不降**：
  - 核心算法保持高覆盖；
  - 高风险编排包设阶段性下限并补关键路径测试；
  - 热点文件给“拆分触发线”而非硬性行数；
  - 文档事实源加机器可校验的关键断言；
  - CI 保留现有 race/跨平台/自检，增加低成本的覆盖基线与文档元数据检查。采用 C。
- **D. 只修当前文档漂移，不加检查**：短期干净，但下次还会漂；不采用。

## 决策

### 1. 覆盖率基线与补测优先级

新增 CI 检查（脚本放 `truss-plugins/timeooout-dev-workflow/scripts/` 或仓库脚本目录，按现有习惯）：

- 用 `go test -coverprofile` 生成覆盖率，按包解析语句覆盖率；
- 维护一份基线表，规则：
  - **核心纯算法** `gate/graph/repair` 不低于 80%，不得回退；
  - **关键编排/运行时**：`roundhost`、`pythonenv`、`app`、`host`、`mcp`、`manifest`、`recordsbuiltins`、`cmd/truss` 不低于本 devnote 记录值的“向下取整且不回退”，并按下表逐步提高；
  - `plugincatalog` 保持 90%+；`storage/runstore`、`storage/registry`、`platform/capability`、`twc/workflow` 不得低于当前值 -2%；
  - 新增包默认要求至少 50% 或给出豁免理由；
  - 低于基线的包必须在 CI 失败，除非同 PR 在 devnote/CR 里登记豁免与补测计划。

阶段性目标（不要求一次达标，按切片推进）：

| 包 | 当前 | 下一目标 | 优先补测内容 |
|---|---:|---:|---|
| `internal/services/roundhost` | 25.2% | ≥ 60% | round start/finish、fencing/stateVersion 冲突、admission、finish 前 run reconcile、lease 过期/续租、失败回滚 |
| `internal/platform/pythonenv` | 38.0% | ≥ 50% | 无 Python/版本不符/venv 创建失败/pip 失败/离线回退、缓存命中、清理 |
| `internal/app` | 47.7% | ≥ 55% | 启动/关闭顺序、OnReady 失败、项目注册/恢复、stack 重建、后台/前台宿主差异 |
| `internal/host` | 57.8% | ≥ 60% | 注册文件损坏、healthz pid/stale、优雅关闭、端口回退、实例锁 |
| `internal/adapters/mcp` | 56.4% | ≥ 60% | 默认只读/allow-write 边界、资源错误、工具参数校验、离线回退 |
| `internal/contract/manifest` | 55.7% | ≥ 60% | 严格解析、未知字段、BOM/尾随、版本范围边界、observed 语义 |
| `cmd/truss` | 53.8% | ≥ 55% | 随 0112 迁移后主要保留参数/输出/退出码测试，服务层覆盖补上 |
| `internal/contract/records` | 0% | 直接单测覆盖核心解析/索引 | devnote/round/ROADMAP 元数据错误、缺失章节、重复 ID |
| `internal/support/contractdocs` | 0% | 直接单测覆盖读取/未知 topic | 内嵌 docs 读取、topic 列表、错误路径 |

测试原则：

- 表驱动优先，断言具体错误/状态，不写“只跑通不崩溃”的空测试；
- 并发/关闭/回滚路径优先用 `-race`；对已知慢 runner 易抖动的测试保留宽松等待但不掩盖逻辑问题；
- 不在本轮追求全仓 80%，先补会直接影响数据安全和用户可见行为的包。

### 2. 热点文件拆分规则

- 触发线：单文件超过 **800 行** 或 **25 KB** 时，下一次实质修改必须二选一：
  1. 按职责拆文件（不是拆包），或
  2. 在本 devnote/对应 CR 中写明暂不拆的理由与拆分计划。
- 优先拆分顺序：
  1. `cmd/truss/hook_install.go` / `newproject.go`（与 0112 的服务抽取同步）；
  2. `internal/platform/scheduler/scheduler.go`：拆 `start/stop/rollback/health` 或状态机辅助，保持锁与不变量集中；
  3. `internal/contract/manifest/manifest.go`：解析、结构校验、版本解析、observed 处理分文件；
  4. `internal/adapters/httpapi/plugin_ui.go` / `workbench.go`：会话/资源/代理/快照组装分文件，handler 保持薄；
  5. `twc/project/project.go` / `twc/round/journal.go`：按解析/校验/持久化事务拆分。
- 拆分必须是行为等价重构，单独提交，不与功能修改混在一起；每个拆分后跑对应包测试与 `-race`。

### 3. 文档事实源校验

- **ROADMAP metadata**：
  - 修当前漂移：`updatedAt` 至少不早于最新变更记录日期（当前应为 2026-12-30）；`latestCommit` 更新为当前基线或明确由发布流程维护；`latestRound` 与最近 CR 轮次一致；
  - 扩展 `truss roadmap check`（或 `doc-sync`）：校验 `currentVersion` 与 README `CR-LEDGER:README-VERSION`、ledger `project.version` 一致；`updatedAt` 不早于最新 changelog 日期；`latestCommit` 格式为 7–40 位十六进制且（在 git 仓库中）可解析到提交；`latestRound` 若填写则必须存在于 ledger。
  - `latestCommit` 若无法在每次提交自动更新，应在 release 流程或 roadmap 更新命令中生成，而不是手工遗忘。
- **architecture 文档**：
  - 立即修正 `docs/architecture.md` 的 workspace 矛盾：删除/改写“首次启动自动创建默认工作区”的旧段落，明确 0082 后 app 不创建默认工作区，workspace 仅保留离线检查与自描述配置；
  - 更新“不能声称/能声称”段落，使其与当前 v2.7.9 能力一致；
  - `repocheck` 保留包表/依赖表校验，并新增一条轻量断言：架构文档不得再出现“首次启动自动创建默认工作区”等已知过时表述（或把 workspace 数据布局块改为“仅离线/可选，不由 app 自动创建”）；
  - 文档头版本只在实质编辑时更新，但实质修改正文时同步更新。
- **其他文档**：`docs/mcp.md` 工具表与代码同步已由 `docs_sync_test.go` 覆盖；继续沿用。新增/修改内嵌 docs 时同步 `contractdocs` topic 与测试。

### 4. CI 与发布稳定性

- 保留现有 CI：Linux/Windows `go vet`、`go test`、Linux `-race ./internal/... ./twc/... ./cmd/truss`、project/workspace check、CR ledger check、roundselfcheck、single-exe smoke。
- 新增低成本步骤：
  1. 覆盖率基线检查（见上）；
  2. `truss roadmap check .`（若 `project check` 未覆盖）；
  3. 针对已知并发/时序敏感测试的重复 smoke（如 `TestStopCancelsInFlightStartWithoutRelease`、`TestServeHTTPGracefulShutdown`）在 Linux 上 `-count=20` 或至少 `-count=5`，防止慢 runner 回归；
  4. 发布前 tag/main 一致性检查与 Release Notes 同步（0109/0110 已有经验，保留脚本并加测试）。
- 不把 `-race` 扩到全仓 Windows（成本高、平台限制）；Windows 继续全量 `go test`，Linux 负责 race。

## 后果

- **正面**：
  - 高风险包的覆盖有可见底线，新增功能不能轻易把 `roundhost`/`pythonenv`/`app` 继续拉低；
  - 大文件增长有明确触发线和拆分顺序，避免 `cmd/truss`/scheduler/manifest 继续变成“改一处要读全文件”；
  - ROADMAP 与 architecture 的关键事实由机器检查，减少“文档说一套、代码做一套”；
  - CI 继续覆盖跨平台与 race，同时增加覆盖/文档元数据这类低成本门禁。
- **成本与风险**：
  - 覆盖率脚本需要处理“包内无语句”“跨包测试不计入”等边界，不能把 0% 的 `contractdocs` 误判为严重回归；
  - 设定过低目标会流于形式，过高会逼出无意义测试；采用“当前值不回退 + 关键包阶段目标”；
  - 文档检查只能覆盖明确断言，不能替代 review；架构文档仍需随重大变更更新；
- 热点拆分可能带来 import/测试改动，需与功能提交分离，避免回归定位困难。

## 实施进度

- **2026-12-30 第一批已实施**：修复 `docs/architecture.md` 的 workspace 矛盾与过时“不能声称”表述；修复 ROADMAP `truss-meta`（`updatedAt` 2026-12-30，`latestRound`/`latestCommit` 保持最近 CR 轮次）；`index-build` 的 `updatedAt` 改为取轮次日期与最新变更记录日期的较大值；`truss roadmap check` 增加 `currentVersion`/`updatedAt`/`latestRound`/`latestCommit` 校验（README、ledger、changelog、git）；新增 `records`/`contractdocs` 直接单测；CI test job checkout 改为 `fetch-depth: 0` 以支持 `latestCommit` 解析。
- **口径说明**：`latestRound`/`latestCommit` 继续由 `index-build` 取最近 CR 轮次对（本轮为 `2026-12-25` / `083e8f5`），不追 main HEAD；`truss roadmap check` 只要求 `latestCommit` 格式合法且在非 shallow git 仓库中可解析为提交。
- **2026-12-30 第二批已实施**：
  - **覆盖率基线**：新增 `scripts/coverage_baseline.py` 与 `scripts/coverage-baseline.json`，登记当前有语句的 42 个包（默认取实测值 -2 个百分点；`gate`/`graph`/`repair` 下限 80%，`plugincatalog` 下限 90%；`dist/`、`truss-plugins/` 前缀豁免）；未登记新包低于 50% 失败，已登记包缺失也失败。CI 测试步骤改为 `go test -cover ./...`（Linux/Windows，bash pipefail + tee），Linux 上执行基线校验。
  - **跨平台校准**：首轮 Linux CI 显示 `internal/platform/datadir` 62.3%、`internal/services/dshroute` 48.5% 低于按 Windows 实测设的下限；两项下限已按 Linux 实测 -2 个百分点校准为 60.3% / 46.5%，其余包 Linux 均达标。
  - **CI 稳定性**：Linux 新增 `TestStopCancelsInFlightStartWithoutRelease`（scheduler）与 `TestServeHTTPGracefulShutdown`（host）各 `-count=20` 重复 smoke；新增 `go run ./cmd/truss roadmap check .` 独立步骤。
  - **热点文件拆分**（行为等价，同包内按职责拆文件）：`internal/platform/scheduler/scheduler.go` → `scheduler.go` / `scheduler_call.go` / `scheduler_lifecycle.go` / `scheduler_layers.go`；`internal/contract/manifest/manifest.go` → `manifest.go` + `validate.go`；`internal/services/hookinstall/hookinstall.go` → `hookinstall.go` / `dsh_bundle.go` / `dsh_project_config.go`。拆分后仓库非测试 Go 源码无超过 800 行或 25 KB 的文件（当前最大 `cmd/truss/hook.go` 23.8 KB）。
  - **0112 服务层直接单测**：为 `projectstore`、`projectcatalog`、`instanceregistry`、`dshroute`、`hookinstall`、`projecttemplates` 补充直接 `*_test.go`（见 0112 进度）。
- **口径**：覆盖率下限以本地 Windows 实测为基线（CI 在 Linux 校验，已留 2 个百分点容差）；**基线是不得回退的 floor，不代表覆盖充分或阶段目标已达成**；热点拆分不设强制门禁，按 800 行/25 KB 触发线在后续实质修改时执行；0113 的共享 fixture 不在 0114 范围内。
- **2026-12-30 发布前覆盖复核**：
  - 当前仍偏低（实测）：`internal/services/projecttemplates` **13.1%**、`internal/services/roundhost` **25.2%**、`internal/support/contractdocs` **42.2%**、`internal/app` **47.7%**、`cmd/truss` **50.1%**、`internal/services/hookinstall` **51.3%**。这些包高于当前基线 floor（分别 9.7 / 23.2 / 40.2 / 44.1 / 46.5 / 45.8），不会让 CI 失败，但覆盖明显不足。
  - **阶段目标仍未达到**：`roundhost` 25.2% < 60%、`app` 47.7% < 55%、`cmd/truss` 50.1% < 55%；`pythonenv`/`host`/`mcp`/`manifest` 当前基线也低于 0114 表中 50/60/60/60 的阶段目标。脚本在 `coverage_baseline.py` 新增 `phaseTargets` 告警（不阻塞基线），输出会明确列出未达目标，避免把“基线通过”误读为“覆盖充分”。
  - **后续补测计划**（下一维护切片，不随本版本阻塞）：优先 `roundhost`（round start/finish、fencing/stateVersion、finish reconcile、lease 过期/续租、失败回滚）；`projecttemplates`（模板 export/import 回滚与路径安全分支）；`hookinstall`（bundle/项目路由配置错误分支）；`contractdocs`（内嵌 docs topic/错误路径）；`app` 启动/恢复集成路径与 `cmd/truss` 参数/退出码。补测后按实测逐步提高 floor，不把当前下调后的值当作长期目标。

## 验证

- 覆盖率脚本在本地和 CI 输出每包覆盖率，并对基线违规返回非 0；阶段目标未达只告警并明确输出；`go test ./...`、`-race` 仍通过。
- `truss roadmap check .` 对当前仓库通过；人为构造 `updatedAt` 过期、`currentVersion` 不一致、悬空 `latestRound` 时能报错。
- `docs/architecture.md` workspace 段落与 0082 实际行为一致；`repocheck`/doc-sync 测试通过。
- 热点拆分后各包测试、`-race`、`go vet`、`gofmt`、`cr_ledger.py check` 全通过；`truss run -workflow default .` 通过。

## 关联

- 0094（internal 分层与门禁）
- 0109 / 0110（v2.7.8 / v2.7.9 发布与 CI 修复经验）
- 0112（cmd/truss 边界治理）
- 0113（DSH 路由单一事实源）
