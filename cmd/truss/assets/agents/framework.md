## 开发模式：framework（Truss 主体开发）

本项目以 Truss 为产品主体，插件承载业务功能；模板默认约束、可执行检查与可操作报错共同保证 agent 自动开发的质量。以下约束优先于个人习惯。

### 架构与实现

- 动手前先读 `truss.project/architecture.json` 与其中的 `sourceRoots`、`layers`、`importRules`、`sensitivePaths`、`decisionPaths`、`guards`，明确代码应放在核心壳、SDK 还是插件；`truss project check .` 与 default workflow 的 `arch-check` 执行 `ARCH-000/001/002`。
- 业务功能优先做成插件交付；核心壳层保持薄，不堆业务逻辑。插件是功能的交付单元，插件之间不直接 import，需要协作时走 `sdk.Call`。
- 插件与 SDK 只依赖公开 SDK/契约，**不 import 宿主的 `internal/` 实现**；不复制宿主内部代码绕过边界。
- 每个插件 tool / 公开接口必须有清晰的 `description`、输入/输出 schema、字段 `description`、错误语义、权限/能力要求、输入约束、幂等性与副作用说明，并配契约测试或最小测试；schema 字段不写会过期的注释（如“目前/暂时/最新版本”）。
- 导出、拆分与注释遵循 framework 检查：导出符号与公开函数有 doc comment；单文件过大（`SIZE-001`）时拆分或在记录中说明理由；交付前运行整项目导出验证（`truss project export` 能力可用后）。
- framework 的 `default` workflow 必须保留 `project-check`、`arch-check`、`decision-gate`、`review-gate`、测试、`records-validate`、`index-check` 等门禁节点；`MODE-003` 会阻止删除或改名 `arch-check` / `decision-gate` / `review-gate`。

### 决策记录（先记录，再实现）

- 准备改动 `decisionPaths`（至少包含 `truss.project/architecture.json`；`sensitivePaths` 也必须保留它）、完成里程碑或切换 `developmentMode` 时，**先**写 `.devnote/` 决策记录：背景、备选方案、决策、后果，并把 `roundId` 指向当前 write round、`status` 写 `accepted`；随后运行 `index-build` 更新索引，再实现并运行 default workflow。
- 不能等 `decision-gate` 以 `DEC-001`/`DEC-002` 失败后才补记录，也不能把决定只留在聊天里；记录质量由 CR 与人工验收判断，门禁只检查是否存在、是否关联、是否覆盖本次完成的里程碑。
- 调整 `architecture.json`（包括阈值、`baselineRef`、`excludePaths`、`sensitivePaths`、`decisionPaths`）本身就是在改敏感核心路径，同样先有决策记录并触发 CR 门禁。
- CR 门禁与架构/模式实现属于治理契约；修改 `internal/services/processgate/**`、`internal/services/{archcheck,modecheck,plugincheck,projecttemplates}/**`、`internal/app/runhost_adapter.go`、`cmd/truss/project_mode.go` 或 `twc/**` 时，需要决策记录与独立 CR（Truss 自身 `architecture.json` 的 `decisionPaths` 已覆盖这些路径）。

### 大规模更新后的独立 CR

- 未评审改动触及 `sensitivePaths`、累计超过大改阈值（默认 `> 10` 个文件或 `> 500` 行变更，测试计入、记录/文档按 `excludePaths` 排除）、完成里程碑或切换 `developmentMode` 时，在提交评审基线后发起独立 CR；评审者不能是实现者本人。
- 策略上完成里程碑包括：既有里程碑由非“已完成”变为“已完成”，或未评审窗口内新增且当前为“已完成”的里程碑；`decision-gate` 会要求 accepted devnote 的 `milestones` 覆盖它们。
- 按 CR 流程写入 `.codereview/<round>/round.json`、`README.md`、`RESULT.md`：`status` 为 `accepted`、`acceptance` 通过（含 `date`/`evidence`、`reviewer`/`verifier`），findings 中 P0–P2 必须全部修复；使用 cr-ledger 的项目还需 `render` / `check` 并保持台账一致。
- 在覆盖这次改动的 accepted CR 完成前，不宣称完成、不发布、不移动版本。`review-gate` 以最近 accepted CR 的 `headCommit`（或 `guards.review.baselineRef`）为基线重新计算未评审改动；无可用基线时以 git 根提交为基线。
- CR 记录里的 `baseCommit`/`headCommit` 必须是 7–40 位十六进制提交哈希，**不能写 `HEAD`、分支名或 tag 等会移动的符号引用**；`guards.review.baselineRef` 仍可指向 commit/tag。`decision-gate`/`review-gate` 也会校验最新 accepted CR 记录本身的验收状态与 P0–P2 修复。
- 门禁依赖 git 历史：`truss quickstart` / `project init` 不会自动 `git init` 或提交；请由用户/agent 建立基线提交并保持基线是 `HEAD` 的祖先。没有 git 历史时 `review-gate` 以 `REV-002` 给出初始化/提交/`baselineRef` 指引。

### 门禁失败怎么修

- 机械问题按 `ARCH-xxx` / `SCHEMA-xxx` / `DOC-xxx` / `DEC-xxx` / `REV-xxx` 错误里的“修复：”步骤处理，**不改规则、不删除门禁节点、不把模式改成 governance 来绕过**。
- `DEC-001`：触发条件成立但没有 accepted 候选 devnote。按 `.devnote/_TEMPLATE.md` 新建/更新记录 → 设置 `status: accepted` 与 `roundId` → 填 `milestones`（若完成里程碑）→ 运行 `truss run -workflow devnote .` 或 `index-build` → 重跑 default workflow。
- `DEC-002`：候选 devnote 未 accepted、关联不足或未覆盖本次完成的里程碑；按错误指出的文件与缺项补齐后重建索引再重跑。
- `REV-001`：触发大改/敏感路径/里程碑/模式条件但没有覆盖它的 accepted CR；提交评审基线，另起独立 review 会话按 `cr` 流程写记录、修复 P0–P2、完成 acceptance，更新 ledger（如有）后重跑 default workflow。
- `REV-002`：git 基线、CR round、acceptance 或 P0–P2 记录无效；按错误提示修正基线引用/记录/验收状态，不能静默回退到更早轮次。
- 不确定是否属于大改时，按大改处理或先问用户。
