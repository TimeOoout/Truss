# Truss 开发约定

> 对应版本：v2.7.9-alpha（最后核对 2026-12-30）

本文件是给人**和 AI** 共同遵守的工程约束。改动架构约定时先改这里，再改代码。
进度与版本规则见 [ROADMAP.md](ROADMAP.md)；决策理由见 `.devnote/`。

## 1. 技术栈

- Go 1.27，**CGO_ENABLED=0**，单文件交付，**零第三方依赖原则**（仅允许已论证的 wazero/x/sys；新增依赖必须在 `.devnote` 里论证并更新许可证记录）
- 内嵌 HTTP：标准库 `net/http`（ServeMux 方法路由），只做入口与路由
- exec 运行时：`os/exec` + localhost HTTP（**已实现**）
- wasm 运行时：wazero v1.12.0（Apache-2.0，已引入依赖并实现，M10 已落地）
- 本地 Web 工作台 / 插件 Web UI / 受控控制台已交付（0096/0099/0101）；旧 M16 Wails 桌面托盘外壳不做。引入任何 GUI 依赖都要先评估体积与平台风险

## 2. 分层与依赖方向

`internal/` 按技术层分组（0094），依赖只能自上而下，跨层规则由 `internal/support/repocheck` 的 `TestLayerDependencyDirections` 守卫：

```text
cmd/truss ──▶ internal/app（唯一组合根）
internal/app                 → 所有层 + twc
internal/adapters/*          → host / services / storage / twc / platform / contract / support
internal/host                → services / storage / twc / platform / contract / support
internal/services/*          → storage / twc / platform / contract / support
internal/storage/*           → twc / platform / contract / support
internal/platform/*          → contract（同层既有依赖见门禁白名单）
internal/contract/*          → 同层既有依赖与标准库
internal/support/*           → 标准库（contractdocs 的内嵌 docs 资源除外）
twc/*                        → contract（保留 twc 领域内既有依赖）
```

四条硬性纪律：

1. **调度层不 import 具体运行时实现**，只依赖 `Runtime` 接口。
2. **`contract/graph` / `contract/gate` / `contract/repair` 不 import 网络、进程、WASM 包**：纯数据结构 + 纯算法，测试毫秒级。
3. **HTTP 层不承载业务逻辑**：handler 只做解码、调用、编码。
4. **越界操作的归属按形态区分**（不要一刀切）：

   | 形态 | 谁执行 | 强制力 |
   |---|---|---|
   | SDK + wasm | **宿主**（import 调用） | **强**：不给 preopen 就接触不到文件系统 |
   | SDK + exec / python | **SDK 在进程内执行** | 弱：不强制，但 SDK 必须上报审计事件 |
   | external | 插件自己 | 无：只能事后审计 |

   native 插件的 IO 走 `sdk`，不直接调 `os`；wasm 目标下 SDK 内部转给宿主，
   exec 目标下本地执行后异步上报。**审计链路是必须的，执行位置可以优化。**

违反以上任一条的改动不予合入。

## 3. 领域模型

插件按**对象**建模，不按配置文件建模：

| 概念 | 字段 |
|---|---|
| 身份 | `id`（安装时分配的 UUIDv7）+ `publisher` + `name` + `version` |
| 形态 | `mode`（`wasm` / `exec` / `python`）+ `sdk`（是否 SDK 开发）+ `stage` + `environments` |
| 方法 | `tools`（含 JSON Schema），唯一对外接口 |
| 引用 | 硬依赖 / 软依赖（`onFailure` 只细化软依赖） |
| 能力 | `capabilities.provides` / `requires`，是鉴权与审计的依据 |
| 生命周期 | 安装 → 调度启动 → 调用 → 停止 → 卸载 |

Gate 的规则都落在对象引用图上：无环、无幻影、版本可满足、能力声明自洽。

## 4. 编码风格

- 接口只在**有第二个实现**时引入；不写 `Manager` / `Helper` / `Util` 空壳。
- 构造函数 `NewXxx(...) (*Xxx, error)` 负责不变式校验。
- 错误用 `fmt.Errorf("...: %w", err)` 包装；对用户的拒绝走**结构化诊断**（规则 ID、级别、路径）。
- 对外入口（HTTP handler、插件调用）必须有超时与 panic 恢复。
- 日志用 `log/slog`；事件一律走 `internal/support/logging`（每条即写即刷）。
- **每个文件开头三段式**：本文件在包内/全局的作用 → 技术路线与原因 → `// truss: vX.Y.Z-<stage>`。
  含 `//go:build` 的文件：build tag 放第一行，空行后接三段式头。
  **头里的版本 = 最后实质编辑该文件的版本**，不是当前发布版本：版本升级不批量改；只有改了这个文件才更新。
  路线/架构变更时单独做文件头审计：核对旧版本文件里的说法与注释，改完才更新版本号。

## 5. 测试要求

- `graph` / `gate` / `repair` / `manifest`：表驱动单测，覆盖环、幻影、版本、能力、预算边界。
- 近似质量：与 `repair.Optimal`（状态空间穷举）比对，不引入外部求解器。
- 涉及进程的测试**直接跑**（`internal/platform/runtime` 会真的起子进程），不靠 `-short` 跳过。
- 新增或收紧校验规则时，必须同步更新全部样本清单——否则测试会成片失败。
- 提交前必须 `go vet ./...` 与 `go test ./...` 通过；其中 `internal/support/repocheck` 检查文件头存在与格式 / build tag 顺序 /
  文档头版本格式 / README 包列表 / architecture 依赖表 / `cmd/truss` import 边界与层间依赖方向。
- **测试按平台显式声明**：`runtime.GOOS` guard 或 build tag，不得依赖 Windows 语义（审计 A1）。

## 6. 提交规范

- 提交信息用祈使句，首行 <= 72 字符；中文可以。
- 一个提交只做一件事；格式化与逻辑改动分开。
- 改了行为就要在提交信息里说明**影响范围**（哪个包、哪个接口）。
- 每个提交必须带 DCO 1.1 sign-off（`git commit -s`，`Signed-off-by:` trailer；姓名/邮箱可识别提交者）。

## 7. 版本与文档

- 版本规则见 ROADMAP §0.2：`alpha` / `beta.N` / `beta` / `rc.N` / `release`，**禁止裸版本号**。
- 文档头写 `> 对应版本：vX.Y.Z-<stage>`；代码头写 `// truss: vX.Y.Z-<stage>`。
  两者记录的都是**最后实质编辑 / 核对该文件的版本**，不是当前版本；版本升级不批量更新；
  路线/架构变更时做一次文件头审计（改说法与注释，改完再更新版本号）。
- CR 产物必须带版本：评审结果开头写评审版本，`RESULT.md` 写 `更新前 → 更新后`。
- **CR 编号全局递增**：`CR-001` 起连续编号，跨轮次不重置、不复用；撤销的条目留空号并注明。
- **CR 事实源**：`.codereview/ledger.json` 记录编号、等级、轮次、修复状态与验证证据；`.codereview/bugs/` 是迁移前的只读历史快照，不再追加；生成页由 `cr_ledger.py render` 重建。
- **鉴权默认关闭即拒绝**：任何端点未配置令牌时返回 403；测试/调试必须显式开启 `Insecure`。
- **Windows 上的 `0600` 不是 ACL 隔离**：文档不得声称"仅同一用户可读"（审计 B3）。
- **CR 模板压缩**：每 1–2 个 minor 一轮 CR；评审 / 验收只保留结论、可执行项与台账（C1–C3）。

## 8. 项目 / 工作区（v2）

- 自描述目录：`truss.project/project.json`（项目契约）；`truss.workspace/workspace.json` 仅用于离线检查与自描述（0082 已从生产运行时解绑）；`.truss/` 通常是默认 dataDir/运行时目录。
- 插件配置放项目配置 `plugins.<id>.config`（优先级：项目 > 插件默认；workspace 配置不再参与运行时）；密钥 / 令牌不进项目配置。
- 能力路径使用逻辑根 `plugin:` / `project:` / `run:`（生产宿主按 0082 不配置 `workspace:` 根，显式调用 fail closed）；普通插件不能读 `truss.project/`、`workspace.json`、`.truss/`。
- 多会话状态确认走 `twc round start/finish` + stateVersion；lease/fencing 已实现（`round renew`、等待/接管与过期处理，状态存宿主 dataDir）。
  详见 `.devnote/0019-multi-session-state.md`；配置 schema 与离线检查见 `.devnote/0024`；
  默认工作区/共享区见 `.devnote/0025`；插件配置见 `.devnote/0026`；工作流引擎见 `.devnote/0027`；
  安装容忍缺依赖与激活检查见 `.devnote/0028`。
