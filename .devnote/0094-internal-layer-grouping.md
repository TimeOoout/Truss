# 0094 internal 按层分组目录方案

- 日期：2026-12-23
- 状态：已落地（切片 0–6 完成，2026-12-23）
- 相关：0092（internal/app 拆分与宿主分层）、0093（接线修复与门禁）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0094",
  "title": "internal 按层分组目录方案",
  "date": "2026-12-23",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

0092 把 `internal/app` 从约 6200 行拆到约 1900 行，并迁出了 `internal/host`、`internal/runhost`、`internal/roundhost`、`internal/goalservice`、`internal/recordsbuiltins`、`internal/runstore`、`internal/twcplan`、`internal/pythonenv` 等领域包。包边界已经建立，但目录仍是扁平的：

- `internal/` 下同时有入口适配（`httpapi`、`mcp`）、组合根（`app`）、宿主生命周期（`host`）、领域服务（`runhost`/`roundhost`/`goalservice`）、持久化（`runstore`/`registry`）、平台能力（`runtime`/`scheduler`/`capability`/`toolchain`/`build`）、契约（`manifest`/`records`/`gate`/`graph`/`repair`）和工具（`bus`/`logging`/`contractdocs`/`repocheck`）；
- 读目录只能按包名猜层次，依赖方向只能靠 `docs/architecture.md` 的依赖表或 `go list` 人工检查；
- 新包容易放错层（例如把 host 适配放进 services、把持久化放进 platform），导致反向依赖和循环；
- 0093 的接线门禁解决的是“字段/端口漏接”，还没有门禁约束“包应该在哪一层、只能 import 哪些层”。

目标是在不改变任何包行为和对外契约的前提下，用机械目录迁移让 `internal/` 自解释，并让 `repocheck` 可以机器检查分层方向。

## 备选方案

A：保持扁平 `internal/`，只维护依赖文档。改动最少，但目录不自解释，依赖方向仍靠人守，后续新增包还会放错层。

B：按功能域分组（如 `workflow/`、`plugin/`、`records/`、`host/`、`tools/`），每域内部再分文件。领域内聚性更强，但跨域基础设施（`logging`、`capability`、`manifest`、`gate`）归属模糊；`internal/host` 本身跨多域，容易形成跨功能域的环形依赖，且既有 package import path 语义变化大。

C：按技术层分组：`adapters`、`app`、`host`、`services`、`storage`、`platform`、`contract`、`support`；`twc/` 与 `cmd/truss` 保持不动。目录直接对应依赖方向，迁移只改目录和 import path，`repocheck` 可按层检查。选择 C。

## 决策

采用 C，分 6 个机械迁移切片落地；每个切片只移动目录并更新 import path，不改 package 名、不改类型/函数/字段名、不改任何业务行为。

### 1. 分层与职责

依赖方向（上层可依赖下层，禁止反向；同层内只允许当前已有的依赖）：

```text
cmd/truss（入口，保留）
  │
  ▼
internal/app                 组合根：启动顺序、生命周期、stack 装配
  │
  ├─▶ internal/adapters     外部协议适配：httpapi、mcp
  ├─▶ internal/host         宿主进程基础设施：ProjectContext/Registry、RuntimeManager、token、审批、HTTP server 等
  ├─▶ internal/services     领域服务：runhost、roundhost、goalservice、twcplan、pluginconfig、recordsbuiltins、devbuiltins
  ├─▶ internal/storage      持久化：runstore、registry
  ├─▶ twc/                  TWC 领域内核（保持原位）
  ├─▶ internal/platform     运行时/平台能力：capability、runtime、scheduler、pythonenv、toolchain、build
  ├─▶ internal/contract     数据契约与诊断：manifest、graph、gate、repair、records
  └─▶ internal/support      低耦合工具：bus、logging、contractdocs、repocheck

twc/                        领域内核（保留）：project、workspace、workflow、round、planner
  └─▶ internal/contract     只依赖 contract（如 manifest、records）
```

各层职责：

| 层 | 职责 | 允许依赖 |
|---|---|---|
| `internal/app` | 唯一组合根；只做装配、生命周期、路由注册 | 所有层 |
| `internal/adapters` | CLI/HTTP/MCP 等外部协议边界；不含业务规则 | host/services/storage/twc/platform/contract/support |
| `internal/host` | 宿主进程与多项目运行时生命周期、token/审批、服务器管理 | services/storage/twc/platform/contract/support |
| `internal/services` | 可独立理解的领域用例与 workflow builtin 服务 | storage/twc/platform/contract/support |
| `internal/storage` | 磁盘布局与持久化（run 记录、插件安装记录） | twc/platform/contract/support |
| `twc/` | TWC 领域契约与内核（项目/工作区/workflow/round/planner） | internal/contract |
| `internal/platform` | 运行时、调度、能力网关、工具链与环境准备 | internal/contract |
| `internal/contract` | 清单/记录/图/诊断等纯契约与校验 | 仅标准库与同层 |
| `internal/support` | 无领域策略的通用工具（事件总线、日志、内嵌文档、仓库自检） | 仅标准库（repocheck 仅测试用 AST） |

明确保留的例外（本方案不解决，只在门禁中登记）：

- `internal/storage/runstore` 依赖 `twc/workflow`（run.json 直接引用 `workflow.Result`）；禁止 `twc/*` 反向依赖 `storage/runstore`；
- `internal/services/pluginconfig` 依赖 `twc/project`、`twc/workspace`（配置合并需要 project/workspace spec）；
- `internal/services/twcplan` 依赖 `twc/planner`、`twc/project`；
- `internal/services/*` 依赖 `twc/round`、`twc/workflow` 等既有领域包。

### 2. 具体目录映射

```text
internal/
├── app/                         （不动）
├── adapters/
│   ├── httpapi/                 ← internal/httpapi
│   └── mcp/                     ← internal/mcp
├── host/                        （不动；仅一个包）
├── services/
│   ├── devbuiltins/             ← internal/devbuiltins
│   ├── goalservice/             ← internal/goalservice
│   ├── pluginconfig/            ← internal/pluginconfig
│   ├── recordsbuiltins/         ← internal/recordsbuiltins
│   ├── roundhost/               ← internal/roundhost
│   ├── runhost/                 ← internal/runhost
│   └── twcplan/                 ← internal/twcplan
├── storage/
│   ├── registry/                ← internal/registry
│   └── runstore/                ← internal/runstore
├── platform/
│   ├── build/                   ← internal/build
│   ├── capability/              ← internal/capability
│   ├── pythonenv/               ← internal/pythonenv
│   ├── runtime/                 ← internal/runtime
│   ├── scheduler/               ← internal/scheduler
│   └── toolchain/               ← internal/toolchain
├── contract/
│   ├── gate/                    ← internal/gate
│   ├── graph/                   ← internal/graph
│   ├── manifest/                ← internal/manifest
│   ├── records/                 ← internal/records
│   └── repair/                  ← internal/repair
└── support/
    ├── bus/                     ← internal/bus
    ├── contractdocs/            ← internal/contractdocs
    ├── logging/                 ← internal/logging
    └── repocheck/               ← internal/repocheck

twc/                             （保留：project/workspace/workflow/round/planner）
cmd/truss/                       （保留）
sdk/、templates/                 （保留，不纳入 internal 分层）
```

说明：

- 只移动目录与 import path；package 声明保持原名（如 `package httpapi`、`package manifest`），避免全仓符号重命名；
- 迁移 `internal/contract/*` 后，`twc/project` 改 import `internal/contract/manifest`，`twc/round` 改 import `internal/contract/records`；`twc/workspace`、`twc/workflow`、`twc/planner` 目录不动；
- `internal/repocheck` 迁到 `internal/support/repocheck` 后，其测试路径与 `go test ./internal/support/repocheck` 同步更新；`README.md` 包列表与 `docs/architecture.md` 依赖表同步改路径；
- 历史 devnote / `.codereview` 归档正文不改写旧路径（append-only），只更新当前文档与代码。

### 3. 迁移切片

按“从底层向上”迁移，保证每片只改被移动包及其调用方 import，单提交可整片 revert：

| 切片 | 内容 | 主要改动面 |
|---|---|---|
| 0 | 盘点与基线：`go list` 导出当前包/边清单，跑 `gofmt`、`vet`、`go test ./...`、`-race`、`GOOS=linux go build ./...` | 无代码改动 |
| 1 | `contract`：迁 `manifest`、`records`、`graph`、`gate`、`repair` | twc、platform、storage、services、host、adapters、app、测试 |
| 2 | `platform`：迁 `capability`、`runtime`、`scheduler`、`pythonenv`、`toolchain`、`build` | host、services、storage、adapters、app、测试 |
| 3 | `storage`：迁 `registry`、`runstore` | host、services、adapters、app、测试 |
| 4 | `services`：迁 `runhost`、`roundhost`、`goalservice`、`twcplan`、`pluginconfig`、`recordsbuiltins`、`devbuiltins` | host、adapters、app、cmd/truss、测试 |
| 5 | `adapters` + `support`：迁 `httpapi`、`mcp`、`bus`、`logging`、`contractdocs`、`repocheck` | app、cmd/truss、docs、README、测试 |
| 6 | 收口：移除旧空目录与临时兼容 allowlist，更新 README/docs 包表与架构图，固化分层门禁 | 全仓文档与 repocheck |

每片验收命令：

```bash
gofmt -l .
go vet ./...
go test ./...
go test -race ./internal/... ./twc/...
GOOS=linux go build ./...
python3 truss-plugins/timeooout-cr-ledger/cr_ledger.py check
```

并通过 `truss project check .`；切片内不混功能修改，行为回归由既有测试与 0093 接线门禁兜底。

### 4. `repocheck` 分层门禁

在 `internal/support/repocheck`（迁移前位于 `internal/repocheck`）增加规则：

1. **包归属**：遍历 `internal/` 下所有含 Go 文件的目录，路径必须命中 `app`、`adapters/*`、`host`、`services/*`、`storage/*`、`platform/*`、`contract/*`、`support/*` 之一；`cmd/`、`twc/`、`sdk/`、`templates/` 不在规则范围但可单独维护允许列表；
2. **依赖方向**：解析每个非测试 Go 文件的 import，按层映射检查是否只依赖允许的下层（映射表见上）；拒绝反向边（如 `contract -> services`、`platform -> host`）；
3. **例外白名单**：只允许本 devnote 登记的 3 类例外（`storage/runstore -> twc/workflow`、`services/pluginconfig -> twc/*`、`services/twcplan -> twc/*`）；新增例外必须同步修改本 devnote 与门禁表；
4. **迁移期 allowlist**：切片 1 开始时规则允许旧扁平路径存在，但 allowlist 必须逐切片缩小，切片 6 清零后删除 allowlist 代码；规则失败信息给出文件、源包、目标包与所属层；
5. **包表同步**：沿用现有 README / `docs/architecture.md` 包列表检查，改为识别分层路径并禁止路径与文档表不一致。

### 5. 不做的事

- 不移动 `twc/`、`cmd/truss`、`sdk/`、`templates/`；
- 不拆包、不合并包、不改导出 API、不改 JSON schema、不改 dataDir 布局、不改 CLI/HTTP/MCP 行为；
- 不在本迁移中解决 `runstore -> twc/workflow` 等已知耦合（只登记方向，后续如需解耦另开方案）；
- 不自动改写历史 devnote / `.codereview` 正文中的旧路径。

## 后果

- 目录结构直接表达架构层次，新人可以从 `internal/` 第一层看出组合根、适配器、宿主、服务、存储、平台、契约与工具；
- 每次移动包都会产生一次 import path 变更，需要更新 import、测试与文档；这是纯机械成本，分 6 片后可 review、可 revert；
- `repocheck` 多一组 AST/import 分层检查，CI 略增成本，但能在新增包放错层时直接失败；
- 包名保持不变意味着外部仍通过 `github.com/TimeOoout/truss/internal/...` 新路径引用；项目尚未正式发布，不保留旧路径兼容层；
- 例外白名单长期存在会削弱分层纯度，后续若要让 `storage/runstore` 不依赖 `twc/workflow`，需要单独评估 DTO 化方案。

当出现以下情况时重新考虑本方案：

- 单个层目录超过约 10 个包或需要二级子域时，在层内按领域再分（如 `services/workflow/*`），保持层边界不变；
- 若未来 `twc/` 也需要对外作为独立模块发布，再评估是否把它移入 `internal` 之外或迁入 `contract/domain`。

## 实施进度

### 切片 0：基线盘点（2026-12-23，`694f402`）

- `go list ./...`：43 个包；`internal/...` 28 个包；`internal → truss` 依赖边 93 条。
- 基线包（平铺，28）：`internal/{app,build,bus,capability,contractdocs,devbuiltins,gate,goalservice,graph,host,httpapi,logging,manifest,mcp,pluginconfig,pythonenv,records,recordsbuiltins,registry,repair,repocheck,roundhost,runhost,runstore,runtime,scheduler,toolchain,twcplan}`。
- 基线依赖边（仅 internal/twc，按层级映射）：`app` 依赖全部可下层；`adapters` 依赖 contract/platform/storage/support；`host` 依赖 contract/platform/services/storage/support；`services` 依赖 contract/platform/services/storage（同层仅 devbuiltins→recordsbuiltins）；`storage` 依赖 contract/platform；`platform` 依赖 contract 及当前同层 pythonenv→runtime/toolchain、runtime→capability、scheduler→runtime；`contract` 仅同层 gate→graph/manifest、graph→manifest、repair→gate/graph/manifest；`support` 仅标准库（contractdocs 的内嵌 docs 资源除外）；`twc` 仅 contract 及自身。
- 本地检查：`gofmt -l cmd internal twc sdk truss-plugins` 无输出（`.cache` 内有历史 worktree，不能对仓库根递归）；`go vet ./...` 通过；`go test ./...` 通过；`GOOS=linux go build ./...` 通过。
- `go test -race` 本机不可执行：本机 Go 环境找不到 C 编译器 `gcc`。最近 CI `694f402` 的 Linux core race 步骤通过；切片 1 后仍由 CI 执行 `go test -race`。

### 切片 1：contract 层迁移（2026-12-23）

- 目录迁移：`internal/manifest` → `internal/contract/manifest`、`internal/records` → `internal/contract/records`、`internal/graph` → `internal/contract/graph`、`internal/gate` → `internal/contract/gate`、`internal/repair` → `internal/contract/repair`；GO 包名不变。
- 机械更新依赖：`twc/project`、`twc/round`、`internal/build`、`capability`、`runtime`、`scheduler`、`host`、`httpapi`、`mcp`、`registry`、`recordsbuiltins`、`app` 及测试的 import path；`docs/architecture.md` 的包路径与依赖 token 改为 `contract/<name>`。
- 当前文档同步：`README.md` 包结构、`docs/manifest.md`、`docs/quickstart.md`、`docs/refs.md`、`docs/repair-eval.md` 的旧路径；历史 `.devnote` / `.codereview` 不改写。
- `repocheck`：`TestReadmePackages` / `TestArchitectureDeps` 改为递归枚举含 Go 文件的包目录，依赖表路径允许 `internal/<layer>/<pkg>`；新增 `layering_test.go`（`TestLayerOwnership` / `TestLayerDependencyDirections`），规则覆盖 8 层和切片 1 剩余 21 个旧扁平路径的迁移期 allowlist、跨层允许表与同层既有边白名单。后续每迁一层即缩减 allowlist，切片 6 清零删表。
- 验证：`gofmt` 无输出、`go vet ./...`、`go test ./...`、`GOOS=linux go build ./...` 通过；default workflow run `20261223-112715-55de` 全节点 ok；CI 的 Ubuntu race 与 Windows 全量在提交后复验。

### 切片 2：platform 层迁移（2026-12-23）

- 目录迁移：`internal/build` → `internal/platform/build`、`internal/capability` → `internal/platform/capability`、`internal/pythonenv` → `internal/platform/pythonenv`、`internal/runtime` → `internal/platform/runtime`、`internal/scheduler` → `internal/platform/scheduler`、`internal/toolchain` → `internal/platform/toolchain`；GO 包名不变。
- 机械更新 49 个 Go 文件的 import；`platform/runtime` 的两个 wasm 测试把临时模块的 repo root 相对路径从两层改为三层（仅测试路径，无行为改动）。
- 当前文档同步：README 包结构、architecture 包路径/依赖 token 改 `platform/<name>`；CONVENTIONS、THIRD_PARTY_NOTICES、docs/licenses 的当前文件引用同步；历史 `.devnote` / `.codereview` 不改写。
- `repocheck/layering_test.go`：从迁移期 allowlist 移除 6 个 platform 旧路径，allowlist 21 → 15；跨层允许表与 platform 同层既有边白名单保持不变并继续通过。
- 验证：`gofmt` 无输出、`go vet ./...`、`go test ./...`、`GOOS=linux go build ./...` 通过；default workflow run `20261223-115321-7517` 全节点 ok；CI 的 Ubuntu race 与 Windows 全量在提交后复验。
- CI 路径补丁：同步 `.github/workflows/ci.yml` 的 Python archive E2E 包路径和 race 包路径，race 扩为 `go test -race ./internal/... ./twc/... ./cmd/truss`；同步 `sdk/serve.go`、`internal/app/python.go` 的当前路径注释。补丁后 default workflow run `20261223-120003-73f0` 全节点 ok。

### 切片 3：storage 层迁移（2026-12-23）

- 目录迁移：`internal/registry` → `internal/storage/registry`、`internal/runstore` → `internal/storage/runstore`；GO 包名不变。
- 机械更新 38 个 Go 文件的 import；`docs/architecture.md` 包路径与依赖 token 改为 `storage/registry`、`storage/runstore`；README、CONVENTIONS 当前路径同步。
- `repocheck/layering_test.go`：迁移期 allowlist 移除 storage 旧路径，15 → 13；跨层规则（storage 可依赖 twc/platform/contract/support）保持不变。
- 验证：`gofmt` 无输出、`go vet ./...`、`go test ./...`、`GOOS=linux go build ./...` 通过；default workflow run `20261223-121441-9fcf` 全节点 ok；CI 结果在提交后记录。

### 切片 4：services 层迁移（2026-12-23）

- 目录迁移：`internal/devbuiltins`、`internal/goalservice`、`internal/pluginconfig`、`internal/recordsbuiltins`、`internal/roundhost`、`internal/runhost`、`internal/twcplan` → `internal/services/*`；GO 包名不变。
- 机械更新 12 个 Go 文件的 import；architecture 包路径与依赖 token 改为 `services/<name>`，README、CONVENTIONS 当前路径同步。
- 迁移后路径适配：`repocheck/wiring_test.go` 的 runhost 文件前缀改 `internal/services/runhost/`；`devbuiltins/builtins_test.go` 的 repo root 相对深度从两层改三层（仅测试路径）。
- `repocheck/layering_test.go`：迁移期 allowlist 移除 services 旧路径，13 → 6（仅剩 httpapi、mcp、bus、contractdocs、logging、repocheck）。
- 验证：`gofmt` 无输出、`go vet ./...`、`go test ./...`、`GOOS=linux go build ./...` 通过；default workflow run `20261223-123104-1559` 全节点 ok；CI 结果在提交后记录。

### 切片 5：adapters + support 层迁移（2026-12-23）

- 目录迁移：`internal/httpapi`、`internal/mcp` → `internal/adapters/*`；`internal/bus`、`internal/contractdocs`、`internal/logging`、`internal/repocheck` → `internal/support/*`；GO 包名不变。
- 机械更新 21 个 Go 文件的 import；architecture 包路径/依赖 token、README/CONVENTIONS/CONTRIBUTING 及当前 docs 路径同步；`truss.project/project.json`、timeooout-dev-workflow 的 `plugin.json`/`plugin.py` 中 `go test ./internal/repocheck` 命令改到 support 路径。
- 适配路径：`repocheck_test.go` 自跳路径与运行注释改为 `internal/support/repocheck`；`devbuiltins/builtins.go` 的 doc-sync 命令改到 `./internal/support/repocheck`。
- `repocheck/layering_test.go`：legacyFlatLayer allowlist 6 → 0（表暂留，切片 6 删兼容分支）；全部 28 个 internal 包已在 8 层内。
- 验证：`gofmt` 无输出、`go vet ./...`、`go test ./...`、`GOOS=linux go build ./...` 通过；重新构建/安装 dev-workflow 插件后 default workflow run `20261223-124306-8058` 全节点 ok；CI 结果在提交后记录。

### 切片 6：收口清理（2026-12-23）

- 删除 `layering_test.go` 的 `legacyFlatLayer` 与 `layerOfPackage` 旧扁平路径兼容分支；`TestLayerOwnership` 冻结 `internal/` 顶层只能有 app/adapters/host/services/storage/platform/contract/support 八个目录，并禁止 internal 根下直接放 Go 文件；分组层内路径保持 `internal/<layer>/<pkg>`。
- `repocheck` 包表检查去掉对 repocheck 自身的跳过：`internal/support/repocheck` 现已列入 README 与 architecture 依赖表（标准库），28 个 internal 包全部纳入包清单/依赖表核对。
- 文档：README「结构」按 8 层重排并补全 `support/repocheck`；`docs/architecture.md` 系统总览改为最终分层依赖图，表补 support/repocheck 行，版本头更新为 v2.5.8-alpha（2026-12-23）；CONVENTIONS §2 的分层与依赖方向同步改写。
- 清理当前 Go 注释里的旧扁平路径引用（17 个文件、仅注释/命令路径）。
- 验证：`gofmt` 无输出、`go vet ./...`、`go test ./...`、`GOOS=linux go build ./...` 通过（43 个 Go 包、28 个 internal 包）；default workflow run `20261223-125401-265d` 全节点 ok；CI 结果在提交后记录。
