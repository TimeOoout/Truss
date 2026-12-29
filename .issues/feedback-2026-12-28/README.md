# Truss 使用反馈（issues）

> 这里记在搭 `lienis-memory`（记忆库）时用 Truss 遇到的不顺手、文档没写清、需要翻 `E:\TimeOoout\.Projects\Truss` 源码才确认的地方。
> 每条一个文件；发现新的就往下编号。

| 编号 | 一句话 |
|---|---|
| [001](001-plugin-json-source-schema.md) | 写 Python 插件时 `plugin.json`（构建源清单）的字段没有文档，只能翻源码 |
| [002](002-truss-sdk-file-location.md) | `truss_sdk.py` 从哪来没写清，只能从已安装的 builtin 插件里抄 |
| [003](003-plugin-call-project-root-unavailable.md) | `truss plugin call` 单独调用时 `project:` 逻辑根不可用 |
| [004](004-reinstall-same-version-M016.md) | 同版本重装插件报 M-016，必须先升版本号 |
| [005](005-twc-context-project-token-access-denied.md) | `trc context` 报 `project.token: Access is denied.`，但 `round start` 能成功 |
| [006](006-inputs-file-bom.md) | `truss run --inputs-file` 的 JSON 不接受 UTF-8 BOM |
| [007](007-plugin-uninstall-needs-uuid.md) | `truss plugin uninstall` 只认 UUID，用名字会被说「未安装」 |
| [008](008-workflow-input-name-regex.md) | workflow 的 input 名要满足 nameRE，camelCase 不行但文档没写 |
| [009](009-update-renames-truss-exe.md) | 更新后 `truss.exe` 被改名，旧命令全部找不到程序 |
| [010](010-state-files-access-denied-after-update.md) | 升级后状态文件写入 `Access is denied`，错误却提示「项目 token 不可用」 |
| [011](011-plugin-registry-lost-after-index-reset.md) | 插件注册表索引丢失后不会自动重扫，插件全变 pending |
| [012](012-project-state-dir-delete-denied.md) | 项目状态目录带删除拒绝，常规移动/删除都失败 |
| [013](013-python-plugin-console-windows.md) | Python 插件子进程在 Windows 上弹出控制台窗口 |
| [014](014-no-custom-plugin-launch-args.md) | 无法给插件自定义启动参数（解释器/命令/参数） |
