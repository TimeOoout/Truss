# 002 · `truss_sdk.py` 从哪来不明确

**场景**：写 Python 插件，`truss docs plugin` 写「打包：`truss build --target=python`（包含同目录 `truss_sdk.py`）」。

**踩到的**：
- 它只说「同目录的 `truss_sdk.py`」，没说这个文件**从哪拿**——`truss new project` 生成的骨架里没有；项目目录里也没有；官网/文档里没看见下载入口。
- 在下最后是 `truss plugin install --builtin dev-workflow` 之后，从
  `<data>/.plugin/github.com/timeooout/dev-workflow-1.0.1/truss_sdk.py`
  把 SDK 文件拷出来用的。还顺便从那个 `plugin.py` 学了 `serve(Plugin(name=..., tools=[Tool(...)]))` 的写法。

**期望**：文档里直接写清楚获取 `truss_sdk.py` 的办法（`truss sdk export`？内嵌解压？或者 `truss new plugin` 生成模板），或者 `truss build` 在源码目录缺 `truss_sdk.py` 时能给一句「从哪放」的报错提示。
