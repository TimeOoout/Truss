# 00 · 评审时的项目理解（Context）

> 这不是规格，也不是决策；只是让上一个会话快速对齐“评审时我理解的 Truss 是什么状态”。

---

## 1. 定位

Truss 是**面向 LLM 生成插件的桌面插件宿主**，不是代码生成器：

- agent（DSH / Aider 等）负责生成插件包；
- Truss 负责接收、校验、自动修复、调度、运行；
- 产品形态最终是一个常驻后台的“软件中心”。

核心前提：**LLM 写的 manifest 不可信，普通用户修不了**。所以把“安装时校验 + 可修复性判定 + 带预算的图编辑修复”前置成调度链的一环。

一句话：**把插件清单当成一张可编辑的依赖图，用预算约束下的图编辑修复，把不可信声明变成可调度对象。**

---

## 2. 主链路

```text
agent 产出 plugin package（manifest.json + plugin.wasm / plugin.exe）
        │
        ▼
POST /v1/check     TrussGate：结构规则 M-xxx + 图规则 G-xxx
POST /v1/repair    TrussRepair：代价模型 5/3/2/1/1，贪心 → 前瞻 → 局部搜索
        │
        ▼
registry / scheduler（未实现）：Kahn 拓扑分层，同层并发
        │
        ▼
Runtime（未接入）：Native = wazero WASM；External = 子进程 + localhost HTTP
        │
        ▼
Bus（未实现）：消息路由 + 能力网关鉴权
```

---

## 3. 当前完成度（评审时）

| 层 | 位置 | 状态 |
|---|---|---|
| 入口/生命周期 | [main.go](../../cmd/truss/main.go)、[app.go](../../internal/app/app.go) | 壳和监听/优雅关闭可用；无测试，无调度 |
| HTTP 契约 | [router.go](../../internal/httpapi/router.go)、[check.go](../../internal/httpapi/check.go)、[repair.go](../../internal/httpapi/repair.go) | `/healthz`、`/v1/check`、`/v1/repair` 可用；`/v1/plugins` 空占位 |
| 清单/结构规则 | [manifest.go](../../internal/manifest/manifest.go)、[version.go](../../internal/manifest/version.go) | M-001～M-015、C-001～C-003、版本范围解析 |
| 图算法 | [graph.go](../../internal/graph/graph.go) | Build / Layers / SCC / Cycles / Phantoms，纯函数 |
| 图规则 | [gate.go](../../internal/gate/gate.go) | G-001～G-006，结构化诊断 + `unverified` |
| 修复 | [plan.go](../../internal/repair/plan.go)、[repair.go](../../internal/repair/repair.go)、[search.go](../../internal/repair/search.go) | 代价模型、候选、贪心/前瞻/局部搜索、`Optimal` 对照 |
| 运行时 | [runtime.go](../../internal/runtime/runtime.go)、[exec.go](../../internal/runtime/exec.go) | External 子进程已实现，**未接入 app/scheduler** |
| 演示页 | [index.html](../../internal/httpapi/web/index.html) | `go:embed` 单页，只走 check/repair |
| 文档/决策/踩坑 | [manifest.md](../../docs/manifest.md)、[repair-eval.md](../../docs/repair-eval.md)、[.devnote](../../.devnote/README.md)、[.debug](../../.debug/README.md) | 规格、ADR、调试记录质量高 |
| 脚本 | [scripts](../../scripts/format_docx.py) | 申报书排版的一次性工具，不属于 Truss 核心 |

未实现：registry、scheduler、Bus/能力网关、Native WASM、`truss build`、安装/调用/SSE、托盘、产品 UI。

---

## 4. 关键设计约束（从代码/文档读到的）

- `declared` 是可修改的声明；`observed` 是构建期“事实”，Gate 只读；
- 插件节点是 `name@version`；边方向是“依赖方 → 被依赖方”；硬依赖进入 Kahn 分层，软依赖不阻塞启动；
- 修复代价：drop-hard=5、drop-soft=3、change-version=2、add-edge=1、add-capability=1；
- `internal/graph`、`internal/gate`、`internal/repair` 不 import 网络/进程/WASM，保证毫秒级测试；
- 输出结构化 `Violation`（ruleId/severity/path/message），供人和 LLM 使用；
- 零第三方依赖，release 构建约 7 MB，单个 exe。

---

## 5. 本次评审的边界与假设

- 基线 `5fb673d`；工作区有未提交修改 `cmd/truss/main.go`（见 CR-021）。
- 只读评审，未渲染页面，未修改源码/现有文档。
- External 运行时存在但没接入 `app`；Native/WASM 不存在。
- `truss build` 不存在，所以 `observed` 目前没有可信的生产者。
- 三个语义决策（软依赖/onFailure、结构可修复性、observed 信任）按用户要求保留，见 [05-open-decisions.md](05-open-decisions.md)。

---

## 6. 为什么这些发现重要

算法层本身不是主要风险。真正会让项目“看起来有保证、实际上没有”的是：

1. **API 把 0 当零预算**，修复成功却报不可行；
2. **重复/`null` 输入**没有结构化诊断，LLM 拿不到反馈；
3. **文档说可修复/可信/有超时**，代码里对应保证还没落地；
4. **External 运行时**没有沙箱、没有真正的 Health 超时、没有响应上限；
5. **`observed` 是自述的**，却被当作阻塞/修复依据。

这些不需要改图算法，但会直接影响论文实验的可信度和产品演示的可用性。
