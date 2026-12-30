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
| `e2e_workbench_browser.mjs` | 真实 Edge/Chromium CDP 冒烟：手工 token 登录、HttpOnly cookie、双语切换与 Build 只读页；需先启动宿主并设置 `TRUSS_URL` / `TRUSS_ADMIN_TOKEN`（可选 `TRUSS_E2E_BROWSER`） |

运行前先构建 `bin/truss.exe`（`go build -trimpath -ldflags "-s -w -X main.version=..." -o bin/truss.exe ./cmd/truss`），并设置需要的环境变量：

- `TRUSS_TEST_BIN`：truss.exe 路径（默认 `<repo>/bin/truss.exe`）
- `TRUSS_TEST_GO`：Go 可执行文件（默认 PATH 的 go，或仓库 `.goSDK/go1.27.5/bin/go.exe`）
- `TRUSS_PYTHON`：Python 解释器（venv / Python 默认脚本需要完整 Python）
- 某些脚本会读取 `TRUSS_TOOLCHAIN_DIR`；默认 toolchain 用项目 `.truss/.toolchain`。

脚本是手工 E2E 冒烟，不随 `go test ./...` 自动运行；执行 `python tests/e2e/e2e_wasm_smoke.py` 或 `node tests/e2e/e2e_workbench_browser.mjs` 等。
