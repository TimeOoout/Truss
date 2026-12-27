# Truss ROADMAP

```truss-meta
{
  "schema": "truss.roadmap/v1",
  "updatedAt": "2026-12-25",
  "currentVersion": "v2.7.2-alpha",
  "latestRound": "2026-12-25",
  "latestCommit": "c9c1430"
}
```

> **本文件是进度的唯一事实来源。** 任何"做到哪了"的问题，答案只在这里。
> 规则：**先改本文件，再改代码**。顺序反了，本文件就变成事后补的装饰。

<!-- BEGIN CR-LEDGER:ROADMAP-TOP -->
- 当前版本：**v2.7.2-alpha**
- 版本名：**Still_Here**
- 发布阶段：**alpha**（v2.7.2-alpha（PATCH +1）：纳入 2026-12-27 的三批修复与一份设计草案：不同发布者同名插件改为 publisher/name 身份键共存（registry/graph/scheduler/policy/token/UI 全链路）；工作台 2 秒自动刷新保留展开详情与滚动位置，输入/文本选择期间暂缓 DOM 重绘；按 Gloss 插件 UI 反馈补 CSP 显式 origin 与外部媒体说明、truss docs 新增 plugin-ui/workbench 专题、壳页 hashchange 换新 ticket 后整页重载与 CLI 提示；0102 wasm 宿主 HTTP 代理（net.out）设计草案归档（仅方法、未实现）。第十九轮 CR-375～CR-383 仍待独立验收。）
- 最后核对：2026-12-27
- 验收基线：`gofmt` 无输出 / `go vet ./...` / `go test ./...` / `GOOS=linux go build ./...` 全通过；Ubuntu 全量 `go test -race` 与 Windows CI 通过；v2.7.2-alpha（publisher/name 同名插件身份、工作台详情刷新保留、插件 UI 反馈修复与 0102 设计草案；第十九轮独立验收仍待收口）
<!-- END CR-LEDGER:ROADMAP-TOP -->

---

## 0. 开发流程

每次开发前按顺序做这几件事。它们存在的唯一原因是：**对话会被压缩，记忆会淡，
文档是唯一可靠的记忆**。

1. **开工前先读本文件**：确认当前里程碑、验收标准与下一个断点，不凭记忆开工。
2. **大决策写 `.devnote`**：换技术路线、改语义、放弃某个方案，都要留一条 ADR。
   只写"决定了什么"的文档没用，要写"当时有哪几个选项、为什么没选别的"。
   普通 CR findings / 每批修复写 `.codereview/.../RESULT*.md`，不按修复批次开 devnote；只有影响架构/安全/数据模型的严重 CR 才另开 devnote。
3. **评审结束写结果**：每次 code review 结束，在对应目录（如 `.codereview/2026-12-11/`）
   写 `RESULT.md`，逐条记录「已修 / 部分 / 未处理」，未处理要写原因和归属里程碑。
   CR 编号、等级、轮次/基线、是否修、验证证据与 P3 责任轮次以 `.codereview/ledger.json` 为唯一事实源；
   用独立 `cr` 流（`timeooout-cr-ledger` 插件）自动 render / check，生成 README / ROADMAP 状态块与评审索引；CI 也跑 check。
4. **进度只写在本文件**：README、docs、`.devnote` 都不写"已完成/未完成"，只写"对应 Mx"。
5. **先改本文件，再改代码**。顺序反了，本文件就变成事后补的装饰。
6. **安全相关修复必须写 `.debug`**：不只写"改了什么"，要写"问题是什么、为什么原来的检查失效"。
   例：`.debug/2026-12-13-junction.md`——三道看似正确的路径检查被 Windows junction 一起绕过。
   这一条是为了让**人**跟得上实现：AI 写代码快，但理解必须留在文字里。
7. **防御必须标注入口**：新增或保留校验时，注释写明"谁能进入这个状态"（可达 / 仅 API / 不可达）。
   详见 `.devnote/0014-reachability.md`：不可达状态降级为断言，重复校验会改变行为。
8. **评审与验收的文档不覆盖，只追加编号**：
   - 每轮评审写 `README.md`；每轮验收写 `07-acceptance.md`、`08-acceptance-2.md`……
   - 每次修复写 `RESULT.md`、`RESULT-2.md`……，**不修改上一份的结论**
   - 理由：验收是带时间点的判断，覆盖历史会让"什么时候通过的"无法追溯

### CR 验收威胁模型

Truss 的定位是长期维护的非商业开源项目。CR 验收不承诺抵御拥有本机用户权限的恶意插件/依赖、同用户恶意进程、恶意提示词或供应链投毒；这类对抗性场景及其残余风险记录为接受边界，不作为闭合阻塞项。

仍作为缺陷检查并阻塞验收的范围：

- LLM 编写的错误插件、错误 manifest / 配置 / 路径 / 输入；
- Gate、能力网关、调度器、运行时、构建与安装链在正常使用下可触发的错误、漏检或绕过（不要求证明主观恶意）；
- 数据完整性、资源配额生命周期、超时/取消、恢复与并发问题；
- 文档对安全边界、隔离能力的虚假承诺或漂移。

已披露的弱隔离限制（exec/Python 插件继承宿主环境变量、pip 构建钩子以宿主当前用户权限执行等）保持有效，不因本威胁模型而放宽现有安全声明。

## 0.1 文档规则

1. **每个代码文件的开头固定三段式**：

```go
// Package manifest 定义插件清单结构并完成结构级校验。
//
// 本文件（manifest.go）：定义 Manifest/Declared/Observed 与 M-001~M-022。
// 在全局：它是 Gate 与 Repair 的输入契约，字段改动会传导到 gate/repair/sdk。
//
// 技术路线：encoding/json + DisallowUnknownFields 严格解析，而不是校验库——
// 第三方 Go 依赖须经论证（当前仅 wazero + x/sys）；错误信息要带 JSON 路径供 LLM 定位。
//
// truss: v2.0.0-alpha
```

   依次是：**本文件在包内与全局的作用 → 技术路线与选择原因 → 最后实质编辑该文件的版本**。
   文件头的版本不是当前发布版本：**版本升级不批量改文件头**，只有真的改了这个文件的内容（代码 / 注释）
   才更新到当时的版本。文档头的 `对应版本` 同理（最后按该版本事实核对 / 编辑）。
   路线或架构变更时做一次**文件头审计**：对仍停留在旧版本的文件逐条核对说法与注释，改完才更新版本号——
   不是只把版本号换掉（2026-12-18 更正此前的批量升版做法）。里程碑只在本文件出现。
2. 推进一个里程碑时同时做三件事：改本文件状态 → 改代码标记 → 更新 §3 文档地图里受影响的文件。
3. 状态取值：`未开始` / `进行中` / `已完成` / `已放弃`（放弃要写原因，不许静默删除）。
4. 带日期的快照（如 `docs/review-status.md`、`.codereview/audit-2026-12-17.md`）要写明"这是快照"，并指向本文件。
5. **含 `//go:build` 的文件**：build tag 在第一行，空行后接三段式头（顺序由 `internal/support/repocheck` 检查）。
6. **文档里的包清单 / 依赖表 / 版本号 / 用例数等事实必须从代码或命令产出**，由 `go test ./internal/support/repocheck` 兜底；
   不要靠续写上一版文档（审计 A3/A4/C7）。

```go
// Package scheduler 按依赖图的拓扑分层启动插件。
//
// truss: v1.0.0-beta.1
package scheduler
```

---

## 0.2 版本规则

```text
MAJOR.MINOR.PATCH[-STAGE[.N]]
```

| 事件 | 版本变化 | 说明 |
|---|---|---|
| 完成一个小 milestone | `PATCH +1` | M0–M8 → `1.0.8`，M9 → `1.0.9` |
| 验收后又改代码 | 加 `-alpha` | 裸 alpha，不带序号（频繁改动，序号没意义） |
| 进入一轮 CR | 改 `-beta.1` | **每次进 beta 都从 `.1` 开始**；同一轮内每多做一次 CR，`N +1` |
| 一轮 CR 结束 + 验收 | 去掉 `.N`，保留 `-beta` | **本轮 CR 的最终版**，如 `1.0.9-beta` |
| 发布前 | 改 `-rc.1` | **每次进 rc 从 `.1` 开始**；同一轮内每修订一次 `N +1`（`rc.1 → rc.2`） |
| 发布 | 去掉 `.N`、改 `-release` 并打 git tag | `1.0.9-release`，**不留裸版本号** |
| 进入新阶段（§0.2.2） | `MINOR +1`，起 `-alpha` | 如 `1.1.0-alpha`；阶段边界须在 ROADMAP 显式声明并有独立验收条件，**验收版永远不复用号码** |

**四条约束**：

1. **版本号不复用**：一个号只对应一批代码。验收后继续改，先 `PATCH +1` 再加 `-alpha`。
2. **状态必须一眼可知**：任何版本都带阶段后缀——`-alpha` / `-beta.N` / `-beta` / `-rc.N` / `-release`。
   **不允许出现裸版本号**（如 `1.0.9`），否则无法区分"验收最终版"和"已发布"。
   **`-beta.N` 的 N 在每个新周期都从 1 开始**：`1.0.9-beta.1 → .2 → …`，
   验收后 `1.0.9-beta`；下一周期（`1.1.0`）的第一次 CR 仍是 `1.1.0-beta.1`，不清零到上一轮的 N。
   **`-rc.N` 同理从 `.1` 开始**：`1.0.9-rc.1 → rc.2 → …`，发布时去掉 `.N` 转 `-release`。
3. **文件头记"最后实质编辑此文件的版本"**：不随版本发布追平；**当前版本只看本文件顶部**。
   路线 / 架构变更时统一审计旧版本文件的说法，改完再更新版本号（见 §0.1）。
4. **CR 相关产物必须带版本**：
   - 评审结果开头写评审时的版本；
   - 修复记录（`RESULT.md`）写 `更新前 → 更新后`，如 `1.0.9-beta.1 → 1.0.9-beta.2`。

> 当前这一轮 CR 结束后版本落到 `1.0.9-beta`，M9 验收通过后进入 `1.1.0-alpha`。

> **v1 不单独发 release**：在 `1.0.9-rc.N` 系列中继续，直到决定进入 v2（`2.0.0-alpha`）。
>
> 一轮 CR 结束或验收通过本身不触发 MINOR；阶段内的小更新/修复按 `PATCH +1`。只有满足 §0.2.2 的新阶段边界才升 MINOR；不确定时按 PATCH。


### 0.2.1 与 ROADMAP 阶段的关系

ROADMAP 的 **v1 / v2 / v3 是产品代际**（做什么）；`MAJOR.MINOR.PATCH` 的 **MAJOR 是兼容性契约**（能不能升级）。
**两者不自动对应。**

| 事件 | 版本动作 |
|---|---|
| 产品进入下一个代际（v2 阶段） | **不自动**升 MAJOR |
| 破坏性变更（清单字段语义、HTTP 契约、数据布局） | **必须**升 MAJOR |
| 满足 §0.2.2 的新阶段边界，且向后兼容 | 升 MINOR |
| 阶段内新增能力、修复、**内部存储布局变更且提供自动迁移** | 升 PATCH +1（对作者与 API 契约无影响） |

判断口径：先按 §0.2.2 判断是不是新阶段；不是新阶段就留在当前阶段内按 PATCH 处理。若变更破坏了对外契约，则仍按上行升 MAJOR。

- 只是我们自己搬目录、改索引格式，启动时自动迁移 → PATCH +1（除非整体同时构成 §0.2.2 的新阶段）
- 要求作者改清单、或调用方改请求、或旧数据无法自动迁移 → MAJOR

### 0.2.2 “新阶段”怎么定义

不要靠“功能大不大、代码多不多、时间长短”这种主观判断，用可核对的标准：

**新阶段 = ROADMAP 中显式声明的一个阶段边界，包含新的用户可见能力或对外契约扩展，并有独立验收条件。**

满足以下至少两点，且已在 ROADMAP 写成阶段条目：

1. **用户可见的新能力类别**：例如引入插件 Web UI、工作台、惰性 round 行为、新的运行时模式；不是已有功能的修补/润色。
2. **对外契约扩展**：CLI 新命令族、HTTP API 新能力域、插件协议/manifest 扩展、数据 schema 新增字段等。
3. **有独立验收条件**：ROADMAP 里写清这一阶段哪些能力/测试算完成，而不是“顺便修点东西”。
4. **跨多个内部切片/CR**：不是一轮 CR 的修复集合。

不满足就是当前阶段内的小更新/修复 → `PATCH +1`；不确定时按 PATCH 处理，不开新 MINOR。是否进入新阶段不看 CR 是否结束；CR 验收只是当前阶段的收口证据之一，不会自动产生新的 MINOR 版本号。

当前对应关系：**ROADMAP 阶段一 ↔ `1.x`（已收尾于 v1.0.9-rc.4）；阶段二 ↔ `2.x`（当前 `v2.2.1-beta`）**。

阶段二（wasm / Python SDK / 共享缓存）如果保持兼容，仍然是 `1.x`。
下一个周期（v2 主线）定为 **`2.0.0`**：插件配置位置、身份键（`publisher/name`）、协作模型都会变，
不保证 v1 数据与配置能原样迁移——属于破坏性变更。
（之前写的"身份键 1.1.0"已并入 v2。）

v3 / v4 主线同理按 `3.0.0` / `4.0.0` 规划；版本号与阶段名不建立自动对应。

### 0.3 质量门禁（审计 2026-12-17 后）

- **机械规则的唯一执行点**：`go test ./internal/support/repocheck` —— 文件头存在与格式、build tag 顺序、文档头版本格式、
  README 包列表、`architecture.md` 依赖表。写文档 / 改结构后先跑它。
- **可证明度**（D6）：每个里程碑完成时要给出至少 3 条可离线复现的断言，验收看"可证明度"。
- **跨平台拆两类**（C8）：交叉编译 build（所有 OS）与主平台运行 test（Windows first）；测试必须显式声明平台
  （`runtime.GOOS` guard 或 build tag），不要依赖 Windows 语义（A1）。
- **文档从代码事实生成**（C7）：包列表、依赖表、用例数、体积用命令产出，不续写旧文档。
- **CR 模板压缩**（C1–C3）：每 1–2 个 minor 一轮 CR；评审 / 验收只保留结论、可执行项与台账。

---

## 1. 里程碑总览

### v1 —— 可演示的完整链路

目标：**从"用户拿到一个插件包"到"插件跑起来并留下日志"**，全链路可演示、可复现。

| 编号 | 里程碑 | 状态 | 验收标准 |
|---|---|---|---|
| M0 | 算法内核（manifest / graph / gate / repair） | **已完成** | 137 用例中 100+ 覆盖；消融实验可复现 |
| M1 | HTTP 接口与演示页 | **已完成** | 4 个端点 + `go:embed` 单页；错误请求有结构化诊断 |
| M2 | exec 运行时 | **已完成** | 子进程 + 本机 HTTP；健康检查四种方式；重启不 panic |
| M3 | 调度器 | **已完成** | Kahn 分层、同层并发、失败回滚、逆序停止 |
| M4 | 注册表与安装流程 | **已完成** | 见下方「M4 细分」 |
| M5 | 日志与崩溃转储 | **已完成** | 按启动时间分组、即写即刷、8 MiB 轮转、崩溃现场、启动快照 |
| M6 | exec 目录隔离 | **已完成（约定版）** | 安装时创建 `data/` 与 `tmp/`；不强制，强制隔离见 M10 |
| M7 | Go SDK 与 `truss build` | **已完成** | SDK API；exec 产物已验证；工具链按需下载+校验；wasm 明确留 M10 |
| M8 | 能力网关与授权（最小版） | **已完成** | 网关内核、`/v1/capability`、SDK `ReadFile/WriteFile`、启动钩子、卸载前停插件；端到端已验证 |
| M9 | v1 验收 | **已完成** | v1 以 rc 系列收尾（未发 release）：演示动线、文档一致性、论文数据与审计处理见 `.devnote/0020`、`docs/demo.md`、`.codereview/audit-2026-12-17.md` |

**M9 是当前唯一断点**：v1 的功能面（M0–M8）已经闭合，剩下的是验收——
演示脚本、文档同步、论文实验数据。M9 完成前不要开 v2 的功能。

#### M4 细分

| 项 | 状态 | 说明 |
|---|---|---|
| `internal/registry` 核心 | 已完成 | 记录、索引原子写、安装/卸载/升级 |
| UUIDv7 分配 | 已完成 | 安装时生成；升级沿用旧 ID（引用稳定） |
| 产物哈希核对 | 已完成 | 与清单 `observed.artifact.sha256` 比对，不一致拒绝安装 |
| 安装前整体校验 | 已完成 | 「已安装 + 待安装」一起过 `gate.Check`，阻塞级违规整体拒绝 |
| `/v1/plugins` 返回真实列表 | 已完成 | 注入 `WithPluginLister`；未注入时返回 `[]` |
| `-data` 数据目录参数 | 已完成 | 默认 ``./.truss``；冒烟测试验证目录自动创建 |
| 安装/卸载 HTTP 接口 | 已完成 | `POST /v1/plugins/install`、`DELETE /v1/plugins/{id}` |
| 安装包解析（zip） | 已完成 | 路径穿越、绝对路径、zip 炸弹三层防护 |
| 安装事件与日志 | 移到 M5 | 依赖日志系统，在 M5 一起做 |

#### M6 验收标准的修订

原定「越界访问由系统拒绝」在当前实现下**做不到**：框架和 exec 插件跑在**同一个用户令牌**下，
ACL 区分不了「框架」和「插件」——两者的权限完全一样。

可行的三条路，成本差别很大：

| 方案 | 能强制吗 | 成本 |
|---|---|---|
| 工作目录 + 环境变量 | 否（君子协定） | 极低 |
| 完整性级别（低 IL 进程 + 高 IL 目录） | 是（降权后写不了普通目录） | 中，需要 syscall |
| AppContainer / 独立用户 | 是 | 高，需要账号或容器 API |

**当前倾向**：v1 只做「工作目录 + 数据目录模板 + 文档如实说明不强制」，
把真正的强制隔离移到 M10（WASM，WASI `preopen` 由框架控制）。

> 一处措辞更正：早期 ROADMAP 写「`observed.source` 由安装器写入」。这是错的——
> 安装器没有参与构建，把 `source` 写成 `build` 就是撒谎。安装器只做两件事：
> 计算产物哈希、与清单声明的哈希比对。`source` 仍由生成方声明，可信度不变。

### v2 —— 多插件协作运行时

目标：多个能力互补、语言异构、权限不同的插件，按一张**可校验、可修复、可调度**的依赖图协作，完成单个插件做不到的任务。
**工作区是核心基础设施**（与 TrussGate / 调度器 / 能力网关同级）——没有它，协作只剩进程间的临时通信。
协作有两种写法：**插件内 Call**（需 `plugin.call` 能力 + 声明过的依赖边）或**工作流编排**（数据来源在项目配置里替换）。
**v2 的规划前端是 TWC L1**（确定性契约 + `project check` + 自举），不含 LLM；概率规划（TWC L2/L2.5）属于 v3。
**多会话状态协议**（0019）：宿主与会话主导，Truss 只做状态 / 契约 / 校验（检查点模式），不做 Agent 编排者；
落地顺序：自描述目录 + `project check` + `twc context` + `round start/finish`（先只做 stateVersion）→ alpha 两会话试跑 → lease / fencing。

| 编号 | 里程碑 | 状态 | 说明 |
|---|---|---|---|
| M20 | **工作区（Workspace）** | **已完成（运行时部分已由 0082 解绑）** | 保留自描述目录 `truss.workspace/workspace.json`、WorkspaceSpec 与离线 `truss workspace check`；workspace 仅作可选项目清单/批处理语义。0082 后生产 runtime 不发现/创建默认工作区、不配置 `workspace:` 逻辑根，也不读取 workspace permissions/pluginDefaults/twc.planner（CR-360 清理残留）；`project:`/`run:` 逻辑根与项目 permissions 白名单继续生效。 |
| M21 | **项目与工作流** | 进行中 | 自描述项目根 `truss.project/`（`project.json` + `spec.json` / `decisions.json` / `workflows/<id>.json` / `gate-report.json` / `plugins.lock.json` / `expansions/` / `gap-plugins/`）；引用的插件、依赖、workflow（step DAG）、给 agent 的简介；"编写插件"与"新建项目"是两个动作；**安装不做依赖闭包检查、激活时才检查**；"打开插件"= 启动其依赖闭包。**已落地**：WorkflowDAG 执行引擎（拓扑顺序 / `${node.output}` / builtin 钩子 / onFailure / 超时）+ `runs/workflows/<run-id>/{input,shared,output,tmp}` 运行目录（`twc/workflow`）；**已落地（续）**：安装期不再拒绝缺硬依赖（`gate.CheckInstall`），启动时激活检查（`scheduler.WithDeferredDependencyCheck`）；**按需打开/关闭**：启动不自动运行；`open`/`close` API + 页面按钮；关闭会连带停止依赖它的 running 插件；`reapIdle` 空闲回收（`-idle-timeout`，默认 30m，0 关闭）；**项目 activate**：`truss project activate` 检查引用插件与硬依赖闭包（P-018）；**已落地（再续）**：工作流宿主入口 `POST /v1/project/run` + `scheduler.Call` 桥 + builtin（project-check/go-test/go-vet/cross-build）+ `runProject` 前接 P-018 激活检查；**已落地（根）**：`project:`/`run:` 逻辑根（`project.read/write`、`run.read/write`；`run:` 随活动 workflow 设置）；**已落地（收敛）**：`doc-sync` builtin（跑 repocheck，不自动改写文档）、builtin 的 go 可执行文件 PATH→托管 SDK 回退、`runProject` 运行前按需打开项目插件；**已落地（收尾）**：workflow CLI `truss run`、页面运行/历史入口、`GET /v1/runs` / `GET /v1/runs/{id}`、`runs/workflows/<id>/run.json` 运行记录；专项测试（插件节点 workflow、Close/ReapIdle/Call、运行历史）；**已落地（最终）**：permissions 白名单运行时生效（项目 > 工作区，声明+白名单双重判定）；并发多 run 不再串行（独立 runId/目录/记录），并发期间 `project:`/`run:` 根 fail closed；**剩余（非主线产物）**：新建项目脚手架、decisions/gate-report/plugins.lock 等、逐 run 权限与项目根精确路由 | **多 workflow（2026-12-20）**：保留 `workflows/<id>.json` 默认 + `workflows/<id>.json` 命名 DAG；`truss run -workflow`/HTTP/round/MCP 选择；project check 遍历全部并校验引用（0073）。 **v2.4.0-alpha 破坏性变更**：移除 `workflow.dag.json`（统一 `workflows/<id>.json`），runs 拆分为 `runs/rounds/` 与 `runs/workflows/`（devnote 0074）。 |
| M22 | **跨插件调用** | **已完成** | 宿主代理 `sdk.Call`；**`plugin.call` 能力可选**（不声明就只能靠编排注入数据）；SDK 同时提供 Call / 工作区 / 事件总线 / 插件配置；插件直连不支持。**已落地**：`sdk.Call` → `/v1/plugin/call` → `scheduler.CallDependency`（依赖边 + 版本范围 + 按需 Open + 嵌套深度上限 3 + 审计）；`twc/planner` 契约骨架（TwcPlan）；`stack.planTWC` 宿主适配（`scheduler.CallByName` → 临时目录 `CheckProjectDir` → violations 回填重试，默认 2 上限 3）；**已落地（续）**：planner HTTP 入口 `POST /v1/twc/plan`（provider 显式传入、严格解码/1 MiB、清写 deadline、handler 测试）；**已落地（再续）**：CLI `truss twc plan`（`-provider/-intent/-dir/-apply/-max-attempts`）、宿主 provider 默认环境变量 `TRUSS_TWC_PLANNER`、显式 `apply=true` 写回（临时备份 → 写 project/workflow/gap-plugins → 写后 CheckProjectDir，失败回滚）；**已落地（总线）**：SDK 事件总线 `sdk.Publish/Subscribe`（`bus.publish`/`bus.subscribe` 可选能力、`internal/bus` 订阅表、`__truss_event` 保留工具同步投递、审计）；**已落地（provider 配置）**：project/workspace `twc.planner`（项目 > 工作区 > env，显式请求优先；P-020/W-009；provider 归一化插件短名；HTTP 缺 provider 400）；**已落地（候选激活检查）**：`planTWC` 候选校验在 `CheckProjectDir` 之后接 `CheckActivation`（P-018 未安装/版本/硬依赖闭包），失败纳入 violations 反馈重试；不重复 `gate.Check`（候选不携带清单，安装期 CheckInstall 已覆盖）；**待做**：事件总线通配符/历史重放/重试等扩展 |
| M23 | **插件配置** | **已完成** | 迁到项目配置 `project.json` 的 `plugins.<id>.config`（取代 0015 的 `.data/.../config.json`）；生效优先级：项目 `plugins.<id>.config` > 插件默认；工作区 `pluginDefaults` 已按 0082 解绑、运行时忽略（CR-360）；密钥 / 令牌不进项目配置；插件可声明配置项。**已落地**：`manifest.declared.config`（M-023）、`internal/pluginconfig` 浅合并、疑似密钥字段拒绝（P-005/W-007）、`TRUSS_PLUGIN_CONFIG` + `sdk.Config()`；宿主解释配置语义（如自动启动）留给插件/后续 |
| M24 | **TWC L1** | **已完成** | 已落地：`twc/v1` 四份 schema + 离线 `project check`（`twc/project`、`truss project check`、`docs/twc-schemas.md`）+ **自举**（仓库自带 `truss.project/`，`project check` 与 `repocheck` 双重自检）+ MCP 只读治理面（`truss mcp`：initialize/ping/tools list/call；project_check/check/repair dry-run/status/logs）；Core 无 LLM（设计约束） |
| M25 | **dev-workflow 模板** | **已完成** | 用 TWC 治理自身开发：check → fix → test → doc-sync（先三节点，再 CR/consolidate）；多会话单一职责、单写入者；内置任务优先。**已落地**：仓库 workflow 单会话自举试跑通过（project-check → go-test → go-vet → cross-build → doc-sync，runId 20261218-123814-3a63）；**已落地（续）**：fix builtin（gofmt，跳过隐藏/vendor）、`truss project init` dev-workflow 模板（check→fix→test，模板 check/E2E 通过）；**已落地（续）**：模板内嵌 go:embed + 模板级 E2E（init→host run check→fix→test 通过（默认 dev-workflow 无 doc-sync））、`dist/v2.1.1-alpha.zip` 分发包（truss.exe+licenses+templates）；**已落地（模板接口）**：`truss project init -template` 内置 dev-workflow/minimal + 外部目录模板（`-templates-dir`/`TRUSS_TEMPLATES_DIR`、`-list`）、`{{name}}` 替换并写后校验；**收尾（v2.3.0-alpha）**：CR/CR-fix 节点与 consolidate 设计债移后后续迭代（0063）；当前模板接口 + Python dev-workflow 自举已完成 |
| M30 | **多会话检查点协议** | **已完成** | 自描述目录识别（向上找 `truss.project/` / `truss.workspace/`）+ context pack + `twc round start/finish` + stateVersion（乐观并发）；单宿主进程（`.truss/truss.lock`）；`runs/rounds/<round-id>/{input,shared,output,tmp}` 隔离（历史，0088 已删除该目录，round 只留宿主 dataDir journal）；lease/fencing、git worktree 后置；防跳步靠 finish 验收（0019）。**已落地（第一片）**：`twc/round` 项目级 stateVersion + `truss twc round start/finish`（初版 `.truss/rounds.json` 已升级为宿主 dataDir `projects/<projectID>/rounds.json` + `rounds/<roundId>.json` RoundJournal；原子写、active round 唯一、finish 校验 round id/baseVersion、成功后 stateVersion+1；context 输出项目/工作流原文；后续补：start 校验节点存在并带 nodeSpec、finish 跑 project.CheckProjectDir 未通过拒绝 ok、outcome=failed 可记录）；**已落地（MCP）**：truss mcp 新增 round_start / round_finish 工具；**已落地（Python 自举插件）**：`truss-plugins/timeooout-dev-workflow` 将当前 workflow 的 project-check/go-test/go-vet/cross-build/doc-sync 改为 Python 插件工具，project.json 引用 `github.com/timeooout/dev-workflow@1.0.0`；**已落地（lease/fencing）**：round Start 发 1h lease + 递增 fencingToken，过期可接管并标 expired，Finish 校验 fencing/lease；CLI/MCP 支持 fencing 参数；runDir 不再创建 runs/rounds 空目录（0088 已删除）；context pack 裁剪待做；`tools/roundselfcheck` 现在自动 round start → `repo_workflow_selfcheck.py`（build Python 插件 → 临时宿主 install → truss run . 验证节点）→ round finish（成功 ok/失败 failed 都留记录）；CI 合并为单步 round + workflow self-check |
| M10 | wasm 运行时（wazero） | **已完成** | WASI 沙箱；`fs.open/read/close` 句柄式接口；分块读避免跨内存拷贝。**已落地（第一版）**：wazero v1.12.0 runtime、wasip1 SDK stdio NDJSON、`build --target=wasm` 编译/魔数校验；**已落地（能力桥）**：`ReadFile`/`WriteFile` 经 stdio host_id 桥走 `CapabilityDeps.ExecForPlugin`（fs.read/write 审计）；**已落地（Call/总线桥）**：wasm `sdk.Call` 经 stdio `plugin.call` → `stack.callPlugin`（depth 传递）；`sdk.Publish/Subscribe` 经 `bus.*` 桥 + `__truss_event` 分发；**已落地（SDK 完整化）**：wasm DataDir/Startup 能力/Stat/List、Python Call/总线/FS、Go/Python API 对齐；**已验**：CLI build --target=wasm → install → project/run E2E（devnote 0054）；Python SDK zip（含 truss_sdk.py 附加脚本）→ install → project/run → fs 能力 E2E（devnote 0055，修了附加脚本安装）；**已补 E2E**：tests/e2e/e2e_python_call_bus.py（两个 Python 插件真实 Call / bus publish→subscribe）通过；tests/e2e/e2e_python_venv.py（truss build --target=python + python.dependencies + venv + project run，run7）通过；**已落地（2026-12-19）**：WASI 句柄式只读 FS + 资源配额（devnote 0072）：`sdk.OpenFile`/`FileHandle.ReadAt`/`Close`；wasm 实例内句柄表（`openedBy` 绑定当前插件/实例）；`fs.open/read(handle)/close` wire op（data base64、offset/limit、EOF）；`capability.Host.OpenFile` 保留逻辑根/白名单/审计；宿主配额 32 句柄 / 单次 1 MiB / 单插件总读写各 64 MiB；超时/Stop/崩溃清空句柄；旧 `fs.read/write/stat/list` 兼容；单测 + 真 wasm E2E |
| M11 | Python SDK | **已完成** | 不打包、不编译：用用户解释器 + 每插件 venv；启动前自检版本与依赖。**已落地（第一版）**：manifest `mode=python`、`runtime.NewPythonFromManifest`（TRUSS_PYTHON/PATH 解释器、TRUSS_ADDR 协议）、`sdk/python/truss_sdk.py`（Tool/serve/config/read_file/write_file，仅标准库）；**已落地（toolchain 下载，实测通过）**：`internal/toolchain` PythonPinned/EnsurePython（Windows/amd64 托管归档已改为 python-build-standalone install_only（含 pip/venv，SHA-256 固定），Linux/amd64 与 Linux/arm64 同源；app 解析 TRUSS_PYTHON > managed > PATH > 自动下载）；runpy launcher 解决 embeddable 的 sys.path；**已落地（build 目标）**：`truss build --target=python` 打包 plugin.py + 同目录 flat `.py`（truss_sdk.py），E2E 通过；**已落地（venv）**：manifest/python `requiresPython` + `dependencies`，每插件 `<data>/.venv/<name>-<version>`，pip --python 安装 + pip check 自检 + stamp 复用；Go toolchain 路径对齐 `<root>/go/<version>`；**已补 E2E**：Python Call/总线真 E2E（tests/e2e/e2e_python_call_bus.py）通过；**uv E2E（2026-12-20）**：tests/e2e/e2e_python_venv.py 支持 `TRUSS_TEST_UV`，真实 uv 0.5.9 显式路径完成 build→install→venv(uv pip install/check)→project run→value=wheel-ok（run2）；**Linux Python 归档（2026-12-20）**：`PythonPinned` 新增 linux/amd64（e9cf6f7d…）与 linux/arm64（91557c4b…）Astral python-build-standalone 20250409 install_only tar.gz，SHA-256 固定；tar 解压支持校验过的相对 symlink 并把顶层 `python/` 归一到 `bin/python3`；Windows 仍用 python.org embeddable；**Linux 真机 CI E2E（2026-12-20）**：ubuntu-latest 的 `TestLinuxPythonArchiveReal` 下载 pin 归档 → venv → pip 本地 wheel 通过；M11 完成 |
| M12 | 共享缓存 | 推迟到 v2+ | 内容寻址、只读共享、全局配额；manifest `cache` 段已就绪 |
| M13 | 组件包 | 推迟到 v2+ | 包级 `pack.json`（含 summary/explanation）；统一生命周期；包内总线 |
| M14 | MCP 接入（治理面先行） | **已完成** | 只读 stdio 工具先暴露：`project check` / `check` / `repair`(dry-run) / `status` / `logs`，以及多会话的 `context` / `state` / `handoff` / `lease`；写操作与插件工具暴露后续单独授权；MCP 只做工具层，不做编排者（0019）。**已落地**：5 个只读治理工具（`truss mcp`）；多会话工具待 M30 **2026-12-20 收口决定**：M14 为对外 release 前最后一个里程碑；增加 agent host hook（`truss hook`）使 agent 先走 Truss workflow/round，并增加 workflow `decision` 字段（agent/human 中途决策，可暂停等待）；M14 完成后 feature freeze，进入对外 release 收口；M12/M13/M15 推迟到 v2+（0077）。**已落地（2026-12-20）**：`truss hook --event session-start|pre-tool|post-tool`（opt-in；session-start 注入 workflow 约定，pre-tool 编辑工具要求活动 round，post-tool 提醒 truss run）；workflow `decision` 字段（P-026；run waiting/pendingDecision；POST /v1/runs/{id}/answer 与 `truss twc answer`）；测试覆盖。**M14 剩余**：真实宿主 adapter 接入与 MCP 收尾。 **已完成（2026-12-20）**：MCP 10 tools（新增 round_state / round_renew，覆盖 state/lease）；`truss hook` 规范化事件与 Claude Code adapter（SessionStart/UserPromptSubmit 注入、PreToolUse 编辑 guard、PostToolUse 提醒）；workflow decision 节点（agent/human 暂停、pendingDecision、POST /v1/runs/{id}/answer、truss twc answer）；docs/agent-hooks + tests；M14 闭合，进入 release 收口。 **MCP 写工具补齐（2026-12-20）**：`truss mcp -allow-write` 显式启用 10 个写工具：workflow_run / run_list / run_get / run_answer / twc_plan / twc_apply / plugin_install / plugin_uninstall / plugin_open / plugin_close；通过宿主 HTTP + admin.token 执行；默认仍只读。文档 docs/mcp.md，测试覆盖。 **CLI 插件运维（2026-12-20）**：`truss plugin install <zip|目录>...`（目录展开 *.zip，bundle 顺序安装）、`plugin list/status`、`plugin open/close/uninstall`；经宿主 HTTP + admin.token；README 示例。 **宿主观测 CLI（2026-12-20）**：`truss status`（/healthz + 插件状态）、`truss logs -lines N`、`truss run list` / `truss run get <id>`（含 pendingDecision）；支持 -json；README 示例。 **HTTP→CLI 全覆盖（2026-12-20）**：新增 `truss check` / `truss repair`（manifest JSON 文件/stdin）、`truss plugin manifest`、`truss api` 通用客户端（原生覆盖 capability/plugin call/bus/build 等插件/低级 HTTP 端点）；docs/cli.md 对照表。 |
| M15 | 文件访问审计 | 推迟到 v2+ | 只做留痕（ETW），不做实时阻断；需要管理员权限，默认关闭 |
| M31 | 单 exe 项目起步（release 收口） | **已完成** | 语言无关治理骨架：`truss new workspace|project` 显式区分（workspace 仅建 `truss.workspace`；project 建骨架并登记到上层或同址 workspace）；`truss new project` 写 `truss.project/`、自描述 `truss.workspace/`、**`ROADMAP.md` 全项目唯一事实来源**（生成+结构校验）、`.devnote/`、`.codereview/`、短 `AGENTS.md`；不生成语言源码；`truss help [cmd]` / `--help` 与选择型 `--list`（starter/workflow 目录）统一命令目录。**内建 workflow 全部可选**：仅写最小合同 `default`=project-check；`devnote`/`cr`/`release` 等语言无关目录模板通过 `truss workflow list/add` 选用（不自动安装）。**template export/import**（`truss-template/v1`）：`template.json`+`files/`，含项目配置、workflow、ROADMAP/AGENTS、plugin 源码；`export` 排除 `.truss/runs/.git/secrets`，`import`=安全解包+替换`{{name}}`+写后校验回滚，不执行脚本/不自动编译安装。agent 规则按需查询（`truss explain`/`truss docs`/MCP resources）；第一方插件可选内嵌 bundle；不改 TWC schema（0078 修订 2）。 **Quickstart**：新增 `docs/quickstart.md` + `truss quickstart [dir]`（= `new project` 默认参数 + 下一步卡片，不启动宿主/不装插件）；人类 5 分钟离线地板（new/project check → 启动宿主 → run default）、agent 路径（短 AGENTS/ROADMAP、decision pause+answer、hook/MCP）、template 往返；验收为干净目录单 exe 无网络 smoke。 **AGENTS.md**：`truss new project`/quickstart 必写项目根 `AGENTS.md`；优先级 `--agents <file>`（原样复制）> template 的 AGENTS > exe 内嵌默认模板（渲染项目名）；默认仅短协议+指针（ROADMAP 为 SSOT、twc context/round/run、ruleId→truss explain、docs plugin、decision answer、hook），不复制 schema/错误编号；校验失败在任何写入前报错。 **已落地（2026-12-20，v2.5.1-alpha）**：`truss new workspace|project`（语言无关骨架、workspace 自动登记/同址自引用、ROADMAP.md、AGENTS.md、`--agents` 优先级、devnote/cr/release 可选 workflow add）、`truss quickstart`、`truss help`/`--help` 与 `--list`、`truss workflow list|add`、`truss template export|import`（truss-template/v1，配置/workflow/ROADMAP/AGENTS/声明 plugin 源码、zip 安全检查、不执行脚本）；docs/quickstart.md；新增测试。**已落地补充**：`truss explain <RULE-ID>` / `truss docs <topic>`（内嵌 docs/，contractdocs 包）与 MCP resources（schema/guide/rule，initialize 声明 resources）；**已落地补充**：第一方内嵌 bundle（`truss-plugins/embed.go` + `cmd/truss/builtin_bundles.go`）→ `truss plugin install --builtin dev-workflow|site-workflow|cr-ledger` 现场组装标准 Python zip 并走宿主 `/v1/plugins/install`；**已完成**：`truss-plugins/timeooout-dev-workflow/scripts/single_exe_smoke.py`（仅复制 exe 到干净 temp → help/quickstart/project check/roadmap check/workspace check → 临时宿主 → run default → run list）；CI 两步（Linux/Windows）加入该 step；本地手动同流程通过。 **已落地补充**：`truss roadmap check` 结构校验（元信息/里程碑/Workflows 链接），`new project`/`template import` 写后校验。 |
| M32 | 插件运行时权限申请与审批通道 | **已完成**（GUI 面板后移 v2+） | 默认拒绝、manifest 声明为上限；插件通过宿主申请被 project allowlist 拦下的已声明能力；PendingApproval pending/approved/denied/expired/consumed，TTL + 审计；HTTP `/v1/permissions/request` + `/v1/approvals*`、MCP approval_list/approval_answer、CLI truss approval、GUI 面板；scope once/run，不自动写回 project.json；workflow decision 与审批分离（0079）。 **已落地（2026-12-20，第一版核心）**：`ProjectSpec.approvals {enabled,approver}`（P-027）；`capability.ApprovalManager`（pending/approved/denied/expired/consumed、TTL、once/run、approver 约束、限流）；`Host.RequestApproval` 仅允许 manifest 已声明且被 allowlist 拦截的能力；`Policy.Allow` 消费临时 grant；HTTP `POST /v1/permissions/request` + GET/POST `/v1/approvals*`；CLI `truss approval list|show|approve|deny`；MCP `approval_list|approval_answer`；Go exec `sdk.RequestPermission`、Python `request_permission`；run 记录 `pendingApprovals`；测试。**待后续**：wasm 能力桥、GUI 待处理面板、runId 自动关联/恢复与完整审计事件。 | **收尾（2026-12-21）**：wasm SDK `RequestPermission`（wasm `permission.request` host_id 能力桥）；approval 记录当前 workflow `runId` 并按 runId 精确匹配 grant；run 结束 `RevokeRun`；完整审计事件 `permission.request/approve/deny/expire/consume/use/revoke`（manager audit 回调 → 宿主日志）。GUI 待处理面板后移到 v2+，不阻塞 release。
| M33 | 交互 REPL 与后台宿主 | **已完成** | 宿主无子命令且 stdin 为终端时提供 `truss> ` REPL，直接复用 CLI 函数解析并注入启动的 -addr/-data；支持 run/status/logs/plugin/workflow/approval/check/repair/api/twc/docs/explain/help/quit；`truss serve [-daemon|-stop]` 前台/脱离终端宿主，PID `<data>/truss.pid`、日志 `<data>/truss.log`，Windows detached / Unix setsid，`truss stop` 清理；不做 systemd/Windows service（0080）。 | **已落地（2026-12-21）**：默认终端宿主启动 `truss> ` REPL（run/status/logs/plugin/workflow/approval/check/repair/api/twc plan|answer/docs/explain/help/quit；复用 CLI 函数并注入启动 -addr/-data；`-repl=false` 关闭；stdin BOM 容错）；`truss serve [-daemon|-stop]` + `truss stop`；PID `<data>/truss.pid`、日志 `<data>/truss.log`；Windows detached process / Unix setsid；`single_exe_smoke.py` 增 REPL + daemon smoke；测试。
| M34 | 多项目共享宿主（先串行） | **已完成** | 单宿主、全局数据/插件、项目 token、项目选择与 registry；默认 data 目录 exe 同级 `.truss`（`-data`/`TRUSS_DATA` 覆盖）；按项目加载 ProjectSpec/permissions/approvals/approver；一个全局 run 互斥锁串行；REPL `project use`、CLI `-project`；0081。 | **已落地（2026-12-21）**：默认 data 目录 exe 同级 `.truss`（`-data`/`TRUSS_DATA` 覆盖）；全局插件 registry + 项目上下文缓存（ProjectSpec/workspace/approval manager/project token）；`truss run --project` 从任意目录加载目标项目并按项目 permissions/approvals；审批 HTTP 按项目 token 或 admin + X-Truss-Project 选择项目 manager；CLI auto project token（403 回退 admin）；REPL `project use`（会话 chdir）；`run list/get` 汇总/查找已登记项目；全局 run 互斥锁串行（M35 再做并发）；测试/文档。
| M35 | 多项目并发 run | **已完成** | 项目级 runtime stack：每项目独立 scheduler/host/plugin tokens/Policy/approvals/runMu（项目内串行、跨项目并发）；主 HTTP 按插件 token 路由 capability/plugin.call/bus/permission.request 到所属项目 runtime；builtin-only workflow 保留 fork runtime 并发；插件安装/卸载 reload 后重建已缓存项目 runtime；并发/refresh 测试（0081）。 |

### v2.7 阶段：插件 Web UI 与工作台（§0.2.2 显式阶段边界）

- 阶段版本：**v2.7.0-beta**（由 `v2.6.2-alpha` **MINOR +1**；2026-12-24 在 ROADMAP 显式声明；2026-12-25 beta）
- 定位：把插件与管理交互从 CLI/JSON 推进到受保护、单端口、可登录的浏览器体验。不是单点修补，而是用户可见能力类别 + 对外契约扩展 + 跨多个切片的阶段交付。
- 满足 §0.2.2 的依据：
  1. **用户可见的新能力类别**：插件 Web UI（清单内静态页、工作台入口）；只读工作台（Overview / Logs / Projects / Runs / Rounds / Plugins / Goals & approvals / Workflow choreographer / Build plugins，light/dark 与 English/中文）；round 惰性启动与 write/read access 体验。
  2. **对外契约扩展**：manifest 可选 `ui.entry/instances/tools`；`/ui/<plugin>/` 静态 UI、ticket→cookie、`/session`、实例/调用/记录 API；`/v1/workbench/*` 与 `truss workbench` / `truss plugin ui`；`runs/plugins` 调用记录；round `access` 字段。
  3. **独立验收条件**：见下。
  4. **跨多个内部切片**：0096（Web UI）、0097（round 锁迁 dataDir）、0098（惰性 round/access）、0099（工作台与登录）、0100（归档，后续开发包）。
- **阶段验收条件**（全部满足才完成本阶段）：
  - [x] 0096：manifest `ui` 校验/打包/安装哈希；ticket 60 秒一次性 + `truss_ui` HttpOnly cookie；单端口壳页 + sandbox iframe + CSP；实例/工具白名单；per-runtime 数据隔离；`runs/plugins` 调用记录。
  - [x] 0097：`rounds.lock` 位于 dataDir 的 stateDir，round 不再创建项目 `.truss`。
  - [x] 0098：纯问答/只读无需 round；active write round 提示与 owner 隔离；同 owner start 幂等；write/read access 字段及独立 read round。
  - [x] 0099：`/workbench/` 替换 demo；`truss workbench` ticket 换持久化 HttpOnly cookie；Origin/CSRF；只读工作台全部页面与 English/中文切换；浏览器 E2E 通过。
  - [x] 0096 调用语义：`starting`/503、`runtime_busy`/409、并发上限 429、30 秒超时 504、`approval_required`/409 + approvalId。
  - [x] 全量 `go test ./...`、`go vet ./...`、`GOOS=linux go build ./...` 通过；default workflow 与真实浏览器 smoke 通过。
  - [ ] 后续（不阻塞本次 alpha 起步）：0096 更多安全验收/示例插件；0100 便携开发包与可嵌入运行时。
- 2026-12-25 续作：归档 accepted `0101`（工作台从只读看板升级为受控控制台）；Slice 1–5 已实现（待独立验收）：审批、Stop run、round Finish/Abort/journal、run details、插件状态/config摘要/zip+builtin安装/启停/卸载/调用记录、Hooks 16 模板编辑校验合并/预览、Goals start/check/finish/abort、SSE snapshot/日志过滤/快捷键。
- 2026-12-25 续作：归档 `0100` 修订稿（补充 §1.3 本地完整版/分发版 cli-only 构建分离，仅归档设计、不实现代码）；归档第十九轮外部独立 CR（CR-375～CR-383，基线 `c9c1430`）并修复其中 9 条问题（工作台 SSE 会话复查、hook 事件/host 参数、Hooks 草稿预览与全局继承确认、hookconfig 严格解析与路径守卫、`truss version`、quickstart 首屏流程）。

### v3 —— TWC L2 / L2.5（概率规划）

目标：TWC 把模糊需求收敛成 ProjectSpec 与候选 DAG；概率规划的正确性由 Gate 与 `project check` 兜底。

| 编号 | 里程碑 | 状态 | 说明 |
|---|---|---|---|
| M26 | TWC L2：模板化 DAG 合成 | 未开始 | 模板选择 + 有限澄清（1–3 题，给默认值）+ 参数填充 + 候选 DAG + Gate 回流 + benchmark |
| M27 | TWC L2.5：受约束缺口展开 | 未开始 | 深度先 1 层（最多 2）；优先组合已有插件成子 DAG，必要时受约束插件合成流水线；预算与白名单；运行图不含悬空缺口 |
| M28 | LLM 语义检查 + 最小澄清/确认 UX | 未开始 | 只出建议、不替换确定性判定；从 M16 拉来最小确认 UX |
| M29 | 本地签名 / 来源标记 | 未开始 | L0 签名 / 验签 + L1 静态索引（D5：v3 只做本地；市场与支付不做或押后） |

v3 验收指标：benchmark 任务集、首次过 Gate 率、修复轮数、澄清问题数、assumption 命中率、缺口展开成功率与预算合规率。

### v4 —— 产品化与团队（原 v3）

| 编号 | 里程碑 | 状态 | 说明 |
|---|---|---|---|
| M16 | 官方 UI | 未开始 | 浏览器外壳先行，Wails 外壳后置；本地服务需随机 token |
| M17 | 云编译 | 未开始 | 代码出本机有隐私成本；需要服务端与账号体系 |
| M18 | 签名与插件市场 | 未开始 | 发布者签名；`observed` 签名后可信度升级；市场 / 支付押后（D5） |
| M19 | 学习型代价模型 | 未开始 | 只调参数、只出建议，不替换确定性判定（语义检查已提前到 v3 M28） |
| — | 团队 / 云端 / 多用户 | 未开始 | 多用户做在 workspace 层（角色 + 审计 + SSO + 计费）；v2 不做多用户（devnote 0017 §9） |
---

## 2. 技术债

> 这是**当前**未还的债。当前未修 P3 见 `.codereview/BACKLOG.md`（由 `.codereview/ledger.json` 生成）；
> 历史条目与逐条状态看 ledger，`.codereview/bugs/` 仅作归档原文。
> 已经还掉的不要留在表里——留着会让"现在还有什么问题"这个问题失真。

### 2.1 仍然开放

| 项 | 优先级 | 归属 |
|---|---|---|
| SDK 的 exec 实现一律走宿主（与「本地执行 + 上报」的设计不一致） | 中 | v2 |
| `pluginRefs` 证据缺失：SDK sdk.Call 已存在，但 build 的观测扫描尚未填 PluginRefs | 中 | v2（M22） |
| `Op.Fixes` 永远为空（CR-014） | 低 | v2 |
| `M-007` 只校验 JSON 合法性（CR-016） | 低 | v2 |
| 实验统计口径（CR-018） | 低 | 与论文一起定 |
| `start` 不在 `reloadMu` 内（CR-094，低风险并发窗口） | 低 | v2 |
| D2 结构规则操作原语（M-008/9/12/15 自动修复） | 中 | v2（需要"改清单结构"的图谱） |
| 跨平台未验证（Linux/macOS） | 中 | v2（交叉编译 + CI；测试已按平台显式声明） |
| CR 产物模板压缩（C1–C3） | 低 | 下一轮 CR |
| 路由层内联闭包偏离「HTTP 只做入口」（B7） | 低 | v2 |

### 2.2 已明确不做 / 押后

| 项 | 决定 | 理由 |
|---|---|---|
| repair 口径加固（CR-069/070/079/082） | **v2** | 论文实验数据需要固定口径，v1 期间不改算法 |
| 重复诊断去重（CR-085） | **不做** | 安装路径不可达；直接去重会改变修复评分（`.devnote/0014`） |
| 批量安装原子性（CR-058） | **M13** | 组件包出现之前没有真实批量安装 |

---

## 3. 文档地图

> 每个文档只有一个职责；新增面向（M10+）时**在这张表里加一行**，
> 不要另立"要同步哪些文件"的清单——那种清单写完就开始漂。

| 文件 | 职责 | 什么时候更新 |
|---|---|---|
| `ROADMAP.md` | 进度、版本、技术债的**唯一事实来源** | 每次改状态/版本前 |
| `CONVENTIONS.md` | 工程约束（评审时的检查表） | 约束变化时 |
| `README.md` | 对外介绍 + 快速开始 + 端点表 | 对外行为变化时 |
| `docs/architecture.md` | 包结构、数据布局、五条工作流 | 结构变化时 |
| `docs/manifest.md` | 清单字段与规则规格 | 规则增删时 |
| `docs/positioning.md` | 项目定位（AI 能力边界、问题与 Truss 的回答、版本与边界） | 路线 / 定位变化时 |
| `docs/refs.md` | 外部数据出处 | 引入外部数字时 |
| `docs/repair-eval.md` | 修复质量实验与复现命令 | 算法或实验口径变化时 |
| `docs/twc-schemas.md` | TWC L1 schema（`twc/v1`）：项目 + 工作区与 P-*/W-* 规则 | schema / 规则变化时 |
| `docs/project-templates.md` | `truss project init` 模板接口：内置/外部目录模板、`{{name}}`、选择优先级 | 模板接口或内置模板变化时 |
| `truss.project/` | Truss 自己的 TWC 项目规格（自举）：验收条目 + 开发 workflow | 工程约束 / 开发流程变化时 |
| `truss.workspace/` | Truss 自己的默认工作区（自举）：项目引用与默认配置 | 工作区项目 / 默认配置变化时 |
| `docs/demo.md` | 演示动线（可当讲稿） | 演示流程变化时 |
| `docs/rc-checklist.md` | 跨机验证清单 | 打包方式变化时 |
| `docs/release-notes-v1.0.9-rc.4.md` | 本次发布说明 | 发布时按版本另建 |
| `.devnote/` | 决策与理由（为什么这么选） | 做架构决定时 |
| `.debug/` | 踩坑记录（问题是什么、为什么检查失效） | 修完安全/边界问题后 |
| `.codereview/` | 评审、审计与验收归档、`bugs/` 台账 | 每轮评审 / 审计后 |

## 4. 明确延后 / 不做的部分

这些不是"永远不做"，而是"当前版本不包含"。措辞上不要写死。

| 内容 | 结论 | 原因 |
|---|---|---|
| 代码热替换 | 延后 | 与调度器的启停语义冲突，收益低 |
| 增量拓扑更新 | 延后 | 全量重建在几十个节点规模下够快 |
| 任意资源粒度的策略引擎 | 不包含 | 能力授权的粒度只做到"路径前缀 + 读写分离" |
| exec 插件的实时文件阻断 | 不包含 | 需要内核驱动；退化为目录隔离 + 审计 |
| 单文件自包含（含工具链） | 不包含 | 体积会从约 8.6 MB 涨到数百 MB |
| **Truss Server（云端多租户 + 无头 Agent）** | 延后到 v3 之后 | 需要 wasm-only、租户隔离、远程调度；是独立产品面，不是开关 |

---

## 5. 变更记录

| 日期 | 变更 |
|---|---|
| 2026-12-27 | 版本推进 `v2.7.1-alpha → v2.7.2-alpha`（PATCH +1）：纳入同日三批修复与设计草案：不同发布者同名插件改为 `publisher/name` 身份键共存（`703cb56`）；工作台 2 秒自动刷新保留展开详情与滚动位置（`33e434a`）；按 Gloss 插件 UI 反馈修 CSP 显式 origin、`truss docs` 新增 `plugin-ui`/`workbench` 专题、壳页 hashchange 换新 ticket 整页重载与 CLI 提示（`78cf7ce`）；`0102` wasm 宿主 HTTP 代理（`net.out`）设计草案已归档（未实现）。重建 `Still_Here-v2.7.2-alpha-truss.exe`（SHA-256 `D26B18ABBCDC2CBC463526D1D74F3F468C184B40E4FB8CDFBB22BBC69CCD7AC9`，14,181,888 bytes）；`truss version`、`/healthz` 返回 `v2.7.2-alpha`，default workflow `20261227-092733-da85` 通过；full test/vet、gofmt 及 `GOOS=linux go build ./...` 通过；第十九轮独立验收仍待收口；`v2.7.0-beta` tag 保留。 |
| 2026-12-27 | 按 Gloss 插件 UI 反馈修四处：① `/assets/` 的 CSP 在 `sandbox allow-scripts` + 无 `allow-same-origin` 下额外写入请求的显式 origin（`'self'` 保留；含 Host 防注入校验与 `media-src`），同一 origin 相对 CSS/JS/图片/字体可用；② `docs/plugin-ui.md` 增补 CSP/外部媒体/`connect-src 'none'`/data URL 桥接说明与同标签换票重载；③ `truss docs` 新增 `plugin-ui`、`workbench` 专题并同步 help 与 MCP guide resources；④ 壳页监听 `hashchange`，消费新 ticket 后整页重载，CLI 未自动打开浏览器时明确提示手动复制 URL；补 CSP、hashchange Node 行为、docs/MCP 回归。full `go test ./...`、`go vet ./...`、default workflow `20261227-092301-8cb5` 通过；重建 exe `14,181,888` bytes，SHA-256 `4E305CE9FC798920BC9819E801E3C9BAD27773B28D3E6A229451E7EA15A8020B`。注：本机 Edge 159 headless 对照未能复现旧 `'self'` 拦截（新旧 CSP 下 sandbox iframe 相对资源都可加载），显式 origin 作为兼容修复保留；若反馈环境仍拦，请抓 DevTools 的 CSP violation。 |
| 2026-12-27 | 新增 `0102` 设计草案（仅方法讨论、未实现）：wasm 没有 socket，提出宿主 HTTP(S) 代理能力 `net.out` + 项目级 host allowlist + SDK `HTTPDo`；记录 SSRF/DNS pin/重定向/TLS/大小/超时/审计/配额边界与分期。另修工作台每 2 秒快照重绘会收回已展开详情：11 个详情节点加稳定 `data-detail-key`，重绘前捕获、重绘后恢复 open 状态与滚动位置；输入框/select/文本选择期间暂缓 SSE/轮询的 DOM 更新（快照仍在内存更新）。新增 Node 行为回归（展开保留、轮询暂缓、所有详情 key）。full `go test ./...`、`go vet ./...`、default workflow `20261227-085347-8a7d` 通过；重建 exe `14,176,768` bytes，SHA-256 `6ABDA12BDA064BE89DA5C38C05CA63F11488DF7284C558B700E8459E39924ED0`。 |
| 2026-12-27 | 填 v1 身份键坑：不同发布者同名插件可共存。插件身份统一为 `publisher/name`（无 publisher 退回 `name`）：registry 允许同名不同 publisher（含同版本、同批）安装并存，产物落 `.plugin/<publisher>/<name>-<version>/`，旧扁平 `Dir` 记录升级时迁移；同一 `publisher/name` 仍是升级/重复。依赖图、scheduler、repair 节点 ID 改为 `publisher/name@version`；tokens、能力 policy、数据目录、bus caller、生命周期、activation 依赖解析、插件 UI ticket/shell/cookie 与工作台 Open UI 全部按发布者身份隔离。新增同名共存、同版本批装、旧目录升级、策略隔离、调度依赖、UI URL、激活回归。真实 exe E2E：`github.com/alice/dup` 与 `github.com/bob/dup` 同名同版本 zip 同批命令安装成功并落到各自产物目录。full `go test ./...`、`go vet ./...`、default workflow `20261227-080128-e5f5` 通过；重建 exe `14,173,184` bytes，SHA-256 `B9DC903E0E7C1CFD490EFBA3DF09A4AEBC3F8F47313DD215AD702DDC17D8CAC8`。 |
| 2026-12-25 | 单 exe 体积回到 15 MB 预算内：移除插件 UI 固定壳页对 `html/template` 的唯一依赖，改用固定 HTML + `html.EscapeString` + `strings.NewReplacer`（输出与转义语义等价，保留 script/style CSP nonce 与 JSON 字面量）；不再链接 `html/template`/`text/template` 及其相关依赖（`go list -deps ./cmd/truss` 已无 template 包）。v2.7.1-alpha exe `16,690,176 → 14,168,576` bytes（14.17 MB / 13.51 MiB）；新增壳页 HTML 转义与 CSP nonce 回归。full `go test ./...`、`go vet ./...`、default workflow `20261225-054314-8a42` 通过；重建 exe SHA-256 `F948506C41B2C5C9C17CF581D6243C981786B0A997412B285C7EB718DEE72E36`。 |
| 2026-12-25 | 修复 REPL 与顶层 CLI/help 不同步：REPL 改为显式命令表 `replDispatch`（`workbench`、`goal`、`version`、`hook install` 现可调用，自动注入当前 `-addr`/`-data`），REPL `help` 只列出实际支持命令并明确 `serve`/`stop`/`mcp` 的原因；`topLevelHelp` 补 `goal`，`helpFor` 补 `goal`/`project`/`workspace`/`build`/`help`；新增 `repl_sync_test.go` 目录/分发门禁，README/docs/cli 补 REPL 用法。验证 full `go test ./...`、`go vet ./...`、真实管道 REPL（`version`/`help`/`workbench -no-open`/`goal status`/`quit`）与 default workflow `20261225-053019-f06b` 通过；重建同样 v2.7.1-alpha exe（SHA-256 `F948506C41B2C5C9C17CF581D6243C981786B0A997412B285C7EB718DEE72E36`，14,168,576 bytes）。 |
| 2026-12-25 | 重写 README 作为面向使用者的入口：用简单语言说明 Truss 是什么/解决什么问题，5 分钟接上 coding agent（Claude Code / DSH / 其他宿主），明确先安装 Hook 的强制拦截与验证方法（含 DSH 需另装桥接插件、profile 级安装提示）、agent 内 round/run 开发循环、常用 workflow/工作台/核心概念/文档地图；包结构折叠到 `## 结构` 开发参考；保留 CR-LEDGER 生成块与 repocheck 包清单。验证：full `go test ./...`、`go vet ./...`、default workflow `20261225-052151-bdad` 通过。 |
| 2026-12-25 | 版本推进 `v2.7.0-beta → v2.7.1-alpha`（PATCH +1，验收后新 alpha 周期）：包含 0101 工作台受控控制台 Slice 1–5、CR-375～CR-383 修复、追加修复（Hooks 全局保存缓存污染、dev-workflow 1.0.1 外部 dataDir 根、CLI -addr scheme）、site-workflow 1.1.6 自动评审卡片元数据；重建 `Still_Here-v2.7.1-alpha-truss.exe`（SHA-256 `F948506C41B2C5C9C17CF581D6243C981786B0A997412B285C7EB718DEE72E36`，14,168,576 bytes），`truss version` 输出 `truss version v2.7.1-alpha`；full test/vet/linux、default workflow `20261225-045643-08bf` 与仓库外 dataDir run `20261225-045558-bde7` 通过；v2.7.1-alpha 构建实测 default workflow `20261225-050259-9f97` 通过，`/healthz` 与 `truss version` 均返回 v2.7.1-alpha，served workbench.js 已含 hookMutationURL 修复。第十九轮独立验收仍待收口；`v2.7.0-beta` tag 保留为上一收口版本。 |
| 2026-12-25 | 修复新发现的三处一致性/数据安全问题：① 工作台 Hooks 保存/重置 Global 时携带当前 project query，避免仅含 global 的响应污染 Project 缓存并在后续保存时静默清空既有项目覆盖（补 JS 回归）；② `dev-workflow` Python 插件 `find_root()` 优先使用宿主 `TRUSS_PROJECT_ROOT`（及调用参数 `projectRoot`），dataDir 位于仓库外时不再在插件安装 cwd 跑 `go` 找不到 go.mod；插件升级 `1.0.1`、项目引用同步；③ CLI 客户端统一 `hostBaseURL()`，`-addr` 兼容 `host:port` / `http(s)://`，修复 run/twc/twc answer/serve/REPL 重复拼 `http://`。验证：full `go test ./...`、`go vet ./...`、Linux build、Node `--check` 通过；dataDir 位于仓库外的第二宿主 run `20261225-045558-bde7`（`-addr http://127.0.0.1:17799`，dev-workflow 1.0.1，default 8 节点）通过，直接验证 root/cwd 与 scheme 修复；主宿主 default run `20261225-045643-08bf` 通过；重建 exe SHA-256 72C0613A2C6B44FFDBD57166262C7E9AAE707BE26663D71DF3333396F68CA742。第十九轮独立审查仍 open；本批为中断会话线索的追加修复。 |
| 2026-12-25 | 评审卡片元数据改为自动：无 `REVIEW_PRESENTATION` 条目的新轮次从 README H1（含中文轮次）、结论行与评审/评审时版本字段推导 title/summary/version；手写表保留为旧轮精选覆盖。修复第十九轮（2026-12-25）CI 卡片元数据失败；`site-workflow 1.1.6` |
| 2026-12-25 | 归档 `0100` devnote 修订（§1.3 本地完整版与分发版 cli-only 分离，仅设计归档、不在本轮实现）并导入外部独立评审第十九轮 CR（基线 `c9c1430`，`v2.7.0-beta`，CR-375～CR-383：P2×1、P3×8，见 `.codereview/2026-12-25/`）。全部 9 条已修复（版本保持 `v2.7.0-beta`，待独立验收，`round` 仍 open）：SSE 每次推送前只读复查 cookie 会话（logout/idle/absolute 失效即关流，纯 token 直连不受影响）；hook `normalizeHookEvent` 统一决策与 claude-code 输出事件拼写并补 `--tool`、`{{host}}` 回填且默认 `generic`；Hooks 页预览按 scope 继承+草稿实时更新不丢焦点、Global 只继承 defaults/badge 只显覆盖继承、保存前影响确认且只交勾选覆盖项；`hookconfig` 拒绝尾随 JSON 并以 `os.OpenRoot` 句柄相对操作拒绝父路径/目标 symlink 与越界 junction；新增 `truss version` / `--version` / `-version`（不支持 `-v`）；quickstart 输出、README 快速开始与 `docs/quickstart.md` 首屏统一为交给 agent（`AGENTS.md`+`ROADMAP.md`）主路径，手动前台+`run` 下沉进阶小节。验证：`gofmt` 无输出、`go vet ./...`、`GOOS=linux go build ./...` 通过，全量 `go test ./...` 覆盖通过（本机沙箱下 `cmd/truss` 与外层 workspace 探测隔离跑，见 `01-fix-report.md`）；本机 Windows 无 `gcc` 未跑 `-race`（留 CI/独立验收环境）。修复报告 `.codereview/2026-12-25/01-fix-report.md`；default workflow `20261225-040445-9f4b` 全部 8 节点通过（`status=succeeded`），`records-validate`、`index-build`、`cr_ledger.py check`、`repocheck` 通过。TWC 执行 round `20261225T032446-cd4dcdb8` 已收口；CR 轮次 `2026-12-25` 保持 `open` 待独立验收。 |
| 2026-12-25 | 完成 0101 工作台控制台 Slice 2–5：Rounds/Run 详情与 round Finish/Abort/journal、read rounds；插件状态/config摘要/zip+builtin安装/启停/卸载/调用记录；Hook 提示词模板（16 key/参数白名单/default<global<project/显式空/原子保存/非法回退，hook 决策不变）与 Hooks 页；Goals start/form/Advance-Check/Finish/Abort；SSE snapshot 流/日志 level+project 过滤/快捷键。full `go test ./...`、`go vet ./...`、`GOOS=linux go build ./...` 通过；default workflow `20261225-000533-3b68` 通过；Node `--check` 通过；host 实际 smoke 验证 snapshot 新字段/hooks 16 key + 23 params/SSE `event: snapshot`；重建 `dist\Still_Here-v2.7.0-beta-truss.exe`（SHA-256 944EE5747AF3E9BB19DEBB2300E743B5A2D2EE667AB2A3737A5CFC9C69F0B08C，16,606,208 bytes）。真实浏览器 E2E 本切片未重试（前序 Edge headless 受 DSH 沙箱限制）；以 HTTP 路由/权限/CSRF 测试、UI 资产 smoke 与 Node syntax check 等价覆盖。 |
| 2026-12-25 | 归档 0101「工作台从只读看板升级为受控控制台」并实现 Slice 1：审批 approve once/run/reject（复用 `/v1/approvals/{id}/decision`，工作台以 cookie+CSRF+Origin+X-Truss-Project 路由，actor=human）；新增 `POST /v1/runs/{id}/cancel`、host-wide run cancel 注册表（Run/StartAsync 注册、startup 队列 RunMu ctx-aware、workflow ctx 边界检查）；2s 自动刷新/hidden pause/manual toggle、loading/toast/confirm/401；补 handler/auth/取消/UI资产测试。full test/vet/linux 与 default workflow `20261224-234225-0fa1` 通过；Node `--check` 通过；Edge headless E2E 受 DSH 沙箱限制未能启动（未作为通过依据），以 HTTP/路由与 UI 资产 smoke 等价覆盖；重建 v2.7.0-beta exe。 |
| 2026-12-25 | 首页项目路线改为当前 v2.7 阶段四切片（0096 插件 Web UI / 0097 round 锁迁 dataDir / 0098 惰性 round 与 read access / 0099 只读工作台，状态读阶段验收清单）；删除页首 `open-source / Apache-2.0` eyebrow；`site-workflow 1.1.5` |
| 2026-12-25 | 补第十八轮评审卡片 `REVIEW_PRESENTATION`（第 18 轮、v2.7.0-alpha）；`site-workflow 1.1.4` |
| 2026-12-25 | 发布 **v2.7.0-beta**（`v2.7.0-alpha → v2.7.0-beta`）：第十八轮 CR-371～CR-374 验收通过，0096–0099 插件 Web UI/工作台阶段交付；创建 annotated tag `v2.7.0-beta`。验证 full test/vet/linux 与 default workflow `20261224-161121-68ad` 通过；`/healthz`、status 返回 v2.7.0-beta；构建 Still_Here-v2.7.0-beta-truss.exe。 |
| 2026-12-25 | CR-371～CR-374 独立验收通过（`01-acceptance-1.md`）：round.json=accepted/fixed，ledger round closed=true、4 findings acceptanceText=通过/acceptanceEvidence=2026-12-24/01-acceptance-1.md，ROADMAP latestCommit=ccc19c9；records-validate、cr_ledger check、default workflow `20261224-160854-6e2d` 通过。 |
| 2026-12-24 | 第十八轮 CR-371～CR-374 修复：异步启动 starting 占位写目标项目 runs/workflows（主 stack runsDir 为空也可查）；admin.token 跨重启复用（显式替换/删除才轮换，session 指纹匹配）；工作台 withAuth 落盘按 60s 节流、登录/logout 立即；lookup→relock 会话被并发删除不再注入 admin 身份。补测试与文档，full test/vet/linux 与 default workflow `20261224-155110-ba5a` 通过；重建 v2.7.0-alpha exe。 |
| 2026-12-24 | 修 UI/workflow runtime 并发边界：RuntimeManager.Get 增加每项目 runtimeBuildMu 单飞（并发 Get 只 Build 一次，失败清缓存后重试），补并发回归；truss_ui Set-Cookie 用 renewedAt 限频（5m，内存仍每请求滑动），版本升级拒绝后清理旧 session；成功调用产生 pending approval 时成功 data 带 approvalRequired/approvalId。full test/vet/linux 与 default workflow `20261224-151137-237f` 通过；重建 v2.7.0-alpha exe。 |
| 2026-12-24 | 修 0096/0099 六项 UI 安全与生命周期问题：truss_ui 30m 滑动（Set-Cookie 续期）+2h 绝对上限及测试；RuntimeManager 失败前清 pc.Runtime、下次 Get 重试重建及测试；插件 UI 每会话 CSRF（GET/POST session 返回，shell 带 X-Truss-CSRF；/api/call 同源 Origin+CSRF、/api/calls CSRF）；/api/calls 限定 standalone/已注册 Available 项目；caller 通过 X-Truss-Caller 区分 cli/mcp/http/ui；成功调用不再被新 pending approval 强行改 409 approval_required。full test/vet/linux 通过，default workflow `20261224-150506-2272` 通过；重建 v2.7.0-alpha exe。 |
| 2026-12-24 | 修 CI flaky `TestStartAsyncEarlyFailureMarksPlaceholderFailed`：`runhost.StartAsync` 等待循环去掉 `run.json` 轮询与 `errCh` 的竞态，改为只等 worker 结果或 bounded timer；在 deadline 再非阻塞查一次 errCh；新增确定性回归（placeholder 先标 failed、随后 worker 返回 error，不能丢原错误）。50 次 runhost 测试、全量 test/vet/linux、default workflow `20261224-144810-a8b3` 通过；重建 v2.7.0-alpha exe。 |
| 2026-12-24 | 版本推进 `v2.6.2-alpha → v2.7.0-alpha`（MINOR +1，§0.2.2 新阶段边界）：声明 v2.7「插件 Web UI 与工作台」阶段；用户可见新能力类别（插件 Web UI、只读工作台/双语、惰性 round/write+read）；对外契约扩展（manifest ui、/ui ticket+cookie、/v1/workbench/*、truss workbench / plugin ui、runs/plugins、round access）；阶段验收条列于 v2.7 阶段小节；0096/0097/0098/0099 与其测试为成员切片。验证：full test/vet/linux、default workflow `20261224-143901-17be`、`/healthz`/status报告 v2.7.0-alpha。 |
| 2026-12-24 | 0098 后续：实现 read round 独立 `read_rounds.json`（不写 rounds.json/journal、不增 stateVersion/fencing）；多个 read 并发、可与 write 并存、不占写锁、不授权编辑、Stop 不拦、30m lease 过期；同 owner 同 workflow/node start 幂等；`round state` 返回 readRounds；hook SessionStart 只提示 read 会话，编辑仍要求 write。全量 test/vet/linux、default workflow `20261224-143246-0892` 通过；CLI smoke：write round 活跃时 `--access read` 成功两次（不改变 write state/fencing，state 返回 readRounds=2）；重建 exe 后已删除该 smoke sidecar。 |
| 2026-12-24 | 实现 0098（write/惰性切片）：hook SessionStart/UserPromptSubmit 改“纯问答只读不需要 round，写前才 start”；其它 session 的 active write round 注入只读提示，编辑 PreToolUse 按 owner/round/lease 拒绝，Stop 只拦 own write；Round/Journal/activity 加 `access`（默认 write；read 值冻结、当前拒绝创建为后续）；CLI/MCP/HTTP start 透传，同 session 相同 workflow/node 幂等复用现有 round；AGENTS/quickstart/agent-hooks/help 同步；新增回归测试。全量 test/vet/linux 通过；default workflow `20261224-142423-92d7` 通过；重建 exe 的 CLI smoke：同 session 重复 start 返回现有 round=20261224T142019-5351b0c3/fencing=65，未新建第二个。 |
| 2026-12-24 | 修复 workbench 文档接入：排除 `docs/embed.go`（Go embed 源文件）进入站点与 Docs 资产列表，避免生成 `site/docs` 被 `go test ./...` 编译报 `*.md: no matching files found`；`site-workflow 1.1.3` |
| 2026-12-24 | 站点支持 0099 工作台静态原型：`docs/**/*.html` 在 MkDocs hook 中注入 SEO/OG/Twitter 元数据并去 Google Fonts 外链（源文件不改）；Docs 页把原型按 `工作台原型` 展示并显示 HTML 徽标；`site-workflow 1.1.2`；site check 285 HTML 页全通过 |
| 2026-12-24 | 0096 调用语义补齐：project runtime 未启动→503 starting + Retry-After + 后台启动；active workflow→409 runtime_busy；UI 并发上限4→429；30s超时→504；新 pending approval→409 approval_required+approvalId；UI调用失败/超时仍写runs/plugins。真实InPrivate Edge E2E通过：手动token登录切换、English/中文、Build只读页（CUA驱动）。归档0100《便携嵌入形态、项目插件分发与 Truss 开发包》（原样，devnote/README与ROADMAP索引已重建；当前不改实现）。全量test/vet/linux通过，default workflow `20261224-141136-5b96` 通过；0100 records-validate + index-build 通过。 |
| 2026-12-24 | 0099 剩余切片：新增工作台 English/中文切换（所有导航/视图/表格/空状态/提示/sign-in 文本；默认跟随浏览器语言，localStorage 只存语言）；Build plugins 接只读数据：`<dataDir>/src` 源码目录、CLI 构建步骤、build 相关日志；`docs/workbench.md` 更新。全量 test/vet/linux 与 default workflow `20261224-135857-25f0` 通过；smoke snapshot buildSources=0 workflows=4、双语资产served。浏览器 E2E 脚本已写但 DSH 沙箱下 Edge headless 启动失败，未验证。 |
| 2026-12-24 | 恢复 light/dark sign-in 原型；修复手动 token 登录成功后页面不切到工作台：`.shell`/`.signin` 的 display 覆盖了 hidden 属性，补 `[hidden]{display:none!important}`；补手动 token 成功换 session 回归测试（/v1/workbench/session/token → me 200）；全量 test/vet 与 default workflow `20261224-134506-5fb4` 通过；重建 exe smoke session/me 200、hidden CSS 已 served、sign-in原型2张。 |
| 2026-12-24 | 0099 续：工作台快照新增真实 Goals（goals/*.json）与 approvals（已加载项目 runtime）、只读 Workflow choreographer（已注册项目 workflows/*.json 与节点）；页面接上 Goals/approvals 与 Choreographer，Build plugins 仍为后续原型入口；按用户要求删除 light/dark sign-in 两张原型（余18张），实际登录引导仍保留；全量 test/vet/linux build 与 default workflow `20261224-133830-6768` 通过；真实snapshot smoke projects=1 plugins=3 runs=71 workflows=4。 |
| 2026-12-24 | 实现 0099 工作台首版：归档 20 张 light/dark 原型到 docs/workbench/prototypes；`/workbench/` 嵌入单页替换 `/demo/`，`truss workbench` 申请一次性 60 秒 ticket 换 `truss_workbench` HttpOnly cookie（30 天滑动/90 天绝对、持久化哈希 session、admin token 轮换失效）、手动 token 兜底、logout、`/v1/workbench/me|snapshot`；cookie 认证管理 API，写请求同源 Origin+CSRF 拒绝 Origin:null；`truss plugin ui` 与工作台 Open UI 申请插件 ticket；只读 Overview/Projects/Runs/Logs/Rounds/Plugin manager，Goals/approvals、choreographer/build 为原型入口后续。全量 test/vet/linux build 与 default workflow `20261224-133317-b3dc` 通过；重建 exe 真实 smoke：`truss workbench -no-open` → ticket → cookie session → `/me` → snapshot 200（projects=1 plugins=3 runs=70 logs=10）→ `/workbench/` 200。 |
| 2026-12-24 | 同步 0096/0099 统一认证模型：作用域 cookie `truss_workbench`/`truss_ui` 互不复用、首次进入 ticket→cookie、无 cookie/ticket 只显示引导不自动签发、ticket 60秒/cookie 30分钟滑动+2小时绝对、`POST /ui/<plugin>/session`、CLI/工作台 ticket 来源与 manual token 兜底、Origin:null/CSRF 边界、审批/starting/超时调用语义、calls 权限与 plugin.call/bus 不进 runs/plugins、ui.tools 保留工具、静态资源 nosniff/无目录列表/映射规则、修正独立端口笔误。代码先把旧 `/api/session` 迁到 `/session`、ticket TTL 60s 与会话30m；CLI/工作台/审批响应后续落地；全量 go test/vet/linux build 与 default workflow `20261224-125817-e8a9` 通过。 |
| 2026-12-24 | 实现 0096 插件 Web UI 主体：manifest 可选 `ui.entry/instances/tools` 严格校验，build 将入口目录静态文件打同一 zip，registry 安装/哈希校验；单端口 `/ui/<plugin>/` 薄壳 + ticket 换 HttpOnly SameSite=Strict `truss_ui` cookie + sandbox iframe/postMessage bridge + CSP/no-store/no-referrer；`/api/instances` 返回 standalone + 已注册项目不启动 runtime，`/api/call` standalone 主 stack、project runtime；插件数据改为 `instances/standalone` / `instances/projects/<id>` 并注入 `TRUSS_INSTANCE_ID`；新增 `runs/plugins/<callId>/call.json`（truss.plugin-call/v1，成功失败均记，500 条上限）及 `/api/calls`；新增 manifest/build/HTTP UI 合约测试与 docs/plugin-ui.md；全量 go test/vet/linux build 通过，default workflow `20261224-104637-60d2` 通过。 |
| 2026-12-24 | 实现 0097：round 跨进程锁 `rounds.lock` 从项目 `.truss/` 迁入 dataDir 的 `projects/<projectID>/`（`Store.lock` 使用 stateDir；Unix/Win 锁语义不变）；round Start/Finish/Renew 不再创建项目 `.truss/`，旧残留不自动清。补 stateDir 锁位置/空锁文件/无项目 .truss 回归测试；更新 architecture/quickstart/README 与 roundselfcheck 注释；保留模板 `.gitignore` 的 `.truss/`（`truss build` 默认 out/work 仍是 cwd `.truss/.temp`，与 round 无关）；default workflow `20261224-103140-c3b5` 通过；新 exe 新建临时项目真实 start/finish smoke：项目目录始终无 `.truss/`，`<data>/projects/<id>/rounds.lock` 存在。 |
| 2026-12-24 | 修复非默认 `-addr` daemon 下客户端仍连 7777：新增 `resolveHostAddr`，所有运行期 CLI 未显式传 `-addr` 时读取 `<data>/truss.addr`、读不到才回退 `127.0.0.1:7777`；显式 `-addr` 仍最高优先，`hostHTTP`/`api`/`run`/`twc`/MCP 等路径统一走解析，连接失败报错提示核对 `-addr` 与 `<data>/truss.addr`。补解析/HTTP 回归测试并更新 CLI 文档与 README；default workflow `20261224-102529-95cb` 通过；临时宿主 `-addr 127.0.0.1:7797` + 独立 dataDir 真实 exe smoke：不传 `-addr` 的 `status` / `run list` 均成功，错误显式地址报错带 `-addr`/`truss.addr` 提示。 |
| 2026-12-24 | 归档 0096–0099 四份设计：0096 替换为同日修订稿（Web UI 改为真实项目 runtime 路由、单端口宿主壳 + 沙箱 iframe、UI ticket 与 `runs/plugins` 调用记录），新增 0097（`rounds.lock` 迁入 dataDir、移除项目 `.truss`）、0098（round 惰性启动、`access` 与活跃写提示）、0099（内嵌工作台与 HttpOnly 登录会话，替代 demo）；版本规则 §0.2 改为只有 ROADMAP 显式声明的新阶段边界才 `MINOR+1`，新增 §0.2.2 可核对定义，CR 结束/阶段内小更新只按 PATCH；本次归档不改当前版本号 v2.6.2-alpha。 |
| 2026-12-24 | 版本推进 `v2.6.1-alpha → v2.6.2-alpha`（PATCH +1）：新增 accepted devnote 0096 插件 Web UI 设计——插件 zip 内可选 `ui` 静态页面，Truss Host 托管静态资源并提供 `/ui/<plugin>/api/instances` 与 `/api/call`（复用 0089 standalone 直调、无项目/round），实例用页面下拉框逻辑选择，UI 使用短时插件作用域 token/cookie、不暴露 admin token；记录同源隔离与实现切片。 |
| 2026-12-24 | 实现多会话独立 DSH hook（0095）：`truss hook install --host dsh` 改为 profile 级全局安装，dataDir 固定为安装 exe 同级 `.truss`，生成全局 settings/安装提示与不含 `projectDir` 的 bridge bundle；`truss hook --route-by-session` 按 payload `session_id` + `cwd` 路由并校验 active round 的 `ownerSessionId`；`truss twc round start` 默认读取 `DSH_SESSION_ID`，MCP `round_start` 可选 `sessionId`，goal 自动阶段 round 继承 goal owner；保留无 `session_id` 旧宿主兼容与同项目单 active round 边界。补安装器/多会话路由/owner 持久化回归测试及文档，default workflow `20261224-052944-4799` 通过；真实 exe 两项目 smoke：session-a 仅 pa、session-b 仅 pb 的 active round 放行，跨 session 被拒。 |
| 2026-12-24 | 修复 `truss build --target=python` 仍提前解析/下载托管 Go 工具链的 bug：仅在目标为 `exec` / `wasm` 时解析 Go（`buildTargetNeedsGo`），Python 目标直接打包；补目标分派与无 Go 工具链构建回归测试并更新 rc-checklist，default workflow `20261224-043919-c073` 通过。 |
| 2026-12-24 | 修复托管 Go 工具链跟随 cwd 的 bug：`truss build` 新增 `-data`（默认 `defaultDataDir`，与宿主共享数据目录；REPL 转发宿主 `-data`），`managedGoRoot` 先看 `TRUSS_TOOLCHAIN_DIR`，否则 `<data>/.toolchain`，不再固定在 `cwd/.truss/.toolchain`；更新 rc-checklist 并移除 ROADMAP 技术债项，补路径与 REPL 参数回归测试，default workflow `20261224-042302-6072` 通过。 |
| 2026-12-23 | 版本推进 `v2.6.0-beta → v2.6.1-alpha`（PATCH +1，进入新 alpha 周期）：新增 `truss hook install --host dsh`——生成 `.claude/settings.json` 与 `<data>/dsh-hooks/truss-claude-hooks-bundle/` 稳定 DSH bridge bundle（包名 `@local/dsh-truss-hooks-bundle`、行 id `truss-dsh-hooks`，与旧 `.cache` 残留区分），并把带 `TRUSS DSH HOOK SETUP` 标记的首次安装 prompt 写入项目 `AGENTS.md`；重载/新开 DSH 会话后由 agent 读取提示，按 DSH 权限审批自行安装官方 bridge 包，Truss 不改 DSH profile。补 DSH 安装器/幂等提示块/版本检测测试与文档；构建 `Still_Here-v2.6.1-alpha-truss.exe`，default workflow `20261223-160649-081e` 通过，用于新项目验证。 |
| 2026-12-23 | v2.6.0-beta 版本名定为 **Still_Here**（ledger `project.versionName` 更新并重渲染 ROADMAP；release tag 同步到含该元数据的提交）。 |
| 2026-12-23 | 修复代码评审归档页第 11 轮起的卡片展示：补全 `REVIEW_PRESENTATION` 的 8 条 title/summary/version（含 RoundJournal 补录），并让 fallback 能解析粗体 `评审版本`；`check_site` 增加缺版本/回退元数据门禁；`site-workflow 1.1.1` |
| 2026-12-23 | 发布 **v2.6.0-beta**：补齐上一周期漏计的 MINOR +1（`v2.5.9-alpha → v2.6.0-beta`；`v2.5.7`～`v2.5.9` 为未发布的内部 alpha 号，不复用）。第十七轮 CR（CR-361～CR-370）验收通过，P3 backlog CR-360/331/322 清理完成，0092–0094 内部架构重构周期结束；创建 annotated tag `v2.6.0-beta`，准备 v2.6 收口。 |
| 2026-12-23 | 清理最后一条带 ownerRound 的 P3 backlog CR-322（`template-and-usage-optimization`）：异步 run 先预写可查询的 `status=starting` 占位 run.json（runId/canonical root/inputs）；3 秒等待超时改为返回同一 runId+`status:starting` 且无错误，调用方用 `GET /v1/runs/{id}` 轮询而非重试新建 run；早错仍返回并标记占位 failed；`RecoverInterruptedRuns` 恢复 starting→failed；补超时/早错/恢复回归测试与 MCP/CLI/quickstart 文档；default workflow `20261223-151005-2308` 通过；待独立复验。 |
| 2026-12-23 | 清理 P3 backlog CR-331（`ownerRound=template-and-usage-optimization`）：`GoalProjectDigest` 改为只排除项目根相对 `.git/.truss/runs/shared`（嵌套同名目录计入），返回 `(digest,error)` 并传播遍历/读文件错误；大文件改 `io.Copy` 流式 SHA-256。`Start` 在 `StartRound` 前计算 digest，失败不建 round/不保存 goal；`Check` digest 失败持久化 blocked/LastError/Attempts、failed 收口阶段 round、保存/publish 并返回错误。补 domain/service 回归测试；default workflow `20261223-145738-6061` 通过；待独立复验。 |
| 2026-12-23 | 清理 P3 backlog CR-360（`ownerRound=workspace-permissions-followup`）：按 devnote 0082 将 workspace 从生产 runtime 解绑落为显式废弃——`EffectiveAllowlist` / `pluginconfig.Resolve` 移除 workspace 入参，`NewCapabilityHost` 不再传 `WithWorkspaceRoot`，运行时仅项目 permissions/plugins.config 生效；补 `NewCapabilityHost` 项目权限与 workspace fail-closed 回归测试；同步 README/docs/twc-schemas/architecture 中误称 workspace 运行时权限、pluginDefaults、twc.planner 生效的说明；default workflow `20261223-144557-088a` 通过；待独立复验。 |
| 2026-12-23 | 第十七轮独立 CR（`2026-12-23-02`）CR-361～CR-370 修复：`/v1/build` publisher 校验前移与目录断言；hook Bash 只读前缀元字符过滤；Python SDK 事件分支写调用深度；wasm 自订阅延迟投递剥离重入标记；损坏 active journal 备份并恢复 failed 终态；once 文件能力并发消费只放行一次；HEAD `/v1/` 同样鉴权；install/uninstall 激活结果读取串行化；AnswerRun 拒绝非 waiting run 且恢复清 pendingDecision；RegisterRun 失败即中止并持久化失败记录。回归测试已补，default workflow `20261223-141615-3861` 通过；`2026-12-23-02` 独立验收通过（见 `.codereview/2026-12-23-02/01-acceptance-1.md`）。 |
| 2026-12-23 | 完成 0094 后按版本规则 PATCH+1：`v2.5.8-alpha → v2.5.9-alpha`；0092 app 拆分、0093 接线修复/门禁、0094 internal 按层分组（切片 0–6）内部重构周期收口。 |
| 2026-12-22 | CR-334～CR-345 修复：finish 前 journal 校验/读错误不覆盖/空 summary 拒绝/artifact 存在与 roundId 交叉校验/锁内原子错误传播；MCP round_* 统一走 host HTTP；start actor/goal、finish actor/goal/手工 decisions、handoff.next[]；lease 过期不绑定；runs 缓存删除降级归档；ROADMAP 索引链接；null inputs 防 panic；journal 时间/action/rounds 一致性；清理 runs/rounds 死代码与 lockfile；hook matcher 升级。自动化测试通过，待独立复验；推送因 GitHub SSH 443 超时暂留本地。 |
| 2026-12-22 | CR-346～CR-347 残余修复：start/finish journal 写失败回滚 state；active journal run 缓存保护与降级校验；终态 run 必须 run action；finish 返回手工 decision ID 映射；重建 ROADMAP 索引；真正取消跟踪 .truss 锁文件；文档/注释与 dataDir RoundJournal 对齐；归档 0090 自动上下文包、0091 架构维护、0092 app 拆分。自动化测试通过，待独立复验。 |
| 2026-12-22 | CR-348～CR-351 修复：引入最小 `round.Store`（canonical root/dataDir 显式注入，删除 SetDataDir 与本地 .truss fallback）；CLI/Host/MCP round 路径 canonical 化；过期接管快照 state+旧/新 journal 全量回滚；RecordRun 幂等 upsert + finish 前 reconcile、run journal 写失败写 run.Error；清理 round 注释/usage/ROADMAP M30 历史表述。B 方案与 app 拆分未启动。 |
| 2026-12-22 | CR-352～CR-354 残余修复：快照删除事务前不存在的新 journal；journal 先于 state 落盘并加 OpenStore 崩溃恢复（journal 终态补 state、active 缺 journal 落定 failed、清理 orphan active journal）；records-validate 增加 DataDir 集成入口；Journal roundId 安全 slug 校验；清理 projects/round_service/twc_round 注释。 |
| 2026-12-22 | Windows CI flake：run.json 原子替换在并发 reader 短暂占用目标时对 access denied 做 2s 重试，修复真实临时目录下 TestDecisionPauseAnswerRoundTrip 的 rename 失败；CI-like 临时目录全量 go test 通过。 |
| 2026-12-22 | app 重构前置 0：删除 app 侧 round mirror（roundStateMirror/mirrorRoundState/restoreRoundMirror）与旧测试；项目目录不再由 Host round 动作写 `.truss/rounds.json` / `.truss/rounds/`，仅保留 Store 的 `.truss/rounds.lock`；补不写 legacy mirror 的回归测试，并清除本地 .truss legacy rounds.json。 |
| 2026-12-22 | 0092 切片 1：新建 `internal/recordsbuiltins`（records.go / cr.go / builtins.go），迁移 records-validate、index-build、cr-result、cr、cr-fix 及解析/校验/索引实现；app 只保留 builtin 注册与兼容薄入口；对应测试随包迁移并补 cr/cr-fix 覆盖；README 与 architecture 包/依赖表更新。 |
| 2026-12-22 | 0092 切片 2：新建 `internal/runstore`（Record/Store、run.json 原子读写/列表/查找、run 目录、缓存淘汰、启动恢复、Windows rename 重试）；app workflow_runs 仅留活动 run 注册/审批注入/项目过滤协调；recordsbuiltins 的 journal 校验复用 runstore；缓存测试与恢复测试随包迁移，README/architecture 包表更新。 |
| 2026-12-22 | 0092 切片 3：新建 `internal/pythonenv`，迁入 Python 解释器解析、版本约束、venv/pip/uv 准备、崩溃恢复、懒启动 runtime；app python.go 仅保留显式 Config 薄适配，stack 工厂改用 pythonenv.NewLazyRuntime；相关测试随包迁移并补 venv/lazy 测试；README/architecture 包表更新；修 TestCR321AsyncFastWorkflowReturnsRunID 的 TempDir cleanup 竞态。 |
| 2026-12-22 | 0092 切片 4：新建 `internal/goalservice`，迁出 Goal 类型、存储、模板/快照/digest/验收纯逻辑与 Start/Finish/Check 状态机；Service 通过 StartRound/FinishRound/RunStage/PublishActivity 函数端口调用 app，app goal.go 仅 action 适配与锁/端口接线；goal 测试迁出纯领域并新增假端口阶段推进/预算独立测试；README/architecture 包表更新。 |
| 2026-12-22 | 0092 切片 5：新建 `internal/twcplan`，迁出 planner 调用/重试反馈、候选 L1/激活检查、apply/备份/写后校验回滚与 symlink 防护；Service 注入 Call/InstalledManifests 端口；app twc_plan.go 仅 HTTP/provider 适配与端口接线，twc_apply.go 删除；planner/apply 测试改为 fake Call 与 Service.Apply 独立测试；README/architecture 包表更新。 |
| 2026-12-22 | 0092 切片 6：新建 `internal/runhost`，迁出单次 run 执行管线、异步入口/forced run id、decision 等待/回答与 journal 采集；Service 显式注入 runstore/builtins/inputs/clock-ID/scheduler/活动 run 注册/缓存与 run 回调；app workflow.go 保留 admission/runtime 分发与 builtin 定义，主路径和 builtin-only fork 共用 runhost.Service.Run；decision/journal 相关独立测试新增；README/architecture 包表更新；Windows run.json 并发读取 access/sharing 错误重试。 |
| 2026-12-22 | 0092 切片 7 第一批：新建 `internal/roundhost`（round action + Start/Finish gate + run 准入）与 `internal/host`（canonical 路径/ID + activity 快照）；app round_service/round_admission/activity 改薄适配，host/roundhost 独立测试新增；stack/projects/project_runtime/app.go 的迁移留作 7 后续批次。 |
| 2026-12-22 | 0092 切片 7b 第一批：`internal/host` 新增泛型 ProjectContext、NewProjectContext、WriteProjectRegistration、SpecApprovalConfig、ApprovalManagerMatches；app projectContext 改为 host.ProjectContext[*stack] 别名、PendingRuns 导出字段；上下文/注册/审批配置独立测试新增；stack 生命周期与 app.go HTTP 装配仍待后续批次。 |
| 2026-12-22 | 0092 切片 7b 第二批：迁出 Host 进程基础设施到 `internal/host`（LockDataDir/ListenWithFallback/PID alive、NewToken、LoadInstalled 哈希校验、WithLogging 中间件）；app 删除 listen/alive 文件与对应 app.go 实现，stack/projects 改调 host；测试兼容 wrapper 保留；stack 生命周期/project_runtime/Run HTTP 编排仍待后续。 |
| 2026-12-22 | 0092 切片 7b 第三批：迁出 NewProjectApprovalManager 与 EffectiveAllowlist 到 `internal/host/approval.go` 并新增独立测试；app 对应 helper 改薄调用（host 增加 twc/workspace 依赖）；stack 生命周期/project_runtime/Run 编排仍待后续。 |
| 2026-12-22 | 0092 剩余工作重排为新切片 8–11：8 ProjectRegistry；9 RuntimeLifecycle；10 Stack 生命周期；11 app.go 活动 run/loggedStore/Run/HTTP 收尾。切片 8 完成：internal/host 新增泛型 ProjectRegistry（上下文/token 锁、ensure/refresh/approvals/authorize），app projects.go 改薄、stack 三字段合成注册表；host registry 独立测试新增。 |
| 2026-12-22 | 0092 新切片 9 完成：internal/host 新增泛型 RuntimeManager/RuntimeHooks（generation 缓存、build 期间失效重试、Invalidate、Runtimes 过滤快照）；app project_runtime 的 projectRuntime/invalidate/runtimeStacks/stackForPluginToken 改走 manager，build 装配与 HTTP/token 适配留 app；host runtime 独立测试新增；剩余切片 10–12（Stack 生命周期、Run 状态、app.go 收尾）已详细列入 0092 记录。 |
| 2026-12-23 | 0092 新切片 10a（第一批）完成：internal/host 新增插件 runtime 构建的纯装配阶段（PluginTokens/NewPluginTokens、NewPluginScheduler、NewCapabilityHost），app stack.load 改调 host helper；factory 的 exec/wasm/python 接线与锁顺序开始/替换/停止旧栈仍在 app，留 10b/10c；host pluginruntime 独立测试新增；文档依赖表更新（host +runtime/scheduler）。 |
| 2026-12-23 | 0092 新切片 10b（第一批）完成：internal/host 新增 PluginRuntimeState（scheduler/host/token maps，锁安全 Scheduler/Host/Start/Replace/CTL/HasCTL）；app stack 删除 mu/sched/host/ctl/tokens 字段并统一走 pluginState；load/start/now/statuses/token 路由改用 host state；新增 host runtime_state 独立测试；project_runtime 版本头更新。 |
| 2026-12-23 | 0092 新切片 10b（第二批）完成：internal/host 新增 RunningPluginIDs/ReopenRunningPlugins/CloseOnSchedulers/ReapIdleSchedulers/StopAllSchedulers/MergePluginStatuses；app stack 增 schedulersNow 集合并替换 reload/close/reapIdle/stopAll/statuses 的对应实现；host plugin_lifecycle 测试新增；文档同步。 |
| 2026-12-23 | 0092 新切片 10c（第一批）完成：internal/host 新增 PluginFactoryDeps/NewPluginRuntimeFactory，迁出 exec/wasm/python runtime factory 策略；app stack.load 改为注入端口调用 host factory；缺 token factory 测试新增；host 依赖表 +pluginconfig/pythonenv。 |
| 2026-12-23 | 0092 新切片 10c（第二批）完成：host 新增 ReplaceAndStop、FindInstalledPlugin、OpenInstalledPlugin；app stack.load 替换/Stop 与 close/open record/ResetUsage/sched.Open 顺序改走 host helper；新增缺失 record 测试；reload/stop 控制流与 applyRunRoots 回调留 app。 |
| 2026-12-23 | 0092 新切片 11 完成：internal/host 新增 RunScope/RunState（本地 active run scope、ApplyHostRoots、ActiveRunIDForProject、root active IDs/project 计数、PreserveIDs）；app stack 删 runStateMu/activeRuns/activeIDsMu/activeRunIDs/activeProjects 字段改持 host.RunState，register/unregister/hasActive/preserve/load 重放/activity 改走 host；RunState 独立测试新增；README/architecture/0092/ROADMAP 更新。 |
| 2026-12-23 | 0092 新切片 12（第一批）完成：internal/host 新增 LoggedStore（安装/卸载/purge 日志与激活状态，Reload/StopPlugin 端口）和 StopInstalledPlugin；app 删除 loggedStore 改用 host.NewLoggedStore，并新增 stopInstalledRecord 回调；host plugin_store 单测新增；剩余 Run HTTP/进程编排收尾。 |
| 2026-12-23 | 0092 新切片 12（第二批）完成：host 新增 NewHTTPServer/ServeHTTP（超时配置、serve/shutdown、idle reaper），app.Run 末尾改 host server/serve helper；http_server 独立测试新增；收紧 ProjectRegistry 错误粒度、RefreshSpecIfChanged/RuntimeManager 注释与测试 ProjectsLocked 加锁；切片 12 收尾。 |
| 2026-12-23 | 0092 最终清理批：新建 internal/devbuiltins 迁出 builtinTasks/runGoFmtFix/goBin/runGoTask/runConsolidate/硬链接检测，app workflow.go 仅存入口/admission/runtime 分发；roundhost 新增 ReconcileRoundRuns，app workflow_journal 删除 reconcile；删除 app host_adapter.go 与 records_builtins.go 兼容 wrapper并更新全部调用/测试；README/architecture/0092 同步。 |
| 2026-12-23 | 0093 / CR-355～359 修复：workflow.Options 显式 RunDir（空值报错）、runhost 传参/断言与真实文件回归测试；runhost.Service.Validate（DataDir/Store.RunsDir）与测试；capDeps 调用期闭包 + 提前装配；forkForProject 共享项目注册表；journal 注释与 canonical path 下沉重构到 twc/project；新增 repocheck 接线规则；CR-360 workspace allowlist 为 P3 暂押。 |
| 2026-12-23 | CR 台账收口：补录 CR-334～354 原始验收/复验（`2026-12-22-02`，保留 open 待独立复验）并新增 `2026-12-23` 验收记录；CR-355～359 fixed、CR-360 P3 backlog（ownerRound=workspace-permissions-followup）；cr_ledger check、records-validate、default workflow run `20261223-105134-d932` 通过。 |
| 2026-12-23 | 修 Windows CI 暴露的 CR-321 残余 flake：unregisterRun 把根级 active run 标记移除延后到 activity 发布之后，避免 TempDir cleanup 与后台 activity.json 写入竞争；`TestCR321AsyncFastWorkflowReturnsRunID -count=30`、全量 go test 通过。 |
| 2026-12-23 | 0094 切片 0+1：记录 43 包/93 internal 依赖边基线并跑 gofmt/vet/test/linux build；`internal/{manifest,records,graph,gate,repair}` 迁至 `internal/contract/*`，同步 twc/platform/storage/services/host/adapters/app 与测试 import；README/docs/architecture 路径更新；repocheck 包表递归识别分层路径，新增包归属与依赖方向门禁（21 条旧扁平路径迁移期 allowlist）。 |
| 2026-12-23 | 0094 切片 2：`internal/{build,capability,pythonenv,runtime,scheduler,toolchain}` 迁至 `internal/platform/*`，同步 49 个 Go import、README/architecture 依赖表及 CONVENTIONS/THIRD_PARTY_NOTICES/licenses 当前引用，修 wasm 测试临时模块 repo root 深度；分层 allowlist 21→15；gofmt/vet/test/linux build/default workflow `20261223-115321-7517` 通过。 |
| 2026-12-23 | 0094 切片 2 CI 路径补丁：`.github/workflows/ci.yml` 的 Python archive E2E 与 race 包路径改到 `internal/platform/*`；race 扩为 `go test -race ./internal/... ./twc/... ./cmd/truss`；同步 sdk/app 注释路径；default workflow `20261223-120003-73f0` 通过。 |
| 2026-12-23 | 0094 切片 3：`internal/{registry,runstore}` 迁至 `internal/storage/*`，同步 38 个 Go import 与 README/architecture 依赖表；分层 allowlist 15→13；gofmt/vet/test/linux build 及 default workflow `20261223-121441-9fcf` 通过。 |
| 2026-12-23 | 0094 切片 4：七个服务包迁至 `internal/services/*`，同步 import 与 README/architecture/CONVENTIONS 路径/依赖 token；适配 wiring/devbuiltins 测试路径；allowlist 13→6；gofmt/vet/test/linux build 及 default workflow `20261223-123104-1559` 通过。 |
| 2026-12-23 | 0094 切片 5：httpapi/mcp 迁至 `internal/adapters/*`，bus/contractdocs/logging/repocheck 迁至 `internal/support/*`；同步 21 个 Go import、文档、project.json 与 dev-workflow 插件 doc-sync 命令；迁移期 allowlist 6→0；gofmt/vet/test/linux build 及 default workflow `20261223-124306-8058` 通过。 |
| 2026-12-23 | 0094 切片 6 收口：删除 layer gate 迁移期 allowlist/旧扁平分支并冻结 8 层顶层布局；README/architecture 分层总览与包表补全（含 support/repocheck）、CONVENTIONS 依赖图同步；清理 Go 注释旧路径；gofmt/vet/test/linux build 及 default workflow `20261223-125401-265d` 通过。 |
| 2026-12-22 | 0088/0089 实施：workflow inputs 契约与 CLI/HTTP/MCP 传参、round.json inputs 记录；RoundJournal `truss.round-journal/v1`（dataDir 落盘、slim rounds.json+journalPath、run/decision/check 自动采集、records-validate 校验、CLI/HTTP/MCP 查询）；删除未消费 workflow/project 槽位与 round 空目录；CR round schema `truss.cr-round/v1`；standalone 插件直调 app/HTTP/CLI/MCP/hook 与测试；文档更新。独立验收尚未进行。 |
| 2026-12-21 | 第十三轮 CR 第五次（最终）验收**通过**：CR-294 修复完成（按 `truss.addr` 实际/fallback 地址与 PID 判断已有 daemon，重复启动保留文件）；CR-230～CR-297 共 68 条全部处理，版本 `v2.5.6-beta.1 → v2.5.6-beta`，见 `.codereview/2026-12-21-01/05-acceptance-5.md` |
| 2026-12-21 | 第十三轮 CR 第四次修复验收**不通过**：CR-293/295/296/297 通过；CR-294 仅修同地址重复启动，`-addr 127.0.0.1:0`/fallback/不同 addr 的重复启动仍会删运行中 daemon 的 PID 与 `truss.addr`，`truss stop` 失效；版本保持 `v2.5.6-beta.1`，见 `.codereview/2026-12-21-01/04-acceptance-4.md` |
| 2026-12-21 | 第十三轮 CR 第三次修复验收**不通过**：新增 CR-293～CR-297（2 P2 / 3 P3）；目标根 Windows junction 绕过安全写、重复 `serve -daemon` 删除运行中 daemon 的 `truss.addr` 使 `truss stop` 失效；版本保持 `v2.5.6-beta.1`，见 `.codereview/2026-12-21-01/03-acceptance-3.md` |
| 2026-12-21 | 第十三轮 CR 第二次修复验收**不通过**：新增 CR-278～CR-292（1 P1 / 9 P2 / 5 P3）；runtime 构建丢并发失效、`project use`+`run .`、UNC 路径、workspace child `--force` 等回归；版本保持 `v2.5.6-beta.1`，见 `.codereview/2026-12-21-01/02-acceptance-2.md` |
| 2026-12-21 | 第十三轮 CR 第一次修复验收**不通过**：19 通过 / 6 部分或未通过 / 8 未修；新增 CR-263～CR-277（1 P1 / 7 P2 / 7 P3）；修复轮引入 registry↔projects 锁环，CR-234 仍可绕过；版本保持 `v2.5.6-beta.1`，见 `.codereview/2026-12-21-01/01-acceptance-1.md` |
| 2026-12-21 | 第十三轮 CR 独立评审归档：P0 无 / P1 5 / P2 18 / P3 10（CR-230～CR-262，均 open）；详见 `.codereview/2026-12-21-01/README.md`，待修复后复验 |
| 2026-12-21 | 开启第十三轮 CR：`v2.5.6-beta.1`，基线 `0a626c7`（M31–M35 + 项目 runtime 缓存刷新）；评审归档 `.codereview/2026-12-21-01/README.md`，等待独立评审 findings |
| 2026-12-21 | M35 完成（v2.5.6-alpha）：项目级 runtime stack（独立 scheduler/host/tokens/approvals/runMu）；插件 token 路由 capability/plugin.call/bus/permission 到项目 runtime；跨项目插件 workflow 并发测试；基线 426 pass / 13,082,624 B |
| 2026-12-21 | M35 第一切片：builtin-only 多项目并发 run（fork runtime、独立上下文/审批/运行记录）；插件 workflow 仍串行；测试；基线 425 pass / 13,067,264 B |
| 2026-12-21 | M34 多项目共享宿主（串行）完成：exe 同级全局 data、项目 token/上下文/审批隔离、`run --project`、REPL `project use`、运行历史跨项目；全局 run 互斥串行；基线 424 pass / 13,060,096 B；M35 并发 run 未开始 |
| 2026-12-21 | M33 完成 → M34 开始；PATCH+1 `v2.5.3-alpha → v2.5.5-alpha`（v2.5.4-alpha 为 M32 收尾）；新增多项目共享宿主设计 0081（全局数据/插件、项目 token、项目上下文、串行 M34 → 并发 M35） |
| 2026-12-21 | M32 收尾完成（v2.5.4-alpha）：wasm RequestPermission 能力桥；approval runId 关联、Policy/Allow 按 runId 精确匹配、run 结束自动 Revoke；审计事件 request/approve/deny/expire/consume/use/revoke；GUI 待处理面板明确后移 v2+；基线 423 pass / 13,022,720 B |
| 2026-12-21 | 修复 M33 CI：stdin TTY 检测改用 Windows GetConsoleMode / Unix ioctl（NUL/管道不再误启 REPL）；REPL EOF 不再取消宿主 context（quit/exit 才取消）；roundselfcheck 本地通过；基线 423 pass / 13,013,504 B |
| 2026-12-21 | M33 完成（v2.5.3-alpha）：终端宿主内置 `truss> ` REPL（复用 CLI；run/status/plugin install/quit 等）；`truss serve -daemon|-stop` 与 `truss stop`、PID/日志、Windows/Linux 脱离终端；smoke 扩展；基线 423 pass / 13,012,992 B |
| 2026-12-21 | M32 第一版 → M33 开始；PATCH+1 `v2.5.2-alpha → v2.5.3-alpha`；新增交互 REPL 与后台宿主/停止/日志/PID 设计（0080） |
| 2026-12-21 | Quickstart 评审修复：未知子命令报错退出 2（不再静默启动宿主）；无项目启动打印 quickstart/help 提示；`workflow add` 自动同步 ROADMAP Workflows 表且 `roadmap check` 校验二者一致；docs/quickstart 增补 `plugin install --builtin`；README 将 Release 单 exe quickstart 提为首屏路径；smoke 增 builtin fixture/docs/explain/template/workspace；explain 格式化规则行；单 exe 基线不变 420 pass / 12,988,928 B |
| 2026-12-20 | M32 第一版核心落地（v2.5.2-alpha）：`project.json.approvals`、capability ApprovalManager/Host.RequestApproval/Policy 临时 grant、HTTP 权限申请+审批端点、CLI truss approval、MCP approval_list/answer、Go exec/Python SDK RequestPermission、run pendingApprovals；基线 420 pass / 12,980,224 B；wasm/GUI 待后续 |
| 2026-12-20 | M31 完成 → M32 开始；PATCH+1 `v2.5.1-alpha → v2.5.2-alpha`；按 0079 实现运行时权限申请与审批通道 |
| 2026-12-20 | M31 完成：新增单 exe 干净环境 smoke 脚本 + CI step（Windows/Linux）——只复制 exe、quickstart/new project、project/roadmap/workspace check、启动宿主、run default、run list；M31 标记已完成，进入 release 收口 |
| 2026-12-20 | M31 第一方 bundle 内嵌：`truss plugin install --builtin dev-workflow|site-workflow|cr-ledger`（内嵌源码→build.AssembleWithFiles→宿主安装），测试；基线 418 pass / 12,922,368 B |
| 2026-12-20 | M31 契约目录落地：`truss explain <RULE-ID>` / `truss docs <topic>`（内嵌 docs/ 的 contractdocs 包）与 MCP resources（schema/guide/rule）；README/architecture 包表更新；基线 418 pass / 12,819,968 B |
| 2026-12-20 | 修复 CI Pages/site check：`.devnote/README.md` 全表按 (date, ref) 倒序；0078 标题去掉未转义 `|`（避免 README 表格列错位/render 缺条目）；build_site + mkdocs + check_site 通过 |
| 2026-12-20 | 新增 M32 插件运行时权限申请/审批通道架构（0079，未实现；默认拒绝、manifest 上限、PendingApproval、HTTP/MCP/CLI、once/run scope）；M31 补 `truss roadmap check` 并接入 new/template 校验；仍仅文档+小校验代码，v2.5.1-alpha |
| 2026-12-20 | M31 首批落地（v2.5.1-alpha）：`truss new workspace|project` + `quickstart` + `help`/`--list`；默认 ROADMAP/AGENTS（--agents 优先）/最小 default workflow；可选 devnote/cr/release 的 `workflow list|add`；`template export/import`（含 plugin 源码）；docs/quickstart.md；基线 415 pass / 12,693,504 B |
| 2026-12-20 | M31 修订 5：`truss new project`/quickstart 必带 `AGENTS.md`；`--agents` 用户文件 > template > 内嵌默认（短协议/指针，无规则表）；校验失败写入前报错；仍仅文档 |
| 2026-12-20 | 为 M31 增加 Quickstart 设计（0078 修订 4）：`docs/quickstart.md` + `truss quickstart [dir]`，人类 5 分钟离线路径、agent 路径（AGENTS/ROADMAP、decision、hook/MCP）、template 往返与 release smoke 验收；仍仅文档 |
| 2026-12-20 | 修订 M31（0078 修订 3）：`truss new workspace` 与 `truss new project` 显式区分、project 自动登记已有/同址 workspace；新增 `truss help [cmd]` 与 `--list` 选择面（starter/workflow）由单一命令注册表生成；仍仅文档，v2.5.1-alpha |
| 2026-12-20 | 修订 M31（0078 修订 2）：`truss new` 带 `ROADMAP.md` 作为全项目唯一事实来源；所有内建 workflow 可选（new 仅最小 default）；新增 template export/import（配置+workflow+ROADMAP+plugin 源码，安全导入、不执行）；仍仅文档，v2.5.1-alpha |
| 2026-12-20 | 修订 M31 架构（0078）：取消 Go 脚手架/`go-service` 假设；改为语言无关 starter + 内建 workflow（default/devnote/cr/release，含 decision 调 agent/human）+ agent 契约目录（`truss explain`/`truss docs`/MCP resources）；仍仅文档，v2.5.1-alpha |
| 2026-12-20 | PATCH+1（仅决策文档）：`v2.5.0-alpha → v2.5.1-alpha`；新增 M31 单 exe 项目起步架构（`truss new` + starter 包 + 自描述 workspace + 可选内嵌 bundle，0078）；未改代码，待实现；基线不变 411 pass / 12,587,520 B |
| 2026-12-20 | CLI 补齐全部 HTTP 能力入口：`truss check` / `truss repair` / `plugin manifest` / `truss api` 通用客户端（插件令牌端点）；docs/cli.md 对照表；基线 411 pass / 12,587,520 B |
| 2026-12-20 | CLI 宿主观测补齐：`truss status`、`truss logs`、`truss run list/get`（含 -json；run 状态可见 pendingDecision）；README 示例；基线 410 pass / 12,572,160 B |
| 2026-12-20 | CLI 补齐插件运维：`truss plugin install`（zip/目录 bundle 安装）、`plugin list/status/open/close/uninstall`（宿主 HTTP + admin.token）；README 示例；基线 409 pass / 12,538,368 B |
| 2026-12-20 | MCP 写工具补齐：`truss mcp -allow-write` 启用 workflow_run / run_list / run_get / run_answer / twc_plan / twc_apply / plugin_install / plugin_uninstall / plugin_open / plugin_close（默认仍只读；经宿主 HTTP + admin.token）；docs/mcp.md；基线 408 pass / 12,517,888 B |
| 2026-12-20 | M14 收尾完成：MCP 新增 round_state/round_renew（10 tools）；`truss hook` 增加 Claude Code adapter（native hookSpecificOutput）；workflow decision 节点与 hook 文档/测试完成；M14 闭合，进入 v2.5.0-alpha 对外 release 收口；基线 407 pass / 12,485,632 B |
| 2026-12-20 | 进入 v2.5.0-alpha M14 收口：M12/M13/M15 推迟到 v2+；workflow `decision` 节点（agent/human 暂停等待，schema P-026、run pendingDecision、POST /v1/runs/{id}/answer、truss twc answer）与 `truss hook`（session-start / pre-tool / post-tool）落地；0077；基线 406 pass / 12,475,904 B |
| 2026-12-20 | CR 自动化拆为独立插件 `truss-plugins/timeooout-cr-ledger`（`cr-ledger@1.0.0`：render/check/show）和独立 `cr` 流；`site-workflow` 回退到 1.1.0，撤销为 CR 页加的导航/标签/`bugs` 特判；旧 `.codereview/bugs/` 只读说明改名 `ARCHIVE.md`，不参与 render/check |
| 2026-12-20 | CR 台账改造（devnote 0076）：新增 `.codereview/ledger.json`（12 轮 / 221 条 findings：等级、是否修、证据、责任轮次）；`cr_ledger.py render/check/show` 生成 README/ROADMAP/评审索引/热层 STATUS/P3 BACKLOG，CI 加 check；历史归档保留 legacy，新政策从下一轮生效 |
| 2026-12-20 | 修复 DCO 检查在新分支/tag 推送时误查整个历史的问题：首次推送只检查 `PUSH_AFTER` 这一个提交（历史未签提交不追溯）；主分支和 PR 范围不变 |
| 2026-12-20 | 第十二轮 CR（CR-220～229）验收通过并闭合：`v2.4.0-beta.1 → v2.4.0-beta`；见 `.codereview/2026-12-20-02/01-acceptance-1.md`；CR-210～219 复验同时通过 |
| 2026-12-20 | 修复第十二轮 CR（CR-220～229）：planner 首 workflow 默认目标、demo workflow 留空自动、runs 清理竞态/注释/guard、`${project.root}` 每 run 传入 site 插件、planner workflowId 一致、P-023、激活兜底 path、Windows Python E2E 进 CI、gofmt/race 扩展、分发包脚本版本/可执行名、README 状态；基线 402 pass / 12,441,088 B |
| 2026-12-20 | runs 缓存治理：`ProjectSpec.runsCacheMaxBytes`（仓库设 256MiB）；workflow run 保存后 / round start 后按命名空间从旧到新清理、保留活动目录；`twc/workspace.CleanRunCache` + 测试；旧顶层 runs 34 个混合目录归档到 `runs/archive/legacy-20261220/`；阈值变化见 P-025；基线 401 pass / 12,439,552 B |
| 2026-12-20 | 修复第十一轮 CR（CR-210～219，RESULT 已归档）：demo 页 workflow 选择框；TRUSS_PROJECT_ROOT 注入 + site-workflow find_root；planner Request/Candidate workflow id并写回命名 workflow；help、P-023/P-024、CheckActivation path、runs 注释、docs 状态、模板校验均修；补 7 类回归测试；基线 399 pass / 12,431,360 B |
| 2026-12-20 | 进入新一轮 CR：`v2.4.0-alpha → v2.4.0-beta.1`；评审基线 `154599e`；待评审范围：移除 workflow.dag.json/workflows 唯一入口、runs rounds/workflows 命名空间、truss-plugins/ 目录与 timeooout- 前缀、page 流/site-workflow、AGENTS 工作流约定、威胁模型；评审由独立会话归档到 `.codereview/2026-12-20/` |
| 2026-12-20 | 修复 `truss-plugins/` 改名后的两处残留路径：`repo_workflow_selfcheck.py` 的插件源码根与 `roundselfcheck` 的脚本入口；仓库 selfcheck 恢复通过 |
| 2026-12-20 | 顶层插件源码目录改名 `plugins/ → truss-plugins/`（目录内保留 timeooout- 发布者前缀）；CI/pages/mkdocs hook/README/CONTRIBUTING/AGENTS/脚本路径同步；运行时 `.truss/plugins/` 与 HTTP `/v1/plugins` 不变 |
| 2026-12-20 | selfcheck 同步 `timeooout-*` 插件目录名：构建输入与 zip 名称改用 `truss-plugins/timeooout-dev-workflow` / `truss-plugins/timeooout-site-workflow`，roundselfcheck 入口路径同步；修复插件目录重命名后的 CI self-check 失败 |
| 2026-12-20 | 仓库内插件目录加发布者前缀：`truss-plugins/timeooout-dev-workflow/`、`truss-plugins/timeooout-site-workflow/`；插件 id/版本不变，构建/安装/CI/文档/mkdocs hook 路径同步 |
| 2026-12-20 | 清空 `tools/`：站点生成/校验/MkDocs hook 移入 `truss-plugins/timeooout-site-workflow/` 并随插件打包（`site-workflow 1.1.0`）；仓库 selfcheck 与分发包脚本移入 `truss-plugins/timeooout-dev-workflow/scripts/`；CI 与文档路径同步 |
| 2026-12-20 | **v2.4.0-alpha（MINOR+1，破坏性布局）**：移除 workflow.dag.json 兼容（仅 workflows/<id>.json；未指定仅在唯一时自动选）；runs 拆为 runs/rounds/<round-id> 与 runs/workflows/<run-id>；模板/项目/文档/测试同步；devnote 0074 |
| 2026-12-20 | `repo_workflow_selfcheck.py` 构建并安装 `project.json` 声明的 `dev-workflow` 与 `site-workflow` 两个插件，修复 page 流接入后的 CI workflow self-check 缺插件失败 |
| 2026-12-20 | 新增并安装 `site-workflow` Python 插件：`site-build`（`tools/build_site.py` → `mkdocs build --strict`）、`site-check`（`tools/check_site.py`）；接入 `page` 流，project-check → doc-sync → site-build → site-check 经宿主全节点通过（run `20261220-061957-e9e0`） |
| 2026-12-20 | M11 Windows Python 托管默认切换：Windows/amd64 从 python.org embeddable（无 pip/venv）改为 python-build-standalone 20250409 x86_64-pc-windows-msvc install_only（SHA 5ac66ae4…），与 Linux 同源；Windows 真机 E2E（下载→解压→pip/venv→本地 wheel）通过；sdk-capabilities 同步；基线 389 pass / 12,427,264 B |
| 2026-12-20 | docs/sdk-capabilities.md 同步最新能力：v2.3.2-alpha；配额按 run/open 重置保留 openHandles；pip/uv 依赖自动安装与原子 venv；Linux amd64/arm64 standalone 归档与 Ubuntu CI E2E；Windows embeddable 无 pip/venv 及回退口径 |
| 2026-12-20 | AGENTS.md 补缺流规则：无 builtin/插件工具时不得手工重放或编造节点，须读 README「写一个插件」/docs/sdk-capabilities/docs/manifest 自写最小插件→build/install/加入 project.plugins→plugin+tool 节点；页面流按此执行 |
| 2026-12-20 | 页面会话新增 `truss.project/workflows/page.json`（project-check → doc-sync）；首次 page workflow 经宿主运行两节点通过 |
| 2026-12-20 | AGENTS.md 补充「每个会话怎么编排自己的 workflow」：builtin 优先、inputs 数据绑定/after 顺序、各自 workflows/<id>.json、只读失败节点重跑、round start/finish；页面会话新建 page 流节奏示例 |
| 2026-12-20 | AGENTS.md 增加会话启动约定：先读 ROADMAP/workflow 定义 → `twc context -workflow -node` → round start -workflow → `truss run -workflow` 验证 → round finish；明确 truss run 不自动起 LLM 会话 |
| 2026-12-20 | M21 多 workflow：新增 `workflows/<id>.json`（legacy `workflow.dag.json` 为 default）；选择入口 CLI/HTTP/MCP/round/context；project check 遍历全部；devnote 0073；测试通过；基线 389 pass / 12,426,752 B |
| 2026-12-20 | ROADMAP §0 新增「CR 验收威胁模型」：长期维护的非商业开源定位；排除需本机用户权限的对抗性场景并与接受边界记录；仍检查 LLM 错误插件/配置/输入与框架/Gate 漏检、数据/配额/并发问题及虚假隔离承诺；保持既有弱隔离声明 |
| 2026-12-20 | M11 Python SDK 收尾**已完成**：Linux amd64/arm64 Python standalone 归档固定 + 安全 tar symlink/顶层归一；ubuntu-latest 真实 E2E 下载→解压→venv→pip 本地 wheel 通过（CI run 50519552799）；版本 v2.3.1-alpha → v2.3.2-alpha；基线 385 pass / 12,412,416 B |
| 2026-12-20 | M11 Linux Python 归档切片：新增 linux/amd64 + linux/arm64 Astral python-build-standalone 20250409 install_only pin（SHA-256SUMS 实测 hash 一致；x86_64 归档含 venv/pip）；安全 tar symlink 解压 + 顶层 python/ 归一；fake tar 布局测试通过；待 Linux 实际执行验证 |
| 2026-12-20 | M11 uv 真实二进制 E2E 通过：`tests/e2e/e2e_python_venv.py` 支持 `TRUSS_TEST_UV`，uv 0.5.9 显式路径走通 build --target=python → install → first Open uv venv/pip install/check → project run value=wheel-ok（e2e-py-venv-uv-run2） |
| 2026-12-19 | 开下一周期 `v2.3.0-beta → v2.3.1-alpha`（验收后 PATCH +1）；tag `v2.3.0-beta` 已创建并推送 main；后续改动进入新 alpha 周期 |
| 2026-12-19 | 第十轮 CR（CR-198～209）验收通过并闭合：版本 `v2.3.0-beta.2 → v2.3.0-beta`；第二次验收见 `.codereview/2026-12-19-03/02-acceptance-2.md`；B1 race 8 包通过、CR-207 真正修复、8 个回归测试 |
| 2026-12-19 | 第十轮 CR 复评归档（2026-12-19-03，CR-198～209）：3 个新 P1（lazyPythonRuntime deadline 回归、能力配额生命周期、bus depth Go/自订阅）、2 P2、7 P3；版本 v2.3.0-beta.2；README badge 同步 |
| 2026-12-19 | 云端 CR 修复（第一批）：normalizeAddr @/端口/路径绕过、token 表只读（重开不写 map）、Stop 持 openMu、load 先换指针再停旧栈、lazyPythonRuntime 可取消/不持锁 I/O、bus 深度上限 3、build 支持 config/完整 capability AST 扫描、empty .lock 清理、capability HTTP body 24MiB；基线 376 pass / 12372480 B |
| 2026-12-19 | 自动化验证打通：roundselfcheck 在 round start 后自动跑仓库 Python workflow，全部成功才 finish outcome=ok，失败会以 failed 留 round 记录；CI 合并 round+workflow self-check |
| 2026-12-19 | M10 WASI 句柄式只读 FS/资源配额落地（devnote 0072）：runtime.Wasm 实例内句柄表 + `fs.open/fs.read(handle)/fs.close`（data base64、offset/limit）；`capability.Host.OpenFile` 沿用逻辑根/白名单/符号链接校验与审计；宿主配额 32 句柄 / 单次 1 MiB / 单插件总读写各 64 MiB，旧 `fs.*` 计入总配额；超时/Stop/实例失败清理；真实 wasm E2E 覆盖分块+EOF、非法/已关闭/跨插件句柄、配额、清理、大文件与旧 ReadFile/WriteFile 回归；基线 376 pass / 12,366,848 B |
| 2026-12-19 | M10/M11 Python build+venv 组合 E2E：e2e_python_venv.py run7（CLI build --target=python → install → first Open lazy venv → wheel-ok）通过；WASI 句柄式 FS/配额仍待做 |
| 2026-12-19 | 修复同插件自订阅 publish 超时：scheduler.Instance.pending 队列 + AfterCallByName，在当前 Runtime.Call endCall 后、返回 workflow 前同步 drain；自订阅 E2E 探针 pub→last 收到 {x:2} |
| 2026-12-19 | M10/M11 Python Call/总线真 E2E：新增 tests/e2e/e2e_python_call_bus.py（e2e-py-call 调 e2e-py-target.Echo；e2e-py-target.Pub→e2e-py-call 订阅收到 {x:2}），实测通过 |
| 2026-12-19 | M25 收尾：cr / cr-fix builtin 记录门禁 + repo workflow doc-sync→cr→cr-fix→consolidate；基线 362 pass / 12325888 B |
| 2026-12-19 | M25 完成：新增 cr（要求最新 CR README.md）与 cr-fix（要求 RESULT.md）builtin 记录门禁；repo workflow 串为 doc-sync→cr→cr-fix→consolidate；consolidate 已有 |
| 2026-12-19 | workflow 运行目录落盘：每节点 input/output 写 runs/<run-id>/{input,output}/<node>.json（builtin 也解析输入引用）；基线 362 pass / 12321280 B |
| 2026-12-19 | M25 consolidate 已实现（workflow.Env.Steps/RunID + consolidate builtin 输出 release-report；repo workflow 加 consolidate 节点）；M10/M11/M25 状态改回进行中，继续补剩余功能 |
| 2026-12-19 | M10/M11/M25 收尾：三个里程碑状态改为已完成；明确剩余增强项（WASI 句柄式 FS/配额、Python build+venv 组合、uv/其他平台归档、CR/consolidate）为后续设计债，不阻塞 v2.3.x；基线 362 pass / 12,313,088 B |
| 2026-12-19 | v2.3.0-alpha 收尾：M30 完成、CI（Linux/Windows + DCO + Python workflow selfcheck）通过；统一验收基线为 362 pass / 12,313,088 B |
| 2026-12-19 | CI 修复：tools/repo_workflow_selfcheck.py 强制 UTF-8 控制台/子进程编解码（Windows Python 默认 locale 下 UTF-8 输出写/读报错）；CI Windows Python workflow self-check 失败修复 |
| 2026-12-19 | 第八轮 CR 验收通过收尾：M30 标记已完成；清理 CR-155 剩余文档措辞；开新周期 v2.3.0-alpha；基线 362 pass / 12,313,088 B；round selfcheck 通过 |
| 2026-12-19 | 第八轮第二次验收**通过**，CR 闭合（见 `.codereview/2026-12-19-01/06-acceptance-2.md`）：去 `.N`，`v2.2.1-beta.1 → v2.2.1-beta`；CR-157 改 OS 文件锁（flock/LockFileEx），stale 文件探针与并发 Start 通过；CR-158/159 已清理；CR-155 仍部分 P3；本机基线 361 pass（286+75）+ 2 skip / 12,313,088 B |
| 2026-12-19 | 验收修复 CR-157 stale lock（OS LockFileEx/flock，移除 O_EXCL）、CR-158 台账回填、CR-159 删除废弃 Finish、CR-155 文档清理；baseline 362 pass / 12313088 B |
| 2026-12-19 | 第八轮 CR 修复：CR-147 强制 fencing/round id、CR-148 round state 文件锁（并发 Start 只 1 成功）、CR-149 Python 工具失败传播、CR-150 twc context 路由、CR-151 MCP schema、CR-152/153/154/155/156；RESULT.md；基线 362 pass / 12,311,040 B |
| 2026-12-19 | 开第八轮 CR（`v2.2.1-alpha → v2.2.1-beta.1`）：归档 `.codereview/2026-12-19-01/`，评审基线 `513051d`，范围 `adae670..513051d`（M30 round/context/handoff、Python dev-workflow 插件与 CI 自检、demo token 移除、scheduler reopen、CR 存量清理）；评审未改生产代码 |
| 2026-12-19 | M30 CI Python 自举：新增 tools/repo_workflow_selfcheck.py（隔离 data/port，build python 插件、HTTP install、truss run . 校验 5 个节点）；CI 加 setup-python + 该 step；本地实测 PYTHON WORKFLOW SELF-CHECK OK |
| 2026-12-19 | M30 结构化 handoff：round.finish 支持 artifacts/next/openQuestions（CLI 可重复 flags / MCP 参数），随 State.last 保存；基线 361 pass / 12304384 B |
| 2026-12-19 | M30 twc context：只读 ContextPack + CLI truss twc context + MCP twc_context（8 个工具）；基线 361 pass / 12,301,312 B |
| 2026-12-19 | M30 Python 自举插件：新增 truss-plugins/timeooout-dev-workflow（5 个 workflow 工具），仓库 workflow 全部改走 plugin 节点；版本 v2.2.1-alpha；基线 361 pass / 12,291,584 B |
| 2026-12-19 | M30 context pack 裁剪：round start 返回 brief/acceptance/upstream 节点 id/nodeSpec/runDir，不再输出完整 project/workflow 原文；基线 361 pass / 12,291,584 B |
| 2026-12-19 | M30 run 隔离：round start 创建 runs/<round-id>/{input,shared,output,tmp} 并返回 runDir；测试 |
| 2026-12-19 | M30 lease/fencing：round lease 1h + fencingToken、过期接管、Finish 校验；CLI -fencing / MCP fencing；测试；基线 361 pass / 12,288,512 B |
| 2026-12-19 | M30 MCP 工具：truss mcp 增加 round_start / round_finish（复用 twc/round，stateVersion 检查点）；架构依赖表更新；基线 360 pass / 12,283,392 B |
| 2026-12-19 | M30 round 深化：start 校验 workflow 节点存在并输出 nodeSpec；finish 跑 project.CheckProjectDir 门禁（失败拒绝 ok、failed 可记录 checksPassed/violations）；新增测试；基线 359 pass / 12,277,760 B |
| 2026-12-19 | M30 第一片：twc/round 项目级 stateVersion + truss twc round start/finish（.truss/rounds.json 原子写、active round 唯一、baseVersion 冲突拒绝、stateVersion+1）；CLI/测试/README/architecture；devnote 0071；基线 358 pass / 12,274,688 B |
| 2026-12-19 | CR-127/130/131 收尾：解释器下载也延迟到首次 Open、硬链接检测（Windows/POSIX）跳过 gofmt -w、venv 切换移旧调度器 Stop 后/.old 自愈清理；devnote 0070；基线 356 pass / 12,255,744 B |
| 2026-12-19 | CR 剩余项清理（二）：CR-126 wasm 行上限、CR-127 懒准备 venv（lazyPythonRuntime + StartTimeout）、CR-129 PATH 全候选/py、CR-140 twc_apply symlink 守卫、CR-141 cmd/truss 测试+E2E 断言、CR-137 文档/文件头；CR-131/130 部分见 devnote 0069；基线 356 pass / 12,252,160 B |
| 2026-12-19 | Windows CI 假失败修复：repocheck 文本门禁 normalizeCRLF（TestFileHeaders/README/architecture 正则）——Windows checkout CRLF 不再报缺少文件头；DCO job 覆盖 push+PR（d189a0f）；基线 353 pass / 12,238,848 B |
| 2026-12-19 | CR 剩余项清理：CR-122 wasm桥审计、CR-139 bus状态码、CR-135 模板列表去重、CR-142 buildPython 自动注入 truss_sdk.py、CR-130 venv .old 恢复/回滚报错、CR-141 测试不再 Skip；其余部分/未修见 devnote 0068；基线 353 pass / 12,238,848 B |
| 2026-12-19 | demo-web 同源托管：新增 templates 包 go:embed demo-web/index.html，GET /demo/ 返回演示模板（无 token 注入），/ 与 /demo 302 到 /demo/；删除旧 internal/httpapi/web 内嵌页；devnote 0067；基线 353 pass / 12,225,024 B |
| 2026-12-19 | 修复演示页「关闭后重新打开失败（failed）」：Scheduler.startOne 对已 stopped/failed 且仍持有一次性 Runtime 的实例，通过 factory 重建运行时（Exec/Wasm/Python Stop 后不可 Start）；新增 TestOpenAfterCloseRecreatesRuntime；基线 353 pass / 12,224,000 B |
| 2026-12-19 | 演示页不再内嵌 admin token（handleIndex/pageInfo/router 去掉注入，HTML 永不含令牌）；新增 TestIndexPageHasNoInjectedToken；新增独立 templates/demo-web 模板（手动 token + sessionStorage）并入 dist 脚本；devnote 0066；基线 352 pass / 12,222,464 B |
| 2026-12-19 | fix builtin 分批调用 gofmt（每批 128 个文件，避免 Windows 命令行长度上限）；基线 351 pass / 12,222,976 B |
| 2026-12-19 | 外部审查修复并开 `v2.2.0-alpha`（验收后 MINOR+1）：Python 归档路径按 a.GOOS（Linux 测试修复）；新增 GitHub Actions CI（Linux/Windows test+vet+gofmt+project/workspace check）与 DCO 检查、PR 模板；README 版本/能力/状态漂移修正；Host 仅允许本机回环（DNS rebinding 加固）+ 测试；/v1/build 清写 deadline；twc_plan/router 注释与 project_templates 冗余 embed 清理；基线 351 pass / 12,221,440 B |
| 2026-12-18 | 第七轮第二次验收**通过**，v2 第二轮 CR 闭合（见 `.codereview/2026-12-18-02/06-acceptance-2.md`）：去 `.N`，版本 `v2.1.1-beta.3 → v2.1.1-beta`；CR-143～146 复核通过（独立 wasm 探针：并发排队 700ms 成功、replyCapability 失败后 failed=true）；未修 P2（CR-122/127）与部分项按 RESULT 登记留后续；§0.2.1 的当前版本更正为 `v2.1.1-beta` |
| 2026-12-18 | 第七轮修复验收（v2.1.1-beta.2）：**通过（有条件）**——P1 ×3（wasm 死锁/超时/阻塞写）实测通过；P2 6 修/4 部分/2 未修、P3 6 修/2 部分/4 未修；新增回归 CR-143（TryLock 拒绝正常并发）+ CR-144（P1 无回归测试）+ CR-145（台账未同步）+ CR-146（replyCapability 失败路径）；见 .codereview/2026-12-18-02/05-acceptance.md |
| 2026-12-18 | 开第七轮 CR（v2 第二轮，版本 `v2.1.1-alpha → v2.1.1-beta.1`）：归档 `.codereview/2026-12-18-02/`，基线 `4201645`；P1 ×3（wasm 重入死锁 / 超时不终止 / stdin 写阻塞）、P2 ×12、P3 ×9，CR-119～142（CR-111～118 为已撤销预审轮次空号）；实测 348 pass（273 顶层 + 75 子）+ 2 skip（本机无可用 Python；349/1 为含 Python 口径）/ 12,212,224 B |
| 2026-12-18 | 预审 findings 修复：Wasm 超时关实例、PATH python 验证、E2E 移入 tests/e2e、默认模板去掉 doc-sync、注释/版本、tools/dist 脚本、venv 原子替换；误开的 CR 轮次已 revert（版本回 v2.1.1-alpha，CR 留给另一会话）；devnote 0065；基线 349 pass / 12,212,224 B |
| 2026-12-18 | 可选模板接口：内置 minimal + 外部目录模板（-template/-templates-dir/-list、{{name}}、写后校验）；devnote 0064；基线 349 pass / 12,209,664 B |
| 2026-12-18 | dev-workflow 模板 go:embed 内嵌 + 模板级 E2E 通过（check→fix→test→doc-sync）；dist/v2.1.1-alpha.zip 分发包（含模板）；consolidate 设计草案 devnote 0063；基线 349 pass / 12,192,256 B |
| 2026-12-18 | M25 续：fix builtin（gofmt）+ `truss project init` dev-workflow 模板（check→fix→test→doc-sync）；模板 check 通过；devnote 0061；基线 349 pass / 12,192,768 B |
| 2026-12-18 | Go toolchain 新路径实测通过（真实下载→`.truss/.toolchain/go/1.27.5/go/bin/go.exe`→`truss build --target=wasm`）；版本按 milestone 规则升为 v2.1.1-alpha；devnote 0060 |
| 2026-12-18 | Go toolchain 路径改为 `<toolchainRoot>/go/<version>/go/bin/go`；M11 Python `python.requiresPython/dependencies` + 每插件 venv（--without-pip + base pip --python，pip check + stamp，TRUSS_UV 可选）；venv E2E 通过；devnote 0059；基线 348 pass / 12,182,016 B |
| 2026-12-18 | 项目路径默认数据目录实测：不设 TRUSS_PYTHON 时自动下载到 `.truss/.toolchain/python/3.12.10/python.exe`；安装 Python 插件→project/run 通过；devnote 0058 |
| 2026-12-18 | Python 自动下载真实联网实测通过（3.12.10 embeddable，内置 SHA256 匹配）；修复 embeddable Python 忽略脚本目录/PYTHONPATH 的 truss_sdk import（runpy launcher 注入 sys.path）；下载的 Python 跑通 build→install→run E2E；devnote 0057 |
| 2026-12-18 | Python SDK 真宿主 E2E 通过（zip + truss_sdk.py 附加脚本安装修复；write/read/stat/list/data_dir/config）；新增 registry 单测；devnote 0055；基线 347 pass / 12,152,320 B |
| 2026-12-18 | wasm CLI E2E 冒烟通过：truss build --target=wasm → install → project/run → wasm 插件 Echo 输出；devnote 0054 |
| 2026-12-18 | SDK 完整化：Go Stat/List；wasm DataDir/Startup 能力桥/depth 递推；Python call/publish/subscribe/__truss_event/data_dir/stat/list；docs/sdk-capabilities.md 更新；devnote 0053；基线 346 pass / 12,148,224 B |
| 2026-12-18 | wasm 事件总线桥（Publish/Subscribe + __truss_event）；新增 docs/sdk-capabilities.md 能力清单；devnote 0052；基线 346 pass / 12,146,176 B |
| 2026-12-18 | wasm sdk.Call 能力桥：stdio plugin.call → app.callPlugin（能力/依赖边/审计；depth 固定 1）；devnote 0051；基线 346 pass / 12,145,664 B |
| 2026-12-18 | wasm 能力桥第一版：工具内 ReadFile/WriteFile 经 stdout host_id 请求 → WasmConfig.Capability → CapabilityDeps.ExecForPlugin（fs.read/fs.write 审计）；devnote 0050；基线 346 pass / 12,144,640 B |
| 2026-12-18 | M10 第一版：wazero wasm 运行时（stdin/stdout NDJSON）、sdk wasip1 Serve、app wasm 分派、build --target=wasm（wasip1 + \x00asm 校验）；devnote 0049；基线 346 pass / 12,140,544 B |
| 2026-12-18 | Apache-2.0 LICENSE / NOTICE、DCO 1.1 CONTRIBUTING、THIRD_PARTY_NOTICES、LICENSES；wazero v1.12.0 + x/sys v0.44.0 依赖已入 go.mod/go.sum（运行时实现待做）；devnote 0048；基线 345 pass / 9,453,056 B |
| 2026-12-18 | v2.1.0-alpha 续：Python 解释器自动下载第一版（toolchain PythonPinned/EnsurePython，Windows/amd64 3.12.10，内置哈希；app 解析优先级）；许可证工作记录 docs/licenses.md；wazero 因当前无网络未能 go get，未改 go.mod；devnote 0047；基线 345 pass / 9,453,056 B |
| 2026-12-18 | v2.1.0-alpha 续：Python SDK 执行模式第一版（mode=python、NewPythonFromManifest、sdk/python/truss_sdk.py、解释器 TRUSS_PYTHON/PATH）；devnote 0046；wasm 因 wazero 第三方依赖待决策未做；基线 342 pass / 9,444,352 B |
| 2026-12-18 | M22 收尾完成：CR-099 附带（pluginconfig 键大小写不敏感）、CR-104 附带（ListReadOnly 排序）、CR-108 plugin.call handler 测试；事件总线/planner/CLI/apply/provider/激活检查就位，M22 标为已完成；devnote 0045；基线 340 pass / 9,439,744 B |
| 2026-12-18 | v2.1.0-alpha 续：TWC planner 候选校验接入激活检查 P-018（validateTWCCandidateFull；失败反馈重试）；devnote 0044；基线 338 pass / 9,438,720 B |
| 2026-12-18 | v2.1.0-alpha 续：TWC planner provider 配置 project/workspace `twc.planner`（显式 > 项目 > 工作区 > TRUSS_TWC_PLANNER；P-020/W-009；归一化短名）；devnote 0043；基线 337 pass / 9,437,184 B |
| 2026-12-18 | v2.1.0-alpha 续：SDK 事件总线 Publish/Subscribe（`bus.publish`/`bus.subscribe` 能力、`internal/bus` broker、`__truss_event` 保留工具投递、审计）；devnote 0042；基线 334 pass / 9,434,112 B |
| 2026-12-18 | v2.1.0-alpha 续：TWC planner CLI `truss twc plan` + 宿主 `TRUSS_TWC_PLANNER` 默认 provider + `-apply` 写回（备份/写后校验/回滚）；devnote 0041；基线 328 pass / 9,413,120 B |
| 2026-12-18 | 版本更正：`v2.0.4-alpha → v2.1.0-alpha`（验收后新开发周期按 §0.2 `MINOR +1，起 -alpha`；此前误按 PATCH+1，ROADMAP/0040/新文件头同步更正） |
| 2026-12-18 | v2.1.0-alpha 下一轮：TWC planner 宿主 HTTP 入口 `POST /v1/twc/plan`（provider 显式、1 MiB 严格解码、清写 deadline、handler 测试）；新增 devnote 0040；基线 326 pass / 9,395,200 B |
| 2026-12-18 | 验收后新开发周期：`v2.0.3-beta → v2.1.0-alpha`；下一轮先接 TWC planner 宿主 HTTP 入口（provider 显式传入；provider 默认配置/CLI/写回后置） |
| 2026-12-18 | 第一轮 v2 CR 验收通过并闭合（见 `.codereview/2026-12-18/06-acceptance.md`）：去 `.N`，版本 `v2.0.3-beta.2 → v2.0.3-beta`；P1 1 / P2 3 实测通过，P3 7 修 / 3 部分接受（CR-102/108/110）；验收记录的用例计数 323/248/75 与本次重跑不一致，ROADMAP 按重跑值 325 pass（250 顶层 + 75 子测试，另 1 顶层 skip）记录（CR-099/104 附带小项留后续） |
| 2026-12-18 | 开第一轮 v2 CR：版本 `v2.0.3-alpha → v2.0.3-beta.1`；评审目录 `.codereview/2026-12-18/`（基线 `fc78c04`，315 用例 / 9,363,968 B；范围 v2 全部改动；CR 编号从 CR-095 起，待确认）；CR 期间暂停新功能 |
| 2026-12-18 | 版本更正：`v2.0.0-alpha → v2.0.3-alpha`（自 v2 开始已完成 M20、M23、M24 各 +1 PATCH；MINOR 仍 0，因 v2.0.0 尚未发布；开 CR 时 → `v2.0.3-beta.1`） |
| 2026-12-18 | M22 续：TWC planner 宿主适配 `stack.planTWC` + `scheduler.CallByName`（TwcPlan → 临时 truss.project CheckProjectDir → violations 反馈重试，默认 2/上限 3）；devnote 0039；基线 315 用例 |
| 2026-12-18 | M22 进行中：`sdk.Call` + `/v1/plugin/call` + `scheduler.CallDependency`（插件调用仅限声明依赖边、plugin.call 可选能力、嵌套深度 3、审计）；TWC Planner 契约骨架 `twc/planner`；devnote 0038 |
| 2026-12-18 | TWC 内核归位顶层 `twc/{project,workspace,workflow}`（原 internal/*）；repocheck 包表/依赖表扩展检查 twc 子包；记录 native=SDK 插件、SDK exec/wasm/py 模式与 TWC planner 作为 SDK 插件的修订决策（devnote 0037） |
| 2026-12-18 | M20 完成：permissions 白名单运行时生效（项目 > 工作区）；M21 去 runMu 串行化：并发 run 独立目录/记录，并发期 project:/run: fail closed（逐 run 路由未做）；devnote 0035 |
| 2026-12-18 | M21 收尾：工作流运行历史 `runs/<id>/run.json`、`GET /v1/runs`、页面运行/历史、`truss run` CLI；插件节点 workflow 与 Close/ReapIdle/Call 专项测试；修复 ReapIdle 活跃依赖方保护反向；devnote 0034 |
| 2026-12-18 | M21 收敛：`doc-sync` builtin（repocheck 文档一致性检查）+ go PATH/GOROOT 回退；runProject 前打开项目插件；devnote 0033 |
| 2026-12-18 | M24 完成：`truss mcp` 只读 MCP 治理面（stdio JSON-RPC 2.0；project_check/check/repair dry-run/status/logs）；M14 进行中（多会话工具待 M30）；devnote 0032 |
| 2026-12-18 | M21 续：`project:` / `run:` 逻辑根接入能力网关（project.* / run.* 能力、SDK 自动映射、workflow 运行期 run 根）；devnote 0031 |
| 2026-12-18 | M21 续：工作流宿主入口 POST /v1/project/run + scheduler.Call 桥 + builtin 任务；runProject 接入 P-018 激活检查 |
| 2026-12-18 | 按需打开的关闭/空闲回收（`scheduler.Close`/`ReapIdle`、`/v1/plugins/{id}/close`、`-idle-timeout`）；`truss project activate` 依赖闭包检查（P-018） |
| 2026-12-18 | 按需打开插件：启动不再自动运行全部插件；`scheduler.Open` 启动硬依赖闭包；`POST /v1/plugins/{id}/open` + 页面「打开」；devnote 0029 |
| 2026-12-18 | M21 续：安装期允许缺硬依赖（`gate.CheckInstall`）、激活期依赖闭包检查（调度器标记 failed 并继续其它插件）；devnote 0028 |
| 2026-12-18 | M21 第一片：`twc/workflow` 工作流执行引擎（拓扑顺序、输出绑定、builtin 钩子、skip/abort、超时）+ 运行目录 `runs/<run-id>/`；devnote 0027；M21 进行中 |
| 2026-12-18 | M20 运行时切片：启动时发现/创建默认工作区 + `shared/` 共享区 + `workspace:` 逻辑根（`workspace.read`/`workspace.write`）；M23 插件配置：`manifest.declared.config`（M-023）+ `internal/pluginconfig` 合并 + `TRUSS_PLUGIN_CONFIG`/`sdk.Config()`；devnote 0025/0026 |
| 2026-12-18 | 工作区配置切片：WorkspaceSpec（twc/v1）+ `truss workspace check` + 仓库 `truss.workspace/` 自举；devnote 0024；M20 进行中（运行时部分待做） |
| 2026-12-18 | TWC 自举：仓库根新增 `truss.project/`（验收条目 + 开发 workflow）；WorkflowDAG 增加 `builtin` 节点（与 plugin+tool 二选一）；`repocheck` 增加自检；devnote 0023 |
| 2026-12-18 | 更正文件头规则：文件头版本 = 最后实质编辑该文件的版本（不再随版本发布批量更新）；路线/架构变更时才做文件头审计，逐条改说法再更新头。README/positioning 按新定位重写（AI 能力边界 / 声明不可信 / 缺受控运行时 / Truss 的回答 / 版本与边界） |
| 2026-12-18 | 进入 v2：版本 `v2.0.0-alpha`；M9 标记完成（v1 以 rc.4 收尾）；TWC L1 首批落地：`twc/v1` 四份 schema、`twc/project`、`truss project check`、`docs/twc-schemas.md`；M24 进行中 |
| 2026-12-18 | B6 修复：进程树终止（Windows Job Object + `taskkill /T` 兜底；Unix 进程组）；新增回归测试；技术债删除该项；版本升到 `v1.0.9-rc.4` |
| 2026-12-18 | 入库 devnote 0019（多会话检查点协议）；M20/M21/M23 改为自描述目录与项目配置模型；新增 M30（round/context/stateVersion，lease 后置）；M14 工具面补充；本仓库审计 devnote 编号让到 0020 |
| 2026-12-17 | 审计（`.codereview/audit-2026-12-17.md`）处理：P0 全修（A1 平台测试、A2 文件头/build tag 规则、A3/A4 文档事实、A5 状态字段、A6 `internal/repocheck` 机器门禁）；B1 fail-closed 令牌、B2/B3 边界表述、B4 注释；B6 优先级上调为高；C1–C3 模板压缩、D5/D6/D7 纳入 §0.3 |
| 2026-12-17 | TWC 规划落地：v2 增加 TWC L1（M24）与 dev-workflow 模板（M25）；v3 改为 TWC L2/L2.5（M26–M29）；原 v3（M16–M19）移到 v4；devnote 0017/0018 入库；定位同步 |
| 2026-12-17 | 版本升到 `v1.0.9-rc.3` |
| 2026-12-15 | 定位分段：v1 是地基、v2 主线是「多插件协作运行时」；新增 v2 里程碑 M20–M23（工作区/项目工作流/跨插件调用/插件配置）；下一周期定为 `2.0.0`；v1 只发 rc 不发 release |
| 2026-12-14 | 版本升到 `v1.0.9-rc.2`（rc 也带序号、每次从 rc.1 开始）；index 记录当前版本；粘贴源码留 `src/`、装完只清本次 `.temp` 目录 |
| 2026-12-12 | 建立本文件；M0-M3 完成；M4/M5/M6 完成（M6 为约定版） |
| 2026-12-13 | 版本号与发布阶段入档；M0–M8 全部完成；文件头改为版本标记 |
| 2026-12-13 | 第五轮 CR 启动（版本 `v1.0.9-beta.5`）：归档 `.codereview/2026-12-13-04/`，1 条 P1（`runtime.command`）、12 条 P2、14 条 P3；验收基线改为实测值 |
| 2026-12-13 | 第五轮修复验收**未通过**：P1 通过；CR-088 未实现且修复记录虚报、CR-090（失败安装停掉全部插件）为新增回归；返工后重跑，见 `07-acceptance.md` |
| 2026-12-13 | 第五轮第二次验收**通过（有条件）**：CR-090/CR-091 返工验证通过，P1/P2 闭合；余 4 条收尾条件（CR-064/077/080/093）与台账修正，见 `08-acceptance-2.md`、`09-ledger-audit.md` |
| 2026-12-13 | 第五轮第三次验收（最终）**通过**：收尾条件落实、台账 96 条按审计更正（72/12/6/1/4/1）；版本落 `v1.0.9-beta`，第五轮 CR 闭合，下一步 M9 |

## 决策索引

<!-- BEGIN RECORDS:ROADMAP-DECISIONS -->
| devnoteId | date | title | status | roundId | crIds | milestones |
|---|---|---|---|---|---|---|
| [0102](.devnote/0102-wasm-host-network.md) | 2026-12-27 | wasm 宿主联网能力（net.out）与 SDK HTTP 代理 | draft |  | — | — |
| [0101](.devnote/0101-workbench-control-p.md) | 2026-12-25 | 工作台从只读看板升级为受控控制台 | accepted |  | — | — |
| [0100](.devnote/0100-portable-embedding-.md) | 2026-12-24 | 便携嵌入形态、项目插件分发与 Truss 开发包 | accepted |  | — | — |
| [0099](.devnote/0099-workbench-and-workb.md) | 2026-12-24 | 工作台页面与工作台登录会话（替代 demo 页） | accepted |  | — | — |
| [0098](.devnote/0098-lazy-round-and-acce.md) | 2026-12-24 | Round 惰性启动、access 模式与活跃写提示 | accepted |  | — | — |
| [0097](.devnote/0097-round-lock-in-datad.md) | 2026-12-24 | rounds.lock 迁入 dataDir，移除项目 .truss 目录 | accepted |  | — | — |
| [0096](.devnote/0096-plugin-web-ui.md) | 2026-12-24 | 插件 Web UI：包内静态页、真实实例路由、单端口沙箱与调用记录 | accepted |  | — | — |
| [0095](.devnote/0095-dsh-multi-session-hook.md) | 2026-12-24 | 多会话独立 DSH Hook：全局单桥与会话路由 | accepted |  | — | — |
| [0094](.devnote/0094-internal-layer-grouping.md) | 2026-12-23 | internal 按层分组目录方案 | accepted |  | — | — |
| [0093](.devnote/0093-refactor-wiring-reg.md) | 2026-12-23 | 重构接线丢失防护与真实依赖测试 | accepted |  | — | — |
| [0092](.devnote/0092-app-split-and-host-layering.md) | 2026-12-22 | internal/app 拆分与宿主分层收口 | accepted |  | — | — |
| [0091](.devnote/0091-architecture-maintenance.md) | 2026-12-22 | 架构维护与周期收口（功能—收口—功能） | accepted |  | — | — |
| [0090](.devnote/0090-auto-context-pack.md) | 2026-12-22 | 自动生成短项目上下文包 | draft |  | — | — |
| [0089](.devnote/0089-standalone-plugin-direct-call.md) | 2026-12-22 | Standalone 插件直调契约 | draft |  | — | M22 |
| [0088](.devnote/0088-workflow-io-and-round-journal.md) | 2026-12-22 | Workflow IO 字段清理与 Round 决策动作日志 | draft |  | — | M21 |
| [0087](.devnote/0087-records-contract-and-workflow-order.md) | 2026-12-22 | 记录契约与标准 Workflow 顺序 | accepted | 20261222T040108-9255f865 | — | M21 |
| [0086](.devnote/0086-dsh-hook-bridge.md) | 2026-12-22 | DSH Hook Bridge 接入与安装命令修正 | accepted |  | — | — |
| [0085](.devnote/0085-builtin-workflows-and-hook-install.md) | 2026-12-22 | 内置 devnote/cr 门禁与 Hook 安装 | accepted |  | — | — |
| [0084](.devnote/0084-agent-goal-loop-and-outbound.md) | 2026-12-21 | 按 Workflow 反复驱动 Agent：Hook 目标循环（A，当前）与 Truss Outbound 编排（B，v3） | accepted |  | — | — |
| [0083](.devnote/0083-same-project-concurrency-draft.md) | 2026-12-21 | 同项目并发 run/round（v2+ 草案） | draft |  | — | — |
| [0082](.devnote/0082-host-projects-runtime-stack.md) | 2026-12-21 | Host / ProjectContext / RuntimeStack 目标架构与所有权重整（设计稿） | accepted |  | — | — |
| [0081](.devnote/0081-multi-project-host.md) | 2026-12-21 | 多项目共享宿主（全局插件服务）与并发 run | accepted |  | — | — |
| [0080](.devnote/0080-repl-and-daemon.md) | 2026-12-21 | 交互 REPL 与后台宿主（`truss serve -daemon` / `truss stop`） | accepted |  | — | — |
| [0079](.devnote/0079-runtime-permission-approval.md) | 2026-12-20 | 插件运行时权限申请与 agent/human 审批通道 | accepted |  | — | — |
| [0078](.devnote/0078-single-exe-bootstrap.md) | 2026-12-20 | 单 exe 项目起步（release 收口）：语言无关 starter、ROADMAP SSOT、可选 workflow 与模板导入导出 | accepted |  | — | — |
| [0077](.devnote/0077-m14-closeout-hooks-decisions.md) | 2026-12-20 | 收口到对外 release：M14 范围、agent hook 与 workflow decision | accepted |  | — | — |
| [0076](.devnote/0076-cr-ledger.md) | 2026-12-20 | CR 台账单一事实源与冷热分层 | accepted |  | — | — |
| [0075](.devnote/0075-runs-cache.md) | 2026-12-20 | runs 缓存上限 runsCacheMaxBytes 与旧 runs 归档 | accepted |  | — | — |
| [0074](.devnote/0074-breaking-m4-layout.md) | 2026-12-20 | v2.4.0-alpha 破坏性布局：移除 workflow.dag.json、runs 命名空间 | accepted |  | — | — |
| [0073](.devnote/0073-multi-workflow.md) | 2026-12-20 | 一个 project 多条 workflow | accepted |  | — | — |
| [0072](.devnote/0072-wasi-handle-fs-quota.md) | 2026-12-19 | WASI 句柄式只读 FS 与资源配额 | accepted |  | — | — |
| [0071](.devnote/0071-round-protocol-slice.md) | 2026-12-19 | M30 第一片：project 级 stateVersion + round start/finish | accepted |  | — | — |
| [0070](.devnote/0070-cr-127-130-131.md) | 2026-12-19 | CR-127/130/131 收尾（全部剩余项闭合） | accepted |  | — | — |
| [0069](.devnote/0069-cr-remaining-fixes-2.md) | 2026-12-19 | 第七轮 CR 剩余项清理（二） | accepted |  | — | — |
| [0068](.devnote/0068-cr-remaining-fixes.md) | 2026-12-19 | 第七轮 CR 剩余项清理（非 P1） | accepted |  | — | — |
| [0067](.devnote/0067-demo-web-hosted.md) | 2026-12-19 | demo-web 同源托管（/demo/）并删除旧内嵌页 | accepted |  | — | — |
| [0066](.devnote/0066-demo-page-token.md) | 2026-12-19 | 演示页不再内嵌 admin token + 独立 demo-web 模板骨架 | accepted |  | — | — |
| [0065](.devnote/0065-pre-review-fixes.md) | 2026-12-18 | 预审 findings 修复（CR 由另一会话开启） | accepted |  | — | — |
| [0064](.devnote/0064-pluggable-templates.md) | 2026-12-18 | 可选模板接口（内置 + 外部目录模板） | accepted |  | — | — |
| [0063](.devnote/0063-consolidate-design.md) | 2026-12-18 | consolidate 节点设计考虑（未实现） | draft |  | — | — |
| [0062](.devnote/0062-template-e2e-dist.md) | 2026-12-18 | dev-workflow 模板 E2E + 分发打包 | accepted |  | — | — |
| [0061](.devnote/0061-m25-fix-template.md) | 2026-12-18 | M25 切片：fix builtin（gofmt）+ `truss project init` dev-workflow 模板 | accepted |  | — | — |
| [0060](.devnote/0060-go-toolchain-path-verified.md) | 2026-12-18 | 新 Go toolchain 路径实测 + 版本升到 v2.1.1-alpha | accepted |  | — | — |
| [0059](.devnote/0059-go-toolchain-path-and-venv.md) | 2026-12-18 | Go toolchain 路径对齐 Python + M11 venv / 依赖自检 | accepted |  | — | — |
| [0058](.devnote/0058-default-toolchain-path.md) | 2026-12-18 | 项目路径默认 toolchain 自动下载实测 | accepted |  | — | — |
| [0057](.devnote/0057-python-download-verified.md) | 2026-12-18 | Python 自动下载实测通过 + 嵌入式解释器 sys.path 修复 | accepted |  | — | — |
| [0056](.devnote/0056-python-build-target.md) | 2026-12-18 | `truss build --target=python` + Python E2E | accepted |  | — | — |
| [0055](.devnote/0055-python-e2e.md) | 2026-12-18 | Python SDK 真宿主 E2E + Python zip 附加脚本安装 | accepted |  | — | — |
| [0054](.devnote/0054-wasm-cli-e2e.md) | 2026-12-18 | wasm CLI 端到端冒烟通过 | accepted |  | — | — |
| [0053](.devnote/0053-sdk-parity.md) | 2026-12-18 | SDK 完整化一轮：wasm 深度/Startup/DataDir/Stat/List + Python Call/总线/FS | accepted |  | — | — |
| [0052](.devnote/0052-wasm-bus-and-sdk-inventory.md) | 2026-12-18 | wasm 事件总线桥 + SDK 能力清单 | accepted |  | — | — |
| [0051](.devnote/0051-wasm-call-bridge.md) | 2026-12-18 | wasm 的 sdk.Call 能力桥（plugin.call） | accepted |  | — | — |
| [0050](.devnote/0050-wasm-capability-bridge.md) | 2026-12-18 | wasm 能力桥第一版（ReadFile / WriteFile） | accepted |  | — | — |
| [0049](.devnote/0049-wasm-runtime-first-slice.md) | 2026-12-18 | wasm 运行时 / SDK wasip1 第一版（M10） | accepted |  | — | — |
| [0048](.devnote/0048-license-dco-wazero.md) | 2026-12-18 | Apache-2.0、DCO 与 wazero 依赖引入 | accepted |  | — | — |
| [0047](.devnote/0047-python-toolchain-download.md) | 2026-12-18 | Python 解释器自动下载进 toolchain（Windows/amd64 第一版） | accepted |  | — | — |
| [0046](.devnote/0046-python-mode.md) | 2026-12-18 | Python SDK / 执行模式第一版（M11）；wasm 待依赖决策 | accepted |  | — | — |
| [0045](.devnote/0045-m22-closeout.md) | 2026-12-18 | M22 收尾：CR 残留清理与 handler 测试 | accepted |  | — | — |
| [0044](.devnote/0044-twc-candidate-activation.md) | 2026-12-18 | TWC planner 候选校验接入激活检查（P-018） | accepted |  | — | — |
| [0043](.devnote/0043-twc-provider-config.md) | 2026-12-18 | TWC planner provider 的 workspace / 项目级配置 | accepted |  | — | — |
| [0042](.devnote/0042-sdk-event-bus.md) | 2026-12-18 | SDK 事件总线（Publish / Subscribe） | accepted |  | — | — |
| [0041](.devnote/0041-twc-cli-apply.md) | 2026-12-18 | TWC planner 的 CLI 入口、provider 默认值与候选写回 | accepted |  | — | — |
| [0040](.devnote/0040-planner-http.md) | 2026-12-18 | TWC planner 宿主 HTTP 入口（v2.1.0-alpha） | accepted |  | — | — |
| [0039](.devnote/0039-planner-host-adapter.md) | 2026-12-18 | TWC Planner 宿主适配：TwcPlan → L1 校验 → 反馈重试 | accepted |  | — | — |
| [0038](.devnote/0038-plugin-call-and-planner.md) | 2026-12-18 | M22 第一步：`plugin.call` 宿主代理 + TWC Planner 契约骨架 | accepted |  | — | — |
| [0037](.devnote/0037-twc-core-and-sdk-modes.md) | 2026-12-18 | TWC 内核归位 `twc/`；native 插件与 SDK 执行模式（修订上一轮设计） | accepted |  | — | — |
| [0036](.devnote/0036-self-bootstrap-trial.md) | 2026-12-18 | 单会话自举试跑（M25 起点） | accepted |  | — | — |
| [0035](.devnote/0035-permissions-concurrency.md) | 2026-12-18 | permissions 运行时生效与并发多 run | accepted |  | — | — |
| [0034](.devnote/0034-workflow-runs-cli.md) | 2026-12-18 | 工作流 CLI / 页面入口与运行历史 | accepted |  | — | — |
| [0033](.devnote/0033-docsync-builtin.md) | 2026-12-18 | doc-sync builtin：确定性的文档一致性检查 | accepted |  | — | — |
| [0032](.devnote/0032-mcp-readonly.md) | 2026-12-18 | MCP 只读治理面（M24 / M14 第一步） | accepted |  | — | — |
| [0031](.devnote/0031-project-run-roots.md) | 2026-12-18 | project: / run: 逻辑根（M21） | accepted |  | — | — |
| [0030](.devnote/0030-close-idle-activate.md) | 2026-12-18 | 关闭 / 空闲回收 / 项目激活闭包检查 | accepted |  | — | — |
| [0029](.devnote/0029-on-demand-open.md) | 2026-12-18 | M21 续：按需打开插件 = 启动硬依赖闭包 | accepted |  | — | — |
| [0028](.devnote/0028-activation-deps.md) | 2026-12-18 | M21 续：安装容忍缺依赖，启动做激活检查 | accepted |  | — | — |
| [0027](.devnote/0027-workflow-engine.md) | 2026-12-18 | M21 第一片：工作流执行引擎与运行目录 | accepted |  | — | — |
| [0026](.devnote/0026-plugin-config.md) | 2026-12-18 | M23 插件配置：声明、优先级合并与 SDK 交付 | accepted |  | — | — |
| [0025](.devnote/0025-workspace-runtime.md) | 2026-12-18 | M20 运行时切片：默认工作区、共享区与 workspace: 逻辑根 | accepted |  | — | — |
| [0024](.devnote/0024-workspace-config.md) | 2026-12-18 | 工作区配置：WorkspaceSpec 与 workspace check | accepted |  | — | — |
| [0023](.devnote/0023-self-bootstrap.md) | 2026-12-18 | TWC 自举：Truss 仓库成为第一个 truss.project | accepted |  | — | — |
| [0022](.devnote/0022-twc-l1-schemas.md) | 2026-12-18 | TWC L1 首批：twc/v1 schema 与 project check | accepted |  | — | — |
| [0021](.devnote/0021-process-tree-kill.md) | 2026-12-18 | B6 · 进程树终止 | accepted |  | — | — |
| [0019](.devnote/0019-multi-session-state.md) | 2026-12-18 | 多会话协作协议：自描述目录、上下文包与轮次确认 | accepted |  | — | — |
| [0020](.devnote/0020-audit-2026-12-17.md) | 2026-12-17 | 审计 2026-12-17 的处理与质量门禁 | accepted |  | — | — |
| [0018](.devnote/0018-twc-dev-workflow.md) | 2026-12-17 | 用 TWC 治理 Truss 自身的开发流程（dogfooding workflow） | accepted |  | — | — |
| [0017](.devnote/0017-twc-composer.md) | 2026-12-17 | TWC（Truss Workflow Composer）：项目规格与工作流合成前端 | accepted |  | — | — |
| [0016](.devnote/0016-plugin-call.md) | 2026-12-15 | `plugin.call`：协作的两种写法 | accepted |  | — | — |
| [0015](.devnote/0015-collaboration-runtime.md) | 2026-12-15 | 多插件协作运行时与工作区 | accepted |  | — | — |
| [0014](.devnote/0014-reachability.md) | 2026-12-13 | 防御的可达性原则 | accepted |  | — | — |
| [0013](.devnote/0013-M8接线方案.md) | 2026-12-12 | M8 接线方案：把调度器与能力网关接进 app | accepted |  | — | — |
| [0012](.devnote/0012-术语拆分.md) | 2026-12-12 | 术语拆分：作者身份与运行形态 | accepted |  | — | — |
| [0011](.devnote/0011-工具链策略.md) | 2026-12-12 | 工具链策略：内置哈希、失败关闭 | accepted |  | — | — |
| [0010](.devnote/0010-SDK形态与构建目标.md) | 2026-12-12 | SDK 形态与构建目标 | accepted |  | — | — |
| [0009](.devnote/0009-External文件访问边界.md) | 2026-12-12 | External 插件的文件访问：隔离优先于监控 | accepted |  | — | — |
| [0008](.devnote/0008-文档治理.md) | 2026-12-12 | 文档治理：ROADMAP 是唯一进度源 | accepted |  | — | — |
| [0007](.devnote/0007-调度器设计.md) | 2026-12-12 | 调度器：分层并发与失败回滚 | accepted |  | — | — |
| [0006](.devnote/0006-External运行时加固.md) | 2026-12-11 | External 运行时的加固边界 | accepted |  | — | — |
| [0005](.devnote/0005-observed来源与可信度.md) | 2026-12-11 | observed 的来源与可信度 | accepted |  | — | — |
| [0004](.devnote/0004-依赖强度与降级策略.md) | 2026-12-11 | 依赖强度与降级策略：Kind 是权威 | accepted |  | — | — |
| [0003](.devnote/0003-弃用Gin改用标准库.md) | 2026-12-10 | 弃用 Gin，改用标准库 net/http | accepted |  | — | — |
| [0002](.devnote/0002-共享缓存.md) | 2026-12-10 | 共享缓存 | accepted |  | — | — |
| [0001](.devnote/0001-插件形态与生产链路.md) | 2026-12-10 | 插件形态、UI 承载与编译链路 | accepted |  | — | — |
<!-- END RECORDS:ROADMAP-DECISIONS -->

## 轮次表

<!-- BEGIN RECORDS:ROADMAP-ROUNDS -->
| roundId | date | resultStatus | crIds | devnoteIds | runId/evidence | roadmapChanges |
|---|---|---|---|---|---|---|
| 2026-12-25 | 2026-12-25 | open | CR-375, CR-376, CR-377, CR-378, CR-379, CR-380, CR-381, CR-382, CR-383 | 0101 | — | — |
| 2026-12-24 | 2026-12-24 | accepted | CR-371, CR-372, CR-373, CR-374 | — | 2026-12-24/01-acceptance-1.md | — |
| 2026-12-23-02 | 2026-12-23 | accepted | CR-361, CR-362, CR-363, CR-364, CR-365, CR-366, CR-367, CR-368, CR-369, CR-370 | — | ledger acceptance | — |
| 2026-12-23 | 2026-12-23 | accepted | CR-355, CR-356, CR-357, CR-358, CR-359, CR-360 | — | ledger acceptance | — |
| 2026-12-22-02 | 2026-12-22 | open | CR-334, CR-335, CR-336, CR-337, CR-338, CR-339, CR-340, CR-341, CR-342, CR-343, CR-344, CR-345, CR-346, CR-347, CR-348, CR-349, CR-350, CR-351, CR-352, CR-353, CR-354 | — | — | — |
| 2026-12-22-01 | 2026-12-22 | accepted | CR-323, CR-324, CR-325, CR-326, CR-327, CR-328, CR-329, CR-330, CR-331, CR-332, CR-333 | — | ledger acceptance | — |
| 2026-12-21-02 | 2026-12-21 | accepted | CR-298, CR-299, CR-300, CR-301, CR-302, CR-303, CR-304, CR-305, CR-306, CR-307, CR-308, CR-309, CR-310, CR-311, CR-312, CR-313, CR-314, CR-315, CR-316, CR-317, CR-318, CR-319, CR-320, CR-321, CR-322 | — | ledger acceptance | — |
| 2026-12-21-01 | 2026-12-21 | accepted | CR-230, CR-231, CR-232, CR-233, CR-234, CR-235, CR-236, CR-237, CR-238, CR-239, CR-240, CR-241, CR-242, CR-243, CR-244, CR-245, CR-246, CR-247, CR-248, CR-249, CR-250, CR-251, CR-252, CR-253, CR-254, CR-255, CR-256, CR-257, CR-258, CR-259, CR-260, CR-261, CR-262, CR-263, CR-264, CR-265, CR-266, CR-267, CR-268, CR-269, CR-270, CR-271, CR-272, CR-273, CR-274, CR-275, CR-276, CR-277, CR-278, CR-279, CR-280, CR-281, CR-282, CR-283, CR-284, CR-285, CR-286, CR-287, CR-288, CR-289, CR-290, CR-291, CR-292, CR-293, CR-294, CR-295, CR-296, CR-297 | — | ledger acceptance | — |
| 2026-12-20-02 | 2026-12-20 | accepted | CR-220, CR-221, CR-222, CR-223, CR-224, CR-225, CR-226, CR-227, CR-228, CR-229 | — | ledger acceptance | — |
| 2026-12-20 | 2026-12-20 | accepted | CR-210, CR-211, CR-212, CR-213, CR-214, CR-215, CR-216, CR-217, CR-218, CR-219 | — | ledger acceptance | — |
| 2026-12-19-03 | 2026-12-19 | accepted | CR-198, CR-199, CR-200, CR-201, CR-202, CR-203, CR-204, CR-205, CR-206, CR-207, CR-208, CR-209 | — | ledger acceptance | — |
| 2026-12-19-02 | 2026-12-19 | accepted | CR-160, CR-161, CR-162, CR-163, CR-164, CR-165, CR-166, CR-167, CR-168, CR-169, CR-170, CR-171, CR-172, CR-173, CR-174, CR-175, CR-176, CR-177, CR-178, CR-179, CR-180, CR-181, CR-182, CR-183, CR-184, CR-185, CR-186, CR-187, CR-188, CR-189, CR-190, CR-191, CR-192, CR-193, CR-194, CR-195, CR-196, CR-197 | — | ledger acceptance | — |
| 2026-12-19-01 | 2026-12-19 | accepted | CR-147, CR-148, CR-149, CR-150, CR-151, CR-152, CR-153, CR-154, CR-155, CR-156, CR-157, CR-158, CR-159 | — | ledger acceptance | — |
| 2026-12-18-02 | 2026-12-18 | accepted | CR-119, CR-120, CR-121, CR-122, CR-123, CR-124, CR-125, CR-126, CR-127, CR-128, CR-129, CR-130, CR-131, CR-132, CR-133, CR-134, CR-135, CR-136, CR-137, CR-138, CR-139, CR-140, CR-141, CR-142, CR-143, CR-144, CR-145, CR-146 | — | ledger acceptance | — |
| 2026-12-18 | 2026-12-18 | accepted | CR-097, CR-098, CR-099, CR-100, CR-101, CR-102, CR-103, CR-104, CR-105, CR-106, CR-107, CR-108, CR-109, CR-110 | — | ledger acceptance | — |
| 2026-12-13-04 | 2026-12-13 | accepted | CR-063, CR-064, CR-065, CR-066, CR-067, CR-068, CR-069, CR-070, CR-071, CR-072, CR-073, CR-074, CR-075, CR-076, CR-077, CR-078, CR-079, CR-080, CR-081, CR-082, CR-083, CR-084, CR-085, CR-086, CR-087, CR-088, CR-089, CR-090, CR-091, CR-092, CR-093, CR-094, CR-095, CR-096 | — | ledger acceptance | — |
| 2026-12-13-03 | 2026-12-13 | accepted | CR-051, CR-052, CR-053, CR-054, CR-055, CR-056, CR-057, CR-058, CR-059, CR-060, CR-061, CR-062 | — | ledger acceptance | — |
| 2026-12-13-02 | 2026-12-13 | accepted | CR-041, CR-042, CR-043, CR-044, CR-045, CR-046, CR-047, CR-048, CR-049, CR-050 | — | ledger acceptance | — |
| 2026-12-13 | 2026-12-13 | accepted | CR-024, CR-025, CR-026, CR-027, CR-028, CR-029, CR-030, CR-031, CR-032, CR-033, CR-034, CR-035, CR-036, CR-037, CR-038, CR-039, CR-040 | — | ledger acceptance | — |
| 2026-12-11 | 2026-12-11 | accepted | CR-001, CR-002, CR-003, CR-004, CR-005, CR-006, CR-007, CR-008, CR-009, CR-010, CR-011, CR-012, CR-013, CR-014, CR-015, CR-016, CR-017, CR-018, CR-019, CR-020, CR-021, CR-022, CR-023 | — | ledger acceptance | — |
<!-- END RECORDS:ROADMAP-ROUNDS -->
