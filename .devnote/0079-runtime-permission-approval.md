# 0079 · 插件运行时权限申请与 agent/human 审批通道

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0079",
  "title": "插件运行时权限申请与 agent/human 审批通道",
  "date": "2026-12-20",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

- 日期：2026-12-20
- 状态：已落地（M32 完成；2026-12-21：wasm 能力桥、runId 关联与自动撤销、审计事件补齐；GUI 面板后移 v2+）
- 对应里程碑：M32（release 收口 / 权限审批）
- 版本：仍 `v2.5.1-alpha`（只改决策文档）

## 背景 / 现状

当前权限模型是**静态**的：

- `manifest.capabilities.requires` 是插件可用的能力上限（未声明即 `ErrDenied`）；
- 项目 `permissions` / 工作区 `permissions` 是静态 allowlist（项目优先，未配置则不额外限制）；
- `capability.Policy.Allow` 只做声明 + allowlist 检查；没有运行时申请、审批、临时授权。

所以答案是：**目前没有**。如果 CLI 被隐藏（插件只从 GUI/MCP/agent 触发），而项目 allowlist 又缺少某个能力，插件只能失败；没有办法让 Truss 向 agent/human 发起“是否允许”的请求。工作流 `decision` 节点只解决工作流暂停，不解决能力网关的授权。

## 目标

- 插件可以**请求**一个它已在 manifest 声明、但被当前项目/工作区 permissions 白名单拦下的能力；
- 宿主将请求以结构化 pending 记录暴露给外部（MCP / HTTP / GUI / CLI），由 policy 指定的 approver（agent 或 human）批准/拒绝；
- **默认拒绝**、manifest 是上限、不自动授权、不绕过项目静态策略；审批有审计、时限和范围；
- 不依赖可见 CLI 也能审批：host 是审批状态的中介，MCP/HTTP/GUI 是第一等通道，CLI 只是其中一个客户端。

## 备选方案

| 方案 | 说明 | 取舍 |
|---|---|---|
| A. 继续只靠静态 `project.json permissions` | 权限在启动前配好 | 安全简单，但 agent/GUI 会话中缺权限无法继续；拒绝 |
| B. 插件直接询问 agent/LLM 平台 | 插件自带弹窗/请求 | 跨宿主耦合、插件可绕过 host 审计、不可移植；拒绝 |
| C. **host 中介的 PendingApproval + 多通道响应（采用）** | 插件向宿主申请；宿主登记、暴露、审批；审批后限范围放行 | 需要新 API/状态/审计，但安全边界与 GUI/CLI 无关 |
| D. 运行时审批直接写回 project.json 永久扩容 | 简单持久 | 授权扩散、难回收、易被 agent 过度批准；拒绝（持久授权仍需人工编辑配置） |

## 决策

### 1. 申请资格与策略

- 插件只能请求**manifest 已声明**的能力；请求未声明能力仍直接 `ErrDenied`（请求本身不能扩大 manifest）。
- 项目/宿主策略决定是否允许运行时申请及默认审批者，默认关闭/拒绝；建议字段类似（名字实现时定稿）：
  ```json
  "approvals": {"enabled": true, "approver": "agent"} // agent | human；缺省 human
  ```
- 请求 API（SDK：`sdk.RequestPermission(ctx, capability, reason)`；宿主：`POST /v1/permissions/request`）由插件令牌认证身份；请求体含 capability、reason、目标逻辑根/资源摘要、（可选）建议 scope；不能携带自述 plugin 身份。
- 请求本身不执行任何被请求的操作；只登记 `PendingApproval`。重复/恶意请求按插件/run 限流，保留上限。

### 2. PendingApproval 与暴露通道

```json
{
  "id": "apr-...",
  "plugin": "github.com/timeooout/example",
  "capability": "fs.write",
  "reason": "需要写入生成的 docs 输出",
  "runId": "...",
  "requestedAt": "...",
  "expiresAt": "...",
  "status": "pending" // pending / approved / denied / expired / consumed
}
```

- 宿主在内存/运行时状态保存 pending approval（带 TTL；host 重启不恢复，按拒绝处理）。
- 暴露：
  - HTTP（admin token）：`GET /v1/approvals?status=pending`、`POST /v1/approvals/{id}/decision` `{decision:"approve"|"deny", scope:"once"|"run", reason?}`；actor 由宿主凭据派生（admin/project token → agent，`X-Truss-Approval-Token` → human），请求体 `by` 不再作为权限依据；
  - MCP（`-allow-write` 写工具）：`approval_list`（或复用 run_get pendingApprovals）、`approval_answer`；
  - CLI（CLI 可见时方便）：`truss approval list|show|approve|deny <id> [--scope once|run]`；
  - 活动 workflow run 的 `run.json` 增加 `pendingApprovals`（或通过 `run get` 看到），让只通过 `workflow_run` / MCP 驱动 agent 的会话也能发现；
  - GUI 后续把 pending approval 做成与 `decision` 同一“待处理”面板。
- 审批动作必须显式 `approve` 或 `deny`；未响应到 `expiresAt` 自动 `expired`（拒绝）。agent 只有在策略 `approver` 允许时才能批准；插件自己永远不能审批自己的请求。

### 3. 授权范围（最小权限）

- `once`：仅下一次匹配 plugin + capability + runId 的 capability 调用放行，消费后状态 `consumed`；
- `run`：在当前 run 生命周期（或直到租约过期）内放行该 plugin 的该 capability；run 结束/取消即失效；
- 不把运行时批准写回 `project.json`；要持久授权，由人显式修改项目 permissions（审计中说明）。
- 审批不改变 manifest 声明集合；只对已声明能力做额外放行。

### 4. 与 workflow decision 的关系

- `decision(agent|human)` 是**工作流作者定义的业务问题**（暂停一个节点，输出成为节点输出）；
- PendingApproval 是**能力网关的安全审批**（可发生在任意插件调用中，不限于 workflow 节点）；两者共用“宿主生成 pending → 外部回答 → 审计 → 继续/重试”的交互模式，但不混为同一个对象。
- 第一版不做自动挂起/恢复任意插件调用；插件收到 `approval_required`（含 approvalId）后可在同一 run 内轮询状态，批准后重试原始能力调用。是否由 workflow 引擎自动等待/重试由后续决定，避免把安全审批和业务并行语义混在一起。

### 5. 审计与不足

- 每次 request / approve / deny / expire / consume 都写入日志事件（plugin、capability、scope、approver、runId、理由）；`status`/日志可查；
- 审批不会覆盖 project/workspace 的静态白名单；project permissions 仍然是启动时策略，运行时的额外放行仅限上述瞬时范围；
- 若没有外部 approver（无 GUI/MCP/CLI），请求到期即拒绝；不阻塞宿主主循环。

## 影响 / 实施顺序（后续代码）

1. capability/policy：PendingApproval 类型、请求登记、作用域检查、TTL/限流、审计；
2. HTTP：`/v1/permissions/request`（插件令牌）+ `/v1/approvals*`（admin）+ run record 的 pendingApprovals；
3. SDK（Go/Python/wasm）：`RequestPermission` 或 `ErrApprovalRequired` 结构化返回；不破坏已有 deny 语义；
4. MCP（写工具）：`approval_list` / `approval_answer`；CLI `truss approval`；
5. 测试：未声明仍拒绝、manifest 上限、默认关闭、agent/human 权限范围、once/run 消费、过期/重启、审计、并发；
6. 文档：`docs/twc-schemas.md`、`docs/sdk-capabilities.md`、`docs/mcp.md`、`docs/cli.md`，以及 hook/human 交互说明。

## 后果

- CLI 不可见时，插件仍可通过宿主向 agent/human 请求权限；MCP/HTTP/GUI 是正式审批通道，CLI 不再是唯一途径。
- 权限默认拒绝和“manifest 是上限”的安全边界不被破坏；运行时审批只做临时、可审计的显式放行。
- 仍未做的持久授权/路径级细粒度审批、自动挂起恢复能力调用，留作后续；本决策先保证有安全、可观测的申请/回答闭环。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
