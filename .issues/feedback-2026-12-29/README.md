# Truss 使用反馈（issues）

> 这里记录在搭建 `lienis-site` 插件 UI、以及管理 Bot-Lienis 实例里误注册项目时，用 Truss 遇到的不顺手、文档没写清、需要翻源码才确认的地方。
> 每条一个文件；发现新的就往下编号。原文来自 `lienis-assistant/issues/`。

| 编号 | 一句话 |
|---|---|
| [015](015-mcp-doc-drift.md) | MCP 文档与代码实际暴露的工具不一致，未标注读写属性与 `-allow-write` |
| [016](016-mcp-plugin-discovery.md) | MCP 缺少插件发现接口（`plugin_list` / `plugin_describe`），只能猜工具名和参数 |
| [017](017-plugin-ui-sandbox-external-assets.md) | 插件 UI 的 sandbox iframe 用相对路径加载外部 CSS/JS 被 SameSite cookie 拦截返回 401；文档未写 503 starting 重试、两层返回体与 instances 结构 |
| [018](018-instance-missing-docs-project-api.md) | 实例/MCP 缺 docs 入口、缺项目注册列表/注销接口、前台宿主停止方式与 admin API 说明 |

处理结论见 [RESOLUTION.md](RESOLUTION.md)。
