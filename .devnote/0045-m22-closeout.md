# 0045 · M22 收尾：CR 残留清理与 handler 测试

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0045",
  "title": "M22 收尾：CR 残留清理与 handler 测试",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已定（`v2.1.0-alpha`）

## 清理项

- **CR-099 附带**：`pluginconfig.Resolve` 查 `workspace.PluginDefaults` / `project.Plugins` 改为大小写不敏感匹配（`strings.EqualFold(strings.TrimSpace(k), PluginID(m))`）；补 `TestResolveCaseInsensitivePluginKeys`；
- **CR-104 附带**：`registry.ListReadOnly` 结果现在按 name / version 排序（与 `Registry.List` 一致）；
- **CR-108 残留**：新增 `TestPluginCallHandler`（`/v1/plugin/call` 缺失令牌 403、非法 JSON 400 不调用、深度 4 403、成功透传 caller/target/tool/depth/input）；
- 其余 CR-102/110 等仍按验收记录归属后续（M25 / 后续 CR）。

## M22 状态

`M22` 的核心交付已齐全：`sdk.Call`（plugin.call 宿主代理、依赖边、深度、审计）、`twc/planner` 契约 + 宿主适配（planTWC/HTTP/CLI/apply/provider 配置/激活检查）、SDK 事件总线 Publish/Subscribe。事件总线的通配符/历史重放/重试等扩展未做，作为后续增强，不阻塞 M22 完成。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
