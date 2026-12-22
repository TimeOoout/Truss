# 0090 自动生成短项目上下文包（v2+）

- 日期：2026-12-22
- 状态：草案（v2+ 延后；不阻塞当前 1.0 收口）
- 相关：0087（记录契约）、0088（Workflow 输入与 RoundJournal）、0084（Goal 循环）、0086（Hook 桥接）

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0090",
  "title": "自动生成短项目上下文包",
  "date": "2026-12-22",
  "status": "draft",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

## 背景

长会话和频繁新开会话都在付出两类成本：

1. 单会话持续累积历史，累计 token 可达千万级，模型注意力被旧讨论稀释；
2. 每开一个新会话，agent 往往要重新铺读 `ROADMAP.md`、`.devnote/`、`.codereview/`、项目配置和大量源码才能理解当前状态，冷启动成本高且重复。

现有材料各自可用，但没有一个“短入口”：

- `AGENTS.md` 只给协议和指针；
- `truss twc context` 面向活动 round 的单个 workflow 节点；
- `truss goal context` 只服务 goal；
- `ROADMAP.md` 含完整历史，`.devnote/` / `.codereview/` 是全量记录；
- Hook 的 `session-start` 目前主要注入 workflow 列表和 round 提示，仍需 agent 自行探索。

目标：由 Truss 确定性地生成一个**短、稳定、可追溯、预算受限**的项目上下文包，让 agent 冷启动后先读这一份，再按引用读取具体文件或文档。

## 备选方案

A：仓库内手写 `CONTEXT.md`。需要人工持续维护，必然与 ROADMAP/devnote/CR/代码漂移，与 0087 的记录契约冲突。

B：让 LLM 每次自动摘要项目。输出不确定、需要额外模型调用、可能漏掉或编造状态，也违背 Core 不内置 LLM 的约束；且摘要本身又是一份不可追踪的二级真相。

C：从现有结构化记录和运行态按需确定性生成，按字节预算裁剪，输出 Markdown/JSON，不落仓库。选择 C。

## 决策

选择 C：新增 `context pack`（短项目上下文包），由现有记录派生，不引入新的权威数据源。

### 1. 输出与入口

- **CLI**：`truss context [-dir 目录] [--budget 字节] [--json] [--profile full|brief]`
  - 默认 Markdown，适合直接注入 agent 上下文或终端查看；
  - 默认 `budget=8192` 字节，最小 2048、最大 32768；`brief` profile 默认 2048；
  - 每次按需重新生成，不写仓库、不生成 `CONTEXT.md`，避免第二份漂移文档。
- **Host HTTP**：`GET /v1/context-pack?profile=full|brief&budget=...`，使用项目令牌，返回 JSON 或 Markdown。
- **MCP**：新增只读工具 `context_pack`（参数 `profile`、`budget`），默认无需写权限；Hook 的 `session-start` 也复用同一 builder。
- **JSON envelope**（`truss.context-pack/v1`）用于工具集成：

```json
{
  "schema": "truss.context-pack/v1",
  "generatedAt": "2026-12-22T10:00:00Z",
  "project": "truss",
  "profile": "full",
  "budgetBytes": 8192,
  "usedBytes": 4312,
  "fingerprint": "sha256:...",
  "sections": [
    {
      "id": "state",
      "title": "当前状态",
      "priority": "P0",
      "bytes": 1024,
      "truncated": false,
      "content": "...",
      "refs": ["ROADMAP.md", ".devnote/0088-...md"]
    }
  ],
  "warnings": []
}
```

Markdown 输出与 JSON 由同一 builder 生成，不能各自维护一套逻辑。

### 2. 内容与优先级

只放“定位下一步需要的最小信息”，不放正文、代码、日志、完整 journal：

| 优先级 | section | 内容 |
|---|---|---|
| P0 | `project` | 项目名、项目根、默认 workflow、项目检查/运行命令入口 |
| P0 | `state` | 当前里程碑/阶段、当前活动 round（如有：roundId/workflow/node/goal/lease）、最近一次 handoff 的 `summary/next/openQuestions`（如无活动 round） |
| P0 | `workflows` | 可用 workflow ID 列表及简短说明，不展开 DAG |
| P1 | `active-devnotes` | 与当前里程碑相关或最近的 draft/accepted devnote：ID、标题、status、路径，不含正文 |
| P1 | `open-cr` | 最近 CR 轮的开放项统计（按 P0/P1/P2/P3）、高优先级 finding 标题与路径，不含 RESULT 正文 |
| P1 | `layout` | 关键目录/插件位置索引（如 `truss-plugins/*`、`.devnote/`、`.codereview/`、项目配置） |
| P2 | `docs-pointers` | `truss docs plugin/workflow/schema/quickstart/mcp`、`truss explain`、MCP resource 的入口提示 |
| P2 | `recent-runs` | 最近少量 run/round 的状态摘要（ID、状态、时间），不展开节点输出 |

来源：

- `ROADMAP.md` 的 `truss-meta` 与当前里程碑段；
- `.devnote/*.md` 的 `truss-meta`；
- `.codereview/ledger.json` / CR `round.json`（如果有）；
- `truss.project/project.json` 与 `truss.project/workflows/*.json`；
- dataDir 中的 round/journal 状态（只读，不修改）；
- 可选 git HEAD/branch 摘要（git 不可用时省略，不影响生成）。

明确不包含：devnote/CR 正文、源码全文、完整 journal actions、命令输出、环境变量、token/密钥、`.env` 内容。

### 3. 预算、确定性与降级

- 按 section 优先级 P0 → P1 → P2 填充，每个 section 有条目上限（如 devnote ≤ 5、CR finding ≤ 10、workflow 全列但单行）；
- 预算不足时按完整条目/行边界截断，UTF-8 不拆字符，标记 `truncated: true`，保留对应 `refs` 让 agent 按需读取完整来源；
- 预算低于最小可用大小时报错，而不是输出误导性的半截状态；
- **不使用 LLM、不使用网络、不做语义总结**；同一输入和同一 `--now` 下结果确定；`fingerprint` 为输入摘要，用于调试/后续缓存；
- 记录文件缺失或解析失败时：跳过该 section 并写入 `warnings`，核心项目信息仍输出；项目根本身无效时返回错误；
- v2+ 不做持久缓存，每次按需生成即可；以后如加缓存，必须按 `fingerprint` 失效，不得成为第二份可编辑真相。

### 4. 与 Hook / Goal / Round 的衔接

- `hook --event session-start` 注入 `brief` profile（默认 ≤ 2 KiB），包含最小项目状态、活动 round 和“运行 `truss context` 获取完整包”的提示；不取代 `AGENTS.md`；
- `truss twc context` 与 `truss goal context` 保持现有语义；context pack 只负责“冷启动总览”，它们需要更细上下文时仍可单独调用；
- 活动 round 的 handoff/decisions/actions 仍以 RoundJournal 为权威，context pack 只摘取摘要和引用，不写回、不修改 lease/journal；
- context pack 生成不要求存在活动 round，也不要求 Host 在线（CLI 本地读取即可）。

### 5. 暂缓与不做

- 不做 embedding / RAG / 全仓库索引；
- 不做 LLM 摘要、自动更新文档或自动写入 `ROADMAP.md`；
- 不做跨项目聚合、云端共享；
- 不新增 devnote/CR/ROADMAP schema 字段；优先复用 0087 现有 meta；
- 暂缓 Web 页面展示、缓存、个性化 profile。

## 实施顺序

1. 新增 `internal/contextpack`：纯 builder + 预算器 + section 渲染；数据来源通过接口注入，不读全局变量、不直接写盘；
2. 接入仓库记录读取（ROADMAP/devnote/CR/project workflow）和 dataDir round 状态读取；
3. CLI `truss context`（Markdown/JSON、`--budget`、`--profile`），补 fixture/golden/截断/损坏记录测试；
4. 增加 Host `GET /v1/context-pack`（项目令牌）与 MCP 只读 `context_pack`；
5. Hook `session-start` 注入 brief 包，补无 round、无 Host、记录损坏等边界测试；
6. 更新 `docs/cli.md`、`docs/mcp.md`、`docs/agent-hooks.md`、`docs/quickstart.md` 与默认 `AGENTS.md` 模板，把 `truss context` 作为新会话第一步；生成/门禁测试同步。

## 后果

- 新会话/新阶段的冷启动上下文有明确上限，agent 不再靠铺读所有文档和历史猜项目状态；
- 所有摘要均可追溯到 `ROADMAP.md`、devnote meta、CR 记录、round/journal 和项目配置，不制造第二份真相；
- 运行成本降低，但要求这些记录的 meta/状态保持准确；记录损坏时通过 `warnings` 显式暴露，不静默编造；
- 后续插件项目、goal 循环、模板都可以复用同一个 context pack 入口，而不各自发明上下文注入格式。
