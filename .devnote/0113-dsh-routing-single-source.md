# 0113 DSH 路由单一事实源与注册表概念收敛

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0113",
  "title": "DSH 路由单一事实源与注册表概念收敛（架构健康 02）",
  "date": "2026-12-30",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 归档说明（2026-12-30）：原稿编号 0112，因仓库已有 0111（hook 安装去重）占用，归档时重编为 0113，并同步顺延正文交叉引用；正文内容未改。

## 背景

0108 落地了 DSH 按项目/会话路由，解决多实例 hook/MCP 串线问题；同时留下了两个可维护性隐患：**路由规则 Go/JS 双实现**，以及**“registry”概念过多、职责边界不清**。

### 现状证据

1. **Go/JS 双实现**
   - Go 侧：
     - `cmd/truss/instance_registry.go` 593 行：`truss.instance/v1` 读写、健康核对、项目根发现、候选匹配；
     - `cmd/truss/dsh_project.go` 256 行：`truss.hook-project/v1` 解析、发现优先级；
     - `cmd/truss/hook_route.go` 249 行：dispatcher、子进程转发、递归守卫。
   - JS 侧：
     - `cmd/truss/assets/dsh-router/index.js` 485 行：独立实现配置/注册表发现和匹配，按 DSH Agent scope 挂载 `truss mcp`。
   - 0108 明确记录：“JS 独立实现与 Go 一致的配置/注册表发现和匹配”。目前 Go 侧有 `dsh_project_test.go`、`instance_registry_test.go`、`hook_route_test.go`，Node 侧有 router mock 测试；但两边没有共享的用例/契约文件，规则改动靠人同时改两处。
   - 容易漂移的规则包括：`cwd`/`workingDirectory` 取值、向上查找 `truss.project/hook.json` 与 `.truss/hook.json` 的优先级、workspace 单项目/多项目歧义、`projectDir` 相对路径解析、`mcp.enabled=false` 不回落注册表、注册表同项目取最新、`TRUSS_INSTANCE_DIR` / `-instance-dir` 覆盖、旧 `--route-by-session` 隐式回退。

2. **“registry”概念分散**

| 名称 | 位置 | 数据/状态 | 使用者 | 风险 |
|---|---|---|---|---|
| 插件注册表 | `internal/storage/registry` | `dataDir/index.json` + `.plugin/` | 安装/调度/HTTP/MCP | 与“项目/实例注册”同名易混 |
| 宿主运行时项目表 | `internal/host/registry.go` | 进程内 `ProjectContext` + token | host/app | 只在宿主进程内，不是持久注册表 |
| 项目注册文件 | `internal/host/registration.go` | `dataDir/projects/<id>/{root.txt,project.token}` | host、CLI 项目列表/删除 | 文件格式读写与 CLI 视图耦合；JS router 又独立读 `root.txt` |
| CLI 项目目录 | `cmd/truss/project_registry.go` | HTTP `/v1/admin/projects` + 离线摘要 | `truss project list/remove` | 与 host registration 双处解析 |
| DSH 实例注册表 | `cmd/truss/instance_registry.go` | 用户级 `~/.truss/instances/<id>.json` | hook dispatcher、MCP router、`truss instance` | 与上面四者都叫 registry，但生命周期/信任边界不同 |

3. **信任与失败语义**
   - `hook.json` 和实例注册表都可以指向项目外 exe/dataDir；0108 已声明“信任边界由用户控制”，但需要更明确地文档化并测试非法配置 fail-closed。
   - 实例注册表有 stale/live 判定、写入回退、healthz pid 等逻辑（0110），与项目注册文件、CLI 项目目录的健康/离线语义不同；命名不清会让后续维护者把健康核对放错层。

## 备选方案

- **A. 保持 Go/JS 双实现，只补文档**：改动最小，但规则一多就会漂移；0108 已经证明两边要同时处理 workspace 根、显式覆盖、`mcp.enabled`、旧兼容等复杂分支。
- **B. JS router 每次调用 Go 二进制做解析**：可以消除双实现，但增加进程启动/路径依赖/沙箱权限问题；DSH router 需要在 Agent 创建时快速决定挂载配置，频繁 spawn 不可取。
- **C. 共享行为契约 + 共享 golden fixture，两边按同一份用例测试；同时收敛 Go 服务层与注册表命名**：不改变现有运行时结构，先让漂移可被测试发现，再逐步把 Go 逻辑下沉到 `internal/services/*`。采用 C。
- **D. 从 Go 生成 JS router 代码**：理论上单一事实源，但需要引入代码生成链、模板和调试成本，当前收益不足；作为未来选项保留。
- **E. 把所有“registry”合并成一个包**：生命周期和信任边界不同（插件安装事实 / 宿主内存状态 / 项目注册文件 / DSH 实例发现），强行合并会制造大包；不采用，改为明确 taxonomy 和共享底层存储。

## 决策

### 1. 共享 DSH 路由行为契约

新增一个与语言无关的 fixture 目录（建议 `internal/services/dshroute/testdata/` 或 `cmd/truss/testdata/dsh-route/`），定义 `truss.dsh-route/v1` 用例格式：

```json
{
  "schema": "truss.dsh-route/v1",
  "cases": [
    {
      "name": "explicit-project-hook-over-registry",
      "cwd": "/work/app",
      "files": {
        "/work/app/truss.project/hook.json": {"dataDir": "/data/app", "mcp": {"enabled": true, "allowWrite": true}},
        "/work/app/truss.project/project.json": {}
      },
      "registry": [],
      "env": {},
      "expect": {"projectRoot": "/work/app", "dataDir": "/data/app", "mcpEnabled": true}
    }
  ]
}
```

首批必须覆盖：

1. 普通项目：`truss.project/hook.json` 命中；
2. workspace 根：`.truss/hook.json` + `projectDir`；
3. 只有注册表：按项目根最深匹配；
4. 同一项目多个注册：取最新注册；
5. workspace 只有一个直接子项目：自动映射；
6. workspace 多个子项目：必须 `-project`/显式配置，否则歧义 fail-closed；
7. `mcp.enabled=false`：不回落注册表，直接跳过 MCP；
8. 非法 `hook.json` / 缺 `dataDir` / exe 不存在：明确错误，不静默换实例；
9. `TRUSS_INSTANCE_DIR` / `-instance-dir` 覆盖注册目录；
10. 旧 `--route-by-session` 在未显式指定时回退 `<--data>/instances`；
11. stale 记录（pid/version 不一致、addr 无应答）不参与有效路由；
12. 递归守卫：路由后的子进程带 `TRUSS_HOOK_ROUTED=1`，不会再次路由。

Go 侧测试和 Node router mock 测试都读取同一批 fixture（Node 侧可直接读取 JSON 或由生成器复制到临时目录），任何一边行为不一致立即失败。

### 2. Go 侧下沉与 JS 侧边界

- Go 领域逻辑迁入 `internal/services/instanceregistry` 与 `internal/services/dshroute`（与 0112 的切片 2/3 一致）；`cmd/truss` 只保留 flag/stdin/stdout 和 `hook install` 输出。
- `internal/services/dshroute` 暴露纯解析/匹配函数（输入 cwd、文件内容、注册表快照、env，输出 route/error），便于 fixture 测试；子进程转发由窄接口注入，避免服务层直接依赖 CLI。
- JS router 仍作为 DSH 运行时适配器保留，但必须：
  - 读取同一 fixture 跑一致性测试；
  - 文件头部注释明确“行为契约来源是 `truss.dsh-route/v1`，修改规则必须同步 Go/JS/fixture”；
  - 只做 DSH Agent scope 挂载、`mcp.enabled` 过滤和 `truss mcp` 启动，不新增独有匹配规则。
- 若未来 fixture 维护成本过高，再评估从 Go 生成 JS 或让 JS 调用 Go 单次解析；当前先以“可测试的一致性”优先。

### 3. 注册表概念 taxonomy

在 `docs/architecture.md` 增加“注册/目录概念”小节，并统一命名：

| 术语 | 唯一实现 | 定位 | 持久化 | 不应承担 |
|---|---|---|---|---|
| 插件注册表（plugin registry） | `internal/storage/registry` | 插件安装事实 | `dataDir/index.json` + `.plugin/` | 项目/实例路由 |
| 宿主项目上下文表（project runtime registry） | `internal/host/registry.go` | 进程内 `ProjectContext`/token | 内存 | 磁盘注册文件格式 |
| 项目注册文件（project registration） | `internal/storage/projectstore`（从 `host/registration.go` 下沉） | `dataDir/projects/<id>/{root.txt,project.token}` | 磁盘 | CLI 输出/HTTP 路由 |
| 项目目录（project catalog） | `internal/services/projectcatalog` | 在线/离线项目摘要、列表/注销 | 读 store + runstore | 文件格式解析 |
| DSH 实例注册表（instance registry） | `internal/services/instanceregistry` | 本机 Truss 实例发现/健康/路由候选 | 用户级 `~/.truss/instances/*.json`（可覆盖） | 项目/插件注册 |

规则：

- 新代码不得在 `cmd/truss` 或 `internal/host` 新增 `*registry.go` 承载可复用格式/匹配逻辑；
- 只有 `internal/storage/registry` 可以叫插件 registry；其他统一用 `catalog`、`projectstore`、`instanceregistry` 等具体名称；
- 项目注册文件读写只允许 `projectstore`；JS router 只读必要字段，不重新实现校验规则（读取失败按 fail-closed 处理并提示）。

### 4. 优先级与失败语义固定下来

路由优先级（从高到低）：

1. 显式 `-dir` 或事件 `cwd` 向上找到的最近 `truss.project/hook.json`；
2. 同一路径层级或工作区根的 `.truss/hook.json`（带 `projectDir`，相对路径相对路由根解析）；
3. 实例注册表（默认用户目录，可由 `TRUSS_INSTANCE_DIR`/`-instance-dir` 覆盖）；
4. 自身 exe + `--data` 兜底。

固定规则：

- 显式配置非法（JSON/schema/路径/exe 不可用）→ 报错，不回落；
- `mcp.enabled=false` → MCP 跳过，不回落注册表；
- 注册表多条命中同一项目 → 取 `updatedAt` 最新；同时间按 `id` 稳定排序；
- 多项目 workspace 无法唯一确定 → 歧义错误，列出候选；
- 注册项不可用（dataDir/exe 不存在、stale、healthz pid/version 不符）→ 不作为有效候选；全部不可用时走兜底或明确失败；
- 路由子进程必须设置 `TRUSS_HOOK_ROUTED=1`，重复路由直接失败/兜底，避免递归。

### 5. 旧兼容与信任边界

- `--route-by-session` 的隐式注册表回退是 0108 的过渡兼容；本决策原计划保留并标记 deprecated，等所有生成的 DSH hook 配置升级且至少一个发布周期无旧调用后再移除。**2026-12-30 后续**：按用户要求不再等待旧兼容退出条件，已直接移除隐式回退；`--route-by-session` 仅保留 `session_id` 的 active round owner 校验，全局入口必须使用 `--route-by-project` + `--instance-dir`。
- 注册表/`hook.json` 可指向项目外 exe；保持“仅信任本机用户控制的注册表/项目配置”的边界，不引入网络广播、不自动信任局域网发现。非法/越界路径按显式配置规则 fail-closed。
- 注册文件不存 token/secret；实例注册表只存 `exe`/`dataDir`/`addr`/`pid`/`version`/`workspace`/`updatedAt` 等发现信息。

## 后果

- **正面**：
  - Go/JS 路由规则由同一套 fixture 锁定，workspace 根、显式覆盖、歧义、`mcp.enabled`、stale 等边界不再靠“两处都记得改”；
  - 注册表 taxonomy 清楚，后续新增项目/插件/实例能力知道该放哪一层；
  - 旧兼容债务有明确退出条件，不会无限期留在主路径；
  - 服务层纯解析函数让路由规则可以表驱动测试，降低 CLI/DSH 实装调试成本。
- **成本与风险**：
  - 需要设计 fixture schema 并改造 Go/Node 测试加载器；
  - 迁移 Go 逻辑到 `internal/services/*` 与 0112 切片耦合，需要分步落地；
  - JS router 与 Go 实现仍有两份代码，fixture 只能保证覆盖到的规则一致，未覆盖分支仍需 review；
- 信任边界仍是“本机用户可信”，不是多租户/远程安全模型；不解决不可信注册表问题。

## 实施进度

- **2026-12-30 taxonomy 已实施**：`docs/architecture.md` 新增 §4.3“注册/目录概念（taxonomy）”，区分插件注册表、宿主项目上下文表、项目注册文件、DSH 实例注册表、DSH 路由双实现，写明命名规则、迁移方向、路由优先级/失败语义、`--route-by-session` 过渡状态与信任边界；并明确 `stale` 记录不参与有效路由尚待实现。
- **2026-12-30 共享 fixture 与一致性测试已实施**：新增 `internal/services/dshroute/testdata/dsh-route/cases.json`（schema `truss.dsh-route/v1`，28 个用例），覆盖显式项目/工作区配置、同层优先级、默认 exe、非法 JSON/schema/未知字段/缺 `dataDir`/缺 exe、`mcp.enabled=false` 不回落、注册表最深/最新/同时间 id 排序、workspace 单项目自动映射与多项目歧义、`TRUSS_INSTANCE_DIR` 覆盖、缺失 exe、stale 过滤与无 `addr` 跳过；Go `internal/services/dshroute/contract_test.go` 与 Node `cmd/truss/assets/dsh-router/router.test.mjs` 读取同一 fixture，CI 增加 `node .../router.test.mjs` 步骤。fixture 路径与相对路径约定见用例根说明。
- **2026-12-30 stale 路由行为已实施**：`instanceregistry.EntryStale` 统一判定（无应答、pid/version 与 `/healthz` 不一致）；Go `ResolveInstanceRoute` 在候选匹配前跳过带 `addr` 的 stale 记录；无 `addr` 的记录无法核对健康状态，也同样不参与路由。JS router 实际挂载改用异步 `resolveSessionRouteAsync` 预检 `/healthz` 并过滤 stale，同步 `resolveSessionRoute` 保留作无健康预检的兼容入口（但同样过滤无 `addr` 记录）。全部候选不可用时 Go dispatcher 走兜底、JS 跳过 MCP。
- **2026-12-30 显式配置 exe 校验**：Go `ReadProjectRoute` 与 JS `readProjectRoute` 对写了 `trussExe` 但文件不存在的显式配置直接报错，不回落注册表；缺省 `trussExe` 仍分别回退 dispatcher 自身 exe / `defaultTrussExe`。相关 hook install 测试补真实 exe 文件。
- **2026-12-30 后续（取消旧兼容）**：按用户要求直接移除旧兼容，不再等待退出条件：
  - 无 `addr` 注册记录不再参与路由（Go `instanceEntryStale`、JS `resolveRegistryRouteFromEntries`/`resolveSessionRouteAsync`）；fixture 所有可路由注册项补 `addr`/`pid`/`version` 与健康响应，并新增 `registry-no-addr-skips` 用例；
  - 删除 `--route-by-session` 隐式回退：移除 `cmd/truss/hook.go` 的旧分支与 `<--data>/instances` 探测、`cmd/truss/hook_route.go` 的 `maybeRouteHookBySession` 包装、`dshroute.MaybeRouteHookBySession` 及对应旧测试；`--route-by-session` 仅保留 `session_id` 的 active round owner 校验；
  - `truss hook install --host dsh` 安装提示、`docs/agent-hooks.md`/`architecture.md`/`cli.md`/`dsh-plugin.md` 同步；`cmd/truss` 路由测试改用一个测试 `/healthz` 服务。
- **剩余**：无（旧 `--route-by-session` 调用方需重载/重启 DSH，使 hook 命令升级为 `--route-by-project --instance-dir`）。

## 验证

- `go test ./internal/services/dshroute ./internal/services/instanceregistry ./cmd/truss` 全通过，且 Go 测试加载 `truss.dsh-route/v1` fixture。
- Node router mock 加载同一 fixture 并通过；`router-js-tests: OK`。
- 真实 DSH/CLI smoke：`truss instance list`、`truss hook --route-by-project`、`truss hook --route-by-session`、`truss hook install --host dsh` 生成物检查。
- 文档：`docs/agent-hooks.md`、`docs/dsh-plugin.md`、`docs/architecture.md`、`docs/cli.md` 更新；`truss docs dsh-plugin` 可用。
- 全量：`gofmt`、`go vet ./...`、`go test ./...`、`go test -race ./internal/... ./twc/... ./cmd/truss`。

## 关联

- 0105（DSH 每项目 hook 配置设计）
- 0108（DSH 实例注册表与按会话 MCP 路由实现）
- 0110（实例注册表 019/020 修复）
- 0112（cmd/truss 边界治理与分层门禁扩展）
