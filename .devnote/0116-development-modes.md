# 0116 三种开发范式与 framework 模式 agent 自动开发约束

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0116",
  "title": "三种开发范式与 framework 模式 agent 自动开发约束",
  "date": "2027-01-02",
  "status": "accepted",
  "milestones": ["v2-23", "v2-24", "v2-25", "v2-26", "v2-27"],
  "roundId": "20270102T095830-2eb019b4",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 定稿记录（2027-01-02）：本记录由 `draft` 转为 `accepted`。批准口径：先做“切片 0（模式声明与脚手架）”，暂以 `governance` 为默认新项目模式，保留 `default` workflow id，已有项目用 `truss project mode` 维护；开发模式新增 `v2-23`～`v2-27` 里程碑，排在 `v2-20`～`v2-22` 之前推进。framework 强约束除架构/schema/文档外，必须加入两道可执行门禁：**devnote 决策记录门禁**和**大规模更新后的独立 CR 门禁**（见 §4.7、§4.8）。
>
> 归档说明（2027-01-02）：原稿为本地草稿编号 0001；正式归档入 Truss 仓库 `.devnote/` 时按仓库当时最大编号重编为 0116；此次定稿保留原背景、备选方案、决策与后果，补充可执行规格、规则 ID、实施切片与验证口径。

## 背景

Truss 同时服务两类使用者：

- **普通用户**：只想把项目交给 coding agent，由 agent 自动搭建、开发、维护；
- **开发者**：在已有项目或宿主应用中按自己的架构使用 Truss，不希望被强加一套框架风格。

此前讨论已经确定三种开发范式，并确认模式字段名为 `developmentMode`：

1. **Truss 主体开发（framework）**：以 Truss 为框架，插件承载功能；
2. **功能性嵌入开发（embedded）**：把 Truss 内嵌为运行时框架，宿主应用是主体；
3. **辅助性开发（governance）**：以 Truss 约束为主，现有项目保持自己的技术栈和运行时。

核心取舍是：

- **framework 面向普通用户和 agent 自动开发，Truss 提供强预设和可执行约束**，尽量减少人工干预；
- **embedded / governance 面向开发者，Truss 只保必要的边界**，内部架构、注释风格、接口 schema 由开发者自己决定；
- 三种模式共用公共流程，但 `AGENTS.md` 的指令模板分开，避免 agent 读到互相冲突的要求。

原稿（draft）只定义了边界和方向。定稿前核对了仓库现状，以下事实直接影响动工顺序：

- 代码中尚无 `developmentMode`、`truss.project/architecture.json`、`arch-check`、`truss plugin new`、`truss project export`；`0100`（便携嵌入形态与开发包）状态为 accepted、待实现。因此 framework 的导出检查、embedded 的 `embed-smoke` 不能作为第一波目标。
- 现有 `twc/project` 严格解析 `project.json`；旧项目缺少新字段会按兼容路径处理，但**旧版 exe 读取带新字段的 `project.json` 会报 `P-000 unknown field`**，需要在升级说明中写明。
- 仓库已有严格的 TWC 记录契约、`records-validate`、`index-build`/`index-check`、`cr-ledger`、`round` 与独立 CR 流程；`AGENTS.md` 要求重大架构/技术决策写 `.devnote/`、CR 归档写 `.codereview/<round>/`。这些是 framework 流程门禁的现成基础设施，不需要另起一套记录系统。
- 现有仓库 default workflow 为 11 个节点；`records-validate`、`index-check`、`cr-ledger-check` 已在其中。新增的 `decision-gate`/`review-gate` 应作为宿主 builtin 接入同一机制，避免把逻辑塞进 `cmd/truss`。
- 现有第一方插件的 tool `description` 已有，但 `inputSchema`/`outputSchema` 仍多为 `{ "type": "object" }` 的占位形态；framework 的 schema 检查落地前需要补齐，或先把这类规则设为 warning/分阶段启用，不能一上线就把自身仓库全部阻断。

2027-01-02 新增的明确要求：**framework 的强约束不能只靠 `AGENTS.md` 提示词，必须包括**：

1. 重大决策必须有 `.devnote/` 决策记录，并且能被 workflow 检查到；
2. 大规模更新（以及敏感路径/里程碑/模式切换）之后必须有独立 CR 轮次、修复和验收记录，未验收前默认 workflow 不得通过；
3. 这些约束必须可执行、错误可操作、规则可 `truss explain`，不能成为“写在文档里但没人检查”的倡议。

## 目标与非目标

### 目标

- 用 `developmentMode` 显式声明项目采用的开发范式；
- 新项目通过 `quickstart` / `project init` 选择模式，自动生成对应骨架、检查预设和 `AGENTS.md`；
- framework 模式把“架构分层、代码可维护、注释清晰、不绑定时效性、插件/接口 schema 规范、**决策留痕**、**大改必评**”变成**模板默认值 + 可执行检查 + 可操作报错**，而不是只写在提示词里；
- embedded 模式只强制嵌入安全边界，governance 模式只提供治理框架和开发者自定义规则，不打扰开发者；
- 模式可演进，但切换需要显式决定和记录（devnote + CR）；
- 所有自动校验保持确定性、可测试、离线可跑；不引入 LLM 判断作为门禁结论。

### 非目标

- 不把 framework 的插件规范、文件拆分线、注释要求强加给 embedded/governance；
- 不追求 100% 注释率或硬性函数长度限制；
- 不让 Truss 成为通用 agent 平台、团队云端平台或商业产品；
- 不要求三种模式共用同一份 `AGENTS.md` 正文；
- 不在 v2-23～v2-27 中改变 Truss 现有的 round/hook/CR 核心协议；新增门禁复用既有 round、devnote、CR round 与 builtin/workflow 机制；
- 不由确定性检查代替真正的独立 review、人工验收或代码质量判断；门禁只验证**记录、范围、基线和状态**，无法证明 reviewer 的独立性或 review 的质量；
- 不承诺在用户绕过 workflow、手动删除门禁节点且切换到 governance 的情况下无法绕过；这种违规由 CR/审计/人工治理发现（见 §4.9 的边界说明）。

## 备选方案

### 模式与模板

- **A. 单一通用 `AGENTS.md` / 一套约束**：维护成本最低，但 framework、embedded、governance 对“Truss 是否是生产主体”的要求直接冲突，agent 容易按错模式行事。
- **B. 三套完全独立的模板与约束**：各模式边界清晰，但 round/workflow/CR/devnote/文档同步等公共流程会在三份副本之间漂移。
- **C. 公共底座 + 模式 overlay，并配套可执行检查（采用）**：三种模式共用公共流程，各自只追加本模式的约束；framework 把约束落到模板默认值、可执行检查和可操作报错；embedded/governance 只保留必要边界。
- **D. 只写提示词、不做检查**：实现最快，但约束不可验证，文档和实际行为仍会漂移，不采用。

### 决策记录与 CR 门禁的落地方式

- **A. 只写进 `AGENTS.md`，靠 agent 自觉**：最便宜，但与“强约束”矛盾，无法验收，不采用。
- **B. 只在 CI / 发布脚本检查**：反馈太晚，agent 在本地迭代时不知道自己漏了 devnote 或 CR；且通用项目未必有同一套 CI，不采用为唯一方式。
- **C. 复用 git 基线与现有记录，在 framework default workflow 中加两个确定性 builtin（采用）**：
  - `decision-gate` 检查“为什么做”的决策记录（`.devnote/`）；
  - `review-gate` 检查“改得对不对”的独立 CR 验收记录（`.codereview/*/round.json`）；
  - 两者共用同一份“未评审改动”范围计算（上次已接受 CR 的 `headCommit` 或根提交 → 当前工作树），基于 git 历史，不引入新数据库或远程服务；
  - 与现有 `records-validate`/`index-check`/`cr-ledger-check` 组合，不另造记录格式；
  - 失败时给出规则 ID、触发原因、需要补的记录和重跑命令。
- **D. 单独建一套流程台账/数据库**：与现有 devnote、CR round、ledger 重复，违反唯一事实源，不采用。
- **E. 用文件修改时间或人工声明触发，不看 git**：不稳定、不可复现，也无法计算“大规模改动”，不采用。

### 其他口径

- **新项目默认模式**：直接默认 `framework` 会让普通用户在 arch-check/schema/gates 尚未落地时读到尚不能兑现的强约束；**先默认 `governance`**，等 framework 的架构与门禁齐备后在后续明确决策中切默认（见 §十）。
- **workflow 命名**：不新造 `framework`/`embedded`/`governance` 三套 workflow id；三种模式均使用 `default`，由模式预设生成其内容并由 `MODE-003` 校验必需节点。
- **配置位置**：用 `truss.project/architecture.json` 承载架构与门禁参数；不再新增平行的 `guards.json`/`review.json`，避免多个事实源。

## 决策

1. **模式声明**：采用 `developmentMode` 三值（`framework` / `embedded` / `governance`），可选字段，缺失按 `governance` 兼容；非法值报 `MODE-001`。新项目从 `v2-23` 起默认写 `governance`，允许 `--mode` 显式选择；等 framework 检查闭环后再评估是否把默认值改为 `framework`。
2. **公共底座 + 模式 overlay**：`AGENTS.md = base + 当前模式 overlay`，以 `<!-- truss:agents:begin -->` / `<!-- truss:agents:end -->` 托管块维护；已有项目只更新托管块，不覆盖块外内容；`--agents` 自定义文件继续原样复制、不生成托管块。
3. **统一入口**：`quickstart/new project --mode`、`project init -mode`、`truss project mode <mode>` 使用同一套模式/模板服务；`truss project mode` 只改 `project.json` 与 AGENTS 托管块并提示后续同步，不静默改 workflow/架构/schema。
4. **默认 workflow 与门禁节点**：三种模式保留 `default` id；framework 的 `default` 必须包含 `arch-check`、`decision-gate`、`review-gate` 三个 builtin 节点，否则 `project check` 报 `MODE-003`。
5. **framework 架构预设**：framework 必须生成/维护 `truss.project/architecture.json` v1（`schemaVersion`、`mode`、`layers`/`sourceRoots`、`importRules`、`sensitivePaths`、`decisionPaths`、`guards`）；`arch-check` 执行 `ARCH-001`/`ARCH-002`，并接入 `project check` 与 framework default workflow。schema 采用严格 JSON、未知字段拒绝，后续只做向后兼容扩展。
6. **决策记录门禁（新增，强制）**：framework 的未评审改动只要触及 `decisionPaths`、导致里程碑变为已完成、或改变 `developmentMode`，必须存在与当前 round 或本次改动关联的、状态为 `accepted` 的 `.devnote/` 记录，否则 `decision-gate` 以 `DEC-001`/`DEC-002` 失败。详见 §4.7。
7. **大改 CR 门禁（新增，强制）**：framework 的未评审改动只要触及 `sensitivePaths`、触发大改阈值（默认 >10 个文件或 >500 行变更）、完成里程碑、或改变 `developmentMode`，必须已有一轮状态为 `accepted`、验收通过且无未修 P0–P2 的独立 CR round，否则 `review-gate` 以 `REV-001`/`REV-002` 失败。详见 §4.8。
8. **门禁不可静默关闭**：framework 模式不提供 `guards.*.enabled=false`；`architecture.json` 只能调整路径、排除项、阈值和基线引用；由于 `architecture.json` 同时在 `sensitivePaths`/`decisionPaths` 中，任何调参本身也会触发决策和 CR 门禁。移除 default workflow 的必需节点由 `MODE-003` 阻止。
9. **基线**：门禁默认以最近一轮已接受 CR 的 `headCommit` 为基线；没有已接受 CR 时用 git 根提交；可在 `guards.review.baselineRef` 显式指定提交/标签。两者都存在时，取**较新（后代）**的那个作为基线，这样新 CR 验收后基线能够前移而不会死锁在旧 `baselineRef`。基线需要 git 历史；framework 项目需在 git 仓库中运行门禁（见 §4.8）。
10. **依赖与顺序**：先做 `v2-23`（模式声明/脚手架）→ `v2-24`（架构规则）→ `v2-25`（决策与 CR 门禁）→ `v2-26`（schema/插件规范/脚手架）→ `v2-27`（embedded/governance 与收口、dogfooding）。`0100` 的嵌入运行时、`truss project export` 及对应 `embed-smoke`/`export-check` 在其能力可用后再接入，不作为 v2-23～v2-25 的前置条件。

## 一、模式声明：`developmentMode`

### 1.1 数据与校验

`truss.project/project.json` 增加可选字段：

```json
{
  "schemaVersion": "twc/v1",
  "name": "my-app",
  "description": "...",
  "acceptance": ["..."],
  "developmentMode": "framework"
}
```

- 合法值固定为 `framework`、`embedded`、`governance`；比较前做大小写/空白规范化，写入时始终写小写标准值。
- 缺省/空字符串：合法，有效模式（effective mode）为 `governance`；`project check` 不报错、不自动改文件。
- 非法值：`project check` 报 `MODE-001`（error），路径 `project.json#developmentMode`。
- 新项目（`quickstart` / `new project` / `project init -mode`）一律写出该字段（默认 `governance`），新项目不再依赖缺省推断。
- Go 侧在 `twc/project` 增加常量与 `EffectiveDevelopmentMode()` 辅助方法（不放进 `cmd/truss`），供 CLI、检查器、工作台/快照后续复用。
- 旧项目不需要迁移；兼容性说明写明：旧版 exe 严格解析 `project.json`，读到 `developmentMode` 会报 `P-000 unknown field`，升级 exe 后再使用新字段。

### 1.2 CLI 行为

| 命令 | 对 `developmentMode` | AGENTS / 预设 | 说明 |
|---|---|---|---|
| `truss quickstart [--mode <mode>] [目录]` | 写入；省略默认 `governance` | 生成 `base + overlay` 托管块 | 新项目完整骨架；`--mode framework` 为显式选择 |
| `truss new project [--mode <mode>] ...` | 同上 | 同上 | 与 `quickstart` 共用 `runNewProjectMode` |
| `truss project init [-mode <mode>] ...` | 传了 `-mode` 才写入；否则保持模板内容 | 传了 `-mode` 时确保根 `AGENTS.md` 托管块（块外内容保留，不存在则创建） | 不传 `-mode` 保持既有行为，仅写 `truss.project/` |
| `truss project mode <framework\|embedded\|governance> [目录]` | 修改已有 `project.json` | 更新托管块；framework 缺 `architecture.json` 时在 v2-24+ 给出明确指引/生成预设 | 只接受合法模式；拒绝损坏/多个托管块；打印“需同步的 workflow/架构/devnote/CR”提示；不自动改其他文件 |

- 非法模式参数：退出码 `2`，打印可用值；写入失败/项目缺失：退出码 `1`。
- `--agents <file>` 与 `--mode` 可同时使用：自定义 AGENTS 原样复制，**不**追加托管块；`developmentMode` 仍按 `--mode` 写入。这保持旧脚本行为，并在帮助文本中说明。
- `truss project mode` 是模式迁移入口；迁移前必须在当前 round 写 accepted devnote（说明旧模式→新模式、影响范围、迁移计划），并按 §4.8 走 CR。CLI 不替代这些记录，只负责机械写文件；门禁负责验收。
- `truss project init -mode` 的模板优先级：外部模板/内置模板自带的 `project.json` 先渲染，再写/覆盖 `developmentMode`；写入后照常调用 `CheckProjectDir`。

### 1.3 预设一致性规则

- `MODE-001`：`developmentMode` 非法。
- `MODE-002`：framework 模式下 `architecture.json` 缺失、`architecture.json#mode` 与当前模式不一致，或框架必需字段（`truss.project/architecture.json` 必须在 `sensitivePaths`/`decisionPaths` 中）被移除。
- `MODE-003`：framework 模式 default workflow 缺少必需 builtin 节点 `arch-check`/`decision-gate`/`review-gate` 中的任一项。
- 以上由 `project check` 报出；规则解释通过 `docs/twc-schemas.md` 规则表与 `truss explain MODE-00x` 提供。

## 二、三种模式的具体实现方式

| 维度 | framework（Truss 主体开发） | embedded（功能性嵌入开发） | governance（辅助性开发） |
|---|---|---|---|
| 主体 | Truss 宿主/框架 | 宿主应用 | 现有项目 |
| Truss 是否进入生产运行时 | 是，产品核心 | 是，内嵌运行时 | 否，仅在开发/治理期 |
| 功能放哪 | 插件是功能交付单元 | 插件是运行时扩展点，随宿主分发 | 插件只作为开发/检查工具，不进生产 |
| 典型目录 | `truss.project/`、`plugins/`/`truss-plugins/`、少量核心壳 | 宿主工程 + 嵌入适配层 + 内置插件包 | 原项目 + `truss.project/` |
| 默认约束强度 | 强预设，开箱即用 | 只保嵌入边界 | 只保治理框架，其余开发者自定义 |
| 决策记录/大改 CR | **强制门禁**（`DEC-*`/`REV-*`） | 公共流程可用；默认不强制，可在 architecture.json 显式开启 guards | 公共流程可用；默认不强制，可显式开启 |
| 交付物 | 整个 Truss 应用包（`truss project export`） | 宿主应用 + 固定版本内嵌 Truss runtime + 插件包 | 原项目产物；Truss 配置只在开发/CI |
| 默认检查 | 架构、插件契约、schema、文档、决策、CR、测试、导出 | 公开边界、版本 pin、dataDir/生命周期、embed smoke | round/hook/workflow/CR + 开发者定义的架构规则 |
| 切换条件 | 产品核心就是 Truss 应用 | 产品核心是宿主，Truss 只是运行时 | 插件进入生产或 Truss 变成主体时迁到前两种 |

### 1. framework 模式

- Truss 是产品主体，插件承载业务功能；
- 核心壳层保持薄，不塞业务；
- 插件只依赖公开 SDK/契约，不 import 宿主内部实现，插件之间不直接 import；
- 默认 workflow 包含架构检查、决策记录检查、大改 CR 检查、测试、文档同步；插件契约/schema/导出检查按切片逐步启用；
- 通过 `truss project export` 导出整个项目（运行包 / 项目定义包），导出接口是稳定公共契约（导出能力落地后再接入 `export-check`）；
- 适合普通用户把项目交给 agent 自动开发，强约束由 Truss 模板和检查承担，用户只做目标确认、授权和验收。

### 2. embedded 模式

- 宿主应用是主项目，Truss 作为内嵌运行时依赖；
- 宿主只通过公开 API/CLI/HTTP/MCP/SDK 使用 Truss，不依赖 Truss 内部实现；
- 需要记录并校验 Truss 版本 pin、运行时变体、dataDir 归属、端口分配、启停生命周期；建议在 v2-27 用 `truss.project/embed.json` 承载（字段见 §五；最终 schema 在实现前定稿）；
- 宿主代码改动与 Truss 内嵌内容改动分开评审；
- 默认检查只覆盖嵌入安全边界和 lifecycle smoke；宿主内部架构、注释、schema 由开发者自己决定；
- 不 fork Truss 内部，不把宿主密钥/用户数据打进插件包；
- `embed-smoke` 依赖 `0100` 的实现；在 `0100` 落地前，v2-27 只交付可静态验证的边界与配置检查，不伪造运行期验收。

### 3. governance 模式

- 原项目保留自己的技术栈、构建和运行时；
- Truss 只提供 hook、round、workflow、CR、devnote、文档同步和开发者配置的架构检查；
- 生产代码不依赖 Truss SDK、不调用 Truss 宿主、不把 Truss 运行时作为部署前提；
- 插件只用于开发/CI 检查，不随生产发布；
- 默认不启用 framework 的插件 schema、文件拆分、注释细则；开发者可通过 `architecture.json` 自行定义规则；
- 如果某个插件或能力进入生产，应把模式迁移到 framework 或 embedded，而不是继续挂在 governance 下；
- governance 可显式在 `architecture.json` 中开启 `guards` 和门禁节点（opt-in），但默认不强制；工作台作为本地开发辅助工具允许使用，不作为生产运行时依赖（见 §十）。

## 三、`AGENTS.md` 拆分与生成

### 1. 源模板与嵌入路径

实际仓库使用内嵌资产，不新建运行期读取的外部模板目录：

```text
cmd/truss/assets/agents/base.md          # 公共流程（TWC、round、run、记录、文档、敏感操作）
cmd/truss/assets/agents/framework.md     # framework 强约束（含决策记录与 CR 门禁）
cmd/truss/assets/agents/embedded.md      # embedded 边界
cmd/truss/assets/agents/governance.md    # governance 边界
```

- 由 `cmd/truss` 用 `//go:embed` 读取并通过 `internal/services/projecttemplates` 的纯函数合成；模板内容不写入 `internal/services`，保持现有“CLI 提供资产、服务做组合与校验”的分工。
- 现有 `cmd/truss/assets/AGENTS.md.tmpl` 拆分为 `base.md` 的公共内容 + 模式 overlay；模板中的 `{{name}}` 仍替换为项目名。
- 组合结果写入一份项目根 `AGENTS.md`；已有项目的块外内容保持不变。

### 2. 托管块格式

```markdown
<!-- truss:agents:begin -->
... base + 当前 mode overlay（生成的完整内容，不含第二层标记）...
<!-- truss:agents:end -->
```

合并/更新规则：

1. 没有 `AGENTS.md`：直接写入托管块（新项目默认如此）。
2. 有 `AGENTS.md` 但没有标记：把托管块追加到文件末尾，**不覆盖**原内容；保留空行分隔。
3. 有且仅有一对标记：替换两标记之间内容；标记外原文逐字节保留。
4. 只有开始/结束标记、重复块、结束在开始之前：返回错误并拒绝写入；不猜测、不强行修复。
5. 新项目生成的 AGENTS 也带标记，便于后续 `truss project mode` 切换；旧 `--agents` 自定义文件例外（不写标记）。
6. 替换内容做换行规范化（写入 LF），但保留块外内容原样（除平台换行差异外不做格式化）。

实现建议：在 `internal/services/projecttemplates` 增加 `ComposeAgents(base, overlay, name string) string` 与 `UpsertAgentsBlock(existing, managed string) ([]byte, error)`，配套纯函数测试；`cmd/truss` 只负责读取资产与写文件。

### 3. 各模板内容边界

**`base.md`（公共）**

- 开工前读 `ROADMAP.md`、项目架构说明、对应 workflow；
- 使用 `truss twc context` / `round start` / `truss run` / `round finish`；
- 不绕过检查、不伪造通过结果；
- 改动同步文档、devnote/CR；敏感路径先确认；
- 失败时读失败节点输出，不重复手工重放已编排步骤；
- 插件 UI/数据目录/可选工具的公共提示（保留当前模板中与模式无关的内容）。

**`framework.md`（详细、强引导）**

- 先读 `architecture.json` 和分层规则，明确代码应放核心壳、插件还是 SDK；
- 业务功能优先做成插件，核心不堆业务；
- 插件只依赖公开 SDK/契约，不 import 宿主内部实现，插件间走 `sdk.Call`；
- 所有插件工具/接口必须有清晰 schema、description、错误语义和契约测试；
- 导出/拆分/注释遵循 framework 检查；交付前跑整项目导出验证（导出能力可用后）；
- **决策记录**：准备改动 `decisionPaths`、完成里程碑、切换模式时，先写 `.devnote/`（背景/备选方案/决策/后果），把 `roundId` 指向当前 write round，状态写 `accepted`，跑 `index-build`；再实现并运行 default workflow。不能等门禁失败后才补；不能把决定只留在聊天里；
- **大规模更新后的 CR**：触及敏感路径、累计改动超过阈值（默认 >10 个文件或 >500 行）、完成里程碑或切换模式时，在提交评审基线后发起独立 CR；评审者不能是实现者本人；写入 `.codereview/<round>/round.json` + `README.md`/`RESULT.md`，P0–P2 必须修复并通过人工验收；使用 cr-ledger 的项目还需 `render`/`check`；在 accepted CR 覆盖这次改动前，不宣称完成、不发布、不移动版本；
- 机械问题按 `ARCH-xxx`/`SCHEMA-xxx`/`DEC-xxx`/`REV-xxx` 错误提示修，**不改规则或删除门禁节点绕过**；
- 遇到门禁提示时按错误里的“修复步骤”执行；不确定是否属于大改时，按大改处理或先问用户。

**`embedded.md`（简短）**

- 宿主是主体，Truss 是内嵌运行时；
- 只通过公开 API/CLI/HTTP/MCP/SDK 使用 Truss，**不能 import Truss `internal/`**，不依赖 dataDir 私有文件格式；
- 修改 Truss 版本 pin、适配层、宿主启动入口、dataDir 策略前先确认；
- 宿主内部规范和 Truss 内嵌内容分开；跑 embed smoke/版本 pin 检查；
- 不 fork Truss 内部实现；不把宿主密钥/用户数据打进插件包。

**`governance.md`（简短）**

- 沿用原项目已有的代码规范和架构；
- Truss 只在开发/治理期存在，不把 Truss 运行时或 SDK 引入生产；
- 按开发者配置的 `architecture.json`/workflow 执行 round、hook、检查和 CR；
- 没有配置的领域由开发者自行决定，不主动套用 framework 的插件/schema/注释细则；
- 若功能需要进入生产运行时，提醒切换开发模式并记录决策；
- 启用 `guards` 时遵循 framework 的决策/CR 门禁说明（opt-in）。

### 4. 已有项目的处理

- 不覆盖已有 `AGENTS.md`；只插入/更新带标记的托管块（规则见上）；
- 切换模式时只替换托管块中的 overlay，保留项目原有约定；块外自定义内容不丢；
- `truss project mode` 更新 `project.json` 和托管块；若发现缺 `architecture.json`、default workflow 缺门禁节点或 mode 不一致，打印明确后续动作，不静默补齐所有文件；
- Truss 仓库自己的 `AGENTS.md` 在 v2-27 迁移为 framework 托管块样例（dogfooding），迁移前保留当前文件。

## 四、framework 模式的自动开发约束

framework 的约束要同时落在三个地方：**模板默认值、可执行检查、可操作错误提示**，不能只靠注释或提示词。

### 4.1 `architecture.json` v1 规格

位置：`truss.project/architecture.json`；framework 模式必需，其他模式可选（用于自定义规则/opt-in guards）。严格 JSON，未知字段拒绝。v1 字段固定如下（后续只做向后兼容扩展）：

```json
{
  "schemaVersion": "twc/v1",
  "mode": "framework",
  "sourceRoots": ["cmd/**", "internal/**", "twc/**", "sdk/**", "plugins/**"],
  "layers": [
    {"id": "core", "paths": ["cmd/**", "internal/**", "twc/**"]},
    {"id": "sdk", "paths": ["sdk/**"]},
    {"id": "plugins", "paths": ["plugins/**"]}
  ],
  "importRules": [
    {
      "from": ["plugins/**", "sdk/**"],
      "forbid": ["github.com/TimeOoout/truss/internal/**"],
      "message": "插件/SDK 只能依赖公开契约，不能 import Truss internal"
    }
  ],
  "sensitivePaths": [
    "truss.project/architecture.json",
    "truss.project/project.json",
    "truss.project/workflows/**",
    "cmd/**",
    "internal/**",
    "sdk/**",
    "twc/**"
  ],
  "decisionPaths": [
    "truss.project/architecture.json",
    "truss.project/workflows/**",
    "sdk/**",
    "internal/contract/**",
    "twc/**"
  ],
  "guards": {
    "review": {
      "baselineRef": "",
      "maxFiles": 10,
      "maxChangedLines": 500,
      "excludePaths": [".codereview/**", ".devnote/**", "docs/**", "ROADMAP.md", "README.md", "dist/**", ".truss/**"],
      "requireOnMilestone": true
    },
    "decision": {
      "requireOnMilestone": true
    }
  }
}
```

字段语义：

| 字段 | 必需 | 语义 |
|---|---|---|
| `schemaVersion` | 是 | 固定 `twc/v1`；不支持其它值 |
| `mode` | framework 必需 | 必须等于 `project.json#developmentMode`；不一致报 `MODE-002` |
| `sourceRoots` | 否 | 项目源码根的通配列表；声明后 `ARCH-002` 检查其中文件是否落入某个 layer |
| `layers` | framework 推荐 | `{id, paths[]}`；同一文件不能命中多个 layer；layer id 不能重复 |
| `importRules` | framework 推荐 | `{from[], forbid[], message}`；命中 `from` 的 Go 文件 import 路径匹配任一 `forbid` 前缀/通配则报 `ARCH-001` |
| `sensitivePaths` | framework 必需 | 命中则 `review-gate` 触发；必须包含 `truss.project/architecture.json` |
| `decisionPaths` | framework 必需 | 命中则 `decision-gate` 触发；必须包含 `truss.project/architecture.json` |
| `guards.review` | framework 必需 | `baselineRef`（空=自动）、`maxFiles`、`maxChangedLines`（正整数）、`excludePaths`、`requireOnMilestone`（默认 true） |
| `guards.decision` | framework 必需 | `requireOnMilestone`（默认 true）、`requireAccepted` 固定为 true（不提供关闭项） |
| `governance` | 否 | 可选 `{ "forbidTrussRuntime": true }`，供 governance 模式 `GOV-002` 检查使用；v1 允许该可选对象 |

- 路径语义：相对于项目根的 `/` 分隔 glob；`*` 匹配单段内任意字符（不跨 `/`），`**` 匹配任意深度（0 个或多个路径段），`?` 匹配单字符；Windows `\` 先归一化为 `/`；空路径段（`//`、结尾 `/`）与 `.` 段在匹配前清理。`arch-check`/`project check` 与 `decision-gate`/`review-gate` 使用同一语义（processgate 复用 `twc/project.ValidateArchPattern`/`MatchGlob`）。非法/空模式报 `ARCH-000`。
- 默认值：若 `guards.review.maxFiles`/`maxChangedLines` 省略则分别按 10/500；`baselineRef` 为空时使用 §4.8 的自动基线；`excludePaths` 省略时用上表示例的默认集。修改 `maxFiles`/`maxChangedLines`/`baselineRef`/`excludePaths`/`sensitivePaths`/`decisionPaths` 都是改 `architecture.json` 本身，因此必然触发决策记录和 CR 门禁（防止通过调参静默放水）。
- `MODE-002` 额外要求：framework 的 `sensitivePaths` 与 `decisionPaths` 都必须包含 `truss.project/architecture.json`；缺少 `guards` 或 `maxFiles`/`maxChangedLines` 非正整数直接失败。
- v1 的静态 import 检查覆盖 Go；Python/JS/wasm 的 import 边界按语言适配在 v2-26 补齐。在补齐前，这些语言不伪装成“已扫描全部 import”，其路径归属/schema 规则照常执行。
- 变更 `architecture.json` 本身必须先有 devnote（决策记录）并在大改/敏感触发时通过 CR；它是 framework 的敏感核心路径。

### 4.2 架构检查 `arch-check`（`ARCH-*`）

- 共享检查服务（建议 `internal/services/archcheck`）同时供 `arch-check` builtin 和 `project check` 调用；`cmd/truss` 只做参数与输出，不实现规则；接入方式与现有 `internal/services/devbuiltins`/`recordsbuiltins` 一致。
- `ARCH-000`（error）：`architecture.json` 缺失（framework 下由 `MODE-002` 报）、读取/解析失败、字段非法（含未知字段、非法 glob、layer 重复、阈值非法）。
- `ARCH-001`（error）：非测试 Go 文件（跳过 `_test.go`，与仓库分层检查口径一致）的 import 命中任一条 `importRules` 的 `forbid`；报错含文件、import、命中规则、修复建议。插件之间直接 import 宿主内部/跨插件实现也由规则表达；需要默认禁止跨插件 import 时，在 framework 预设的 `importRules` 中提供对应条目。
- `ARCH-002`（error）：`layers` 重叠，或 `sourceRoots` 声明的文件不在任何 layer；报错给出文件、所属 layer（若重叠）和应放层。
- `project check` 负责 `MODE-001/002/003` 与 `ARCH-000/001/002`；framework default workflow 的 `arch-check` 输出同样结果并作为门禁节点保留；`truss explain ARCH-001/ARCH-002` 可查规则。
- Truss 仓库自身在 v2-24 提供一份真实的 `architecture.json` 作为 dogfooding 样例，并逐步把现有 `repocheck` 中的边界规则平移/对应到其中；`repocheck` 已有的分层测试不删除，两者互相校验。

### 4.3 代码可维护性

- **文件拆分触发线（`SIZE-001`，warning）**：单文件超过 800 行或 25KB 时提示拆文件或在 devnote/CR 说明理由；不硬性禁止长文件，避免误伤。
- **测试要求**：插件必须有契约测试/最小测试；新增 tool 至少覆盖成功、参数错误、权限/能力失败路径；`truss plugin new`（v2-26）生成的骨架自带测试。
- **禁止死代码/占位入口进入默认模板**；生成代码必须能通过 `gofmt`、`go vet`、现有测试和 `project check`。
- **framework 默认 workflow 必含**：`project-check`、`arch-check`、`decision-gate`、`review-gate`、测试、`records-validate`、`index-check`；`test`/`vet`/`doc-sync`/语言特定节点由模板按项目类型生成。
- **减少重复实现**：公共逻辑优先抽到 SDK/共享服务，不复制粘贴到多个插件；检查可用轻量规则或 review 发现，不追求复杂静态分析。

### 4.4 注释与文档

framework 只要求“契约性、不会过期的注释”，不要求每行都写注释：

- 导出的 Go 符号、插件入口、公开函数必须有 doc comment；缺失时 `DOC-001`（warning）提示；
- 每个插件 tool 必须有 `description`；每个 schema 字段必须有 `description`；缺失或结构非法时报 `SCHEMA-001`（error）；
- 必须说明错误语义、权限/能力要求、输入约束、幂等性和副作用；
- 不写“目前/暂时/以后会改”“当前最新版本是……”这类会过期的注释，写不变量、契约和边界；
- 注释与 manifest 描述可作为生成文档/tool schema 的来源，避免代码与文档两份漂移；
- `doc-check`/`schema-check` 不强制 100% 注释率；只检查公开契约和可机读描述。
- 现有第一方插件补齐 schema/描述前，v2-26 可先以 warning 输出并附清单，补齐后切为 error；切换时必须在 release note 写明。

### 4.5 不绑定时效性

按“规则、模板和生成物不依赖当前时间或临时版本假设”落实：

- 插件和接口使用 `schemaVersion`、能力声明和语义化版本，不写死某个 Truss 版本字符串（`requiresTruss` 等显式约束除外）；
- 模板和检查不依赖系统日期、当前模型代际或“最新版本”；
- 代码里的时间依赖集中走可注入的 clock/配置，便于测试和长期运行；
- 注释描述长期契约，不写时效性判断；
- 文档允许带日期，但校验逻辑不能依赖“今天几号才成立”；
- 生成器不写死具体日期、临时 token、机器路径或当前环境信息。

### 4.6 插件与接口 schema 规范

framework 模式默认强制以下规范（`SCHEMA-*`/`DOC-*`）：

1. **输入 schema**
   - 每个插件 tool 使用明确的 JSON Schema 子集：`type`、`properties`、`required`、字段 `description`、类型约束；
   - 能限制 `additionalProperties: false` 就限制；
   - 参数名语义清晰，不暴露实现细节；
   - 不接受的类型/范围在 schema 和运行时同时校验。
2. **输出与错误**
   - 统一输出/错误结构（例如 `{ok, data, error}` 或稳定错误码）；工具描述说明成功返回、失败返回和幂等性；`outputSchema` 的强制程度见 §十（建议先 warning，待补齐后收紧）。
   - 避免让调用方靠猜字段名。
3. **配置 schema**
   - 插件配置复用声明类型、`required`、`default` 规则；
   - 项目覆盖值按声明类型校验，不把字符串 `"8080"` 当 number；
   - 密钥字段不得出现在默认值或导出包中。
4. **版本与兼容**
   - 工具名和字段名稳定；新增字段优先，不随意删除/改名；
   - 破坏性变更先标记 deprecated，再在明确版本移除；
   - 插件 manifest/接口变更附带 golden/契约测试和文档更新。
5. **自动检查与脚手架**
   - `SCHEMA-001`（error）：tool 缺 `description`、`inputSchema`/`outputSchema` 缺顶层 `type`/`properties` 结构、声明了 `properties` 但字段缺 `description`（或字段 type/required 非法）；`SCHEMA-002`（error）：项目级 config 覆盖值类型与插件声明不符（`plugin-check` 对照项目内扫描到的 `plugin.json#config` 声明检查；运行时 `pluginconfig.Resolve` 继续校验合并结果与 required）；
   - `truss plugin new`（v2-26，建议先支持 Go/Python 至少一种可运行骨架，再扩 wasm）生成合规 manifest、schema、注释和测试骨架；
   - `truss build` / `plugin install` / `project check` 校验 schema 合法性和描述完整性；
   - 错误给稳定规则 ID（`SCHEMA-001`/`SCHEMA-002`/`DOC-001`），可 `truss explain`；
   - 机械问题自动提示/补全，语义决策由人或主 agent 确认。

### 4.7 决策记录门禁：`decision-gate`（`DEC-*`，新增）

**目的**：让 framework 项目中的架构/契约/协议等重大决定必须留下 `.devnote/` 决策记录；不再依赖“agent 记得写”。

**检查位置**：framework default workflow 的 `decision-gate` builtin（建议放在 `records-validate`/`index-check` 之后，确保记录与索引已校验；具体顺序见 §4.9）。可单独在测试/工具中调用同一服务。

**触发条件**（任一满足；只看“未评审改动”，定义见 §4.8 的基线算法）：

1. 未评审改动触及 `decisionPaths` 中的任一文件（glob 匹配；包含新增/修改/重命名；未跟踪文件也计算）；
2. `ROADMAP.md` 里程碑表中，有里程碑状态从非“已完成”变为“已完成”，或未评审窗口内新增且当前已为“已完成”的里程碑；
3. `project.json#developmentMode` 相对于基线发生变化（包括从缺失/governance 切到 framework，或从 framework 切走）。

不触发时直接通过（返回 `triggers: []`），不要求 active round；触发时才进入下面的记录检查。

**记录要求**：

- 读取 `.devnote/*.md`（`records.LoadDevnotes`），只接受 `status == "accepted"` 且 meta/四节合法的记录；
- 候选记录至少满足下列关联之一：
  - 当前存在 active write round，且 devnote 的 `roundId` 等于该 round ID；
  - 该 devnote 文件本身出现在未评审改动列表中（新增或修改）；
- 若触发原因包含“里程碑变为已完成”，每个本次变为已完成的 milestone 都必须被至少一条候选 devnote 的 `milestones` 引用；
- 若触发原因包含模式改变，候选 devnote 必须是本次未评审窗口内的记录（文件出现在未评审改动，或 roundId 匹配当前 round）；门禁检查记录存在，语义是否充分由 CR/人审判断；
- `.devnote` 文件在 review 大改阈值统计中被排除，但决策门禁自己的候选检测仍使用完整未评审改动列表。

**规则与失败语义**：

- `DEC-001`（error）：触发条件成立，但没有任何 accepted 候选 devnote（或没有 active round 且没有随本次改动提交的 devnote）。错误信息列出：触发原因（前 10 个文件/里程碑/模式变化）、当前 round ID、基线提交、缺失条件。
- `DEC-002`（error）：存在候选 devnote，但状态不是 `accepted`、meta/四节不合法、`roundId` 未关联当前 round 且文件也不在未评审改动中，或未覆盖本次完成的 milestone。错误信息给出具体 devnote 文件与缺项。
- 错误必须包含修复路径：按 `.devnote/_TEMPLATE.md` 新建/更新记录 → 设置 `status: "accepted"` 与 `roundId` → 填 `milestones`（若适用）→ 运行 `truss run -workflow devnote .` 或 `index-build` 更新索引 → 重跑 default workflow。
- 失败退出非零；builtin 返回结构化 JSON（`triggered`, `baseline`, `triggers`, `candidateDevnotes`）并让节点失败。

**不把门禁做成 LLM 判断**：门禁只检查“是否有 accepted 记录、是否关联、是否覆盖”。记录质量由 CR review 与人工验收判断。

### 4.8 大规模更新后的独立 CR 门禁：`review-gate`（`REV-*`，新增）

**目的**：framework 项目在敏感改动/大规模更新/里程碑完成/模式切换后，必须经过独立 CR 轮次、修复 P0–P2、完成验收；未完成前 default workflow 不通过。

**基线算法**（`decision-gate` 与 `review-gate` 共用）：

1. 解析 `architecture.json`；framework 下缺失由 `MODE-002` 报错，门禁本身也报 `REV-002`。
2. 计算两个候选基线：`guards.review.baselineRef`（非空时解析该 commit/tag/ref）与 `.codereview/*/round.json` 中状态为 `accepted` 的最新一轮（按 `roundId`/date 排序）的 `headCommit`。其中 CR 记录的 `headCommit` 必须是 7–40 位十六进制固定提交哈希（短 SHA 可接受），禁止 `HEAD`/分支名/tag/`HEAD~0` 等会移动的符号引用；`decision-gate` 与 `review-gate` 都先用 `validateAcceptedCR` 校验该记录（验收字段、reviewer/verifier、提交祖先关系、P0–P2 fixed），无效时 `REV-002`（不静默使用或回退）。任一候选无法解析、不存在或不是 `HEAD` 的祖先，立即报 `REV-002`。
3. 若两个候选都存在：取**较新（后代）**的那个（若二者不可比，报 `REV-002`）；只有 `baselineRef` 时用 `baselineRef`；只有 accepted CR 时用其 `headCommit`。这样 `baselineRef` 可以作为初始基线（忽略启用前历史），而新 CR 验收后基线仍能前移到新 `headCommit`。
4. 若没有任何候选：基线为 git 根提交（`git rev-list --max-parents=0 HEAD`）；多个根提交/无提交/非 git 仓库报 `REV-002` 并提示初始化 git、提交基线或设置 `baselineRef`。
5. 计算“未评审改动” = `<baseline>..工作树`：`git diff --numstat/--name-status <baseline>`（包含已暂存/未暂存改动）+ 未跟踪且未被忽略的文件；重命名同时计旧/新路径；行数按增删合计。排除 `guards.review.excludePaths` 后再进行大改阈值统计；敏感路径/决策路径/里程碑/模式检测可用完整列表（`.devnote`、`.codereview` 等记录路径按配置排除）。
6. 当前 `HEAD` 必须存在且基线是祖先；工作树脏不报错（未提交改动算未评审）；若 `HEAD` 不存在（空仓库）报 `REV-002`。

**触发条件**（任一满足，前提是未评审改动非空）：

1. 改动文件触及 `sensitivePaths`（glob；包含新增/修改/重命名/未跟踪）；
2. 排除 `excludePaths` 后，变更文件数 > `guards.review.maxFiles`（默认 **10**）或增删行数 > `guards.review.maxChangedLines`（默认 **500**）；测试文件计入，文档/记录/生成物按默认排除；
3. `ROADMAP.md` 中本次有里程碑变为“已完成”（`requireOnMilestone` 默认 true）；
4. `project.json#developmentMode` 相对基线发生变化；
5. 发布/打版本前的显式要求：framework 项目在发布前必须使 default workflow（含 `review-gate`）通过；是否在 release workflow 中自动跑 default 作为 v2-27 收口项，不替代本条协议。

**“已接受 CR”要求**：

- 取最新一轮 accepted CR 的实际记录（`.codereview/<round>/round.json`，复用现有 `truss.cr-round/v1`），而不是只看最近用户声明的“已评审”文本；
- `status == "accepted"`，`acceptance` 非空且 `outcome == "accepted"`，`acceptance.date`/`evidence` 非空；`reviewer`、`verifier` 非空；`baseCommit`/`headCommit` 是 7–40 位十六进制固定提交哈希（不接受 `HEAD`/分支/tag/rev 表达式），能在 git 中解析且 `baseCommit` 是 `headCommit` 祖先；`headCommit` 是当前 `HEAD` 祖先（否则 `REV-002`）；
- findings 中 `P0`/`P1`/`P2` 必须全部 `status == "fixed"`；存在未修 P0–P2 时 `REV-002`（或由 `cr-ledger-check` 报错；generic framework 的 `review-gate` 自身也要检查，不能假定装了 cr-ledger 插件）；
- 使用 `.codereview/ledger.json` 的项目还需 `cr-ledger-check` 通过（Truss 仓库 default workflow 已有该节点）；ledger 的 `render`/`check` 与 CR round 的 `acceptance` 保持一致；
- 独立 review 的“评审者不是实现者本人”是协议要求，确定性门禁无法验证身份；由 reviewer/verifier 字段、人工验收和 CR 审计约束。

**通过与失败语义**：

- 触发后，如果未评审改动尚未被某轮 accepted CR 覆盖，报 `REV-001`（error）：列出基线、当前 HEAD、改动文件数/行数、触发原因（敏感路径/超阈值/里程碑/模式变化）、最近 accepted CR 及其 headCommit，并提示“按 `cr` 流程做独立评审、修复 P0–P2、完成验收、更新 ledger（如有）、提交后重跑 default workflow”。
- 走完 CR 并把 accepted CR 的 `headCommit` 提交后，未评审范围从新的 `headCommit` 重新计算；若剩余变更仅为排除的文档/记录或低于阈值且不触敏感路径/里程碑/模式，则门禁通过。其余改动继续累计，直到再次触发。
- `REV-002`（error）：基线/round 记录/git 历史无效（无 git、headCommit 不存在或不是祖先、acceptance 缺失、P0–P2 未修等）。
- 门禁不自动发起 CR、不调用 LLM、不修改代码；它只负责阻断与给出可操作错误。独立 review 仍由独立会话/人工按 `AGENTS.md` 与 `cr` 流程执行。
- 大改阈值的默认值（10 文件/500 行）是工程经验值，可由 `architecture.json` 调整；调整会改动 `architecture.json` 本身从而触发两道门禁，不能静默放水。若用户认为阈值太松/太严，在 v2-25 验收前可直接提出调整。

**与既有 CR 流程的关系**：

- 不新增 CR 格式；沿用 `.codereview/<round>/round.json`、`README.md`、`RESULT.md`、`acceptance` 和 `cr` workflow；
- `cr`/`cr-fix` builtin 仍检查最新轮次记录存在；`cr-ledger` 仍负责台账/政策/render/check；`review-gate` 新增的是“**范围触发 + 基线覆盖 + 记录有效 + 阻断**”这四个动作；
- Truss 仓库的 default workflow 保留 `cr-ledger-check`、`cr`、`cr-fix` 并新增 `decision-gate`/`review-gate`；通用 framework 模板不强制安装 cr-ledger 插件，但默认包含 `decision-gate`/`review-gate` 与 `records-validate`/`index-check`。

### 4.9 门禁顺序、关系与绕过边界

推荐 framework default workflow 顺序（Truss 仓库版；通用模板按项目能力裁剪，但 `project-check`、`arch-check`、`decision-gate`、`records-validate`、`index-check`、`review-gate` 为必需）：

```text
check/project-check → arch-check → test → vet → cross-build → doc-sync
  → records-validate → index-check → decision-gate → cr-ledger-check
  → review-gate → cr → cr-fix → consolidate
```

- 两个门禁共用基线计算；`decision-gate` 关注“做过决策记录”，`review-gate` 关注“大改已经独立评审并验收”。典型流程：
  1. agent 判断是否触发决策条件；若是，先写 `.devnote/`（`roundId`=当前 round，`status: accepted`），运行 `index-build`；
  2. 实现改动，提交/形成评审基线；
  3. 若触发 CR 条件，另起独立 review 会话按 `cr` 流程写 `round.json`、`README.md`、`RESULT.md`，修复 P0–P2，完成 `acceptance`，必要时更新 ledger；
  4. 重跑 `truss run -workflow default .`；`review-gate` 以最新 accepted CR 的 `headCommit` 为新基线；剩余改动低于阈值/仅记录文档后通过；
  5. 关闭 write round；发布前再次确认 default workflow 通过。
- `MODE-003` 在 `project check` 中检查 framework default workflow 是否包含 `arch-check`/`decision-gate`/`review-gate` 三个 builtin 节点；删除/改名/替换都会失败。`architecture.json` 不提供关闭门禁的开关；`sensitivePaths`/`decisionPaths` 必须保留 `architecture.json` 自身。
- **诚实边界**：
  - 门禁依赖项目使用 Truss workflow 执行；如果用户手动编辑 default workflow 删除节点，`project check` 在 framework 下会报 `MODE-003`；如果同时把 `developmentMode` 改成 governance，静态门禁不再被要求——这属于绕过项目治理协议的违规行为，只能由 CR/审计/人工发现，不能宣称纯本地静态检查可完全防住。
  - 门禁验证的是记录与范围，不能证明 reviewer 的独立性、审查质量或 finding 完整性；需要人工验收与 CR 文化配合。
  - framework 的两个门禁依赖 git；非 git 项目运行门禁会得到 `REV-002` 与初始化/提交/`baselineRef` 指引；`quickstart` 不自动执行 `git init`/commit（避免替用户产生提交身份与历史），由 agent/用户建立基线提交；文档必须写明。
- **为什么不在 `cmd/truss` 里新增一堆逻辑**：与 `0112`/`0114` 一致，规则与 git 范围计算放 `internal/services/*`（建议 `processgate`），`cmd/truss` 只做参数、显示和文件写入；便于单测、复用和后续 MCP/HTTP 暴露。

### 4.10 错误提示与解释（agent 可执行）

错误统一结构：`<severity> <ruleId> <path>: <message>；修复：<steps>`。示例：

```text
error DEC-001 .devnote: 本次未评审改动触发决策记录条件（sdk/**, truss.project/architecture.json），但当前 round 20270102T100000-abcd1234 没有 accepted 的 devnote 记录；修复：新增 .devnote/0118-*.md（status=accepted，roundId=当前 round，填入 milestones，若完成里程碑），运行 index-build 后重跑 truss run -workflow default .
error REV-001 .codereview: 未评审改动 36 个文件 / 1280 行（> 10 文件 / > 500 行），最近 accepted CR 2026-12-31（head 43afcb4）未覆盖当前改动；修复：提交评审基线，另起独立 review 写 .codereview/<round>/round.json 等，修完 P0–P2 并完成 acceptance 后重跑 default workflow。
```

- 每个新规则 ID 必须有对应文档行与 `truss explain <ID>` 测试；错误输出不能只给“验证失败”而无修复步骤。
- framework overlay 的 AGENTS 必须包含这两类错误的处理流程；CR 结果、devnote 验证与命令示例同步到 `docs/development-modes.md`、`docs/twc-schemas.md`、`docs/cli.md`、`docs/quickstart.md`、`docs/project-templates.md`（按切片）。

## 五、embedded / governance 的轻量边界

### embedded 的默认检查（v2-27 静态部分）

只强制以下嵌入安全边界：

- `EMBED-001`（error）：宿主 Go 代码 import Truss `internal/`（或复制/绕过公开接口的内部实现；静态检查先覆盖 Go import）；宿主只能通过公开 CLI/HTTP/MCP/SDK 使用 Truss；
- `EMBED-002`（error）：版本 pin、运行时变体、dataDir 归属、端口、启停生命周期配置缺失或非法（最小字段建议：`schemaVersion`、`trussVersion`、`runtimeVariant` 默认 `cli-only`（`full` 显式开启）、`dataDir` 归属/路径、`port`（0=自动）、`lifecycle`；文件 `truss.project/embed.json` 在 v2-27 实现前定稿；v1 不默认带工作台）；
- `EMBED-003`（error）：embed smoke 失败/生命周期 smoke 失败——**依赖 0100 的嵌入运行时，0100 落地前不启用**；在此之前 v2-27 只交付 `EMBED-001/002` 与可运行的外部进程边界 smoke（如果已有可执行的便携 exe 方案）；
- 宿主内部架构、注释、schema、文件大小由开发者自行决定；开发者可在 `architecture.json` 自行添加规则（opt-in），Truss 不默认启用 framework 模板规则；
- 不把宿主密钥/用户数据打进插件包。

### governance 的默认检查

只提供：

- round/hook/workflow/CR/devnote/文档同步；
- 开发者自己配置的 `architecture.json` 规则（`GOV-001`：命中自定义 forbid import/path 规则）；
- 生产代码不引入 Truss 运行时依赖的边界提示（如配置了 `GOV-002` 或对应 `forbid` 规则则强制检查）；
- 不默认要求插件 schema、导出结构、framework 的注释和文件拆分规则；开发者要更严格约束时，可以通过 `architecture.json` 显式开启（包括 `guards` 决策/CR 门禁与相应 workflow 节点）。

### “宿主不能 import Truss `internal/`”是什么意思

- Go 的 `internal/` 是编译器强制的私有目录：Truss 仓库里的 `github.com/TimeOoout/truss/internal/...` 只允许 Truss 模块自身（及同父目录树）引用；独立宿主模块写 `import "github.com/TimeOoout/truss/internal/host"` 会直接编译失败；
- 即使宿主通过 vendor、复制源码、`replace` 或把代码放进 Truss 仓库绕过编译限制，也不允许，因为这会把宿主绑死在无兼容承诺的内部实现上；
- 宿主应使用公开边界：运行 `truss` 可执行文件、HTTP API、MCP、Go `sdk`、Python SDK/公开 manifest 格式；不要直接读写 `dataDir` 内部文件布局；
- 非 Go 宿主等价规则是：不调用未公开内部接口、不依赖内部文件格式、不把 Truss 内部实现复制进产品；
- 如果未来需要进程内嵌入，Truss 应新增公开稳定包（如 `embed`/`runtime`）作为契约，而不是开放 `internal/`。

## 六、规则与检查标识

规则编号格式固定 `^[A-Z]+-[0-9]{3}$`（`truss explain` 已使用该格式）；新增规则全部登记到 `docs/twc-schemas.md` 规则表并在文档中有修复说明；`truss explain <ID>` 应能查到每条。

| 前缀/规则 | 范围 | 级别 | 检查位置 |
|---|---|---|---|
| `MODE-001` | `developmentMode` 非法值 | error | project check |
| `MODE-002` | framework 的 `architecture.json` 缺失、mode 不一致、必需敏感/决策路径或 guards 被移除 | error | project check / arch-check |
| `MODE-003` | framework default workflow 缺 `arch-check`/`decision-gate`/`review-gate` 节点 | error | project check |
| `ARCH-000` | `architecture.json` 解析/字段/glob 非法 | error | project check / arch-check |
| `ARCH-001` | 命中 `importRules` 的禁止 import | error | arch-check / project check |
| `ARCH-002` | layer 重叠或 `sourceRoots` 文件无归属 layer | error | arch-check / project check |
| `SCHEMA-001` | `plugin-check`：tool 缺 description、inputSchema/outputSchema 顶层结构或字段 description/type/required 非法 | error | `plugin-check` builtin（v2-26） |
| `SCHEMA-002` | `plugin-check`：项目级 config 覆盖值类型与插件声明不符 | error | `plugin-check` builtin（v2-26） |
| `DOC-001` | 公开符号/接口缺 doc comment | warning | v2-26 |
| `SIZE-001` | 单文件超过 800 行或 25KB | warning | v2-26 |
| `DEC-001` | 触发决策条件但没有当前 round/本次改动关联的 accepted devnote | error | `decision-gate` |
| `DEC-002` | 候选 devnote 未 accepted、关联/覆盖缺失或非法 | error | `decision-gate` |
| `REV-001` | 未评审改动触发大改/敏感路径/里程碑/模式条件，缺少覆盖它的 accepted CR | error | `review-gate` |
| `REV-002` | git 基线/CR round/acceptance/P0–P2 记录无效 | error | `review-gate` |
| `EMBED-001` | 宿主 import Truss `internal` 或内部实现 | error | v2-27 |
| `EMBED-002` | 版本 pin/运行时变体/dataDir/端口/生命周期配置缺失或非法 | error | v2-27 |
| `EMBED-003` | embed smoke/生命周期 smoke 失败 | error | 依赖 0100，后续启用 |
| `GOV-001` | 命中 governance 自定义架构规则 | error | v2-27 |
| `GOV-002` | 配置禁止时生产代码引入 Truss 运行时/SDK | error | v2-27 |

- 插件契约/导出检查（`plugin-contract`、`export-check`）的规则 ID 在 `truss project export` 设计落地时分配并登记，不改变既有前缀语义；不预先假装已有实现。
- 规则表更新后，`truss explain <ID>` 测试必须覆盖 `MODE-001`、`ARCH-001`、`DEC-001`、`REV-001` 等新增 ID；旧规则号不重排、不复用。

## 七、实现切片与里程碑

新增里程碑 `v2-23`～`v2-27`，按依赖顺序推进；`v2-20`～`v2-22` 保留延后。每个切片独立可验收，版本号按 ROADMAP §0.2 在收口时决定。

### v2-23 开发模式声明与脚手架（切片 0）

范围：

- `twc/project/project.go`：`DevelopmentMode` 字段、常量、`EffectiveDevelopmentMode()`、`MODE-001` 校验；保持严格 JSON 对旧字段的兼容；补旧项目缺省、合法/非法值、未知字段边界测试。
- `internal/services/projecttemplates`：`ComposeAgents`、`UpsertAgentsBlock` 纯函数与测试；`DefaultProjectBytes(name, mode)`（或等价选项）生成带 `developmentMode` 的 `project.json`；`NewProjectFiles` 接受 mode/agents 资产。
- `cmd/truss/assets/agents/{base,framework,embedded,governance}.md` + `//go:embed`；`newproject.go` 增加 `--mode`；`project_init.go` 增加 `-mode`；新增 `project mode` 子命令（`cmd/truss/project.go`/新文件）。
- 文档：`docs/twc-schemas.md`（字段/`MODE-001`）、`docs/quickstart.md`、`docs/cli.md`、`docs/project-templates.md`、`README.md` 最小同步；新增 `docs/development-modes.md` 框架页（与 §四 对齐，后续切片更新）。
- 测试：模板/托管块保真、模式参数、已有项目不覆盖块外内容、`--agents` 向后兼容、`truss explain MODE-001`；default workflow 全绿。

退出标准：旧项目无不兼容报错；新项目可选三种模式并生成正确 AGENTS；非法模式有明确错误；`truss project mode` 幂等且能保留自定义内容；本切片不启用 framework 强检查。

### v2-24 framework 架构规则（切片 1）

范围：

- `architecture.json` v1 数据模型、严格解析/校验（建议 `twc/project` 或独立 `internal/contract/architecture`，不把领域逻辑放 CLI）；
- 共享检查服务（建议 `internal/services/archcheck`）：`ARCH-000/001/002`、Go import 扫描、layer 归属；接 `project check` 与 `arch-check` builtin（宿主 builtins 注册，方式同 `devbuiltins`/`recordsbuiltins`）；
- `MODE-002/003` 静态一致性校验；framework preset 生成 `architecture.json` 与 default workflow 骨架（含 `arch-check`）；`truss explain ARCH-*`；
- Truss 仓库增加 `architecture.json` 并在 default workflow 加 `arch-check`；保留 `repocheck` 原分层测试；
- 测试：`ARCH-001` 禁止 import、`ARCH-002` layer 重叠/覆盖、`MODE-002/003`、glob/Windows 路径、`truss explain`。

退出标准：framework quickstart 生成可校验架构预设；`project check`/`arch-check` 能阻止插件 import 宿主内部；`MODE-003` 能阻止删除 `arch-check` 节点；default workflow 在本仓库通过。

### v2-25 framework 决策记录与大改 CR 门禁（切片 2，新增重点）

范围：

- 新服务（建议 `internal/services/processgate`）：git 基线/未评审改动计算、milestone/mode 变化检测、devnote 候选校验、CR round/acceptance/P0–P2 校验；`decision-gate`、`review-gate` builtin 注册；
- 规则 `DEC-001/002`、`REV-001/002`；严格错误 JSON + 可操作错误文本；`truss explain`；
- framework default workflow 必需节点更新为 `arch-check`+`decision-gate`+`review-gate`；Truss 仓库 default workflow 加入两个 gate（保留现有 cr-ledger/cr/cr-fix 节点）；`MODE-003` 更新；
- framework overlay 的 AGENTS 写清决策/CR 流程；cr/devnote workflow 在 framework quickstart 中默认提供或明确生成；
- 文档：`docs/development-modes.md`（完整流程/阈值/基线/边界）、`docs/twc-schemas.md`（DEC/REV 规则）、`docs/cli.md`/`docs/quickstart.md` 命令与 git 前置；
- 测试（使用临时 git 仓库夹具）：小改动不触发；敏感路径触发 DEC/REV；超过 10 文件或 500 行触发 REV；完成里程碑触发；mode 切换触发；无 active round/缺 devnote → DEC-001；draft/devnote 不覆盖 milestone → DEC-002；无 CR/旧 CR 未覆盖 → REV-001；accepted 但 P0–P2 未修/无 acceptance/headCommit 非祖先 → REV-002；accepted CR 覆盖后通过；文档排除后不触发；无 git/空仓库有明确失败；`baselineRef` 生效；删除 gate 节点由 MODE-003 报错；`truss explain DEC-001/REV-001`；
- 退出标准：本仓库 default workflow 集成两门禁且行为可复现；framework 模板带门禁；文档给出从失败到 CR 验收的完整命令闭环。

### v2-26 framework 插件规范与脚手架（切片 3）

范围：

- `SCHEMA-001/002`、`DOC-001`、`SIZE-001` 检查；tools/config schema 描述完整性；Go 公开符号注释扫描（按语言能力标注覆盖范围）；
- `truss plugin new` 最小脚手架（先覆盖至少一种可运行插件形态，优先 Go/Python；wasm 模板后续）；生成 manifest/schema/注释/测试骨架；
- framework default workflow 接入 schema/doc/测试/插件契约检查（按可用性）；
- 补齐 Truss 第一方插件 schema/描述，或先 warning 清单、再切 error；`plugin-contract`/`export-check` 在 `truss project export` 落地后接入（不阻塞本切片其余内容）；
- 文档/测试/explain。退出标准：新插件脚手架直接通过 framework 检查；现有插件合规；错误可操作。

### v2-27 embedded / governance 专属检查与收口（切片 4）

范围：

- `EMBED-001/002`（及 `embed.json` v1 定稿）、`GOV-001/002`；embedded/governance 默认不启用 framework 强约束；governance 可 opt-in guards；
- 模式切换检查：`truss project mode` 提示 + `DEC/REV` 对 mode 变化触发；迁移记录要求写入 `docs/development-modes.md`；
- Truss 仓库 dogfooding：`developmentMode: "framework"`、`AGENTS.md` 迁移到托管块、architecture/default workflow 门禁全接入；按本记录走一次独立 CR（若 `REV-001` 要求）并完成验收；`truss run -workflow default .` 通过；
- 更新 `docs/architecture.md`、`docs/quickstart.md`、`docs/cli.md`、`docs/twc-schemas.md`、`docs/development-modes.md`、README/模板说明；补旧项目兼容、模式切换、自定义规则覆盖测试；全量 gofmt/vet/test/默认 workflow/覆盖率基线/跨平台构建；
- `embed-smoke`/`EMBED-003` 与 `export-check` 在 0100/导出能力完成后另开后续里程碑（可追加 v2-28+），不在本切片伪造完成。

### 依赖图

```text
v2-23（模式声明/AGENTS/CLI）
  ├─→ v2-24（architecture + arch-check）
  │     ├─→ v2-25（decision-gate + review-gate）──→ v2-27（embedded/governance + dogfooding）
  │     └─→ v2-26（schema/doc/plugin new）
  └─→ 0100 后续（export/embed runtime）──→ export-check / EMBED-003
```

## 八、验收标准

### framework

- 新项目 `quickstart --mode framework` 生成合规 `project.json`、`architecture.json`、`AGENTS.md`、示例插件和默认 workflow（示例插件按切片能力落地）；
- 插件 import 宿主内部/跨插件直接 import/核心塞业务时 `arch-check` 失败并给出明确修复建议；
- 插件 tool 缺 schema/description/字段描述时 `SCHEMA-xxx` 失败；公开符号缺注释时 `DOC-xxx` 提示；生成物不依赖当前日期或临时版本号；
- 默认 workflow 能跑通并执行插件契约；导出包可被重新导入/校验（导出能力可用后）；
- **决策记录**：触及 `decisionPaths`、完成里程碑或切换模式时，没有当前 round/改动关联的 accepted devnote，default workflow 以 `DEC-001/002` 失败；补 devnote + index-build 后通过；
- **大改 CR**：未评审改动触及 `sensitivePaths`、超过默认 10 文件/500 行、完成里程碑或切换模式时，没有覆盖它的 accepted CR，default workflow 以 `REV-001/002` 失败；完成独立 CR（P0–P2 修复 + acceptance）后通过；
- 删除 framework default workflow 的门禁节点会由 `MODE-003` 失败；调整 `architecture.json` 阈值本身会触发决策/CR 门禁；
- `truss explain` 能查到 `MODE-*`/`ARCH-*`/`SCHEMA-*`/`DOC-*`/`DEC-*`/`REV-*` 规则；错误包含修复步骤。

### embedded

- 宿主 import Truss `internal/...` 或依赖内部文件格式时检查失败；
- 版本 pin、dataDir、生命周期、embed smoke 可验证（运行期部分依赖 0100）；
- 不强制 framework 的插件/注释/schema 风格规则；宿主内部架构可由开发者在 `architecture.json` 自定义。

### governance

- 缺省旧项目不被强制启用 framework 规则；
- round/hook/workflow/CR/devnote/文档同步可正常使用；
- 生产代码引入 Truss 运行时依赖时，如开发者配置了该检查则失败；
- 不强制插件 schema/注释/导出规范；显式启用 `guards` 时遵循 DEC/REV 流程；
- 模式迁移有 devnote + CR 记录且检查一致。

### 通用

- 每个切片对应测试与文档同步；`gofmt`、`go vet ./...`、`go test ./...`、`GOOS=linux go build ./...`、default workflow、README/CR 生成物检查通过；
- 门禁仅依赖本地确定性逻辑（git + 仓库记录），可在 CI 与本地复现；不调用 LLM、不依赖网络。

## 九、与现有工作的关系

- `0100`（便携嵌入形态、项目插件分发与 Truss 开发包）：embedded 的运行时变体、版本 pin、分发边界与 §五一致；`truss project export`、`embed-smoke` 以 `0100` 落地为前提；
- `0087`（记录契约与标准 Workflow 顺序）：继续使用 `.devnote/`、`.codereview/<round>/round.json`、`acceptance`；`DEC/REV` 不新造记录格式，只做门禁；
- `0088`（workflow inputs 与 RoundJournal）：各模式继续使用现有 round/run 协议，不另起一套；
- `0111`–`0114`（cmd/truss 边界、DSH 路由单一事实源、可维护性基线）：`arch-check`/`processgate` 接入 `internal/services/*` 与 repocheck 体系，不把领域逻辑塞回 `cmd/truss`；
- `0117`（工作台体验升级）：工作台可展示/触发模式字段与门禁状态属后续 UI 增强，不在本批前列；`developmentMode` 字段加入后需保持快照/文档同步；
- `0087` 与 `.codereview/` 既有历史轮次无需追溯改写；新门禁只约束启用 framework（或显式 opt-in guards）后的未评审改动；
- 现有 `docs/architecture.md`、`AGENTS.md`、`.devnote/` 编号体系：Truss 自身在 v2-27 完成 dogfooding 与文档收口。

## 十、已定与待确认决策

### 已定（本次定稿）

1. **新项目默认模式**：v2-23 起默认写 `governance` 并允许 `--mode` 选择；等 framework 的 arch-check/schema/门禁齐备后再评估是否把默认改为 `framework`（需单独决策记录）。
2. **workflow 命名**：三种模式统一用 `default`，内容由预设生成，必需节点由 `MODE-003` 检查。
3. **AGENTS 维护**：`base + overlay`，`truss project mode` 更新托管块；新文件带标记，已有项目保留块外内容；`--agents` 保持原样复制。
4. **architecture.json v1**：字段与语义见 §4.1；严格 JSON、只做向后兼容扩展；`MODE-002` 要求 framework 的 `architecture.json` 自身留在 `sensitivePaths`/`decisionPaths`。
5. **决策与大改 CR 门禁**：framework 强制，默认阈值 10 文件/500 行，基线默认“最近 accepted CR 的 headCommit 与可选 baselineRef 取较新者，否则根提交”；不允许通过 `enabled` 开关静默关闭；调参本身触发门禁。
6. **模式切换**：必须在当前 round 写 accepted devnote 并完成独立 CR（触发 `DEC-*`/`REV-*`）；`truss project mode` 只做文件机械更新并提示。
7. **git 前置**：framework 的门禁依赖 git 历史；`quickstart` 不自动 `git init`/commit；错误提示初始化和提交基线；如确需无 git 运行，只能用 `baselineRef`/显式流程并在 CR 中说明（默认仍报 `REV-002`）。
8. **embedded 运行时变体**：v2-27 的 `embed.json` 建议默认 `cli-only`（不默认带工作台），`full` 显式开启；最终定稿在 v2-27 前。

### 待确认/后续（实现前定，不影响 v2-23 开工）

1. **`outputSchema` 强制程度**：建议 v2-26 先要求 `inputSchema`、tool/字段 description，并把 `outputSchema` 设为 warning，待第一方插件补齐后再收紧为 error；如要求一开始就强制，需要同步补全现有插件 schema。
2. **embedded 运行期（`EMBED-003`/`embed-smoke`）**：依赖 `0100` 的具体落地；在 `0100` 前只交静态边界与配置检查，后续里程碑再启用运行期验收。
3. **governance 工作台**：允许作为本地开发辅助工具，不作为生产运行时依赖；如用户要完全禁用工作台，可增加显式配置（默认不需要）。
4. **大改阈值的默认值**：10 文件/500 行是初始值；v2-25 用真实仓库演练后可回调，但调整需同时更新 `architecture.json`、devnote、CR 和本文档。
5. **framework 默认模式切换时机**：待 v2-24/v2-25/v2-26 验收后，再决定是否把 `quickstart` 默认从 `governance` 改为 `framework`，并评估是否需要新的版本段/默认模板迁移说明。

## 后果

- **正面**：三种模式各自得到与自身边界匹配的约束；framework 可以把“可维护、可验证、**决策留痕、大改必评**”落实到默认模板和可执行门禁；embedded/governance 不被强加 framework 风格；公共流程只有一份底座，减少重复维护。
- **成本与风险**：需要维护公共底座与模式 overlay 的组合生成/更新逻辑；framework 的架构、schema、注释检查以及 git 基线门禁若过严可能误伤，需要稳定规则 ID、可解释错误和可调阈值；模式切换、旧项目缺省、门禁绕过、非 git 项目需要测试与文档覆盖；`DEC/REV` 只校验记录，不证明 review 质量，必须保留人工验收。
- **落地顺序**：先完成模式声明与模板（v2-23），再做架构规则（v2-24）、决策与大改 CR 门禁（v2-25），随后 schema/插件脚手架（v2-26）与模式专属检查/收口（v2-27）；`0100` 的导出/嵌入运行时能力不阻塞前四个切片。
- **对普通用户的行为变化**：新项目从 v2-23 起会写出 `developmentMode: "governance"` 并生成托管 AGENTS 块；旧项目仍可运行；选择 framework 后，agent 会先要求 devnote 决策记录并可能要求独立 CR，这是有意的质量门槛，不是故障。

## 验收基线（实施阶段回填）

- 文档与规则：`truss explain` 覆盖 `MODE-001`、`MODE-002`、`MODE-003`、`ARCH-001`、`ARCH-002`、`DEC-001`、`DEC-002`、`REV-001`、`REV-002`；`docs/development-modes.md` 与规则表同步。
- 代码：`gofmt` 无输出、`go vet ./...`、`go test ./...`、`GOOS=linux go build ./...`、default workflow、`records-validate`/`index-check`/`cr-ledger check` 通过；每个切片独立跑 `truss run -workflow default .`。
- dogfooding：Truss 仓库自身 `developmentMode: "framework"`、`architecture.json`、托管 AGENTS、default workflow 三门禁节点通过；Truss 相关改动按 `DEC/REV` 留下记录与 CR 验收（按 v2-27 验收时的仓库历史基线执行）。

## 实施与验证记录

- 2027-01-02 定稿：0116 由 draft 转为 accepted；补充 `architecture.json` v1、`DEC-*`/`REV-*` 门禁、git 基线算法、规则表、v2-23～v2-27 切片与验收标准；本次只修改设计与路线记录，不实现运行时代码。验证：`truss run -workflow default .` run `20270102-100258-bcf9` 通过（11 节点全 ok）；`.devnote/README.md` 与 ROADMAP 决策索引由 `index-build` 重建；round `20270102T095830-2eb019b4`。
- 2027-01-02 实施 v2-23～v2-27（子任务 task-24～28 + lead 集成）：
  - v2-23：`ProjectSpec.DevelopmentMode`/`EffectiveDevelopmentMode`/`MODE-001`；`cmd/truss/assets/agents/{base,framework,embedded,governance}.md`；`projecttemplates` 纯函数组合/托管块/预设；`quickstart|new project|project init --mode` 与 `truss project mode`；`AGENTS.md` 迁移为托管块。
  - v2-24：`twc/project/architecture.go`（v1 严格解析、glob、`MODE-002/003`、`ARCH-000/001/002`）与 `internal/services/archcheck`（arch-check builtin）；`project.CheckProjectDir` 集成。
  - v2-25：`internal/services/processgate`（git 基线/未评审改动、`decision-gate`/`review-gate`、`DEC-001/002`、`REV-001/002`）；Truss repo `architecture.json`（`baselineRef: v2.7.12-alpha`）、`developmentMode: framework`、default workflow 接入 `arch-check`/`plugin-check`/`decision-gate`/`review-gate`。
  - v2-26：`internal/services/plugincheck`（SCHEMA-001/002、DOC-001、SIZE-001）与 `truss plugin new`（生成 plugin.json/plugin.py/test_plugin.py/README.md 四个文件）；当前第一方 manifest 通过 SCHEMA 检查；仓库全量扫描产生 200+ 条 DOC/SIZE warning（非阻塞，待后续按需收敛）。
  - v2-27：`internal/services/modecheck`（`mode-boundary`：EMBED-001/002、GOV-001/002）；embedded 的 quickstart/new project/project init 生成 `embed.json` 预设与含 `mode-boundary` 的 default workflow；`truss project mode embedded` 缺 `embed.json` 时写预设、只提示缺 `mode-boundary` 节点；governance 初始实现保持最小 default workflow（`mode-boundary` 可显式加入用于自定义规则），CR-399 修复后新 governance 项目/`project init -mode governance` 默认带 `mode-boundary`，`project mode governance` 对旧项目只提示补齐；`EMBED-003`/embed-smoke 仍按设计依赖 0100 未启用。
  - 实现口径记录：`ARCH-001` 与 `GOV-001` 跳过 `_test.go`（与 repocheck 口径一致）；`SCHEMA-001` 管 tool description、input/output schema 顶层结构与字段描述/type/required，`SCHEMA-002` 管项目级 config 覆盖值类型（`plugin new` 已生成 `test_plugin.py` 测试骨架）；`review-gate` 即使未触发也校验最新 accepted CR 记录有效性（避免缺验收/未修 P0–P2 被静默放过）；`decision-gate` 同样校验最新 accepted CR 记录，避免无效 CR 前移基线。`outputSchema` 目前与 `inputSchema` 同口径按 error 检查（第一方插件均已带 `outputSchema`；§十待确认项按更严格口径落地）。
  - 验证：`truss run -workflow default .` run `20270102-104030-77b6`：check/arch-check/plugin-check/test/vet/cross-build/doc-sync/records-validate/index-check/decision-gate/cr-ledger-check 全 ok；`review-gate` 按预期 `REV-001` 等待独立 CR 验收（77 个未评审文件/66 个计阈值文件，基线 `v2.7.12-alpha`）；CR 完成后重跑 default workflow 收口。
- 2027-01-02 独立 CR（round `2027-01-02`，CR-397～CR-406）修复：
  - CR-397（P1）：accepted CR 的 `baseCommit`/`headCommit` 只接受 7–40 位 hex 固定提交哈希（`resolveFixedCommit`），拒绝 `HEAD`/分支/tag/`HEAD~0` 等符号引用；并要求 git 解析结果以输入 hex 为前缀，拒绝同名的 7–40 位 hex 分支/tag（二次验收加固）；`decision-gate`/`review-gate` 共用 `validateLatestAcceptedCR`，无效记录报 `REV-002` 且不前移基线（同时修复 CR-401）。
  - CR-398（P2）：`processgate` 的 glob 复用 `twc/project.ValidateArchPattern`/`MatchGlob`，支持 `?`、`**` 零段并清理 `//`/`.`/尾 `/`，与 `arch-check` 和文档一致。
  - CR-399（P2）：新增 `GovernanceDefaultWorkflowJSON`（`project-check` → `mode-boundary`），governance 新项目/`project init -mode` 自动带该节点，`project mode governance` 缺节点只提示不重写；配置 `governance.forbidTrussRuntime` 后 GOV-002 在 default workflow 真实执行。
  - CR-400（P2）：`truss plugin new` 写入前拒绝目标目录/祖先/目标文件为符号链接或 junction，预检全部生成文件后经 `safeWriteNewFile` 写入；`-force` 仅覆盖 4 个生成文件。
  - CR-402/403/404（P3）：新增且当前已完成的里程碑计入 milestone 触发；补齐 19 个规则的 `explain` 表驱动测试、CR-397/398/399/400 回归测试与 `test_plugin.py` 测试骨架（5 用例）；`DOC-001` 接受组注释/共享注释，`SIZE-001` 跳过 `site`、`*.min.*`、`*.bundle.*` 与生成标记文件（仓库 warning 229→174，0 error）。
  - CR-405/406（P3）：更新本次改动文件 `// truss:` 头；`docs/architecture.md` 依赖表同步；Truss `architecture.json` 将 `go.mod`/`go.sum` 纳入 `sensitivePaths`，将 gate/builtin 实现、`projecttemplates`、`runhost_adapter`、`project_mode` 纳入 `decisionPaths`，并在 docs/AGENTS 说明跨插件 import 的检查口径；宿主工具调用预算从 2 分钟调整为与 workflow 节点超时对齐的 10 分钟（冷缓存 `go test ./...` 超过旧上限）。
- 2027-01-02 独立验收（round `2027-01-02`，verifier `cr-verify-0116`）：首轮与二次验收均通过，CR-397～CR-406 全部 fixed；评审基线 `f6e81ff`（tag `v2.7.12-alpha`），实现基线 `ff66288`，修复提交 `b2fad2e`（由 `7f6fd8c` amend 补 hex 同名分支前缀校验）；二次验收 default workflow run `20270102-115727-136a` 15/15 节点全部通过（基线 `b2fad2e`，`review-gate`/`decision-gate` 未触发），`cr_ledger.py check` 为 rounds=22、findings=398、policy_blockers=0；验收记录见 `.codereview/2027-01-02/01-acceptance-1.md`、`02-acceptance-2.md`。版本保持 `v2.7.12-alpha`，tag 未移动。
- 2027-01-02 后续 CR（round `2027-01-02-02`，verifier `cr-verify-0116`）：修复 Pages 站点校验失败（`2027-01-02` CR README 补 `评审版本：v2.7.12-alpha`，`check_site.py` 的 review version 可解析）与 Windows CI M30 `roundselfcheck` 300s 超时（`repo_workflow_selfcheck.py` 的 default workflow 外层 subprocess timeout 300s→1200s，节点预算仍为 test 600s/cross-build 900s）；修复提交 `b447365`；独立验收 default workflow run `20270102-130007-fec9` 15/15 通过，`cr_ledger.py check` 为 rounds=23、findings=398、policy_blockers=0；P3 建议（外层预算可再提高/环境变量化、与节点预算关系写入注释）记录在 `.codereview/2027-01-02-02/RESULT.md`，不阻塞。
