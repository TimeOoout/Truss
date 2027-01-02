# 开发模式（framework / embedded / governance）

> 对应版本：v2.7.12-alpha（最后核对 2027-01-02）

本文说明 Truss 的三种开发范式、`developmentMode` 字段、新项目/已有项目的设置方式，以及 framework 模式下的架构检查、决策记录门禁和大规模改动后的独立 CR 门禁。完整设计见 [`.devnote/0116-development-modes.md`](../.devnote/0116-development-modes.md)。

## 1. 三种模式

| 模式 | 主体 | Truss 的位置 | 默认约束 |
|---|---|---|---|
| `framework` | Truss 应用 | 产品核心；业务功能做成插件 | 强约束：架构、插件 schema/文档、决策记录、大改 CR、测试/文档/导出检查 |
| `embedded` | 宿主应用 | 内嵌运行时 | 只保嵌入边界：公开接口、版本 pin、dataDir/端口/生命周期、embed smoke（依赖 0100） |
| `governance` | 现有项目 | 仅开发/治理期使用 | 保持原技术栈与运行时；只提供 round/workflow/CR/devnote 与自定义规则 |

- 字段：`truss.project/project.json` 的可选 `developmentMode`。
- 缺省（旧项目没有该字段）：有效模式按 `governance` 处理，不自动改文件。
- 新项目从 v2-23 起默认写 `governance`；framework 的检查/门禁齐备后再单独决定是否把默认值改为 `framework`。
- **兼容提醒**：旧版 exe 严格解析 `project.json`，读到 `developmentMode` 会报 `P-000 unknown field`；升级 exe 后再使用新字段。

## 2. 新项目与已有项目

```bash
# 新项目：默认 governance
truss quickstart my-app
truss quickstart --mode framework my-app
truss new project --mode embedded my-app

# 只生成/更新 truss.project（-mode 可选；传了会写 mode 并维护根 AGENTS 托管块）
truss project init -mode framework ./my-app

# 已有项目切换模式（更新 project.json + AGENTS 托管块；framework 缺 architecture.json 时写预设）
truss project mode governance
truss project mode framework ./my-app
```

- `quickstart` / `new project`：生成 `AGENTS.md`（公共底座 + 当前模式 overlay，带 `<!-- truss:agents:begin -->` / `<!-- truss:agents:end -->` 托管块）、带 `developmentMode` 的 `project.json`；framework 还会生成 `architecture.json` 和含门禁节点的 default workflow；embedded 会生成 `embed.json` 预设（`runtimeVariant: cli-only`、`port: 0`）和含 `mode-boundary` 的 default workflow；governance 的 default workflow 为 `project-check` → `mode-boundary`（无 governance 配置时直接通过，开启 `forbidTrussRuntime` 后 GOV-002 生效）。
- `project init -mode`：只写 `truss.project/`；传了 `-mode` 时同时确保项目根 `AGENTS.md` 托管块（块外内容原样保留，不存在则创建）；framework 同时补齐缺失的 `architecture.json` 与 default workflow 门禁节点，embedded 同时补齐缺失的 `embed.json` 与 `mode-boundary` 节点，governance 补齐缺失的 `mode-boundary` 节点。
- `truss project mode`：更新 `project.json` 的 `developmentMode`、AGENTS 托管块，以及 framework 缺失时的 `architecture.json` 预设、embedded 缺失时的 `embed.json` 预设；不静默改已有 workflow/其他文件，并打印需要同步的 workflow/架构/嵌入配置/记录提示（embedded/governance 只提示缺失的 `mode-boundary` 节点）。模式迁移必须写 accepted devnote 并完成独立 CR。
- `--agents <文件>`：保持原样复制自定义 AGENTS；不添加托管块（即使同时传了 `--mode`，`developmentMode` 仍按 `--mode` 写入）。
- 已有 AGENTS 没有标记时，更新只在文件末尾追加托管块；标记损坏/重复时命令失败，不会覆盖原内容。

## 3. framework 架构规则（`architecture.json`）

framework 必须维护 `truss.project/architecture.json`（严格 JSON，未知字段拒绝）。最小示例：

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
    "sdk/**"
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
    "decision": {"requireOnMilestone": true}
  }
}
```

- 路径 glob：`/` 分隔；`*` 段内匹配（不跨 `/`）、`**` 任意深度（0 个或多个路径段）、`?` 匹配单个字符；Windows `\` 自动归一化；空路径段（`//`、结尾 `/`）与 `.` 段在匹配前清理。`project check`/`arch-check` 与 `decision-gate`/`review-gate` 使用同一语义。
- `sourceRoots` + `layers`：同一文件不能命中多个 layer；`sourceRoots` 下的文件必须归属某个 layer（`ARCH-002`）。
- `importRules`：匹配 `from` 的 Go 文件 import 命中 `forbid` 时报 `ARCH-001`（v1 静态扫描非测试 Go 文件；`_test.go` 跳过，与仓库分层检查口径一致；Python/JS/wasm 的 import 规则按语言后续补齐）。
- 跨插件直接 import：通用框架预设只内置“插件/SDK 不得 import 宿主 `internal/`”规则；插件之间不直接 import 的约定由契约测试与独立 CR/review 把关。若项目需要机器门禁，可在 `importRules` 中按实际 Go 模块路径增加具体条目（`from` 插件路径、`forbid` 其他插件/模块路径），泛型预设无法枚举任意项目的模块前缀。
- `sensitivePaths`：大改 CR 门禁触发路径；`decisionPaths`：决策记录门禁触发路径。两者都必须包含 `truss.project/architecture.json`。
- `guards.review`：默认 `maxFiles=10`、`maxChangedLines=500`；`baselineRef` 为空自动取基线；`excludePaths` 只影响文件数/行数阈值统计，不豁免敏感路径触发。`guards.review`/`guards.decision` 不提供 `enabled` 关闭开关；调参本身是修改敏感/决策文件，会触发门禁。
- `governance`（可选）：`{"forbidTrussRuntime": true}` 用于 governance 模式的 `GOV-002` 检查；新 governance 项目的 default workflow 已含 `mode-boundary`，因此配置后默认 workflow 会真实执行该检查。
- v1 的完整字段表、`ARCH-000` 与 `MODE-002/003` 语义见 [docs/twc-schemas.md](twc-schemas.md) 与 0116 §4.1。
- `truss project check` 与 framework default workflow 的 `arch-check` 都会执行静态规则；`truss explain ARCH-001` 可查修复说明。

## 4. framework 强约束：决策记录与大改 CR

framework 的 default workflow 必须包含 `arch-check`、`decision-gate`、`review-gate` 三个 builtin 节点；否则 `project check` 报 `MODE-003`。两个门禁共用同一份“未评审改动”范围，基于 git 基线计算：

1. 候选基线：`guards.review.baselineRef`（非空时，可为 commit/tag）与 `.codereview/*/round.json` 中最新 accepted CR 的 `headCommit`（必须是 7–40 位十六进制提交哈希，不接受 `HEAD`/分支/tag 等会移动的符号引用）；两者都须是当前 `HEAD` 的祖先；都存在时取**较新（后代）**者。
2. 若二者都不存在：使用 git 根提交（`git rev-list --max-parents=0 HEAD`）。
3. 未评审改动 = `<baseline>..工作树`（含已提交、已暂存/未暂存与未跟踪文件）；项目根需为 git 仓库根。
4. 门禁依赖 git 历史；`quickstart` 不自动执行 `git init`/commit。错误会提示初始化/提交基线或设置 `baselineRef`。

### 4.1 决策记录门禁：`decision-gate`（`DEC-001/002`）

触发条件（任一）：

- 未评审改动触及 `decisionPaths`；
- `ROADMAP.md` 中有里程碑由非“已完成”变为“已完成”，或未评审窗口内**新增且当前为“已完成”**的里程碑；
- `project.json#developmentMode` 相对基线发生变化。

触发时必须有状态 `accepted` 的 `.devnote/*.md` 记录，且满足：与当前 active write round 的 `roundId` 一致，或该 devnote 文件本身在本次未评审改动中；完成里程碑还必须被该 devnote 的 `milestones` 引用。缺记录报 `DEC-001`，记录不 accepted/关联或覆盖缺失报 `DEC-002`。

修复流程：按 `.devnote/_TEMPLATE.md` 写记录 → `status: "accepted"`、`roundId` 指向当前 round、填 `milestones` → 运行 `truss run -workflow devnote .`（或 `index-build`）重建索引 → 重跑 default workflow。

### 4.2 大规模更新后的 CR 门禁：`review-gate`（`REV-001/002`）

触发条件（任一）：

- 未评审改动触及 `sensitivePaths`；
- 排除 `excludePaths` 后，改动文件数 > `maxFiles`（默认 10）或增删行数 > `maxChangedLines`（默认 500）；
- 里程碑变为已完成；
- `developmentMode` 变化。

触发后必须有一轮最新的 `accepted` CR round（`.codereview/<round>/round.json`），且：

- `status=accepted`、`acceptance.outcome=accepted`、验收日期/证据非空；
- `reviewer`、`verifier` 非空；
- `baseCommit`/`headCommit` 是 7–40 位十六进制提交哈希（不接受 `HEAD`/分支/tag/表达式），可解析且为先后祖先关系，`headCommit` 是当前 `HEAD` 祖先；
- findings 中 P0/P1/P2 全部 `fixed`；
- 使用 `.codereview/ledger.json` 的项目还需 `cr-ledger-check` 通过。

不满足时：无 accepted CR 或触发条件成立报 `REV-001`；记录无效/未修阻塞项报 `REV-002`。CR 验收后其 `headCommit` 成为新基线；剩余改动若仅为排除路径/文档/记录或低于阈值，default workflow 通过。

`decision-gate` 与 `review-gate` 都会在使用最新 accepted CR 的 `headCommit` 作为基线前校验该记录的验收状态与 P0–P2 修复；无效记录报 `REV-002`，不会静默使用或回退到更早轮次。

典型流程：

1. 触发决策条件时，先写 accepted devnote 并重建索引；
2. 实现改动并提交评审基线（git commit）；
3. 由独立 reviewer（不是实现者）按 `cr` 流程写 `.codereview/<round>/round.json`、`README.md`、`RESULT.md`；修复 P0–P2，完成 `acceptance`；使用 ledger 的项目同步 `ledger.json` 并 `cr_ledger.py render/check`；
4. 重跑 `truss run -workflow default .`；`review-gate` 以新 accepted CR 的 `headCommit` 为基线，剩余改动符合条件后通过；
5. 发布前再次确认 default workflow（含门禁）通过。

### 4.3 边界与限制

- 门禁只验证记录、范围、基线与状态，**不证明** reviewer 独立于实现者、review 质量或 finding 完整性；这些仍由人工验收、CR 审计与协议约束。
- 手动删除 default workflow 的门禁节点会由 `MODE-003` 在 framework 下阻止；同时把模式改成 governance 并删节点属于绕过治理协议的违规行为，只能由 CR/审计/人工发现，纯本地静态检查无法完全阻止。
- framework 门禁需要 git；非 git 项目会收到 `REV-002` 与处理指引。

## 5. 其他 framework 检查（逐步启用）

- `plugin-check`（builtin）：扫描项目内 `plugins/`、`truss-plugins/` 的 `plugin.json`，检查 tool/字段 schema 与描述（`SCHEMA-001`：tool 缺 description、input/output schema 顶层结构、properties 字段缺 description/type 或 `required` 非法）以及项目级 config 覆盖值类型（`SCHEMA-002`，对照扫描到的插件 `config` 声明；required 仍由运行时兜底），并报告 Go 导出符号缺少 doc comment（`DOC-001`，warning）与单文件 >800 行/25KB（`SIZE-001`，warning）。仅 warning 时 builtin 成功。
- `truss plugin new <dir>`：生成最小 Python 插件骨架（合规 `plugin.json`、`plugin.py`、`test_plugin.py`、`README.md`），用于起步；`test_plugin.py` 覆盖 echo 成功与参数错误路径。
- 导出检查（`export-check`）与插件契约检查在 `truss project export` 能力落地后接入；`embed-smoke`/`EMBED-003` 依赖 devnote 0100 的嵌入运行时，当前不启用。

## 6. embedded / governance 轻量边界

- **embedded**：`embed.json` v1 配置（`schemaVersion=twc/v1`、非空 `trussVersion`、`runtimeVariant` 默认 `cli-only` 或 `full`、非空 `dataDir`、必填 `port` 0..65535、可选 `lifecycle`）；`EMBED-001` 禁止宿主 Go 代码 import Truss `internal/`；`EMBED-002` 校验配置。不强制 framework 的 schema/注释/文件大小规则；`embed-smoke` 待 0100 落地后启用。
- **governance**：默认不启用 framework 规则；可在 `architecture.json` 配置 `importRules`（`GOV-001`）与 `governance.forbidTrussRuntime`（`GOV-002`），也可显式添加 gates 节点/guards 做 opt-in；生产代码不应依赖 Truss 运行时/宿主，除非项目明确选择其他模式。新 governance 项目的 default workflow 已含 `mode-boundary`；旧项目或自定义模板若没有该节点，`truss project mode governance` 会提示手工补齐。
- `truss project check` 负责静态 mode/architecture 校验；`mode-boundary`（builtin）对 embedded/governance 执行上述边界检查，framework 下返回 skipped。

## 7. 规则速查

完整规则表、级别和修复说明见 [docs/twc-schemas.md](twc-schemas.md)；`truss explain <RULE-ID>` 可直接查询（如 `MODE-001`、`ARCH-001`、`DEC-001`、`REV-001`）。错误输出统一包含规则 ID、触发原因与修复步骤。

## 8. 相关文档

- 设计依据：[0116 三种开发范式与 framework 模式 agent 自动开发约束](../.devnote/0116-development-modes.md)
- 记录契约与 CR：[quickstart.md](quickstart.md)、[twc-schemas.md](twc-schemas.md)
- 模板接口：[project-templates.md](project-templates.md)
- 嵌入/分发依赖：[0100 便携嵌入形态、项目插件分发与 Truss 开发包](../.devnote/0100-portable-embedding-.md)
