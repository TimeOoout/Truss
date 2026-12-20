# 0078 · 单 exe 起步（release 收口）：`truss new`、starter 与内嵌 bundle

- 日期：2026-12-20
- 状态：已定（架构；实现尚未开始）
- 对应里程碑：M31（v2 release 收口）
- 版本：`v2.5.0-alpha → v2.5.1-alpha`（只改文档/决策，不动代码）

## 背景

对外 release 要在**新环境、只有一个 `truss.exe`** 的情况下能开始一个项目。目前：

- `truss project init` 只生成 `truss.project/`（`project.json` + `workflows/*.json`），这是 TWC 契约生成器；
- 默认 `dev-workflow` 模板的 `go-test` / `fix` 假定目标已有 Go 源码和 `go.mod`，但 `project init` 不生成任何源码/模块文件；
- `truss new` 不存在；新用户还要自己知道先启动宿主、哪些插件需要 zip、从哪里拿 zip；
- 仓库自带的 `dev-workflow` / `site-workflow` / `cr-ledger` 插件源码在 checkout 里，发布物只有 exe，不包含这些插件 bundle；
- 宿主启动才创建默认 `.truss/`（运行时）与 `workspace/`，不是自描述工作区 `truss.workspace/`；
- 工具链（Go/Python）已有明确边界：**不随 exe 打包**，走 PATH 或按需托管下载（M11/M25 已有）。

## 目标 / 非目标

目标（离线地板）：

- 只带一个 exe、无仓库 checkout、无网络，也能创建并校验一个可自描述的项目目录：
  - `truss.project/`（契约 + 至少一条 workflow）
  - `truss.workspace/`（项目自引用，不再依赖宿主顺手建 `workspace/`）
  - 源码脚手架（按 starter 提供）和 `.gitignore`
- 创建的目录可以立即 `truss project check` / `truss workspace check`；启动宿主后可以 `truss run` 执行 builtin workflow。
- 第一方插件可随 exe 内嵌为**可选 bundle**，无需网络、无需 checkout 即可安装（仍不在 `new` 时自动启动插件）。
- 不引入隐藏后台 daemon；宿主仍是显式启动的进程（插件生命周期、admin token、单数据目录锁的既有语义不变）。

非目标：

- 不把 Go/Python/Node 工具链打进 exe（体积会变成数百 MB，沿用既有结论）；`minimal` 的 `project-check` 完全离线可用，`go-service` 需要本机 Go 或已有托管工具链，Python 插件需要本机 Python 或托管下载。
- 不做远程模板仓库、云端编译、签名市场、自动更新；不改变 `truss.project/` 的 TWC schema。
- `truss new` 不自动安装/启动插件；安装必须是显式动作。

## 备选方案

| 方案 | 说明 | 取舍 |
|---|---|---|
| A. 扩展 `truss project init` 写任意源码文件 | 一个命令全包 | 把 TWC 契约模板和项目脚手架耦合，外部模板契约/校验边界变模糊；拒绝 |
| B. 为 Go 模板硬编码生成 `go.mod`/`main.go` | 快 | 只解决一个语言，不能做通用 starter，后续仍要重做格式；拒绝 |
| C. **`truss new` + starter 包 + 内嵌 bundle（采用）** | `project init` 保持契约生成；新增 starter 格式（整棵项目树，可内嵌或本地目录/zip）；插件 bundle 独立于 starter | 需要新增契约与 CLI，但边界清楚、离线可用、可扩展语言模板 |
| D. 首次运行从网络拉模板/插件 | 生态灵活 | 新环境/离线不可用，供应链和签名未做；先不做（可作后续叠加） |

## 决策

### 1. 两个命令，职责分开

- `truss project init` **保持现状**：只写 `truss.project/` 的 TWC 契约（已有外部模板契约与测试不动）。
- 新增对外入口 **`truss new <dir> [--template <id|dir>]`**（starter 名称暂定）：
  1. 解析内置/本地 starter（不联网、不执行 starter 里的代码）；
  2. 写入完整项目树：`truss.project/`、`truss.workspace/`、源码脚手架、`.gitignore`、README 等；
  3. 写后跑 `project.CheckProjectDir` + `workspace.CheckDir`，失败回滚本次新建目录；
  4. 拒绝覆盖非空目录（除非显式 `--force`）；打印下一步命令；
  5. 不启动宿主、不安装插件、不创建 `.truss/`（运行时目录留给宿主首次启动）。

### 2. Starter 包格式（内嵌 + 本地可验）

```text
starters/<id>/
├── starter.json        # {schemaVersion, id, description, requiresTruss, plugins?}
└── files/              # 整棵输出树；必须含 truss.project/，通常含 truss.workspace/
    ├── truss.project/...
    ├── truss.workspace/workspace.json
    ├── go.mod / main.go / .gitignore / README.md ...
```

- 内置 starter 用 `go:embed` 编进 exe；同样格式的本地目录/zip 可用 `--template` 指定，便于分享和测试。
- `files/` 中只有普通文件（拒绝 symlink/路径逃逸）；`{{name}}` 替换保持与现有模板一致；starter 自身不跑脚本。
- 第一版内置 starter 计划：
  - `minimal`：`truss.project/` + `truss.workspace/` + `.gitignore`；workflow 只有 builtin `project-check`，**完全离线可跑**；
  - `go-service`：`go.mod` + 最小 `main.go` + `main_test.go` + truss 契约（`project-check → fix → go-test`）+ 自描述 workspace；运行需 Go（PATH 或托管）。
- `truss.workspace/workspace.json` 里项目自引用（如 `{"id":"<name>","path":"."}`），共享区/运行产物通过 `.gitignore` 排除（`.truss/`、`runs/`）。

### 3. 第一方 bundle 随 exe 内嵌为可选资源

- release 构建把第一方插件 zip 作为 `bundles/<name>/...` 以 `go:embed` 嵌入，并由 `truss plugin install --builtin <id>` 安装到运行中的宿主（与现有 zip 安装同一 Gate/哈希/注册表路径）；`plugin install <path|dir>` 保持。
- 内置 bundle 不自动安装、不自动启动；starter 的 `plugins` 仅声明推荐 bundle 与版本，`truss new` 打印对应安装提示。
- 内置 Python 插件仍依赖 Python 解释器（PATH / 托管下载），不改变 M11 边界；Go/wasm 资源可优先作为离线 bundle。

### 4. 新环境的最小使用路径

```text
truss.exe new my-app                 # 无宿主、无网络；生成并校验项目树
cd my-app
truss.exe project check .            # 离线
truss.exe                            # 前台启动宿主（创建 .truss/、admin.token）
truss.exe run -workflow default .    # 另一个终端；builtin workflow 即可运行
```

`--template go-service` 的后续步骤需要 Go；`minimal` 是最低依赖基线。是否把 `new` 直接做成 `truss init` 的别名暂不在架构里定，先保留显式 `truss new`，避免改变 `project init` 的既有契约。

## 影响 / 实施顺序（代码在后续单独提交，本 devnote 不改代码）

1. **starter 包类型 + 内置 `minimal` + `truss new`**（离线地板；校验 workspace 自引用、失败回滚、拒绝非空目录）。
2. **`go-service` starter**（Go 源码脚手架 + workflow 验证；不内嵌工具链）。
3. **内嵌第一方 bundle + `plugin install --builtin`**（复用现有 zip 安装链路与哈希/Gate；不自动启动）。
4. **release 收口验证**：把单个 exe 复制到干净临时目录（无仓库、无模板目录、无网络）跑 `new minimal` → `project check` → 启动宿主 → `run`；Windows/Linux CI 加 smoke，更新 README/rc-checklist/release notes。

## 后果

- 新用户从“只有一个 exe”到“创建并校验项目”不再需要仓库 checkout、外部模板目录或预先构建的插件 zip；默认路径仅依赖 exe 内嵌资源。
- 模板/插件仍是两层：TWC 模板（`truss project init`）与完整项目 starter（`truss new`）；`plugin` bundle 与 starter 解耦，便于分别演进和测试。
- 工具链边界保持诚实：完全离线的 floor 是 `project-check`/契约校验；需要 Go/Python 的 workflow 会在明确缺失时失败并提示获取工具链，不会偷偷下载到不可预期位置（沿用现有 toolchain 根目录规则）。
- 单文件体积会增加（内嵌 starter 与可选 plugin zip），目标仍控制在十 MB 量级；不含工具链。后续若要做远端模板/市场，可在 starter/bundle 格式上叠加签名解析，不改变 `new` 的本地契约。
