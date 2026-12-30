# 0112 cmd/truss 边界治理与分层门禁扩展

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0112",
  "title": "cmd/truss 边界治理与分层门禁扩展（架构健康 01）",
  "date": "2026-12-30",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 归档说明（2026-12-30）：原稿编号 0111，因仓库已有 0111（hook 安装去重）占用，归档时重编为 0112，并同步顺延正文交叉引用；正文内容未改。

## 背景

2026-12-30 对 `origin/main` `777f221`（`v2.7.9-alpha`）做架构健康检查时确认：`internal/` 的 0094 分层与 `repocheck` 门禁仍然有效，`gofmt`、`go vet`、`go test ./...`、关键包 `-race` 全部通过；但 **`cmd/truss` 已经成长为第二个体量过大的单体，而且完全不在分层门禁里**。

### 现状证据

- `cmd/truss` 非测试代码约 **9,092 行**，含测试约 **12,955 行**。
- 大文件集中：
  - `newproject.go` 775 行
  - `template.go` 758 行
  - `hook.go` 757 行
  - `hook_install.go` 637 行
  - `instance_registry.go` 593 行
  - `project_registry.go` 311 行
  - `dsh_project.go` 256 行
  - `hook_route.go` 249 行
- `cmd/truss` 直接 import 了：
  - `internal/adapters/mcp`
  - `internal/app`
  - `internal/contract/manifest` / `internal/contract/records`
  - `internal/host`
  - `internal/platform/build` / `internal/platform/datadir` / `internal/platform/toolchain`
  - `internal/services/hookconfig`
  - `internal/storage/registry`
  - `internal/support/contractdocs`
  - `sdk/python`
  - `truss-plugins`
  - `twc/project` / `twc/workspace`
- `internal/support/repocheck/layering_test.go` 只遍历 `internal/` 和 `twc/`；`cmd/truss`、`sdk/`、`templates/`、`truss-plugins/` 不在检查范围。`cmd/truss` 可以绕过 `internal/app` 这个“唯一组合根”，直接依赖任意下层包。
- 新功能把领域逻辑继续放在 CLI：
  - `instance_registry.go` 负责 `truss.instance/v1` 读写、stale/live 判定、项目根匹配、路由候选选择；
  - `dsh_project.go` 负责 `truss.hook-project/v1` 解析、workspace/project 发现、优先级；
  - `hook_route.go` 负责 dispatcher、子进程转发、递归守卫；
  - `hook_install.go` 负责 Claude Code / DSH 安装文件与 bundle 生成；
  - `project_registry.go` 负责项目列表/删除的 HTTP 与离线摘要。
- 这些逻辑目前只能被 CLI 测试覆盖（`cmd/truss` 包内覆盖率 53.8%），HTTP、MCP、工作台或未来嵌入式宿主想复用，只能重新实现或反向 import `cmd`（不可行）。

### 问题

1. **第二个组合根**：`cmd/truss` 既做 flag/IO，又做领域发现、文件格式、路由和安装资产生成；`internal/app` 不再是唯一的装配/生命周期入口。
2. **门禁盲区**：0094 的层规则无法阻止 `cmd/truss` 新增对 `internal/host`、`internal/storage`、`internal/platform` 的直接依赖；未来新增命令很容易继续把业务逻辑堆进 `cmd`。
3. **不可复用、难测试**：DSH 路由/实例注册逻辑无法被 MCP 或 HTTP 复用；测试只能通过 CLI 入口或导出函数，边界不清晰。
4. **文件膨胀**：`hook.go`、`hook_install.go`、`newproject.go`、`template.go` 已经超过 600–775 行，继续加功能会进一步耦合协议、文件生成和命令行参数。

## 备选方案

- **A. 维持现状，只补文档说明 `cmd/truss` 也是组合根**：改动最小，但门禁仍然覆盖不到，后续功能会继续堆进 CLI；不可取。
- **B. 一次性把 `cmd/truss` 全部迁入 `internal/`**：方向正确，但一次改动面过大，会同时触碰 hook、模板、构建、安装、注册表、DSH 路由和大量测试，回归风险高。
- **C. 渐进抽取 + `cmd` 门禁**：先建立 `cmd/truss` 的 import allowlist 和基线测试，再按领域切片把可复用逻辑迁入 `internal/services/*` / `internal/storage/*`；`cmd/truss` 只保留参数解析、stdin/stdout、退出码和少量协议入口。采用 C。
- **D. 只拆文件、不迁层**：能缓解单文件过大，但解决不了复用和门禁盲区；作为 C 的附属步骤，不单独采用。

## 决策

### 1. 目标边界

`cmd/truss` 只允许做：

- 命令行参数解析、帮助文本、REPL 命令分派；
- 读取 stdin、写 stdout/stderr、设置退出码；
- 调用 `internal/app`、`internal/services/*`、`internal/storage/*`、`internal/platform/*`、`internal/contract/*`、`twc/*` 的公开入口；
- 启动 `internal/adapters/mcp` 这样的协议入口（仅保留必要的入口胶水）；
- 打包内嵌资源（模板、AGENTS 模板、DSH router 资产）的加载与传递。

`cmd/truss` 不再承担：

- 注册表/实例/项目路由匹配算法；
- `hook.json`、`truss.instance/v1` 等文件格式的解析与校验；
- 项目注册文件（`root.txt` / `project.token`）的读写语义；
- 模板渲染、项目骨架生成、Hook 安装资产的具体生成逻辑；
- 任何可被 HTTP/MCP/嵌入式宿主复用的业务规则。

### 2. 目标包划分

| 新/调整包 | 承接内容 | 依赖方向 | 说明 |
|---|---|---|---|
| `internal/services/instanceregistry` | `truss.instance/v1` 读写、心跳/健康核对、stale 判定、项目根发现、候选匹配、实例视图 | `platform/datadir`、`contract`、`twc/project`、`support` | 不 import `cmd`、`host`、`adapters`；CLI/HTTP/MCP 共用 |
| `internal/services/dshroute` | `truss.hook-project/v1` 解析、显式配置优先级、注册表路由、dispatcher 参数/子进程调用计划 | `services/instanceregistry`、`twc/project`、`platform`、`contract` | 子进程执行可保留在 `platform` 或 `services` 的窄接口，避免 `cmd` 直接拼路径 |
| `internal/storage/projectstore` | `dataDir/projects/<id>/{root.txt,project.token}` 的读写/列表/删除；项目注册文件格式的唯一实现 | `platform/datadir`、`twc/project` | 从 `internal/host/registration.go` 下沉；`host`、CLI、MCP 共用，避免三处解析 |
| `internal/services/projectcatalog` | 在线/离线项目摘要、列表、注销/活动 run 检查、选择器解析 | `storage/projectstore`、`storage/runstore`、`contract`、`twc` | 与 `plugincatalog` 对齐；`host`/CLI 通过它读项目视图 |
| `internal/services/projecttemplates` | `quickstart`/`new` 模板选择、文件清单、渲染与校验 | `contract`、`twc/project`、`templates` | `cmd` 只负责输出路径与提示；模板数据仍由 `templates/` 或嵌入资源提供 |
| `internal/services/hookinstall` | Claude Code / DSH 安装文件、bundle 资产生成、`truss-dsh-setup.md` 生成 | `services/dshroute`、`platform/datadir`、`contract` | 文件系统写入走 `datadir`/`os.Root` 风格约束；资产模板可留在 `cmd/truss/assets` 作为嵌入数据由服务读取 |

> 包名可在实施时微调，但**归属层必须是 services/storage**，不能继续放在 `cmd/truss`；`internal/host` 只保留进程内 `ProjectContext`/token/运行时状态，不再拥有项目注册文件的格式实现。

### 3. 扩展分层门禁

在 `internal/support/repocheck/layering_test.go` 增加 `cmd/truss` 规则：

1. 只检查非测试 `.go` 的 import；
2. 允许：
   - `internal/app`
   - `internal/adapters/mcp`（仅 `truss mcp` 入口）
   - `internal/contract/*`
   - `internal/services/*`
   - `internal/storage/*`
   - `internal/platform/*`
   - `internal/support/*`
   - `twc/*`
   - `sdk/*`、`truss-plugins`、`templates`（资源/公开 SDK）
3. 禁止：
   - `internal/adapters/httpapi`（HTTP 入口只应由 app 装配）；
   - `internal/host`（完成 `projectstore`/`projectcatalog` 下沉后）；
   - 任何未登记的新 `internal/*` 包（新增必须同步更新本 devnote 与门禁表）。
4. 迁移期先登记当前基线允许清单（精确到包），每完成一个切片就删掉对应项；切片 5 后禁止残留旧依赖。
5. 失败信息包含文件、源包、目标包、所属层和“应改用的服务包”提示。

### 4. 文件拆分（与迁移同步，不做大爆炸）

优先按职责拆文件，不强行拆包：

- `hook.go`：只保留事件协议、决策、输出编码；`hook_route.go`、`hook_install.go` 分别承接路由与安装；
- `newproject.go` / `template.go`：模板数据、文件清单、渲染、提示输出分开；
- `project_registry.go`：HTTP 调用与离线摘要分开，摘要模型进 `projectcatalog`；
- `instance_registry.go`：文件格式/读写、健康核对、路由候选匹配分文件，最终整体下沉。

### 5. 迁移切片

| 切片 | 内容 | 验收重点 |
|---|---|---|
| 0 | 基线：导出 `cmd/truss` import 清单，加门禁 baseline allowlist；补现有 CLI 行为 characterization tests | 门禁通过；现有测试全过；不改行为 |
| 1 | `storage/projectstore` + `services/projectcatalog`：从 `host/registration.go` 下沉文件读写；`host` 与 `cmd/truss/project_registry.go` 改用共享实现 | `project list/remove`、离线摘要、活动 run 409、root.txt/token 兼容测试 |
| 2 | `services/instanceregistry`：迁移实例注册表读写、stale/live、项目根匹配、候选排序；`cmd/truss/instance_registry.go` 变薄 | `instance list/register/unregister`、healthz pid、stale 判定、写入回退测试 |
| 3 | `services/dshroute`：迁移 `hook.json` 解析、优先级、dispatcher 路由；`hook_route.go`/`dsh_project.go` 变薄 | Go 路由测试、workspace/多项目歧义、旧 `--route-by-session` 兼容、递归守卫 |
| 4 | `services/hookinstall` + `services/projecttemplates`：迁移安装资产生成和 `newproject` 渲染 | Claude/DSH 安装快照、`quickstart` 输出、`-project`/workspace 行为 |
| 5 | 删除迁移期 allowlist，启用严格 `cmd` 门禁；更新 `docs/architecture.md` 包表与 `README` 包结构 | 门禁通过；无 `cmd -> host` 新依赖；全量测试/race/跨平台构建 |

每个切片必须保持 CLI 输出、JSON 字段、退出码、dataDir 文件格式不变；行为回归由现有测试 + 新服务层测试兜底。

## 后果

- **正面**：
  - DSH 路由/实例注册/项目目录逻辑成为服务层能力，可被 HTTP、MCP、工作台、未来嵌入式宿主复用；
  - `cmd/truss` 体量下降，协议/参数/输出与业务规则分离，测试可在服务层做细粒度覆盖；
  - 分层门禁覆盖 `cmd/truss`，防止“第二组合根”继续扩张；
  - 项目注册文件格式只有一个实现，消除 host/CLI 两处解析漂移风险。
- **成本与风险**：
  - 迁移期需要维护 baseline allowlist 和少量兼容包装；
  - `internal/host/registration.go` 下沉会触碰 host 与 CLI 的 import，需要同步更新测试和文档；
  - DSH 路由对路径、环境变量、stdin/stdout、退出码非常敏感，必须用现有测试和 golden 用例锁定行为；
  - 不改变任何对外契约，避免与 0105/0108 的 DSH 路由行为同时变更。
- **明确不做**：
  - 不重写 DSH 路由规则（规则变更放 0113）；
  - 不引入新的第三方依赖；
- 不把 `templates/`、`sdk/` 搬进 `internal`；
- 不一次性重排 `internal/` 目录。

## 实施进度

- **2026-12-30 slice 0 已实施**：新增 `internal/support/repocheck/cmd_boundary_test.go`：检查 `cmd/truss` 非测试 Go 文件的直接 import——允许 `internal/app`、`internal/adapters/mcp`（入口胶水）、`internal/{contract,services,storage,platform,support}/*`、`twc/*`、`sdk/*`、`truss-plugins`、`templates`；禁止 `internal/adapters/httpapi` 与未登记 internal 顶层包；迁移债务基线暂只登记 `internal/host`（slice 1 下沉 projectstore/projectcatalog 后移除，测试会提醒删除基线条目）。服务层迁移（slice 1–5）尚未开始。
- **2026-12-30 slice 1 已实施**：项目注册文件下沉——新增 `internal/storage/projectstore`（注册读写/列表/移除/`ProjectIDFor`，唯一格式实现）与 `internal/services/projectcatalog`（`ProjectSummary` 离线摘要/`ResolveProjectIDArg`）；`internal/host` 保留兼容包装并改用共享实现；`cmd/truss/project_registry.go` 改用 projectstore/projectcatalog，`cmd/truss` 不再 import `internal/host`，门禁债务基线清空；`docs/architecture.md` 包表/依赖表与 README 包列表同步。
- **2026-12-30 slice 2 已实施**：新增 `internal/services/instanceregistry`（实例注册表读写/健康核对/视图/项目根发现/候选排序）；`cmd/truss/instance_registry.go` 变薄为兼容包装，路由匹配函数暂留 CLI 侧等待 slice 3 下沉 `dshroute`；`docs/architecture.md` 包表/taxonomy 与 README 包列表同步。
- **2026-12-30 slice 3（路由部分）已实施**：新增 `internal/services/dshroute`（`truss.hook-project/v1` 解析/发现/显式优先级、实例候选匹配、workspace 歧义与路径校验）；`cmd/truss/dsh_project.go` 变薄为类型/函数包装，`instance_registry.go` 路由匹配改调服务；`hook_route.go` 的 dispatcher/子进程胶水暂留 CLI。JS router 仍是独立实现，共享 fixture 归 0113。
- **2026-12-30 slice 4a 已实施**：新增 `internal/services/hookinstall`（Claude Code/DSH 设置合并、bridge/router bundle 与安装提示生成、DSH 项目路由配置安装）；`cmd/truss/hook_install.go` 只保留 `runHookInstall` CLI 入口与薄包装，router JS 资产仍内嵌在 CLI 并传参给服务。slice 4b（`projecttemplates`）待做。
- **2026-12-30 slice 4b 已实施**：新增 `internal/services/projecttemplates`（默认 project/workspace 字节、治理模板、`NewProjectFiles` 骨架组装、workflow 行渲染）；`cmd/truss/newproject.go` 与 `roadmap.go` 改为调用服务，内嵌资产与文件系统安全写入仍留在 CLI。
- **2026-12-30 slice 5 收尾**：`cmd/truss` 严格 import 门禁启用且迁移债务基线为空（不再依赖 `internal/host`）；`docs/architecture.md` 包表/依赖表/taxonomy 与 README 包列表已补齐 `projectstore`、`projectcatalog`、`instanceregistry`、`dshroute`、`hookinstall`、`projecttemplates`；全量验证见 ROADMAP 最近提交。
- **CLI 边界说明**：内嵌资产与交互输出作为 CLI 入口胶水保留在 `cmd/truss`；领域解析/生成/匹配逻辑、hook dispatcher 与模板归档 export/import 均已下沉 services/storage。
- **2026-12-30 后续收口**：`hook_route.go` 的 dispatcher/子进程调用计划已下沉 `internal/services/dshroute/dispatcher.go`（进程执行通过 `ForwardFunc` 注入，CLI 仅保留事件 glue 与 `runHookChild` 可替换入口）；`template.go` 的模板归档 export/import 编排已下沉 `internal/services/projecttemplates/template.go`，文件系统安全 helper 通过 `Deps` 注入，CLI 仅保留命令分派与 helper 装配。
- **2026-12-30 服务直接单测**：为 `internal/storage/projectstore`、`internal/services/{projectcatalog,instanceregistry,dshroute,hookinstall,projecttemplates}` 新增直接 `*_test.go`，覆盖注册文件读写/移除与数据保留、离线摘要/ID 解析、注册表读写/健康检查、路由配置优先级/路径校验/dispatcher、hook 事件清理/安装、项目骨架生成与 commit 文件系统 helper；不再只靠 CLI 包装间接覆盖。

## 验证

- 每个切片：`gofmt -l .`、`go vet ./...`、`go test ./...`、`go test -race ./internal/... ./twc/... ./cmd/truss` 全通过。
- `internal/support/repocheck` 新 `cmd` 门禁通过，且失败用例能正确报出违规 import。
- 专项：`truss project list/remove`、`truss instance list/register/unregister`、`truss hook --route-by-project` / `--route-by-session`、`truss hook install --host dsh/claude-code`、`truss quickstart` 的现有测试与真实二进制 smoke 全部通过。
- 文档：`docs/architecture.md` 包表、`README.md` 包结构、`CONVENTIONS.md` 分层说明同步；`truss project check .` 通过。

## 关联

- 0094（internal 分层与门禁）
- 0105（DSH 每项目 hook 配置）
- 0108（DSH 实例注册表与 MCP 路由实现）
- 0113（DSH 路由单一事实源与注册表概念收敛）
- 0114（可维护性基线与文档校验）
