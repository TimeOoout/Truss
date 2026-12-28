# 001 · Python 插件的 `plugin.json`（构建源）字段没有文档

**场景**：写 `lienis-memory` 的 Python 插件，准备 `truss build --target=python`。

**踩到的**：
- `truss docs plugin` 讲的是成品包的 `manifest.json`（`apiVersion` / `declared` / `observed`），没讲**构建源目录里的 `plugin.json`** 长什么样。
- 在下按 manifest 的 `declared` 形状写 `mode`、`sdk`，`truss build` 报：

  ```
  build: plugin.json 解析失败: json: unknown field "mode"
  ```

- 后来翻了 Truss 项目原目录（`E:\TimeOoout\.Projects\Truss`）的 `internal/platform/build/assemble.go` 的 `pluginMeta` 结构体，才知道构建源 `plugin.json` 只有：`name / version / publisher / license / requiresTruss / metadata / dependencies / capabilities / tools / ui / cache / stage / codename / environments / python / config` —— 没有 `mode`、`sdk`（那是构建期自己写的）。
- 还有一条容易踩：PowerShell 5 的 `Set-Content -Encoding UTF8` 会写 BOM，`truss build` 解析 JSON 报 `invalid character '\ufeff'`。要用无 BOM 的 UTF-8。

**期望**：`truss docs plugin` 里补一节「构建源 `plugin.json`」——字段表 + 最小 Python 例子，并提示不要写 `mode`/`sdk`。
