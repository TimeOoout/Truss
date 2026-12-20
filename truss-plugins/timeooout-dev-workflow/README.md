# dev-workflow Python 插件（自举）

把 Truss 仓库当前的 workflow 节点（project-check / go-test / go-vet / cross-build / doc-sync）用 Python 插件工具实现，走 Truss 的 `truss build --target=python` → 安装 → `truss run .` 自检。

- 工具会从插件进程 cwd 向上查找 `truss.project/`，在项目根运行 Go 命令；
- `truss_sdk.py` 由 `buildPython` 自动注入（CR-142），无需手工复制；
- 安装：先启动宿主，然后 `truss build --target=python --install --dir truss-plugins/timeooout-dev-workflow`（CLI 参数见 `truss build -h`）；
- 本项目 `truss.project/project.json` 的 `plugins` 与 `workflows/default.json` 已改为引用 `github.com/timeooout/dev-workflow@1.0.0`。
本地验证：需让宿主进程的 PATH 能找得到 go（CI 的 setup-go 已满足）；否则 Python 插件 subprocess 会 WinError 2。

仓库级的辅助脚本也随本插件维护（`scripts/` 子目录，不随 Python 插件包分发）：

- `scripts/repo_workflow_selfcheck.py`：构建并安装 `dev-workflow` 与 `site-workflow`，在隔离的临时宿主里跑默认 workflow；
- `scripts/roundselfcheck/`：CI 的 round start → selfcheck → round finish 驱动；
- `scripts/build_template_dist.py`：生成本地 dist 模板分发包。
- `scripts/cr_ledger.py`：CR 单一事实源 `.codereview/ledger.json` 的 `render` / `check` / `show CR-xxx`。

```powershell
.venv\Scripts\python.exe truss-plugins\timeooout-dev-workflow\scripts\repo_workflow_selfcheck.py
go run ./truss-plugins/timeooout-dev-workflow/scripts/roundselfcheck
.venv\Scripts\python.exe truss-plugins\timeooout-dev-workflow\scripts\build_template_dist.py <version>
.venv\Scripts\python.exe truss-plugins\timeooout-dev-workflow\scripts\cr_ledger.py check
```
