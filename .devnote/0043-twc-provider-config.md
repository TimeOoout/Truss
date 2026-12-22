# 0043 · TWC planner provider 的 workspace / 项目级配置

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0043",
  "title": "TWC planner provider 的 workspace / 项目级配置",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（已实现于 `v2.1.0-alpha`）

## 配置形状

项目 `project.json` 与工作区 `workspace.json` 均可选带：

```json
"twc": { "planner": "github.com/you/planner" }
```

- `twc` 为对象，`planner` 是 TWC planner 插件标识（插件短名或 `publisher/name`；宿主用最后一段作为调度器短名）；
- 严格 JSON：`twc` 内未知字段被拒；值必须非空、无空白、≤256 字节；
  - 项目规则 **P-020**（`project.json#twc.planner`）；
  - 工作区规则 **W-009**（`workspace.json#twc.planner`）；
- 这是**新增可选字段**，旧 project/workspace 文件不受影响（不会默认写入）。

## 优先级（`stack.resolveTWCProvider`）

```
请求显式 provider（HTTP / CLI）
  > 项目 project.twc.planner
  > 工作区 workspace.twc.planner
  > 环境变量 TRUSS_TWC_PLANNER
  > 空 → HTTP 400（ErrProviderRequired）
```

- HTTP `POST /v1/twc/plan` 不再在 handler 层强制 provider；provider 为空时交给 app 按上述顺序解析，仍未配置则返回 `400`（其他错误 409）；
- provider 规范化为插件短名（`publisher/name` → `name`，`scheduler.CallByName` 用短名）；
- 配置来源是**宿主启动时的活跃项目/工作区**（cwd 向上发现）；`-dir / apply` 指向其他项目时不会重新读该项目的 twc.planner（已知边界，和 permissions 同源问题）；
- CLI `-provider` 留空时同样走 config/env 解析（帮助文案更新）。

## 测试

- `TestResolveTWCProvider`：显式 > 项目 > 工作区 > env、provider 短名归一化、全空返回空；
- `TestTWCProviderValidation`（P-020）/ `TestWorkspaceTWCProviderValidation`（W-009）；
- 更新 `TestTWCPlanHandler`（缺 provider 由回调返回 `ErrProviderRequired` → 400）。

## 未做（M22 后续）

写回前的 `gate.Check` / activate 校验、provider 指到非已安装插件的诊断（执行计划时才会由 `CallByName` 报错）、其他 TWC 配置项（保留 `twc` 命名空间）。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
