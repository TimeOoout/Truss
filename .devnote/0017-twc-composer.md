# 0017 · TWC（Truss Workflow Composer）：项目规格与工作流合成前端

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0017",
  "title": "TWC（Truss Workflow Composer）：项目规格与工作流合成前端",
  "date": "2026-12-17",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-17 · 状态：已定（部分落地：M24 TWC L1 已完成；L2/L2.5 规划）
> 前置：`.devnote/0015-collaboration-runtime.md`（多插件协作运行时主线）、
> `.devnote/0016-plugin-call.md`（协作的两种写法）

## 一、来源：从「生成插件」到「项目脚手架」

TWC 不是一开始就设计出来的，而是沿着 Truss 的演进被逼出来的：

1. **最初愿景**：普通人用自然语言描述需求，LLM 生成插件，Truss 负责加载调度。
2. **第一个问题**：LLM 生成的 Manifest / 依赖声明系统性不可信（幻影依赖、环、版本冲突、
   隐藏依赖、能力越权），所以需要 TrussGate 在安装时做图校验与带预算修复。
3. **第二个问题**：单插件场景价值有限；真正有价值的是**多插件异构协作**——OCR、清洗、分析、
   报表等不同语言、不同隔离级别的插件按 DAG 协作。
4. **数据平面问题**：插件不能各自写私有缓存，也不能把用户数据塞进公共缓存，必须有受控共享的
   Run Workspace（`input/shared/output/tmp`）。
5. **上游问题**：谁来把用户模糊需求变成多插件 DAG？用户不懂 Manifest / DAG；外部 Agent 会把
   状态散在会话里、只做一次性脚本，缺少全局工程治理。
6. **因此需要 TWC**：一个面向项目的规划前端，把模糊需求收敛成 ProjectSpec + WorkflowDAG +
   GapPluginSpec，再由 TrussGate 兜底校验修复，最后交给确定性微内核调度执行。

所以 TWC 的来源不是「再做一个 Agent」，而是：**Truss 从插件宿主演进为多插件协作运行时后，
缺少一个把用户需求编译成可治理项目规格的上游组件。**

## 二、背景：用户、Agent、系统三侧都存在缺口

### 用户侧

- 需求往往模糊、不完整，缺少工程意识（输入输出、验收标准、权限、失败策略、数据边界）。
- 普通用户不会写 Manifest，不懂 DAG，不想配环境，也不一定愿意安装重型桌面应用。
- 他们需要的是：**少量业务选择 + 后台自动补齐工程约束 + 可复现结果**。

### Agent 侧

- 当前 Agent 擅长局部代码生成、临时脚本、即时试错；
- 但缺少长期项目状态、全局依赖图视野、确定性安装时修复、受控数据平面和失败回滚；
- 会话会压缩 / 失忆，换模型、换 Agent 后项目状态容易丢失；
- Agent 生成的插件清单本身可能病态，不能直接信任。

### 系统 / 生态侧

- Coze / Dify / n8n 强在可视化编排与平台托管，但默认节点 / 清单可信，不是面向
  「LLM 生成的多插件不可信依赖图」的安装时治理。
- dsh / OpenClaw 强在 Agent 自主规划与运行时组合，但偏一次性执行，弱于持久化项目 DAG 治理。
- 现有工具覆盖了局部能力（规格驱动、记忆、DAG 执行、沙箱），但缺少
  「以项目为单位、带确定性治理的工程脚手架运行时」。

## 三、TWC 的定位

**一句话定位：**

> TWC 是 Truss 的项目规划前端与规格编译器：把模糊需求收敛为可验收的 ProjectSpec 与多插件
> WorkflowDAG；优先复用已有半通用插件，缺口生成受约束的展开 / 合成计划；所有候选图必须经过
> TrussGate 校验修复后才能进入微内核调度。

**它不是：**

- 第二个通用 Agent 平台；
- 自由全自动代码生成器；
- 聊天机器人 / 多 Agent 社交；
- 编译器 / 执行器 / 调度器本身。

**它是：**

- 需求澄清 + 工程约束注入 + 模板化 DAG 合成 + 缺口受约束展开 + Gate 回流；
- 内核外 / 内置规划组件，**概率性规划层**，正确性由确定性校验与 TrussGate 兜底。

## 四、设计思路

### 1. 入口反转：以 Truss / 项目为主入口

- 用户从 Truss 工作台 / CLI / Web 开始一个项目；
- Truss 在需要时调用 Agent / LLM 作为**可替换规划后端**；
- 项目状态写入项目目录 `truss.project/`，不散落在会话；
- 外部 Agent（通过 MCP）也可调用 Truss，但受同一套项目门控约束。

### 2. 分层解耦：Core / TWC / Agent / UI

- **Truss Core**：确定性微内核，无 LLM、无 Prompt；负责图规则、修复、调度、Workspace、
  能力网关、隔离运行时。
- **TWC**：规划层；负责需求澄清、规格补全、模板 / DAG 合成、缺口展开、Gate 回流。
- **Agent / LLM Provider**：可替换后端（API、MCP Client、本地 CLI、mock / 离线回放）；
  API Key 由宿主管理，不进插件。
- **UI / Web / MCP**：项目入口与展示层，只做关键路径，不污染内核。

### 3. 项目状态托管：`truss.project/` 是唯一事实来源

```text
truss.project/
├── project.json
├── spec.json
├── decisions.json
├── workflow.dag.json
├── expansions/
├── gap-plugins/
├── gate-report.json
└── plugins.lock.json
```

- TWC / UI / MCP 只能通过 Truss API 读写；
- 换 Agent、开新会话、换模型，项目状态不丢；
- 可审查、可版本化、可复现。

### 4. 三层能力：L1 确定性 / L2 概率规划 / L2.5 缺口展开

- **TWC L1（确定性契约层）**
  - ProjectSpec、WorkflowDAG、GapPluginSpec、Workspace 槽位 / 能力声明 Schema；
  - 模板契约与版本兼容；
  - `project check` 离线校验器；
  - 开发期自检（dogfooding / 自举），先于 LLM 规划。

- **TWC L2（有限澄清与模板化 DAG 合成）**
  - 1–3 个高价值澄清问题，给选项和默认值；
  - 低风险可推断项写 assumptions；隐私 / 越权 / 不可逆 / 大额成本显式确认；
  - 优先复用已有插件；缺口输出 GapPluginSpec；
  - 候选 DAG 必须过 TrussGate；诊断后只做**局部修正**，不整图重写。

- **TWC L2.5（受约束缺口展开）**
  - 当项目 DAG 缺能力时，优先组合已有插件形成子 DAG；
  - 无法组合时，输出单个半通用插件合成计划 DAG
    （规格校验 → 模板实例化 → LLM 生成 → 契约 / 冒烟 → Gate → Forge → 注册 → 回填）；
  - 限制展开深度（先 1 层，最多 2 层）、节点 / 生成预算、基础能力白名单；
  - 运行 DAG 与合成 DAG 分离；不允许运行时悬空缺口；禁止无限递归。

### 5. 无感注入工程意识

不是给用户上课，而是把工程约束放进流程和协议：

- 输入输出槽位、验收标准、权限最小化、失败策略、Workspace 读写前缀由 TWC 脚手架补齐；
- 用户只做少量关键决策；
- 后台生成 Assumptions / OpenQuestions / Decisions 并落盘；
- 所有输出仍由确定性检查与 TrussGate 兜底。

### 6. 先模板化，不先自由 DAG

- 固定 2–3 个模板（图片转表格、学情分析、文档清洗）；
- LLM 只做自然语言 → 模板参数映射、有限澄清问题、缺口规格描述；
- 不自由画图、不开放式递归生成；
- 模板稳定后再考虑更自由的 DAG 合成。

### 7. 数据平面协作

- 多插件协作必须有受控共享的 Run Workspace：`input/shared/output/tmp`；
- 公共缓存只读、内容寻址，与工作区严格分离；
- 能力网关做路径前缀、读写分离、防穿越、同层写槽冲突检测、TTL；
- TWC 生成的 DAG 必须显式声明每个节点读写哪些槽位与能力。

### 8. 与 MCP / 外部 Agent 的关系

- Truss 可作为 MCP Server 被外部 Agent 调用；
- TWC 也可作为 Truss 侧工具 / 组件通过 MCP 暴露；
- 两种模式共享同一套 Schema、项目状态、Gate、Workspace；
- **不把 TWC 做成各家 Agent 的插件**，避免状态散落与多宿主适配成本。

## 五、必须守住的边界与风险

1. **Core 不依赖 LLM**：确定性、离线可测；TWC 是概率层。
2. **所有候选 DAG 必须过 TrussGate**：提示词不是正确性保证。
3. **无感引导有边界**：低风险默认；高风险显式确认。
4. **不做通用全自动平台**：先一个场景、模板化、有限澄清。
5. **缺口展开受预算限制**：深度、节点、修复轮数、白名单；运行图不留悬空缺口。
6. **单人成本控制与版本归属**：v2 主线先 Workspace / SDK / 真实流水线 + TWC L1
   （确定性契约 + `project check` + 自举）；**TWC L2 / L2.5 独占 v3**；
   原 v3（官方 UI / 云编译 / 签名与市场 / 学习型代价模型）整体推到 v4。
7. **普通用户入口不必绑死桌面**：Core 无头；可本地，也可 Web / 聊天 / Server 承载。

## 六、落地路径

| 阶段 | 内容 |
|---|---|
| **v2** | TWC L1（Schema + 模板契约 + `project check` + 自举）；Run Workspace + 真 SDK + 真实多插件流水线 + TrussGate 闭环；MCP 治理面；dev-workflow 模板 |
| **v3** | **TWC L2**：模板选择 + 有限澄清 + 参数填充 + 候选 DAG + Gate 回流 + benchmark；**TWC L2.5**：深度 = 1 缺口展开、子 DAG 组合、受约束插件合成流水线；从 v4 拉入：LLM 语义检查、最小澄清 / 确认 UX、本地签名 / 来源标记 |
| **v4** | 原 v3 内容：M16 官方 UI、M17 云编译、M18 签名与市场、M19 学习型代价模型；团队 / 云端 / 多用户（workspace 层角色） |

**v3 的验收指标**（避免「L2 做完」没有定义）：benchmark 任务集、首次过 Gate 率、
修复轮数、澄清问题数、assumption 命中率、缺口展开成功率与预算合规率。

## 七、一句话总结

> TWC 是 Truss 的项目规格与工作流合成前端：把模糊需求在有限澄清下收敛为 ProjectSpec 与候选
> DAG，优先复用半通用插件，缺口做受约束展开，所有图必须过 TrussGate 后由确定性微内核调度执行。
> 它不替代 Agent，而是给 Agent 和普通用户补上项目级工程治理能力。

## 八、后续开发方向：先定 Schema，再用 TWC 自举

推进顺序固定为两步：**先把各级 Schema 定成可校验的契约，再用 TWC 描述 Truss 自己**。

### 1. 第一步：规定各级 Schema

- 解析方式沿用 `manifest` 的做法：JSON + 严格解码（未知字段拒绝）+ 显式版本号（`twc/v1`），
  不引入第三方 Schema 库；
- **L1（确定性契约层）先定四份 schema**：
  - `ProjectSpec`：项目身份、输入输出槽位、验收标准、权限最小化、失败策略、Workspace 读写前缀；
  - `WorkflowDAG`：节点（插件 / 工具）、边、每个节点的槽位读写与能力声明、TTL 与并发约束；
  - `GapPluginSpec`：缺口描述、必须满足的契约（输入输出 schema、能力白名单、模板归属）；
  - 模板契约：模板 ID、版本、参数 schema、兼容范围。
- **L2 只定义产物形状，不定义提示词**：Clarification（问题 / 选项 / 默认值）、Assumptions、
  Decisions、候选 DAG；
- **L2.5 定义展开计划与预算字段**（深度、节点数、生成次数、修复轮数），
  以及「合成 DAG 与运行 DAG 分离」的结构约束；
- 每份 schema 配一个离线校验器 `project check`：不通过就拒绝进入 Gate / 调度，
  诊断与现有 `Violation` 同形（ruleId / severity / path / message）。

### 2. 第二步：用 TWC 自举，规范 Truss 自身的项目规范性

把 Truss 仓库当作第一个 TWC 项目来写规格，用 `project check` 替代人工 / AI 抽样检查：

- 用 `ProjectSpec` 描述仓库的工程约束（目前散在 CONVENTIONS / ROADMAP 的人工约定）：
  文件头三段式（含 build tag 顺序）、分层依赖方向、文档头版本与 ROADMAP 一致、
  测试基线（`go vet`、Windows 运行测试、交叉编译 build）；
- 用 `WorkflowDAG` 描述开发流程：改 ROADMAP → 改代码 → vet / test → 跨平台 build → CR → 验收归档；
  每个节点显式声明读写哪些槽位（文档 / 代码 / 报告）与所需能力；
- 自举的第一个验收目标：`project check` 对当前仓库给出的结论与人工审查一致——
  例如报出缺文件头的 7 个文件、`architecture.md` 里 `graph` 的依赖表错误、`.devnote/0013` 的状态字段误用；
- 自举成立的标志：Truss 的规范性检查由确定性检查执行，不再靠人或 AI 抽样；
  新增规则先改 schema / 模板，再改代码。

### 3. 顺序与依赖

- Schema 属于 L1，必须早于任何 L2 原型：没有 schema 的 LLM 输出进不了 Gate；
- 自举分三步走：先做**只读检查**（对现状出报告）→ 再把开发流程变成 **workflow** →
  最后才考虑让 L2 生成候选规格；
- 与 v2 主线的关系：Workspace 与 SDK 仍是前置；自举只依赖 L1 的 schema 与离线校验器，不依赖 LLM。

## 九、多用户与权限边界：v2 不做，但留接口

### 1. 事实参照：多用户通常不在 project 层

市面上的 Agent / 协作产品普遍把「会话 / 项目」当**内容单位**，把身份与权限放在
**workspace / 团队 / 组织层**：

- Claude / ChatGPT：Projects 是内容容器，共享发生在 Team / Enterprise 的 workspace 里，靠成员与角色控制；
- Cursor / Copilot 类：团队版管计费、SSO、策略；项目规则靠仓库里的配置文件随 git 共享；
- Dify / Coze / n8n：workspace / 团队内分成员与角色，项目 / 应用继承 workspace 权限；
- 项目级细粒度 ACL 很少见，有也是高级特性；例外是 GitHub / GitLab——它的「项目」本身就是
  代码仓库，身份与权限由 git 宿主提供。

### 2. 决定：v2 不做多用户

- v2 的协作是**多插件协作**，不是多人协作（M20–M23 是同一项目内插件按 DAG 协作、
  共享工作区、跨插件调用）；
- 本地单用户 + admin token 符合「数据不出本机」的定位；
- 多用户会引入账号、租户、RBAC、SSO、计费，属于 v4 团队版 / 云端，不应进入 v2。

### 3. 现在要守住的边界（避免以后改 schema）

- **workspace 是未来的租户边界**：`workspaces/<ws-id>/` 可演化为团队 / 租户，
  现在只是本地目录；
- **project 是纯内容单位**：`project.json` / `ProjectSpec` 不塞权限字段；需要时只留可选
  `owner` / `maintainers` 扩展位，不参与本地逻辑；
- **审计事件带 actor**：`capability.call`、`plugin.installed` 等记录 plugin / host 身份，
  未来加 user 只是多一个字段，不要把 actor 写死成「进程」；
- **身份键不动**：`publisher/name` 是插件身份，与用户身份无关；
- **`truss.project/` 可进 git**：本地多人协作交给 git（类似 `.cursor/rules`、
  `.claude/settings.json` 随仓库走），开源 / 开发者场景无需自建账号体系。

### 4. 以后若做（云端 / 团队版）

- 多用户做在 **workspace 层**：成员 + 角色（owner / editor / viewer）+ 审计 + SSO + 计费；
- project 继承 workspace 权限，项目级覆盖只作为可选高级特性；
- 本地模式不需要账号，云端模式才需要（保持「本地免费、云端订阅」双形态）。

## 尚未决定（后续 devnote / schema）

- `ProjectSpec` / `WorkflowDAG` / `GapPluginSpec` 的字段集合与版本号；
- 首批 2–3 个模板的具体选择与参数契约；
- L2 澄清问题的默认上限与「低风险可推断」的判定口径；
- L2.5 展开预算的具体数值（深度、节点数、生成次数、修复轮数）与基础能力白名单范围；
- TWC 内置在 Core 还是独立进程 / 组件（取决于 v2 实现时对「Core 无 LLM」的边界判断）。

## 影响

- **ROADMAP**：待同步——v2 主线补充 TWC L1；v3 目标改写为「TWC L2 / L2.5」；
  原 v3 内容（M16–M19）整体平移到 v4（编号可保留，版本归属改）；
- **docs/positioning.md**：待同步——v2 主线的协作模型需说明「项目规格 / 工作流合成」上游；
- **代码**：本决定仅文档，不动代码；实现从 TWC L1 的 Schema 与 `project check` 开始。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
