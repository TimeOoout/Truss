# 0056 · `truss build --target=python` + Python E2E

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0056",
  "title": "`truss build --target=python` + Python E2E",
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

- `internal/build` 新增 `TargetPython = "python"`：
  - 入口固定为源码目录的 `plugin.py`（不需要 Go 编译）；同目录其它 flat `.py`（如 `truss_sdk.py`）自动作为附加脚本打进 zip；
  - `AssembleWithFiles` 生成 `mode=python` 清单（runtime.command=plugin.py）、observed 记录 plugin.py 的 SHA-256/大小；未知目标错误包含 python；
  - 输出 `<base>-python.zip` + `<base>-manifest.json`；CLI `--target` 帮助更新。
- 与上一轮 `internal/registry` 的 Python 附加脚本安装配合：`truss build --target=python` 产出的 zip 可以直接安装并启动。
- **E2E 通过**（`.scripts/e2e_python_build_smoke.py`）：真实 CLI `truss build --target=python` → zip 4482 B → 宿主 install 200 activated:true → project/run → Python `Storage` 工具输出
  `{"text":"hello-py","stat":{"isDir":false,"size":8},"list":["e2e-py.txt"],"data_dir_set":true,"config":{}}`。
- 仍未做：venv / pip/uv 依赖安装与自检（当前用 `TRUSS_PYTHON`/托管/ PATH/自动下载的解释器，SDK 仅标准库）；Python `call`/事件总线 E2E 未测。

全量 **347 pass（272 顶层 + 75 子测试，1 skip）**，release 12,160,000 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
