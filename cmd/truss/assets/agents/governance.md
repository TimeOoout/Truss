## 开发模式：governance（辅助性开发）

本项目保留自己的技术栈、构建和运行时，Truss 只在开发/治理期提供约束。

- 沿用原项目已有的代码规范、架构与评审习惯；没有配置的领域由开发者自行决定，不主动套用 framework 的插件/schema/注释/导出细则。
- Truss 只在开发/治理期存在：不把 Truss 运行时或 SDK 引入生产，不调用 Truss 宿主，不把 Truss 作为部署前提；插件只作为开发/CI 检查工具，不随生产发布。
- 按开发者配置的 `truss.project/architecture.json` 与 workflow 执行 round、hook、检查和 CR；公共的 devnote/CR/文档同步流程照常可用。
- 新 governance 项目的 default workflow 含 `mode-boundary`（无 governance 配置时直接通过）；旧项目或自定义模板若缺该节点，`truss project mode governance` 会提示补齐，否则 `governance.forbidTrussRuntime` 配置不会被执行。
- 若在 `architecture.json` 中显式开启 `guards`（决策记录或大改 CR 门禁），遵循 framework overlay 的决策/CR 流程说明（opt-in）；framework 的强制模板规则默认不启用。
- 如果某个插件或能力需要进入生产运行时，提醒用户切换开发模式（framework 或 embedded）并在 `.devnote/` 记录决策，而不是继续挂在 governance 下。
