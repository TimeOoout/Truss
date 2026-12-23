# CR-360 backlog 清理记录（待独立复验）

- 开始清理时 main：`1981484`（CR-361～CR-370 验收收口提交）
- Finding：CR-360 P3 — `NewCapabilityHost` 固定空 workspace root / nil allowlist，workspace 级权限未参与
- 责任轮次：`workspace-permissions-followup`

## 处理结论

**按既有决策明确废弃，而不是重新接入 workspace 运行时权限。**

devnote 0082 已 accepted“项目与 workspace 解绑”：workspace 只保留可选项目清单/离线校验语义，
不参与运行时路径、权限或插件配置。本轮据此移除 0092 迁移留下的 workspace 形参/默认值残留，
让生产 runtime 只使用项目 `permissions` 与项目 `plugins.<id>.config`。

## 代码改动

- `internal/host/approval.go`：`EffectiveAllowlist(proj)` 只返回项目 permissions；删除 workspace fallback 与 `twc/workspace` 依赖。
- `internal/host/pluginruntime.go`：`NewCapabilityHost` 用 `EffectiveAllowlist(spec)`，不再传 `WithWorkspaceRoot("")`；`pluginconfig.Resolve` 改为仅项目配置。
- `internal/app/stack.go`：app 的 `effectiveAllowlist` 改单参数薄调用，移除 workspace 依赖；测试同步为项目权限语义（含显式 `[]` 全拒绝）。
- `internal/services/pluginconfig/pluginconfig.go`：`Resolve(m, proj)` 删除 workspace `pluginDefaults` 合并与 `twc/workspace` 依赖；测试改为插件默认 < 项目配置，确认 workspace 字段不再进入有效配置。
- `internal/app/twc_plan.go`、`internal/adapters/httpapi/twc_plan.go`、`cmd/truss/twc.go`：移除 provider 回退到 `workspace.twc.planner` 的过期说明/错误文案（运行时本来只读项目配置与环境变量）。
- `twc/workspace` 文件头/字段注释：标明 0082 后旧 M20 运行时助手不再由 app 调用，schema 字段仍保留；`NewRunID` 继续使用。

## 文档同步

- `docs/architecture.md`：workspace 解绑说明、依赖表（host/pluginconfig 去掉 `twc/workspace`）、插件配置优先级、逻辑根边界。
- `docs/twc-schemas.md`：workspace `permissions` / `pluginDefaults` / `twc.planner` 标为 schema 保留、运行时忽略；项目 `permissions` 未写 = 无白名单限制，不回退 workspace。
- `docs/manifest.md`、`docs/positioning.md`、`README.md`：同步 workspace 运行时解绑后的配置/能力说明。
- `ROADMAP.md`：M20/M23 改为当前事实，新增 CR-360 backlog 清理 changelog。

## 回归验证

- 新增 `TestNewCapabilityHostUsesProjectPermissionsAndNoWorkspaceRoot`：项目 permissions 放行 `fs.read`、显式 `[]` 全拒绝、即使声明并被 allowlist 允许也没有 workspace 根（fail closed）。
- 补/改 `TestEffectiveAllowlistProjectOnly`、`TestResolve*` 等纯函数断言。
- `go test ./...` 通过；`go vet ./...`、`GOOS=linux go build ./...` 通过；`go test ./internal/support/repocheck` 通过。
- default workflow 全节点通过：代码/文档提交前 run `20261223-144433-5371`，台账收口后最终 run `20261223-144557-088a`。

台账状态：CR-360 标为 `fixed`（待独立复验），`BACKLOG.md` 中移除；原 `2026-12-23` 轮的 `round.json` 原始 finding 记录保留不改。
