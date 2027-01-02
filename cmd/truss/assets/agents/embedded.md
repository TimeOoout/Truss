## 开发模式：embedded（功能性嵌入开发）

本项目是宿主应用，Truss 作为内嵌运行时存在；宿主边界优先于 Truss 内部约定。

- 宿主是主体，Truss 是内嵌运行时；功能通过插件作为运行时扩展点随宿主分发。
- 只通过公开 API / CLI / HTTP / MCP / SDK 使用 Truss，**不能 import Truss `internal/` 实现**，也不依赖 dataDir 的私有文件格式；需要进程内嵌入时等待公开的 `embed`/`runtime` 契约包。
- 修改 Truss 版本 pin、适配层、宿主启动入口或 dataDir 策略前，先与用户确认并在 `.devnote/` 记录；宿主代码改动与 Truss 内嵌内容改动分开评审。
- 宿主内部架构、注释风格、schema 由开发者自己决定，不套用 framework 的插件 schema/文件拆分/注释细则；公共 round、hook、workflow、CR、devnote 流程照常使用。
- 不 fork Truss 内部实现，不把宿主密钥/用户数据打进插件包。
- 按可用能力运行 embed smoke 与版本 pin 检查；运行期 smoke 尚未实现时，不伪造运行期验收。
