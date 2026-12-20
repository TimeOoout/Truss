# dev-workflow Python 插件（自举）

把 Truss 仓库当前的 workflow 节点（project-check / go-test / go-vet / cross-build / doc-sync）用 Python 插件工具实现，走 Truss 的 `truss build --target=python` → 安装 → `truss run .` 自检。

- 工具会从插件进程 cwd 向上查找 `truss.project/`，在项目根运行 Go 命令；
- `truss_sdk.py` 由 `buildPython` 自动注入（CR-142），无需手工复制；
- 安装：先启动宿主，然后 `truss build --target=python --install --dir plugins/dev-workflow`（CLI 参数见 `truss build -h`）；
- 本项目 `truss.project/project.json` 的 `plugins` 与 `workflows/default.json` 已改为引用 `github.com/timeooout/dev-workflow@1.0.0`。
本地验证：需让宿主进程的 PATH 能找得到 go（CI 的 setup-go 已满足）；否则 Python 插件 subprocess 会 WinError 2。

