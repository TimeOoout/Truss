# 2026-12-11 评审结果处理记录

> 处理时间：2026-12-11
> 基线：`5fb673d` → 处理后提交见文末
> 处理范围：R1（P0）+ R2（语义 D1/D3/D4）+ R3 部分（运行时加固）+ 2026-12-12 补充（CR-009/010/015）

---

## 一句话结论

4 条 P0 全部修复并有回归测试；D1/D3/D4 按「Kind 权威 / observed 来源标记 / 三档 status」落地；
D2 只做了**文档诚实化**（未实现的原语不再宣称可修复），操作原语本身留到下一轮。

---

## 逐条状态

| ID | 状态 | 说明 |
|---|---|---|
| CR-001 `budget:0` | **已修** | `Feasible()` 单点解释 0 = 不限预算；补 4 个用例 |
| CR-002 `Exec` 重启 panic | **已修** | 运行时改为一次性对象，失败后 `Start` 返回 `ErrNotRestartable`；回归用例覆盖 |
| CR-003 重复 / `null` | **已修** | 新增批次规则 `M-016`，带 `path`（`manifests[i]`）；`null` 不再 500 |
| CR-004 文档说可修实际修不了 | **部分** | 文档改为「只有实现过的才标可修复」；M-008/9/11/12/15 仍需原语，标注为不可自动修 |
| CR-005 软依赖/`onFailure` 未执行 | **已修（D1）** | `M-017` 强制 Kind 与 onFailure 自洽；G-002/G-003 严重级别按 Kind 决定 |
| CR-006 `unverified` 丢失 | **已修（D4）** | `/v1/repair` 返回 `unverified` 与 `status`（verified / structural_only / unverified） |
| CR-007 Health 不是真超时 | **已修** | 每次尝试用剩余时间派生 context；新增「只 accept 不响应」用例 |
| CR-008 响应/stdout 无上限 | **已修** | 健康响应 64 KiB、调用响应 8 MiB、上报地址单行 1 MiB 上限 |
| CR-009 版本规范化不一致 | **已修** | 解析改为严格；`manifest.NodeID` 统一节点标识；`applyOp` 找不到节点返回错误 |
| CR-010 HTTP 无请求超时 | **已修** | `http.Server` 补 Read/Write/Idle 超时与头部上限；单请求最多 512 份清单 |
| CR-011 External 信任边界 | **部分** | 已校验上报地址必须是回环地址；沙箱与环境隔离未做 |
| CR-012 `observed` 信任 | **部分（D3）** | 新增 `observed.source` + `M-018`；非 `build` 来源标 `unverified`；签名留 v2 |
| CR-013 批量诊断归属 | **部分** | 批次级已带 `manifests[i]`；逐条违规的归属字段未加 |
| CR-014 计划契约空洞 | **未处理** | 留 R4 |
| CR-015 `health.type` 被忽略 | **已修** | `http`/`call`/`tcp`/`none` 四种方式生效；`M-019` 校验配置完整性 |
| CR-016 M-007 名不副实 | **未处理** | 留 R4 |
| CR-017 文档漂移 | **部分** | 规则表、README、端口、运行状态已同步；其余按发现逐条修 |
| CR-018 实验统计口径 | **未处理** | 需先读 04 明细 |
| CR-019 测试缺口 | **部分** | 新增 16 个用例（批次、预算、语义、运行时加固） |
| CR-020 仓库卫生 | **已修** | `scripts/` 移出版本控制；`.codereview/` 加入 `.gitignore` |
| CR-021 监听地址 | **无需改代码** | 实际是 `127.0.0.1:7777`（端口改动是项目负责人的未提交修改，已随之提交）；绑定仍是回环 |
| CR-022 `/v1/plugins` 空占位 | **未处理** | 等 registry 落地 |
| CR-023 `manifest.Parse` 未用/尾随内容 | **未处理** | 留 R4 |

---

## 三个语义决策的落地

### D1 软依赖与 `onFailure` —— 选 A（Kind 权威）

- `hard` 只能 `abort`；`soft` 只能 `degrade` / `ignore`（省略等价于默认值）；
- 违反一致性 → `M-017`（error）；
- 图规则严重级别：硬依赖缺失 error，软 + degrade warning，软 + ignore 不报；
- 依赖成环（含纯软环）始终 error——环是结构缺陷，与强度无关。

**没有选 B（onFailure 权威）** 的原因：调度只按 Kind 分层、代价模型只按 Kind 定价，
让 onFailure 决定"是否必需"会造成「Gate 报 warning、调度却在等它」的割裂。

### D2 结构规则可修复边界 —— 只标实现过的

M-010（自依赖）走删边，已实现；M-008/M-009/M-011/M-012/M-015 需要新的操作原语，
v1 不宣称可修。M-011 明确不可自动修：非法版本范围无法推断作者意图。

### D3 `observed` 信任 —— 来源标记（v1）

`observed.source` ∈ {`build`, `runtime`, `self-reported`}；省略按 `self-reported`。
非 `build` 时规则照跑，但结果标 `unverified`。签名留 v2。

### D4 输出契约 —— 三档 `status`

`verified` / `structural_only` / `unverified`，保留 `feasible` 兼容旧调用方。

---

## 仍然开着的口子（按优先级）

1. **进程树终止**：`Kill()` 只杀直接子进程，插件再起的子进程会残留（Windows 尤其明显）。
2. **`Stop` 不能取消 `Start`**：`Start` 持有锁直到拿到地址或超时（默认 10s），关闭时可能卡住。
3. **D2 操作原语**：M-008/9/12/15 需要新原语才能自动修；文档已如实标注为不可自动修。
4. **CR-014 `Op.Fixes` 永远为空**：要么填上，要么删字段。
5. **CR-016 M-007**：只校验了 JSON 合法性，未校验 JSON Schema 语义。
6. **CR-018/019/022/023**：实验统计口径、测试缺口、`/v1/plugins` 占位、`Parse` 未使用。

---

## 验证

```text
go vet ./...      通过
go test ./...     107 个用例全过，约 1.2 秒
release 构建      7.04 MB（-trimpath -s -w）
```

复现本轮修复的关键探针：

| 场景 | 修复前 | 修复后 |
|---|---|---|
| 省略 budget 的修复 | `feasible:false`（ops 已执行） | `feasible:true, status:structural_only` |
| 重复清单 | `{"ok":false,"violations":[]}` | `M-016` + `path:manifests[1]` |
| `manifests:[null]` | HTTP 500 | HTTP 200 + `M-016` |
| 预算 1 修 5 的删边 | `feasible:false` | `feasible:false + budgetExhausted:true` |
