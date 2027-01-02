# 0116 三种开发范式与 framework 模式 agent 自动开发约束

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0116",
  "title": "三种开发范式与 framework 模式 agent 自动开发约束",
  "date": "2027-01-02",
  "status": "draft",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 归档说明（2027-01-02）：原稿为本地草稿编号 0001；正式归档入 Truss 仓库 `.devnote/` 时按仓库当时最大编号重编为 0116，并同步 `.devnote/README.md` 与 `ROADMAP.md` 索引。正文语义未改，状态保留 `draft`。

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

本 devnote 定义三种模式的边界、`AGENTS.md` 拆分方式、framework 模式的自动开发约束、embedded/governance 的轻量边界，以及建议的实现切片和验收标准。

## 目标与非目标

### 目标

- 用 `developmentMode` 显式声明项目采用的开发范式；
- 新项目通过 `quickstart` / `project init` 选择模式，自动生成对应骨架、检查预设和 `AGENTS.md`；
- framework 模式把“架构分层、代码可维护、注释清晰、不绑定时效性、插件/接口 schema 规范”变成**模板默认值 + 可执行检查 + 可操作报错**，而不是只写在提示词里；
- embedded 模式只强制嵌入安全边界，governance 模式只提供治理框架和开发者自定义规则，不打扰开发者；
- 模式可演进，但切换需要显式决定和记录。

### 非目标

- 不把 framework 的插件规范、文件拆分线、注释要求强加给 embedded/governance；
- 不追求 100% 注释率或硬性函数长度限制；
- 不让 Truss 成为通用 agent 平台、团队云端平台或商业产品；
- 不要求三种模式共用同一份 `AGENTS.md` 正文；
- 不在本阶段改变 Truss 现有的 round/hook/CR 核心协议。

## 备选方案

- **A. 单一通用 `AGENTS.md` / 一套约束**：维护成本最低，但 framework、embedded、governance 对“Truss 是否是生产主体”的要求直接冲突，agent 容易按错模式行事。
- **B. 三套完全独立的模板与约束**：各模式边界清晰，但 round/workflow/CR/devnote/文档同步等公共流程会在三份副本之间漂移。
- **C. 公共底座 + 模式 overlay，并配套可执行检查（采用）**：三种模式共用公共流程，各自只追加本模式的约束；framework 把约束落到模板默认值、可执行检查和可操作报错；embedded/governance 只保留必要边界。
- **D. 只写提示词、不做检查**：实现最快，但约束不可验证，文档和实际行为仍会漂移，不采用。

## 决策

采用 `developmentMode` 三值声明（`framework` / `embedded` / `governance`），以“公共底座 + 模式 overlay”生成或维护一份项目 `AGENTS.md`。framework 使用强预设（模板默认值 + 可执行检查 + 可操作错误提示），embedded 只保留嵌入安全边界，governance 保留开发者原有架构与工具链；旧项目缺少字段时按 governance 兼容，模式切换必须留痕。下文各节给出模式定义、`AGENTS.md` 拆分、framework 约束、规则标识与实现切片的完整设计。

## 一、模式声明：`developmentMode`

`truss.project/project.json` 增加字段：

```json
{
  "developmentMode": "framework"
}
```

取值固定为：

- `framework`：Truss 主体开发；
- `embedded`：功能性嵌入开发；
- `governance`：辅助性开发。

规则：

1. 新项目由 `truss quickstart --mode <mode>` 或 `truss project init -mode <mode>` 写入；
2. 旧项目缺少该字段时按 `governance` 处理，不突然启用 framework 强约束；
3. Truss 仓库自身设置为 `framework`，作为 dogfooding 参考；
4. `truss project check` 校验字段存在性、取值合法性和模式预设一致性；
5. 模式只是预设，具体规则可在 `architecture.json` 中覆盖或扩展，但不能静默绕过安全边界；
6. 模式迁移必须通过 devnote/CR 记录，并同步 `project.json`、`architecture.json`、`AGENTS.md`、workflow 和文档。

## 二、三种模式的具体实现方式

| 维度 | framework（Truss 主体开发） | embedded（功能性嵌入开发） | governance（辅助性开发） |
|---|---|---|---|
| 主体 | Truss 宿主/框架 | 宿主应用 | 现有项目 |
| Truss 是否进入生产运行时 | 是，产品核心 | 是，内嵌运行时 | 否，仅在开发/治理期 |
| 功能放哪 | 插件是功能交付单元 | 插件是运行时扩展点，随宿主分发 | 插件只作为开发/检查工具，不进生产 |
| 典型目录 | `truss.project/`、`plugins/`、少量核心壳 | 宿主工程 + 嵌入适配层 + 内置插件包 | 原项目 + `truss.project/` |
| 默认约束强度 | 强预设，开箱即用 | 只保嵌入边界 | 只保治理框架，其余开发者自定义 |
| 交付物 | 整个 Truss 应用包（`truss project export`） | 宿主应用 + 固定版本内嵌 Truss runtime + 插件包 | 原项目产物；Truss 配置只在开发/CI |
| 默认检查 | 架构、插件契约、schema、测试、文档、导出 | 公开边界、版本 pin、dataDir/生命周期、embed smoke | round/hook/workflow/CR + 开发者定义的架构规则 |
| 切换条件 | 产品核心就是 Truss 应用 | 产品核心是宿主，Truss 只是运行时 | 插件进入生产或 Truss 变成主体时迁到前两种 |

### 1. framework 模式

- Truss 是产品主体，插件承载业务功能；
- 核心壳层保持薄，不塞业务；
- 插件只依赖公开 SDK/契约，不 import 宿主内部实现，插件之间不直接互相 import；
- 默认 workflow 包含架构检查、插件契约、schema 检查、测试、文档同步、导出验证；
- 通过 `truss project export` 导出整个项目（运行包 / 项目定义包），导出接口是稳定公共契约；
- 适合普通用户把项目交给 agent 自动开发，强约束由 Truss 模板和检查承担，用户只做目标确认、授权和验收。

### 2. embedded 模式

- 宿主应用是主项目，Truss 作为内嵌运行时依赖；
- 宿主只通过公开 API/CLI/HTTP/MCP/SDK 使用 Truss，不依赖 Truss 内部实现；
- 需要记录并校验 Truss 版本 pin、运行时变体、dataDir 归属、端口分配、启停生命周期；
- 宿主代码改动与 Truss 内嵌内容改动分开评审；
- 默认检查只覆盖嵌入安全边界和 lifecycle smoke；宿主内部架构、注释、schema 由开发者自己决定；
- 不 fork Truss 内部，不把宿主密钥/用户数据打进插件包。

### 3. governance 模式

- 原项目保留自己的技术栈、构建和运行时；
- Truss 只提供 hook、round、workflow、CR、devnote、文档同步和开发者配置的架构检查；
- 生产代码不依赖 Truss SDK、不调用 Truss 宿主、不把 Truss 运行时作为部署前提；
- 插件只用于开发/CI 检查，不随生产发布；
- 默认不启用 framework 的插件 schema、文件拆分、注释细则；开发者可通过 `architecture.json` 自行定义规则；
- 如果某个插件或能力进入生产，应把模式迁移到 framework 或 embedded，而不是继续挂在 governance 下。

## 三、`AGENTS.md` 拆分与生成

### 1. 模板层分开

建议源模板目录：

```text
templates/agents/base.md          # 三种模式共用流程
templates/agents/framework.md     # framework 详细约束
templates/agents/embedded.md      # embedded 简短边界
templates/agents/governance.md    # governance 简短边界
```

项目落地时只生成/维护**一份** `AGENTS.md`：

```text
AGENTS.md = base.md + 当前模式 overlay
```

原因：

- 三种模式给 agent 的指令有直接冲突：framework 要求“功能做成插件、Truss 是核心”，governance 要求“生产代码不要依赖 Truss”，embedded 要求“宿主是主体、Truss 是内嵌运行时”；
- 如果混在一份通用文件里，agent 容易按错模式行事；
- 如果三份完全独立复制，TWC、round、`truss run`、CR、devnote、文档同步这些公共规则又会漂移；
- 因此采用“公共底座 + 模式 overlay”，源模板分开、项目文件合成一份。

### 2. 各模板内容边界

**`base.md`（公共）**

- 开工前读 `ROADMAP.md`、项目架构说明、对应 workflow；
- 使用 `truss twc context` / `round start` / `truss run` / `round finish` 的流程；
- 不绕过检查，不伪造通过结果；
- 改动同步文档、devnote/CR；敏感路径先确认；
- 失败时读失败节点输出，不重复手工重放已编排步骤。

**`framework.md`（详细、强引导）**

- 先读架构分层和 `architecture.json`，明确代码应放核心壳、插件还是 SDK；
- 业务功能优先做成插件，核心不堆业务；
- 插件只依赖公开 SDK/契约，不 import 宿主内部实现，插件间走 `sdk.Call`；
- 所有插件工具/接口必须有清晰 schema、description、错误语义和契约测试；
- 导出/拆分/注释遵循 framework 检查；交付前跑整项目导出验证；
- 机械问题按 `ARCH-xxx`/`SCHEMA-xxx` 错误提示修，不改规则绕过。

**`embedded.md`（简短）**

- 宿主是主体，Truss 是内嵌运行时；
- 只通过公开 API/CLI/HTTP/MCP/SDK 使用 Truss，**不能 import Truss `internal/`**，不依赖 dataDir 私有文件格式；
- 修改 Truss 版本 pin、适配层、宿主启动入口、dataDir 策略前先确认；
- 宿主内部规范和 Truss 内嵌内容分开；跑 embed smoke/版本 pin 检查；
- 不 fork Truss 内部实现。

**`governance.md`（简短）**

- 沿用原项目已有的代码规范和架构；
- Truss 只在开发/治理期存在，不把 Truss 运行时或 SDK 引入生产；
- 按开发者配置的 `architecture.json`/workflow 执行 round、hook、检查和 CR；
- 没有配置的领域由开发者自行决定，不主动套用 framework 的插件/schema/注释细则；
- 若功能需要进入生产运行时，提醒切换开发模式并记录决策。

### 3. 已有项目的处理

- 不要覆盖已有 `AGENTS.md`；
- 只在其中插入/更新带标记的 Truss 托管块：

```markdown
<!-- truss:agents:begin -->
... base + 当前模式 overlay ...
<!-- truss:agents:end -->
```

- 切换模式时只替换托管块中的 overlay，保留项目原有约定；
- Truss 仓库自己的 `AGENTS.md` 作为 framework 模式样例，逐步迁移到同样结构。

## 四、framework 模式的 agent 自动开发约束

framework 的约束要同时落在三个地方：**模板默认值、可执行检查、可操作错误提示**，不能只靠注释或提示词。

### 1. 架构分层

framework 预设一份 `truss.project/architecture.json`，至少约束：

- 核心壳层（入口、装配、少量基础设施）保持薄，业务逻辑放插件；
- 插件只依赖公开 SDK/契约，不 import 宿主内部包；
- 插件之间不直接 import，跨插件调用走 `sdk.Call`；
- 插件 manifest 必须声明工具、能力、依赖；
- 分层依赖方向固定，循环依赖直接失败；
- 敏感路径（`sdk/`、核心契约、`architecture.json`、导出配置、核心入口）改动需要 devnote/CR。

检查方式：

- `arch-check` 规则化检查 import、目录归属、依赖方向和敏感路径；
- 接入 `project check` 和 framework 默认 workflow；
- 规则 ID 稳定，例如 `ARCH-001`、`ARCH-002`；
- 报错必须给出“哪个文件、违反了哪条规则、应改到哪一层”，支持 `truss explain ARCH-xxx`；
- 机械性修复（如模板缺文件、配置缺字段）可提示或自动补，语义性改动交给人确认。

### 2. 代码可维护性

- **文件拆分触发线**：单文件超过约定阈值（建议 800 行或 25KB）时检查给 warning，要求拆文件或在 devnote/CR 说明理由；不硬性禁止长文件，避免误伤；
- **测试要求**：插件必须有契约测试/最小测试；新增 tool 至少覆盖成功、参数错误、权限/能力失败路径；
- **禁止死代码/占位入口进入默认模板**；生成代码必须能通过 `gofmt`、`go vet`、现有测试和 `project check`；
- **默认 workflow 固定执行**：`project-check` → `arch-check` → `test` → `vet` → `doc-sync` → 插件契约 → 导出检查；
- **减少重复实现**：公共逻辑优先抽到 SDK/共享服务，不复制粘贴到多个插件；检查可用轻量规则或 review 发现，不追求复杂静态分析。

### 3. 注释与文档

framework 只要求“契约性、不会过期的注释”，不要求每行都写注释：

- 导出的 Go 符号、插件入口、公开函数必须有 doc comment；
- 每个插件 tool 必须有 `description`；每个 schema 字段必须有 `description`；
- 必须说明错误语义、权限/能力要求、输入约束、幂等性和副作用；
- 不写“目前/暂时/以后会改”“当前最新版本是……”这类会过期的注释，写不变量、契约和边界；
- 注释与 manifest 描述可作为生成文档/tool schema 的来源，避免代码与文档两份漂移；
- 检查方式：`doc-check`/`schema-check` 检查公开符号注释、tool description、schema 字段描述缺失；不强制 100% 注释率。

### 4. 不绑定时效性

按“规则、模板和生成物不依赖当前时间或临时版本假设”落实：

- 插件和接口使用 `schemaVersion`、能力声明和语义化版本，不写死某个 Truss 版本字符串；
- 模板和检查不依赖系统日期、当前模型代际或“最新版本”；
- 代码里的时间依赖集中走可注入的 clock/配置，便于测试和长期运行；
- 注释描述长期契约，不写时效性判断；
- 文档允许带日期，但校验逻辑不能依赖“今天几号才成立”；
- 生成器不写死具体日期、临时 token、机器路径或当前环境信息。

### 5. 插件与接口 schema 规范

framework 模式默认强制以下规范：

1. **输入 schema**
   - 每个插件 tool 使用明确的 JSON Schema 子集：`type`、`properties`、`required`、字段 `description`、类型约束；
   - 能限制 `additionalProperties: false` 就限制；
   - 参数名语义清晰，不暴露实现细节；
   - 不接受的类型/范围在 schema 和运行时同时校验。

2. **输出与错误**
   - 建议统一输出/错误结构，例如 `{ok, data, error}` 或稳定错误码；
   - 工具描述和 schema 必须说明成功返回、失败返回和幂等性；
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
   - `truss plugin new`（或等价脚手架）直接生成合规的 manifest、schema、注释和测试骨架；
   - `truss build` / `plugin install` / `project check` 校验 schema 合法性和描述完整性；
   - 错误给稳定规则 ID（如 `SCHEMA-001`），可 `truss explain`；
   - 机械问题自动提示/补全，语义决策由人或主 agent 确认。

### 6. 减少人工干预

- `truss quickstart --mode framework` 一次生成合规骨架、`architecture.json`、`AGENTS.md`、默认 workflow 和示例插件；
- `truss plugin new` 生成带 schema/description/测试的插件模板；
- `truss run -workflow default .` 自动跑完所有检查，agent 只需按失败输出修复；
- 检查错误包含“改哪里、为什么、参考命令”，不让普通用户理解内部实现；
- 人工只负责：目标确认、敏感路径/高风险操作审批、最终验收。

## 五、embedded / governance 的轻量边界

### embedded 的默认检查

只强制以下嵌入安全边界：

- 宿主代码不能 import Truss `internal/`；不能绕过公开接口直接依赖 Truss 私有数据格式；
- 宿主只通过公开 CLI/HTTP/MCP/SDK 使用 Truss；
- Truss 版本 pin、运行时变体、dataDir、端口、启停生命周期有明确配置和检查；
- 宿主启动/停止/升级 smoke（embed smoke）通过；
- 宿主代码与内嵌 Truss 内容改动分开评审。

宿主内部架构、注释、schema、文件大小由开发者自行决定；开发者可在 `architecture.json` 自行添加规则，但 Truss 不默认启用 framework 模板规则。

### governance 的默认检查

只提供：

- round/hook/workflow/CR/devnote/文档同步；
- 开发者自己配置的 `architecture.json` 规则；
- 生产代码不引入 Truss 运行时依赖的边界提示（如配置了该规则则强制检查）。

不默认要求插件 schema、导出结构、framework 的注释和文件拆分规则。开发者要更严格约束时，可以通过配置自行开启。

### “宿主不能 import Truss `internal/`”是什么意思

- Go 的 `internal/` 是编译器强制的私有目录：Truss 仓库里的 `github.com/TimeOoout/truss/internal/...` 只允许 Truss 模块自身（及同父目录树）引用；独立宿主模块写 `import "github.com/TimeOoout/truss/internal/host"` 会直接编译失败；
- 即使宿主通过 vendor、复制源码、`replace` 或把代码放进 Truss 仓库绕过编译限制，也不允许，因为这会把宿主绑死在无兼容承诺的内部实现上；
- 宿主应使用公开边界：运行 `truss` 可执行文件、HTTP API、MCP、Go `sdk`、Python SDK/公开 manifest 格式；不要直接读写 `dataDir` 内部文件布局；
- 非 Go 宿主等价规则是：不调用未公开内部接口、不依赖内部文件格式、不把 Truss 内部实现复制进产品；
- 如果未来需要进程内嵌入，Truss 应新增公开稳定包（如 `embed`/`runtime`）作为契约，而不是开放 `internal/`。

## 六、规则与检查标识建议

| 前缀 | 范围 | 示例 |
|---|---|---|
| `MODE-xxx` | `developmentMode` 声明、预设一致性、模式切换 | `MODE-001` 缺少/非法 `developmentMode` |
| `ARCH-xxx` | 分层、依赖方向、插件边界、敏感路径 | `ARCH-001` 插件 import 宿主内部包 |
| `SCHEMA-xxx` | 插件 tool schema、配置 schema、描述完整性 | `SCHEMA-001` tool 缺少 description/inputSchema |
| `DOC-xxx` | 公开符号/接口注释、文档同步 | `DOC-001` 导出符号缺少 doc comment |
| `EMBED-xxx` | 嵌入式公开边界、版本 pin、生命周期 | `EMBED-001` 宿主引用 Truss internal |
| `GOV-xxx` | governance 开发者自定义规则 | 由项目 `architecture.json` 定义 |

要求：

- 规则 ID 稳定，不随版本号漂移；
- 规则可按模式预设启用/关闭，但安全边界（如 embedded 禁止 internal import）不可被普通配置静默关闭；
- `truss explain <ID>` 可查看规则含义、修复建议和所属模式。

## 七、实现切片

### 切片 0：模式声明与模板

- `project.json` 增加 `developmentMode`，`project check` 校验；
- `quickstart --mode` / `project init -mode` 支持三种模式；
- 新增 `templates/agents/{base,framework,embedded,governance}.md`；
- 生成/更新项目 `AGENTS.md`（已有项目用托管块，不覆盖）；
- 旧项目缺省按 `governance`；
- 文档补模式说明。

### 切片 1：framework 架构约束

- `truss.project/architecture.json` schema：模式预设、layers、allowed/forbidden imports、sensitivePaths；
- `arch-check` 实现并接入 `project check` 和 framework 默认 workflow；
- `truss explain ARCH-xxx`；
- framework `quickstart` 默认生成 `architecture.json`；
- 敏感路径规则接入 round/CR 提示。

### 切片 2：framework 可维护性与 schema 规范

- `SCHEMA-xxx`/`DOC-xxx` 检查：tool description、inputSchema、字段 description、配置 schema；
- `truss plugin new` 脚手架生成规范 manifest/schema/注释/测试骨架；
- 统一输出/错误结构文档与契约测试示例；
- 文件拆分阈值 warning（800 行/25KB）与报告；
- framework 默认 workflow 接入 schema/doc/plugin-contract 检查。

### 切片 3：模式专属检查

- framework：`plugin-contract`、整项目 `export-check`（导出/导入/校验）；
- embedded：`version-pin`、`embed-smoke`、`bundle-check`、禁止 internal import 检查；
- governance：按开发者 `architecture.json` 执行规则，不默认启用 framework 细则；
- 模式切换检查：切换需 devnote/CR，更新 `AGENTS.md`/workflow/规则。

### 切片 4：收口与 dogfooding

- Truss 仓库本身设为 `framework`，用自身规则检查；
- 更新 `docs/architecture.md`、`README.md`、`docs/quickstart.md`、`docs/agent-hooks.md`、`docs/cli.md`；
- 补模式切换/旧项目兼容/自定义规则覆盖测试；
- 全量 `gofmt`、`go vet`、`go test ./...`、默认 workflow、覆盖率基线和跨平台构建通过。

## 后果

- **正面**：三种模式各自得到与自身边界匹配的约束；framework 可以把“可维护、可验证”落实到默认模板和检查；embedded/governance 不被强加 framework 风格；公共流程只有一份底座，减少重复维护。
- **成本与风险**：需要维护公共底座与模式 overlay 的组合生成/更新逻辑；framework 的架构、schema、注释检查若过严可能误伤，需要稳定规则 ID 和可解释错误；模式切换、旧项目缺省与检查预设一致性需要测试覆盖。
- **落地要求**：先完成模式声明与模板（切片 0），再逐步接入架构/schema/导出等检查；验收标准、与现有工作的关系及待确认问题见后文。

## 八、验收标准

### framework

- 新项目 `quickstart --mode framework` 生成合规 `project.json`、`architecture.json`、`AGENTS.md`、示例插件和默认 workflow；
- 插件 import 宿主内部/跨插件直接 import/核心塞业务时 `arch-check` 失败并给出明确修复建议；
- 插件 tool 缺 schema/description/字段描述时 `SCHEMA-xxx` 失败；
- 公开符号缺注释时 `DOC-xxx` 提示；生成物不依赖当前日期或临时版本号；
- 默认 workflow 能跑通并执行插件契约、导出检查；
- 导出包可被重新导入/校验。

### embedded

- 宿主 import Truss `internal/...` 或依赖内部文件格式时检查失败；
- 版本 pin、dataDir、生命周期、embed smoke 可验证；
- 不强制 framework 的插件/注释/schema 风格规则；
- 宿主内部架构可由开发者在 `architecture.json` 自定义。

### governance

- 缺省旧项目不被强制启用 framework 规则；
- round/hook/workflow/CR/devnote/文档同步可正常使用；
- 生产代码引入 Truss 运行时依赖时，如开发者配置了该检查则失败；
- 不强制插件 schema/注释/导出规范；
- 模式迁移有记录且检查一致。

## 九、与现有工作的关系

- 0100（便携嵌入形态、项目插件分发与开发包）：embedded 的运行时变体、版本 pin、分发边界与本篇一致；
- 0088（workflow inputs 与 RoundJournal）：framework/embedded/governance 的默认 workflow 继续使用现有 round/run 协议，不另起一套；
- 0111–0114（cmd/truss 边界、DSH 路由单一事实源、可维护性基线）：本篇的 `arch-check`、schema 检查、覆盖率/热点规则应接入现有 `internal/services/*` 和 repocheck 体系，不再把领域逻辑塞回 `cmd/truss`；
- 现有 `docs/architecture.md`、`AGENTS.md`、`.devnote/` 编号体系：正式归档时已按仓库规则重编为 0116 并写入索引；原 0001 仅作为本地草稿编号保留在归档说明中。

## 十、待确认/后续决策

1. `architecture.json` 的字段命名和 schema 细节（实施前先定最小闭环）；
2. framework 默认是否强制 `outputSchema`，还是先要求输入 schema + 文档化输出结构；
3. governance 模式是否允许把工作台作为本地开发辅助工具——本文倾向“允许作为开发辅助，但不作为生产运行时依赖”；
4. embedded 是否默认使用 `cli-only` 运行时变体、是否允许按需带工作台；
5. 三种模式的默认 workflow 是否全部命名为 `default`（按模式预设生成），还是使用 `framework`/`embedded`/`governance` 明确文件名；
6. 模式切换的审批强度：仅 devnote+CR，还是要求架构检查全量通过。
