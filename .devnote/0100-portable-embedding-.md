# 0100 便携嵌入形态、项目插件分发与 Truss 开发包

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0100",
  "title": "便携嵌入形态、项目插件分发与 Truss 开发包",
  "date": "2026-12-24",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-24
- 状态：已定，待实现（分阶段；不改变当前收口与 beta 主线）
- 相关：0094（internal 分层）、0096（插件 Web UI 随插件包分发）、0098（round access）、0099（工作台/登录）、0078（单 exe 起步与内嵌模板/插件）
- 修订：2026-12-25 补充“本地完整版 / 分发版（cli-only）”构建分离（§1.3），分发版不包含工作台。

## 背景

Truss 当前的发布形态只有一个（或按平台各一个）单 exe：

- 用户下载 exe 后运行 `quickstart` / `serve` / `plugin` 等命令；
- 第一方插件 `dev-workflow` / `site-workflow` / `cr-ledger` 以内嵌源码 + Python zip 方式通过 `--builtin` 安装；
- 项目里可以有 `truss.project/`、`workflows/`，插件源码可以作为项目的一部分（如 `plugins/` 或 `truss-plugins/`），但打包产物（插件 zip）与 Truss 本体是分开的；
- 调度器、运行时、capability、bus、插件运行时实现目前主要在 `internal/` 下（如 `internal/platform/runtime`、`internal/platform/scheduler`、`internal/platform/capability`、`internal/support/bus`）；
- `sdk/` 提供 Python / Go / wasm 插件 SDK，但很多内容仍内嵌在仓库/二进制中，没有作为独立开发包随 release 发布；
- 默认 dataDir 是 exe 同级 `.truss`（可由 `TRUSS_DATA` 覆盖）；同一个 dataDir 只允许一个宿主（`LockDataDir`）。

实际使用中暴露出几个需求：

1. **便携式 Truss 有意义**：可以不安装、不改 PATH，直接把 Truss 放进项目目录或 CI，项目自己固定版本；也可以作为绿色便携包随项目/工具分发。
2. **项目自带插件时如何分发**：插件的源码属于项目，但插件产物/Truss 本体需要明确的打包边界，不能把 exe/二进制/数据目录随便混进项目仓库。
3. **开发包比 exe 本身更有长期价值**：如果 Truss 定位是 AI infrastructure，开发者不仅需要运行 exe，还需要用 Truss 的插件 SDK、调度器和运行时去写插件、构建自己的工作流，甚至把调度器/运行时嵌进自己的程序。
4. **当前 `internal/` 包不能被外部 Go 模块 import**：要让外部开发者“使用 Truss 的调度器和运行时”，必须设计公开 API 门面，不能直接暴露 internal 实现。
5. **本地使用与对外分发需要的界面不同**：本地自用/开发需要工作台等控制面便于观测与操作；随项目或最终用户分发的版本应尽量精简，只保留 CLI 与运行所需核心能力即可。

## 备选方案

A. 只维护单 exe + 全局安装/PATH：
- 简单，但不利于项目级版本固定、离线/CI、便携分发；也无法形成 SDK/生态；排除为主方案（仍保留为可选安装模式）。

B. 每个项目把自己的 Truss exe、插件、运行时源码全部打进仓库并重编：
- 仓库膨胀、版本漂移、许可证/平台产物重复、升级困难；不采用。

C. 便携二进制 + 独立开发包 + 后续公开可嵌入运行时门面（采用）：
- exe 仍是默认入口与 reference host；
- 项目可以使用项目级/便携版 Truss 并固定版本；
- release 同时提供插件 SDK/模板/schema/文档开发包；
- 逐步抽出公开的运行时/调度器 Go 门面，供外部程序嵌入；
- 所有形态共享同一套核心实现与测试。

D. 直接移动大量 `internal/` 包为公开包以暴露全部能力：
- 公共契约面过大，兼容压力和后续重构成本高；不采用。

## 决策

采用 C，分三层交付：**便携进程级嵌入 → 插件 SDK 开发包 → 可嵌入式运行时 API**。同时明确项目/插件/便携发布的打包边界。

### 1. 便携式 Truss（进程级嵌入）

目标：Truss 可被放进项目或独立便携目录，不安装、不依赖 PATH、可固定版本。

#### 1.1 分发形态

- Release 提供各平台/架构的 zip/exe（当前已有方向），用户可解压到任意**单一规范目录**：
  ```text
  Truss/
    truss.exe / truss
    .truss/        # 默认 dataDir（便携数据）
  ```
- 也支持放项目工具目录，例如：
  ```text
  my-project/
    tools/truss/truss.exe
    truss.project/
    ...
  ```
- 推荐项目级固定版本方式（后续实现/文档化，不在仓库默认提交二进制）：
  - 项目 README/脚本写明 Truss 版本（或后续提供 `truss.lock`/版本清单）；
  - 首次使用由脚本下载对应 release 到固定工具目录/缓存并校验 SHA256；
  - hook/MCP/agent 配置使用该 exe 的**绝对路径**，不依赖 PATH；
  - CI 使用同一版本产物，而不是 latest。

#### 1.2 dataDir 与实例语义

- 便携文件夹模式：默认 dataDir = exe 同级 `.truss`，随目录移动；作为 HMCL 式绿色包，数据与工具在一起。
- 项目内放 exe 模式：默认 dataDir 也会落在 exe 同级，容易进仓库；必须明确选择：
  - 写入项目内 `.truss` 并 `.gitignore`（项目隔离数据）；或
  - 用 `-data` / `TRUSS_DATA` 指向用户目录/外部缓存（避免仓库变大、避免密钥/运行记录进 git）。
- 同一个 dataDir 仍由 `LockDataDir` 保证单宿主；`serve -daemon` 仍做 PID/addr 健康检查。
- 多个项目各带一份 exe 会自然形成多个 dataDir/多个实例：
  - 这是“项目隔离”模式，允许；
  - 若需要“一个常驻宿主服务多个项目”，应使用单一规范 exe + 共享 dataDir，不要复制多份 exe；
  - 文档明确两种模式，避免用户误以为复制 exe 仍连同一个宿主。
- 客户端命令应读取同一 dataDir 的 `truss.addr`（0099 范围），避免非默认端口连接失败；其中 `truss workbench` 仅在本地完整版提供，分发版不包含（见 §1.3）。
- 升级便携 exe：先 `truss stop`，替换 exe/目录，保留 dataDir；旧项目不要求跨版本数据兼容（正式版前），但稳定版后按版本策略处理。

#### 1.3 本地完整版与分发版分离（cli-only）

目标：**本地使用的 Truss 与对外分发的 Truss 使用不同的构建产物**，分发版不需要工作台，保留 CLI 与运行所需核心即可。

- **本地完整版（full / local）**：面向开发者、维护者和本机 agent 协作。包含 CLI、宿主、插件运行时，以及 0096 插件 Web UI 与 0099/0101 工作台（`/workbench` 页面、ticket/cookie 会话、`/v1/workbench/*` 控制台/审批/SSE/Hooks 配置、`truss workbench` 命令等）。继续作为仓库默认构建的 `truss(.exe)`。
- **分发版（dist / cli-only）**：面向随项目分发的便携包、最终用户便携包与 CI。**只需要 CLI 与运行宿主/工作流/插件所需的核心能力**；不包含工作台：
  - 不注册 `/workbench` 与 `/v1/workbench/*`（含 ticket/cookie 会话、控制台、审批/SSE/Hooks 配置等）；
  - 不编译/不嵌入工作台前端资源；
  - 不提供 `truss workbench` 命令与帮助入口（若被调用则明确提示“本构建不包含工作台”，不能半可用或崩溃）；
  - 保留 CLI 依赖的宿主/HTTP 与本地控制面（`serve`、`run`、`plugin`、`status`、`hook`、`mcp` 等所需端点），不能因为去掉工作台而破坏 CLI 本身。
- 边界与实现约定：
  - 两个变体共享同一套核心实现、版本号与插件兼容契约，不维护两套运行时；差异集中在 `cmd/truss` 入口、HTTP 路由注册与资产 embed 边界，用构建期裁剪（构建标签或独立入口）实现，避免把 `//go:build` 分散到业务包。
  - 0096 插件 Web UI 与 0099/0101 工作台是独立能力：本轮明确的是**分发版不含工作台**；插件 Web UI 是否随某类分发包提供，按项目/插件需求单独决定，不默认与工作台绑定。
  - 两种产物使用可区分的文件名（例如本地完整版保持 `truss(.exe)`，分发版使用 `truss-cli(.exe)` 或 `truss-dist(.exe)`，具体命名实现时定），并在 `version`/`help` 输出与 release 资产说明中标注构建变体，避免混用或误以为丢功能。
  - 开发包（SDK）本身不依赖工作台；插件开发与构建在分发版 CLI 上同样可用。

### 2. 项目内插件与打包边界

#### 2.1 仓库内

- 项目仓库保留插件**源码**，例如：
  ```text
  my-project/
    truss.project/
    plugins/my-plugin/
      plugin.json
      plugin.py / main.go
      ui/
    workflows/
  ```
- `truss.project/` 是治理契约，不是可执行包；
- 插件通过 `truss build` 生成插件 zip，再 `truss plugin install` 安装到宿主；
- 不要把 `truss` 二进制、插件构建产物、dataDir 默认提交进 git；
- `truss template export` 只导出模板/源码，不导出 Truss 二进制和运行数据（沿用现有规则）。

#### 2.2 最终用户便携包

当项目要发布给最终用户时，可以生成“项目分发包”：

```text
MyApp-vX-release-<os>-<arch>/
  truss(.exe)
  plugins/
    my-plugin-<version>.zip
  install.ps1 / install.sh      # 可选：首次安装插件/创建快捷方式
  README.md / LICENSE / NOTICE
  SHA256SUMS
```

- 首次运行/安装脚本把预构建插件安装到 dataDir；
- 分发包里的 `truss(.exe)` 使用**分发版（cli-only）**构建，不包含工作台；最终用户通过安装脚本 + CLI 使用与运维插件/工作流；
- 插件 UI（0096）资源打在插件 zip 的 `ui/` 内，不放进 Truss 本体；
- 插件版本与 Truss 版本在 manifest `requiresTruss` 中约束，发布清单记录兼容组合；
- 平台相关插件（exec 二进制）按平台打包；wasm 跨平台复用；Python 插件仍需宿主准备 Python 运行时，若要完全免依赖优先使用 wasm/exec 或内置运行时；
- 只有专用发行版才考虑把插件 `go:embed` 进 Truss 单 exe；普通项目不把插件编译进 Truss 本体，避免插件升级与 Truss 发布强耦合。

### 3. Release 开发包（SDK）

release 不再只提供 exe，还提供独立开发包资产，例如 `truss-sdk-<version>.zip`：

```text
truss-sdk/
  manifest.schema.json
  sdk/
    python/truss_sdk.py
    go/            # 插件 SDK / 示例
    wasm/          # wasm SDK / 示例
  templates/
    plugin-python/
    plugin-go/
    plugin-wasm/
  examples/
    hello-plugin/
  docs/
    manifest.md
    sdk-capabilities.md
    cli.md / mcp.md
  LICENSE / NOTICE / SHA256SUMS
```

原则：

- 开发包与 exe 使用同一版本号和校验和；
- 先覆盖插件开发（Python/Go/wasm SDK、模板、示例、schema、文档）；
- Python SDK 目前内嵌在二进制中，应同时作为独立文件随开发包发布，便于插件项目引用/阅读；
- 文档明确插件开发路径：写 manifest → 实现 tool → `truss build` → `truss plugin install` → 在项目（CLI）或本地完整版工作台使用；
- Go 用户可以通过 Go module tag 引用公开包，但**不能依赖 `internal/...` 路径**。

### 4. 可嵌入的运行时/调度器 API（后续阶段）

为了让外部 Go 程序真正使用 Truss 的调度器和运行时，而不是把 exe 当子进程调用：

#### 4.1 公开门面而非暴露 internal

新增顶层公开包（或 `pkg/`），保持 `internal/` 为实现细节，例如：

```text
github.com/TimeOoout/truss/runtime
github.com/TimeOoout/truss/scheduler
github.com/TimeOoout/truss/capability
github.com/TimeOoout/truss/bus
```

门面只导出最小必要 API：

- `runtime.New(Options{...})`：dataDir、插件/工具注册、capability、审批策略、logger、事件回调等注入；
- 加载/运行 workflow 或内存 DAG：`RunWorkflow(ctx, dag, inputs)`、取消/关闭、事件/结果；
- 插件注册/调用入口；
- 不依赖 HTTP Host、admin token、CLI 全局状态、固定端口；不要求先 `truss serve`。

内部 Host/CLI 也复用同一公开门面（或同一核心），禁止产生两套运行时实现。

#### 4.2 稳定性与兼容

- alpha/beta 阶段可以先提供实验性门面并标注 API 可能变化；
- 首个正式稳定版前冻结公开 API，之后按动机版本兼容规则处理；
- 公开包需要独立文档、最小示例、嵌入场景 E2E、与主程序同源测试；
- 不把全部 internal 包公开；未进入门面的内部结构保持可变。

#### 4.3 顺序

1. 先做插件 SDK 开发包（低风险、马上可用）；
2. 再抽 `runtime/scheduler` 公开门面与嵌入示例；
3. 需要时再评估 Python/其他语言绑定（优先通过 Host HTTP/MCP/插件协议，不急于原生绑定）。

## 实施切片

切片 1（低风险，beta 前后均可）：

1. release 增加 `truss-sdk-<version>.zip`（SDK/模板/schema/示例/文档）与校验和；
2. 文档补“便携使用”“项目内放 exe 的 dataDir/单实例选择”“项目自带插件的构建/安装/分发”“最终用户便携包结构”；
3. hook/MCP/agent 配置使用绝对路径；客户端读取 `truss.addr`（`truss workbench` 仅本地完整版）；
4. 增加本地完整版 / 分发版（cli-only）两个构建目标与产物命名/校验和；分发版裁剪工作台资产、路由、`truss workbench` 命令并补 smoke 测试（CLI 完整可用、访问工作台明确不可用）；CI 同时构建两版。

切片 2（项目/插件分发工具）：

1. 可选的项目分发打包脚本/命令：收集指定平台 Truss exe + 构建好的插件 zip + 安装脚本 + 许可/校验和；
2. 可选版本固定辅助（`truss.lock` 或模板脚本），下载/校验指定 release。

切片 3（可嵌入运行时）：

1. 设计并实现顶层 `runtime`/`scheduler` 公开门面，Host 复用；
2. 提供最小嵌入示例与文档；
3. 补 API 兼容测试与稳定版冻结说明。

## 后果

- Truss 的发布形态从“只有 exe”扩展为：
  - 本地完整版 exe：CLI + 宿主 + 插件运行时 + 插件 Web UI/工作台控制面（供开发/本地使用）；
  - 分发版 exe（cli-only）：CLI + 运行/治理所需核心，不包含工作台（供随项目分发、最终用户便携包与 CI）；
  - 便携/项目级部署形态（进程级嵌入，按需选用本地完整版或分发版）；
  - 插件 SDK 开发包；
  - 后续可嵌入运行时 Go API；
- 项目里可以带插件源码并按项目固定 Truss 版本；最终用户既可用独立 Truss，也可用项目便携包；
- 需要维护 release 资产矩阵（OS/架构/sdk/两版 exe/checksums）、版本兼容规则、SDK 示例和公开 API 文档；
- 两条 exe 产物线共享同一核心与版本号，但发布、测试与文档需分别覆盖：分发版不得误带工作台或缺失 CLI 必需端点，本地完整版不得因裁剪失去工作台功能；
- dataDir/多实例模式需要在文档中明确，避免便携 exe 放进仓库后把 `.truss` 数据误提交或形成意外多实例；
- 可嵌入 API 会新增长期兼容责任，必须晚于核心稳定、基于真实外部使用需求再冻结；
- 风险：开发包/API 增加后维护面增大；避免为了“发布形态完整”而提前冻结尚未稳定的内部结构。
