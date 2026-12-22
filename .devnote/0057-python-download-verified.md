# 0057 · Python 自动下载实测通过 + 嵌入式解释器 sys.path 修复

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0057",
  "title": "Python 自动下载实测通过 + 嵌入式解释器 sys.path 修复",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已验证（`v2.1.0-alpha`）

## 真实联网下载验证

用 `.cache/checkpy/main.go` 调 `toolchain.EnsurePython` 从 python.org 真实下载：

- 归档：`python-3.12.10-embed-amd64.zip`（固定版本 + 内置 SHA-256 校验通过）；
- 解压到 `<root>/python/3.12.10/python.exe`；
- `python.exe --version` → `Python 3.12.10`；`import json, urllib.request, http.server` 正常（stdlib 可用）。

之前 devnote 0047 的“本机无外网、未实际下载验证”已被本次实测取代。

## 发现的问题与修复

把 `TRUSS_PYTHON` 指向刚下载的 embeddable Python 重跑 Python build E2E 时，插件启动报
`ModuleNotFoundError: No module named 'truss_sdk'`：embeddable 发行包的 `python312._pth`
使解释器进入 isolated 模式，`PYTHONPATH` 被忽略，且不会把脚本所在目录加入 `sys.path`。

修复（`internal/runtime/python.go`）：启动参数改为用一段 `runpy` launcher：

```
python -c "import runpy,sys,os; sys.path.insert(0,os.path.dirname(os.path.abspath(sys.argv[1]))); sys.argv=sys.argv[1:]; runpy.run_path(sys.argv[0], run_name='__main__')" plugin.py [...]
```

- 把脚本目录加入 `sys.path`（`truss_sdk.py` 与 `plugin.py` 同目录可 import）；
- `sys.argv` 恢复为 `[script, runtime.args...]`；对普通完整 Python 同样可用；
- 重跑 Python build E2E（下载的 3.12.10 embeddable + `truss build --target=python` → install → project/run）通过：
  `hello-py`、`stat(size=8,isDir=false)`、`list=["e2e-py.txt"]`、`data_dir_set:true`、`config:{}`。

全量 **347 pass（272 顶层 + 75 子测试，1 skip；需 TRUSS_PYTHON 指向可用 Python）**，release 12,160,000 B。
未做仍包括 venv/pip/uv、Python call/总线 E2E、wasm 句柄 FS/配额、联网 go mod verify。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
