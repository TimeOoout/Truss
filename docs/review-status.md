# 评审修复状态快照（2026-12-11，2026-12-12 更新）

> 对应版本：v1.0.9-beta.4（快照时刻；当前版本见 ROADMAP）

> **这是一份带日期的快照，不是当前状态。** 当前进度见 [ROADMAP.md](../ROADMAP.md)。
> 2026-12-12 更新：CR-009 / CR-010 / CR-015 已修复，未完成项从 9 条降到 6 条。

## 已完成

| 项 | 内容 |
|---|---|
| CR-001 | `budget: 0` 语义收口到 `Plan.Feasible()` 一处：0 = 不限预算 |
| CR-002 | `Exec` 改为一次性对象，启动失败后返回 `ErrNotRestartable`，不再 panic |
| CR-003 | 批次级规则 `M-016`：重复清单与 `null` 元素都有带 `path` 的诊断 |
| CR-006 | `/v1/repair` 返回 `unverified` 与 `status`（三档） |
| CR-005 | D1：`M-017` 强制 Kind 与 `onFailure` 自洽；图规则严重级别按 Kind |
| CR-007 | 健康检查按剩余时间派生 context，真正会超时 |
| CR-008 | 健康响应 64 KiB、调用响应 8 MiB、地址行 1 MiB 上限 |
| CR-009 | 版本解析改为严格（拒绝 `+`、空白、前导零）；新增 `manifest.NodeID` 统一节点标识；`applyOp` 找不到节点返回错误 |
| CR-010 | `http.Server` 补齐 Read/Write/Idle 超时与头部上限；一次请求最多 512 份清单 |
| CR-015 | `runtime.health.type` 真正生效：`http` / `call` / `tcp` / `none`；`M-019` 校验配置完整性 |
| CR-011（部分） | 上报地址必须是回环地址 |
| CR-012（部分） | D3：`observed.source` + `M-018`，非 `build` 来源标 `unverified` |
| CR-020 | `scripts/` 移出版本控制，`.codereview/` 加入 `.gitignore` |

## 未完成（按优先级）

| 优先级 | 项 | 影响 |
|---|---|---|
| 中 | **进程树终止** | `Kill()` 只杀直接子进程，插件再起的子进程会残留（Windows 明显） |
| 中 | **`Stop` 无法取消 `Start`** | `Start` 持有锁直到拿到地址或超时（默认 10s），关闭时可能卡住 |
| 中 | **D2 结构规则原语** | M-008/9/12/15 仍不可自动修（文档已如实标注，不再宣称可修） |
| 低 | CR-014 计划契约空洞 | `Op.Fixes` 永远为空；预算耗尽与不可修复在 API 层未完全区分 |
| 低 | CR-016 M-007 名不副实 | 只校验了 JSON 合法性，未校验 JSON Schema 语义 |
| 低 | CR-018/019/022/023 | 实验统计口径、测试缺口、`/v1/plugins` 占位、`Parse` 未使用 |

## 验收基线（快照时刻）

```text
commit          5300643（快照时刻，本文件随后续提交）
go vet ./...    通过
go test ./...   177 个用例全过（快照时刻）
release 构建    7.05 MB（快照时刻，-trimpath -s -w）
```

> 当前基线见 [ROADMAP.md](../ROADMAP.md) 顶部（2026-12-13：220 用例 / 8.52 MiB）；本块只保留快照日的数字，避免「旧快照 + 新数字」混在一起。
