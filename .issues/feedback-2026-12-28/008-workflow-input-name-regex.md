# 008 · workflow 的 input 名必须满足 nameRE，camelCase 会被拒

**场景**：给 `profile-write` 写输入 `displayName`。

**踩到的**：
- `truss project check .` 报 `error P-030 workflows/profile-write.json#inputs.displayName: input 名必须是 nameRE`。
- 文档的 WorkflowDAG 表里只写了「`inputs` map」，没写 input 名必须匹配 `nameRE`（看着像 `[a-z][a-z0-9_]*` 一类，camelCase 不行）。改叫 `display_name` 后再在节点里映射到插件字段 `displayName` 就好了。

**期望**：`docs workflow` 的 inputs 一节把命名规则（正则）补出来；或者报错信息里把允许的格式/示例写上。
