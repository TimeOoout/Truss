# 007 · `truss plugin uninstall` 只认 UUID，用名字会说「插件未安装」

**场景**：清理测试插件 `build-exp`，`truss plugin list` 里能看到它，于是跑 `truss plugin uninstall build-exp`。

**踩到的**：
- 报 `registry: 插件未安装: build-exp`（用 `github.com/timeooout/build-exp` 也一样）。
- 最后是用 `plugin list` 里的 `id`（UUID，如 `01a2bd10-…`）才卸载成功。文档没写 uninstall 该传哪个标识。

**期望**：`truss help plugin` 里写清 uninstall 的参数（id/npm 式名字？），或者 uninstall 同时接受 name / publisher/name / UUID。
