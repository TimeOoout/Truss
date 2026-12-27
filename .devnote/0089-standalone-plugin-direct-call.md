# 0089 Standalone 插件直调契约

- 日期：2026-12-22
- 状态：草案（实施中·未开始代码）
- 相关：0088（Workflow 输入契约与 RoundJournal）、0087（记录契约与标准 Workflow 顺序）、0082（Host/项目 runtime 状态归属）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0089",
  "title": "Standalone 插件直调契约",
  "date": "2026-12-22",
  "status": "draft",
  "milestones": ["v2-05"],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

插件安装在全局 registry，但当前对外只有两种调用方式：

1. 项目 workflow 节点调用：经项目 runtime 的 scheduler 调插件工具，受项目 activation、permissions、`project:`/`run:` 根和 round 协议约束；
2. 插件→插件调用：`/v1/plugin/call` 只认插件令牌，调用方必须是运行中的插件，并受依赖边与深度限制。

这导致“不依赖项目的插件”（例如翻译插件）无法脱离项目临时使用：想插个单词也得有项目、workflow，若走 agent 会话还要先开 round；而 `/v1/plugin/call` 又不能给用户/agent 直接用（只有插件令牌才能识别 caller）。

实际上宿主主 stack 已经加载全部已安装插件；`scheduler.CallByName` 可以在没有项目上下文时按名调用并自动打开目标及硬依赖；主 stack 的 capability host 没有项目/run 根，但插件自己的数据目录可用。缺的是一个明确的项目无关直调入口及其契约。

## 备选方案

A：要求 standalone 调用也建一个临时项目/走 workflow，必要时起 round。语义错误、开销大，还会污染 RoundJournal 与项目记录；插件与项目并非强绑定。

B：复用现有 `/v1/plugin/call`：用管理员令牌直接调用，或按当前目录路由到项目 runtime。会混淆“调用方是插件”与“调用方是用户/agent”两种身份，也会让 standalone 意外带上项目权限或 round 上下文，不可取。

C：新增独立的 project-less 直调模式：走宿主主 stack 的 scheduler，不解析项目、不建 workflow/run/round，新增 CLI / MCP / 管理员 HTTP 入口。保留现有插件运行时与能力网关，只补对外入口和审计。选择 C。

## 决策

### 1. 语义与作用域

Standalone 调用是**一次独立的工具调用**，不是 workflow run，也不属于任何 round：

- 不解析/要求项目目录、`truss.project` 或 `.truss`；不启用项目权限白名单与项目 approvals；
- 不创建 `run.json`、不绑定 round、不写 RoundJournal、不弹出 workflow decision；
- 只写宿主审计日志（`plugin.standalone_call`，记录 plugin/version/tool/status/耗时，不记录完整 input/output）；
- 宿主主 stack 的 scheduler 按**已安装插件**解析目标：默认选该插件名的最高版本，也可用 `name@version` 指定；校验工具已在 manifest 声明（保留工具 `__truss_event` 不可直接调用），按需自动打开目标及其硬依赖闭包，再执行工具调用；
- 不检查项目 activation（项目引用的插件版本约束只在项目 workflow 模式下生效）。

### 2. 与项目模式及插件间通信的关系

- 同一个已安装插件可以同时支持两种使用方式：
  - **Standalone**：直接传入工具 input JSON，无项目/round；
  - **项目 workflow**：通过 0088 的 workflow `inputs` 由 agent 提供参数，绑定项目上下文与 RoundJournal。
- Standalone 使用宿主主 stack，与项目 runtime 是**不同运行实例**：内存状态、bus 订阅、插件令牌互不共享；安装产物与插件数据目录（registry 的 `.data`）是同一个，因此文件缓存会共享。
- 插件间 `plugin.call` 与 bus 在主 stack 内仍可用（调用方/目标都解析到主 stack 的 scheduler/broker）；跨到某个项目 runtime 的插件实例不可见。
- 需要项目上下文、项目权限、`run.json` 或 RoundJournal 时，应使用项目 workflow，而不是 standalone 直调。

### 3. 能力与上下文

- 仍按 manifest 的 `declared.capabilities.requires` 强制检查能力；主 stack 没有项目权限白名单，不再额外叠加项目 permissions；
- 主 stack 的项目根与运行根为空：`project:` / `run:` 逻辑根调用返回明确错误（无项目/无活动运行上下文）；
- 插件自己的 `plugin:` 数据目录、`plugin.call`、`bus.publish/subscribe` 可用（前提是 manifest 声明）；
- 不新增 manifest 字段；插件若希望提供 standalone 工具，应避免在该工具路径依赖 `project:` / `run:` 能力。

### 4. 对外入口

**CLI**

```text
truss plugin call <plugin> <tool> [--input key=value ...] [--inputs-file <json文件>] [-addr 地址] [-data 目录]
```

- `--input` 可重复，值按字符串传入；`--inputs-file` 读取 JSON 对象（适合结构化/强类型参数）；两者合并，重复 key 报错；
- 未提供任何输入时等价于 `{}`；最终输入必须是 JSON 对象；
- `<plugin>` 支持短名或 `name@version`；工具不存在时返回错误并列出该插件声明工具；
- stdout 输出工具返回的 `data` JSON，错误写 stderr 并返回非 0；
- 宿主未运行时复用 hook 的自动拉起逻辑启动 daemon（不污染 stdout），避免临时调用还要先手动 `truss serve`。

**MCP**

新增通用工具 `plugin_call`：

```json
{"plugin": "translate@1.0.0", "tool": "Translate", "input": {"text": "hello", "to": "zh"}}
```

返回 `{"plugin": "translate", "version": "1.0.0", "data": ...}`。`plugin` 可省略版本；`input` 省略时按 `{}`。

**HTTP**

新增管理员令牌端点 `POST /v1/plugins/call`：

```json
{"plugin": "translate", "tool": "Translate", "input": {"text": "hello", "to": "zh"}}
```

返回 `{"plugin": "translate", "version": "1.0.0", "data": ...}`。仅管理员令牌可用，不开放给插件令牌；插件间调用继续走 `/v1/plugin/call`。

**输入校验边界**

- 宿主不实现完整 JSON Schema 校验器（零第三方依赖），`--input`/`--inputs-file` 只保证是 JSON 对象；工具参数结构由插件按 `inputSchema` 自行校验；
- 调用超时/取消沿用现有运行时与调用超时策略。

### 5. Round / hook 行为

- Standalone 调用不需要 round，也不产生 round 记录；
- MCP `plugin_call` 与单条 `truss plugin call` 不视为项目写操作，agent hook 在无活动 round 时放行；带重定向/组合命令的 Bash 仍按现有规则判断；
- 如果 agent 在项目会话中需要把插件调用纳入本轮审计，应改用项目 workflow 节点（输入走 0088 的 workflow `inputs`）。

## 实施顺序

1. app 层增加主 stack 的 standalone 调用：按名/版本解析已安装插件、校验工具、自动打开、执行、写 `plugin.standalone_call` 审计；不创建 run/round；
2. 增加管理员 HTTP 端点 `POST /v1/plugins/call`，补齐鉴权、未知插件/未知工具、项目能力拒绝、硬依赖自动打开测试；
3. CLI 增加 `truss plugin call`（`--input`/`--inputs-file`、自动拉起 daemon、stdout 只输出 data）；
4. MCP 增加 `plugin_call` 工具及测试；
5. 更新 hook：放行无 round 的 standalone 调用（MCP `plugin_call` 与单条 `truss plugin call`）；
6. 用纯计算/翻译类测试插件走一遍 standalone 调用（无项目、无 round），再验证同一插件在项目 workflow 中通过 0088 `inputs` 调用；确认 standalone 不产生 run.json/RoundJournal。

## 后果

- 不依赖项目的插件可以脱离项目和 round 直接调用，同时保持同一份安装产物/数据目录可复用于项目 workflow；
- 项目 workflow 的输入契约（0088）与 standalone 直调边界清晰：前者有项目/round/审计，后者是无项目的一次工具调用；
- 主 stack 与项目 runtime 的插件实例/内存状态/bus 隔离，文档必须明确；若需要共享状态，走项目 runtime 或显式文件（注意插件数据目录跨项目共享）；
- standalone 调用只进宿主日志，不进 `run list` 与 RoundJournal；需要可追踪运行记录时应走 workflow；
- 需同步更新 README、CLI/MCP/hook 文档与插件编写说明（说明 standalone 工具避免使用 `project:`/`run:` 能力）。

## 实施进度（2026-12-22）

尚未开始代码实现；等待 0088 切片完成后按 app standalone 调用 → Admin HTTP → CLI → MCP → hook 放行 / 测试插件的顺序落地。

### 实施进度更新（后续轮次）

已实现：app 主 stack standalone 调用（name@version 解析、最高版本、tool 校验、硬依赖自动打开、plugin.standalone_call 审计、不建 run/round/journal）；管理员 HTTP POST /v1/plugins/call；CLI truss plugin call（--input/--inputs-file、自动拉起 daemon、stdout 只 data）；MCP plugin_call 写工具；hook 放行无 round 单条 truss plugin call / MCP plugin_call；HTTP handler、app 核心、hook 边界测试。待续：真实纯计算测试插件端到端、未知能力/硬依赖测试、与 0088 workflow inputs 对照、文档/ledger 收尾与独立验收。
