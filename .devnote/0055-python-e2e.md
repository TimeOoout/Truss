# 0055 · Python SDK 真宿主 E2E + Python zip 附加脚本安装

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0055",
  "title": "Python SDK 真宿主 E2E + Python zip 附加脚本安装",
  "date": "2026-12-18",
  "status": "accepted",
  "milestones": [],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
```

> 日期：2026-12-18 · 状态：已通过（`v2.1.0-alpha`）

## 发现并修复的问题

首次用真实 Python SDK zip 跑 E2E 时，`import truss_sdk` 报 `ModuleNotFoundError`：`registry.InstallZip` 只读取清单声明的入口文件，zip 里的 `truss_sdk.py` 没被安装。

修复（`internal/registry`）：

- `Package` 增加 `Files map[string][]byte`；
- `parsePackage` 对 `mode=python` 收集额外的 flat `.py` 文件（忽略子目录文件，单文件 32MiB、总量 32MiB 上限）；
- `installOne` 把附加脚本以 0644 写进插件目录（拒绝含路径分隔符/与 manifest、入口同名的名字）；
- 新测试 `TestParsePackagePythonExtraFiles`。

## E2E 冒烟（`.scripts/e2e_python_smoke.py`）

手工 zip（`manifest.json` mode=python + `plugin.py` + `truss_sdk.py`）→ `POST /v1/plugins/install`（200 activated:true）→ 临时项目 `POST /v1/project/run`（真宿主 `truss.exe`，独立 data 目录）→ 单节点调用 Python `Storage` 工具：

- `write_file("plugin:data/e2e-py.txt","hello-py")` → `read_file` 得到 `hello-py`；
- `stat` → `{"isDir":false,"size":8}`；`list_dir` → `["e2e-py.txt"]`；`data_dir_set:true`；`config:{}`；
- 输出：`{"id":"py","status":"ok","output":{"text":"hello-py","stat":{...},"list":[...],"data_dir_set":true,"config":{}}}`。

这验证了 Python runtime + SDK extra file 安装 + 宿主能力网关（fs.read/write/stat/list）+ 工作流调用。
Python 的 `call` / 事件总线还没在这条 E2E 里覆盖；`truss build --target=python` 与 venv 仍待做。

测试基线：**347 pass（272 顶层 + 75 子测试，1 skip）**，release 12,152,320 B。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
