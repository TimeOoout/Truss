# 02 · 权限审批与 token 授权边界（M32/M34）

> 对应评审：[README.md](README.md) · 评审版本：`v2.5.6-beta.1` · 代码基线 `0a626c7`

本组覆盖 approval 的身份语义、投影到多项目后的 manager 路由与 token 权限，以及审批审计/容量。
未修复项如下。

<a id="cr-234"></a>
## CR-234 [P1] `approvals.approver` 只校验调用方自报的 `by`，且缺省自动填入策略角色 → human-only 门禁可被 agent 直接满足

- **Where**：[internal/capability/approvals.go:160-176](../../internal/capability/approvals.go#L160-L176)、[internal/httpapi/approvals.go:152-162](../../internal/httpapi/approvals.go#L152-L162)、[cmd/truss/approval.go:107](../../cmd/truss/approval.go#L107)、[internal/mcp/write_tools.go:215-230](../../internal/mcp/write_tools.go#L215-L230)
- **Trigger / impact**：`Decide` 收不到独立的主体身份，只把请求体/参数里的 `by` 与 `m.approver` 比较；`by == ""` 时直接赋成 `m.approver`。CLI 默认 `-by human`，MCP 的 `approval_answer` 的 `by` 可选（不填就走默认）。因此项目配置 `"approver":"human"` 时，持有 admin token 的 agent 可通过 MCP/CLI 以 `by=human`（或省略）自行批准 “human-only” 的权限申请，整个“agent 不能替代人类”的边界只剩一个不可信字符串。agent 与 human 目前共用 admin token，没有服务端角色凭据或另一个人类确认渠道。
- **Evidence**：`Decide` 没有 caller 参数；HTTP handler 直接 `req.By`；MCP 把它原样转成 JSON body；CLI 默认值写死 human。三处路径都不需要人类参与。
- **Fix direction**：由宿主认证主体并在服务端派生 actor（例如 human 专属通道/独立凭据/本地确认），不要把调用方可控字段作为权限依据；未知/缺省调用者不能自动获得策略角色；补“agent 凭据不能批准 human-only 请求”的测试。

<a id="cr-239"></a>
## CR-239 [P2] MCP `approval_list` / `approval_answer` 不能定位项目级 ApprovalManager

- **Where**：[internal/mcp/write_tools.go:23-46](../../internal/mcp/write_tools.go#L23-L46)、[internal/mcp/write_tools.go:203-230](../../internal/mcp/write_tools.go#L203-L230)、[internal/mcp/write_tools.go:258-259](../../internal/mcp/write_tools.go#L258-L259)、[internal/httpapi/approvals.go:81-113](../../internal/httpapi/approvals.go#L81-L113)
- **Trigger / impact**：MCP `hostDo` 只读 `admin.token` 发 `X-Truss-Token`，**不带** `X-Truss-Project`；`approval_list`/`approval_answer` 也没有 `project`/`dir` 参数。`resolveApprovalManager` 对 admin 且无项目头时返回主 stack 的 `deps.Approvals`。M35 后项目插件 workflow 的 pending approval 存在 `projectContext.Approvals`，所以 MCP 列表看不到（或看到主项目的），用 ID 审批得到 “未找到 approval”（若主项目恰好有相同 `apr-<unix>-<seq>` 还会误操作）。这使“MCP 是审批第一等通道”的设计对多项目 workflow 失效。
- **Evidence**：源码路径；`hostDo` 没有设置任何项目 header/path。
- **Fix direction**：MCP 工具增加项目选择参数或绑定当前 session 的 project，`hostDo` 透传 `X-Truss-Project`；对项目 token/admin 两条路径加跨项目 approval 集成测试；找不到时不能落回主 manager。

<a id="cr-240"></a>
## CR-240 [P2] 全局 GET 中间件只认 admin token：项目 token 的 approvals/runs/logs 读路径不可达；CLI 403 回退 admin 掩盖问题

- **Where**：[internal/httpapi/router.go:248-255](../../internal/httpapi/router.go#L248-L255)、[internal/httpapi/router.go:273-283](../../internal/httpapi/router.go#L273-L283)、[internal/httpapi/approvals.go:83-96](../../internal/httpapi/approvals.go#L83-L96)、[cmd/truss/plugin.go:54-91](../../cmd/truss/plugin.go#L54-L91)、[cmd/truss/run.go:53-69](../../cmd/truss/run.go#L53-L69)
- **Trigger / impact**：`requireAdminV1GET` 对所有 `GET /v1/*` 只做 `authorized(..., deps.Token)`；在项目感知的 `handleApprovalList/Get` 运行之前，项目 token 已被 403。`GET /v1/runs`、`/v1/runs/{id}`、`/v1/logs` 同样不识别项目 token，且 run/log handler 没有项目过滤，不能简单放开。于是 devnote 0081 §1 承诺的“项目 token 用于 run 查询/日志/审批回答”的读路径不可用。`hostHTTP` 对任何 403 都重试 `admin.token`，把缺权限静默提升为全局权限；`truss run` 更是直接读 admin.token，从未尝试项目 token。
- **Evidence**：middleware 判断先于 handler；`resolveApprovalManager` 的项目 token 分支只在 GET 之外的 POST decision 能执行到。`hostHTTP.request` 的 403 循环无条件追加 admin token。
- **Fix direction**：只对真正的宿主级 GET 要求 admin；项目级 GET 在 handler 内按 token 选择项目并过滤资源；明确 token 失效 vs 权限不足，不要对所有 403 回退 admin；`truss run` 按文档优先项目 token。补项目 token 只看到本项目的测试。

<a id="cr-255"></a>
## CR-255 [P3] 持久化 approval 审计缺请求/决定理由、部分 scope/approver；重启后无法还原

- **Where**：[internal/capability/approvals.go:73-85](../../internal/capability/approvals.go#L73-L85)、[internal/capability/approvals.go:156](../../internal/capability/approvals.go#L156)、[internal/capability/approvals.go:202-209](../../internal/capability/approvals.go#L202-L209)、[internal/capability/approvals.go:238-241](../../internal/capability/approvals.go#L238-L241)、[internal/capability/approvals.go:296-300](../../internal/capability/approvals.go#L296-L300)；契约 [.devnote/0079-runtime-permission-approval.md:85](../../.devnote/0079-runtime-permission-approval.md#L85)
- **Trigger / impact**：`emit` 只填 `approval/plugin/capability/runId` 与显式 extras：`permission.request` 不带 `Reason`；`permission.approve/deny` 不带 `DecisionReason`；`permission.consume/use` 不带 approver；`permission.revoke` 不带 scope/usedAt。approval 本体只存在内存（重启即丢失，设计如此），日志又不含这些字段，事后无法还原“申请什么、谁在什么理由下批准了什么范围”。与 0079 的审计要求（plugin、capability、scope、approver、runId、理由）不一致。
- **Evidence**：逐事件调用点与 `emit` 字段清单。
- **Fix direction**：统一审计结构，按事件补齐 reason/scope/approver/by/previousStatus 等（至少 request/approve/deny/revoke），加日志字段测试；若 `projectId` 由外层注入也应测试。

<a id="cr-256"></a>
## CR-256 [P3] approval 历史永不删除；wasm 路径理由大小不受 HTTP 64KiB 限制，长期可累积大块内存

- **Where**：[internal/capability/approvals.go:98-105](../../internal/capability/approvals.go#L98-L105)、[internal/capability/approvals.go:146-157](../../internal/capability/approvals.go#L146-L157)、[internal/app/stack.go:299-308](../../internal/app/stack.go#L299-L308)；HTTP 限长 [internal/httpapi/approvals.go:49](../../internal/httpapi/approvals.go#L49)
- **Trigger / impact**：`items` 只在 `expireLocked` 改状态，不删除任何记录；pending 仅限制同插件 8 条，被否决/过期/消费后的记录及 `Reason` 全保留。HTTP `/v1/permissions/request` 有 64KiB body 上限，但 wasm `permission.request` 走 `Host.RequestApproval` 不经过该上限（仅上游 stdio 行约 8MiB），多 MB reason 可进入内存；循环申请/过期后记录只增不减，长期宿主内存与 List 排序成本无界。违 0079 “重复/恶意请求按插件/run 限流，保留上限”的意图。
- **Fix direction**：为 reason 设置统一长度上限（所有入口），按时间/TTL 修剪已终结记录（或只保留摘要/计数），List 分页；加 wasm 大 reason 与历史增长测试。

