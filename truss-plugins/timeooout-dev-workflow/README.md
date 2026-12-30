# dev-workflow Python 插件（自举）

把 Truss 仓库当前的 workflow 节点（project-check / go-test / go-vet / cross-build / doc-sync）用 Python 插件工具实现，走 Truss 的 `truss build --target=python` → 安装 → `truss run .` 自检。

- 工具优先使用宿主注入的 `TRUSS_PROJECT_ROOT`（或工具调用参数 `projectRoot`），再从 cwd / 插件安装路径向上查找 `truss.project/`，在项目根运行 Go 命令；宿主 dataDir 位于仓库外时也能工作；
- `truss_sdk.py` 由 `buildPython` 自动注入（CR-142），无需手工复制；
- 安装：先启动宿主，然后 `truss build --target=python --out .truss/.temp truss-plugins/timeooout-dev-workflow`，再 `truss plugin install .truss/.temp/dev-workflow-python.zip`（同版本重装用 `--replace`；CLI 参数见 `truss build -h` / `truss plugin install -h`）；
- 本项目 `truss.project/project.json` 的 `plugins` 与 `workflows/default.json` 引用 `github.com/timeooout/dev-workflow@1.0.1`。
本地验证：需让宿主进程的 PATH 能找得到 go（CI 的 setup-go 已满足）；否则 Python 插件 subprocess 会 WinError 2。

仓库级的辅助脚本也随本插件维护（`scripts/` 子目录，不随 Python 插件包分发）：

- `scripts/repo_workflow_selfcheck.py`：构建并安装 `dev-workflow` 与 `site-workflow`，在隔离的临时宿主里跑默认 workflow；
- `scripts/roundselfcheck/`：CI 的 round start → selfcheck → round finish 驱动；
- `scripts/build_template_dist.py`：生成本地 dist 模板分发包。

```powershell
.venv\Scripts\python.exe truss-plugins\timeooout-dev-workflow\scripts\repo_workflow_selfcheck.py
go run ./truss-plugins/timeooout-dev-workflow/scripts/roundselfcheck
.venv\Scripts\python.exe truss-plugins\timeooout-dev-workflow\scripts\build_template_dist.py <version>
```

CR 台账工具是独立插件 `truss-plugins/timeooout-cr-ledger/`（独立 render/check/show；当前 `cr` 流未引用，改 ledger 后直接运行），不属于本插件。
