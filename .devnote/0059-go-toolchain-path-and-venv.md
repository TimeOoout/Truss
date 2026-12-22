# 0059 · Go toolchain 路径对齐 Python + M11 venv / 依赖自检

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0059",
  "title": "Go toolchain 路径对齐 Python + M11 venv / 依赖自检",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已落地（`v2.1.0-alpha`）

## Go toolchain 路径

与 Python 的 `<toolchainRoot>/python/<version>/...` 对齐：
Go 改为 **`<toolchainRoot>/go/<version>/go/bin/go(.exe)`**，归档缓存 `<toolchainRoot>/go/<archive>`；
新增 `toolchain.GoBinary(root, version)`。旧布局 `<root>/<version>/...` 不迁移，会自动重新下载/解压（`ensure` 找不到新路径时按正常流程下载）。

## M11 venv / pip/uv 依赖自检

- manifest / plugin.json 新增可选 **`python`**：`{"requiresPython": ">=3.12,<4", "dependencies": ["<PEP508/ wheel 路径>", ...]}`；
  `build --target=python` 会把 plugin.json 的 python 字段带入清单；
- 启动 mode=python 插件前（`app.preparePythonRuntime`）：
  1. 用 `python -c ...` 取版本，检查 `requiresPython`（支持逗号 AND、`>= <= == != > < ~=`；单段版本如 `<4` 也可）；
  2. `dependencies` 非空时在 **`<data>/.venv/<name>-<version>`** 建独立 venv：
     - `python -m venv --without-pip <venvDir>`（避开 ensurepip 在受限环境的临时目录权限问题）；
     - 用 base Python 的 `pip --python <venvPy> install -r <requirements>`（`TRUSS_UV` 显式设置时用 `uv pip install --python ...`）；
     - 写 `.truss-venv.json` stamp（Python 版本 + requirements 哈希）；
  3. 每次启动都通过 `pip --python <venvPy> check`（或 `uv pip check --python`）自检依赖一致性；stamp 不一致/损坏/自检失败会重建 venv；stamp 一致且自检通过则复用；
  4. 命令的 TEMP/TMP/TMPDIR（以及 `UV_CACHE_DIR`）指到 venv 目录下 `.tmp`，避免受限宿主临时目录写失败；requirements 文件也写在 `.tmp`。
- **embeddable Python 限制**：当前 toolchain 自动下载的是 Windows embeddable zip，**不含 venv/ensurepip/pip**；声明了 `dependencies` 时会返回明确错误，提示安装完整 Python 并设置 `TRUSS_PYTHON`。只有标准库依赖的插件继续可直接用托管 embeddable Python。
- 测试：`TestPythonVersionSatisfies`；`.scripts/e2e_python_venv.py` 用完整 Python + 手工 wheel 跑
  `truss build --target=python`（plugin.json 带 python.dependencies）→ install → project/run：
  工具内 `import demo_pkg` 输出 `wheel-ok`，venv 落在 data 的 `.venv/e2e-py-venv-1.0.0`（含 `Scripts/python.exe`）。
- 未做/未验证：`TRUSS_UV` 的 uv 安装路径未实测（本机 PATH 有 uv，但默认只用 pip，uv 需显式设置）；pip 联网安装未测（E2E 用本地 wheel）。

全量 **348 pass（273 顶层 + 75 子测试，1 skip）**，release 12,182,016 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
