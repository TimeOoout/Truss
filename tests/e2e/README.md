# Truss E2E 冒烟脚本

需要临时的本地环境（会写 `.cache/e2e-*`、启动 `truss.exe` 子进程，可能下载工具链/Python；不要在正式数据目录上跑）。

| 脚本 | 验证 |
|---|---|
| `e2e_wasm_smoke.py` | CLI build `--target=wasm` → install → project/run → wasm Echo |
| `e2e_python_smoke.py` | Python zip（含 truss_sdk.py）→ install → project/run → fs 能力 |
| `e2e_python_build_smoke.py` | CLI build `--target=python` → install → project/run |
| `e2e_python_default_toolchain.py` | 项目根默认 dataDir：自动下载到 `.truss/.toolchain/python/3.12.10`（需要 PATH 不命中可用 python、不设 TRUSS_PYTHON） |
| `e2e_python_venv.py` | plugin.json `python.dependencies` → venv + pip check + project/run（需要 TRUSS_PYTHON 指向带 venv 的完整 Python） |
| `e2e_template_workflow.py` | `truss project init` 模板 → 宿主 run check→fix→test |
| `e2e_python_call_bus.py` | 两个 Python 插件通过真实宿主验证 `sdk.call` 与 `bus.publish/subscribe`（需 PATH 可用的 Python，端口 17923） |
| `e2e_workbench_browser.mjs` | 真实 Edge/Chromium CDP 冒烟：默认本机免登录直接打开工作台（双语、Workflow 用途、Logs 双栏/解释/隐藏 HTTP、Hooks 分组宽编辑器、Workflow runs 摘要分页/详情按需加载/摘要未变跳过重绘、Build 只读页、本机模式标识/隐藏 Sign out）；`TRUSS_E2E_STRICT=1` 时验证严格模式登录页、管理员 token 登录与 Sign out。可选 `TRUSS_UI_PLUGIN=<短名>` 验证本机直接打开插件 UI。需先启动宿主并设置 `TRUSS_URL`；严格模式还需 `TRUSS_ADMIN_TOKEN`（可选 `TRUSS_E2E_BROWSER`） |

运行前先构建 `bin/truss.exe`（`go build -trimpath -ldflags "-s -w -X main.version=..." -o bin/truss.exe ./cmd/truss`），并设置需要的环境变量：

- `TRUSS_TEST_BIN`：truss.exe 路径（默认 `<repo>/bin/truss.exe`）
- `TRUSS_TEST_GO`：Go 可执行文件（默认 PATH 的 go，或仓库 `.goSDK/go1.27.5/bin/go.exe`）
- `TRUSS_PYTHON`：Python 解释器（venv / Python 默认脚本需要完整 Python）
- 某些脚本会读取 `TRUSS_TOOLCHAIN_DIR`；默认 toolchain 用项目 `.truss/.toolchain`。

脚本是手工 E2E 冒烟，不随 `go test ./...` 自动运行；执行 `python tests/e2e/e2e_wasm_smoke.py` 或 `node tests/e2e/e2e_workbench_browser.mjs` 等。

工作台 E2E 的两种宿主模式（运行前宿主需已注册至少一个项目，且该项目至少有一条 workflow 和至少一条 run；否则 Workflow/Logs/Hooks/Workflow runs 页面没有可验证内容；Truss 仓库自身作为已注册项目并跑过一次 workflow 即可）：

- **本机免登录（默认）**：启动宿主时不加 `-require-local-auth`，直接运行 `node tests/e2e/e2e_workbench_browser.mjs`；无需 `TRUSS_ADMIN_TOKEN`。
- **严格模式**：宿主以 `truss serve -require-local-auth` 启动，设置 `TRUSS_E2E_STRICT=1` 与 `TRUSS_ADMIN_TOKEN`（值来自 `<data>/admin.token`），脚本会验证登录页与 token 登录流程。
- 如需验证本机插件 UI 直开，安装一个声明了 `ui` 的插件，并设置 `TRUSS_UI_PLUGIN=<短名或 publisher/name>`；脚本会确认 `/ui/<插件>/` 壳页 iframe 能加载且无错误提示。
- 默认只要求 Workflow 页存在用途说明区域（缺失说明时显示“未填写用途说明”）；设置 `TRUSS_E2E_REQUIRE_DESCRIPTIONS=1` 会额外要求所有已注册 workflow 都已填写用途说明（Truss 仓库自身应满足）。
- 本脚本的 Edge 启动需要能创建本地进程/命名管道；受限沙箱下若 Edge 无法启动，可使用 `TRUSS_E2E_ATTACH=1` 接入已启动的调试浏览器，或在允许完整权限的终端运行。
