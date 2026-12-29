# 016 · MCP 缺少插件发现接口（plugin_list / plugin_describe）

**场景**：接好 Truss MCP 后，想直接通过 MCP 知道每个插件装了哪些工具、每个工具要什么参数（input schema），而不是靠猜工具名或翻插件源码。

**踩到的**：
- MCP 目前只有通用的 `plugin_call`（要自己填 `plugin`、`tool`、`input`），没有列出插件/工具及 schema 的只读接口；
- 模型要调账本、日程这类插件工具时，只能先看项目文件或 `truss plugin call` 的报错来试参数名，容易调错；
- 文档给的 `truss plugin call` 用法与 MCP 的 `plugin_call` 也不同（后者不需要 `root` 参数），发现接口缺位时更难对照。

**期望**：在 MCP 增加只读的：
- `plugin_list`：列出已安装/按需可打开的插件及其版本、状态、暴露的工具名和简述；
- `plugin_describe`：给某个插件，返回每个工具的 `description` 与 `inputSchema`（至少覆盖 `plugin_call` 所需参数）。

（顺带把这两个工具写进 `docs/mcp.md`。）
