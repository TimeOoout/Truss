# 0028 · M21 续：安装容忍缺依赖，启动做激活检查

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0028",
  "title": "M21 续：安装容忍缺依赖，启动做激活检查",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（已实现于 `v2.0.0-alpha`）
> 前置：`.devnote/0015-collaboration-runtime.md`（v2 决定：安装不做依赖闭包检查，激活时检查）

## 决定

### 1. 安装期：允许缺硬依赖

- `gate.CheckInstall(ms)`：在完整 `gate.Check` 的结果上，**移除** G-002（幻影/缺依赖）与 G-003（版本不满足）的
  error 级诊断（软依赖的 warning 保留）；其余规则（M-*、G-001 环、G-004/5/6 等）照旧阻塞；
- `registry.Install` 改用 `CheckInstall`；**依赖环、隐藏依赖、能力越权等仍会在安装期被拒**；
- 已验证：装一个依赖 `ghost` 的插件成功并留下安装记录。

### 2. 启动/激活期：依赖闭包检查

- `scheduler.WithDeferredDependencyCheck()`：在 `scheduler.New` 中，若阻塞诊断只剩 G-002/G-003，不再让整个调度器构造失败；
- `blockedByDeps(manifests)` 计算**硬依赖闭包**（含传递依赖：依赖的候选全部被阻塞也算不可用），
  返回插件 nodeID → 原因；
- 被阻塞的插件以 `StateFailed`（`Runtime=nil`，不启动）留在调度器里，状态接口能看到失败原因；
  其它插件照常按层启动；缺软依赖不影响启动（只有 hard 才阻塞）；
- 其它阻塞违规（环、隐藏依赖、能力越权等）仍让 `New` 返回错误；
- app 的 stack 启用该选项。

### 3. 边界

- `scheduler.New` 的默认行为不变（不带选项时缺依赖仍直接拒绝）——给直接调用者保留严格模式，测试也保留该断言；
- "打开插件 = 启动其依赖闭包"的**按需启动**尚未实现：目前启动时仍启动全部已安装插件，缺依赖的被标 failed；
- 激活期依赖检查目前只看**已安装清单**；项目 `activate` 的闭包检查（项目引用 + 安装集合）留给 M21 后续；
- 被阻塞插件不会出现在 `/v1/plugins` 的可用列表但会出现在 `/v1/plugins/status`（failed + error）。

## 影响

- `internal/gate/gate.go`：新增 `CheckInstall`；`internal/registry/registry.go` 改用；
- `internal/scheduler/scheduler.go`：`WithDeferredDependencyCheck` + `blockedByDeps`；`internal/app/stack.go` 启用；
- 测试：registry 改为验证"缺依赖允许安装 / 环仍拒绝"；scheduler 新增 `TestDeferredDependencyCheck`。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
