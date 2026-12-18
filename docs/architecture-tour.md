# Truss 架构速览（一页纸）

> 对应版本：v2.0.0-alpha（最后核对 2026-12-18）
>
> 目的：不用翻多份文档，就能回答「现在有什么、一条请求怎么走、哪些还没接」。
> 更细的细节见 `docs/architecture.md`、各 `.devnote/`；进度与里程碑只看 `ROADMAP.md`。

## 1. 一句话与三层

**Truss 是项目治理与架构维护的脚手架 + 多插件协作运行时。**

```text
TWC（规格 / 契约 / 检查）          项目与工作区 schema、workflow、project check
      ↓
Gate / Repair（确定性校验 / 修复）   清单规则 M-*、图规则 G-*、带代价修复
      ↓
Core（工作区 / 调度 / 能力网关 / 运行时）   安装、启停、调用、隔离、审计
```

- **不是 Agent 平台 / 会话编排者**：宿主／会话主导，Truss 只做状态、契约、校验；
- **Core 不含 LLM**；TWC L1 也不含 LLM；概率规划（TWC L2/L2.5）属于 v3；
- 多会话采用检查点模式（`round start/finish` + stateVersion）；lease 后置（尚未实现）。

## 2. 现在落地了什么（v2.0.0-alpha）

| 能力 | 状态 |
|---|---|
| v1 地基：Gate/Repair、exec 调度、能力网关、安装/卸载、演示页 | 已完成 |
| TWC L1：`twc/v1` 的 ProjectSpec / WorkflowDAG / GapPluginSpec / TemplateContract + `truss project check` | 已完成 |
| 工作区：WorkspaceSpec + `truss workspace check`、仓库自举 `truss.workspace/` | 已完成 |
| M20 运行时：启动时发现/创建默认工作区、`shared/` 共享区、`workspace:` 逻辑根（`workspace.read/write`） | 部分（`project:`/`run:` 根、`runs/` 接网关、`permissions` 生效未做） |
| M23 插件配置：`manifest.declared.config`（M-023）→ 合并（默认 < 工作区 < 项目）→ `TRUSS_PLUGIN_CONFIG` → `sdk.Config()` | 已完成 |
| M21 依赖语义：安装允许缺硬依赖（`gate.CheckInstall`）；启动时激活检查（缺依赖插件标 failed）；按需打开（`POST /v1/plugins/{id}/open`，启动硬依赖闭包） | 已完成 |
| M21 工作流引擎：`internal/workflow` 拓扑执行、`${node.output}`、builtin 钩子、skip/abort、超时、`runs/<id>/` | 引擎完成；**宿主入口/scheduler 调用桥未接** |
| TWC 自举：仓库根 `truss.project/`；`project check` + `repocheck` 双重自检 | 已完成 |
| MCP 只读治理面、M30 多会话协议、跨插件调用（M22）、wasm（M10）、共享缓存（M12）等 | 未开始 |
| TWC L2/L2.5、dev-workflow 模板（M25）、builtin 执行器 | 未开始 |

（测试数量、体积等基线与详细待办见 `ROADMAP.md` 顶部与 §1/§2。）

## 3. 目录：三个圈

```text
工作区 / 项目（内容，可进 git）              运行时数据目录（默认 ./.truss）
├── truss.project/                           ├── index.json        安装记录
│   ├── project.json     ProjectSpec         ├── admin.token
│   ├── workflow.dag.json                    ├── .plugin/<name>-<ver>/
│   ├── gap-plugins/*.json                   ├── .data/<publisher>/<name>/   plugin: 根
│   └── templates/*.json                     ├── .log/<会话>/
├── truss.workspace/workspace.json           ├── .toolchain/
├── shared/               workspace: 根       ├── src/   粘贴构建源码
├── runs/<run-id>/        input/shared/out/tmp└── .temp/ 构建临时区
└── 源码 / 文档
```

- 仓库自身就是自举样例：根上有 `truss.project/`（`project check` 通过）与 `truss.workspace/`（含项目 `truss → .`）；
- `.truss/` 只装运行时状态，不再承载项目/工作区配置；
- 能力路径支持逻辑根：`plugin:`（缺省）→ 插件私有数据，能力 `fs.*`；`workspace:` → `shared/`，`workspace.read/write`；`project:` → 项目根，`project.read/write`；`run:` → 当前运行目录 `runs/<id>/`，`run.read/write`。

## 4. 包地图（依赖只向下）

```text
cmd/truss
  └─ internal/app          组装点：启动顺序、栈重建、工作区发现、配置注入
       ├─ httpapi          HTTP 路由 + 内嵌页（只编解码）
       ├─ capability       能力网关（策略 + 逻辑根 + 路径约束 + 审计）
       ├─ pluginconfig     插件有效配置合并
       ├─ scheduler        插件分层启停 + 激活依赖检查
       ├─ runtime          Runtime 接口 + exec 实现
       ├─ registry         安装记录 / zip / 哈希
       ├─ logging          会话日志 / 崩溃现场
       └─ manifest / project / workspace

算法内核：manifest → graph → gate → repair
构建：build → manifest；toolchain（标准库）
TWC L1：project（schema + project check）
        workspace（→ project；WorkspaceSpec/check、默认工作区、运行目录）
        workflow（→ project, workspace；DAG 执行引擎）
配置：  pluginconfig（→ manifest, project, workspace）
自检：  internal/repocheck（go test 门禁）
```

纪律：算法层不 import 网络/进程/WASM；scheduler 不依赖具体运行时；HTTP 不承载业务逻辑。

## 5. 五条流

**启动**
`dataDir → .lock → 监听（端口顺延）→ registry → logging → 工作区（cwd 向上找 truss.workspace/；没有则创建同级 workspace/）→ admin.token → stack.load：读已安装清单 → 每插件令牌/配置/runtime → Host（含 workspace: 根）→ scheduler.New（激活依赖检查）→ HTTP serve`
**按需打开**：`POST /v1/plugins/{id}/open` → `scheduler.Open`：计算硬依赖闭包，按层启动未运行的插件、复用已运行实例；页面有「打开」按钮。启动时不再自动启动已安装插件（M21）。

**安装**
`zip → registry.InstallZip → gate.CheckInstall（M/G 规则；缺硬依赖/G-002/G-003 不再阻塞）→ 落盘 .plugin/.data + index.json → stack.load 重建`

**能力调用**
`SDK /v1/capability（X-Truss-Token → 令牌解析插件身份）→ 逻辑根解析（plugin:/workspace:）→ 能力检查（fs.* / workspace.*）→ 路径/链接约束 → 执行 → capability.call 审计`

**插件配置**
`manifest.declared.config 默认 < 工作区 pluginDefaults < 项目 project.json 的 plugins.<id>.config → pluginconfig.Resolve → TRUSS_PLUGIN_CONFIG → sdk.Config()`

**工作流（尚未接入口）**
`project check / workspace check → workflow.Run(dag)：拓扑顺序 → 插件节点（Caller）或 builtin 节点 → ${node.output} 输入绑定 → onFailure abort/skip → 运行目录 runs/<id>/{input,shared,output,tmp}`

## 6. 常用命令

```bash
go test ./...                              # 含机械门禁
go test ./internal/repocheck               # 文件头/文档头/包表/自举检查
go vet ./...

truss project check [-json] [目录]          # 向上找 truss.project
truss workspace check [-json] [目录]        # 向上找 truss.workspace；级联项目
truss build --out <目录> <源码目录>          # 构建插件包
truss                                      # 启动本地宿主（默认 127.0.0.1:7777）
```

## 7. 这次 v2 改动对应的 devnote

| 主题 | devnote |
|---|---|
| 多插件协作运行时与工作区（总方向） | 0015 |
| `plugin.call` 可选 / 两种协作写法 | 0016 |
| TWC 定位与分层 / 自举 | 0017 |
| dev-workflow 自举方向 | 0018 |
| 多会话协议、自描述目录 | 0019 |
| TWC L1 首批 schema | 0022 |
| TWC 自举：仓库 `truss.project/` | 0023 |
| 工作区配置 WorkspaceSpec | 0024 |
| M20 运行时：默认工作区/共享区/`workspace:` 根 | 0025 |
| M23 插件配置 | 0026 |
| M21 工作流引擎 | 0027 |
| 安装容忍缺依赖 + 激活检查 | 0028 |

## 8. 已知断点（最容易被问到）

1. `internal/workflow` 还没被 HTTP/CLI 调用，也没有 scheduler 插件调用桥；
2. `project:` / `run:` 逻辑根已提供；并发多 run 的能力隔离尚未实现（当前进程级单活动运行）；
3. 按需打开插件 = 启动依赖闭包未实现（启动时仍启动全部已安装插件，缺依赖的标 failed）；
4. 项目 `activate` 闭包检查、TWC L2/L2.5、MCP 治理面、`round` 协议未做；
5. exec 隔离是「约定 + 审计」，wasm 强制隔离在 M10。
