# 0058 · 项目路径默认 toolchain 自动下载实测

```truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0058",
  "title": "项目路径默认 toolchain 自动下载实测",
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

用 `.scripts/e2e_python_default_toolchain.py`，从仓库根目录（不设 `TRUSS_PYTHON`、PATH 去掉 WindowsApps 的 Python 假别名、不传 `-data`）启动真实 `truss.exe`：

- 进程数据目录 = 项目路径下的 `.truss`；
- 安装一个 Python `Storage` 插件并 `POST /v1/project/run`；
- 宿主自动下载 Python → **`E:\TimeOoout\.Projects\Truss\.truss\.toolchain\python\3.12.10\python.exe`** 存在；
- 该解释器 `--version` = `Python 3.12.10`；
- 工具输出 `{"text":"toolchain-ok","echo":{"x":"hello"}}`，E2E 通过；测试插件随后通过 `DELETE /v1/plugins/{id}` 卸载清理。

因此默认落盘路径已实测为 **`<dataDir>/.toolchain/python/3.12.10/python.exe`**（项目根 cwd 下默认 dataDir=`./.truss`），不是 `.cache`。

## 背景

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 备选方案

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 决策

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）

## 后果

（历史迁移：原记录未单列此节；保留原有决策正文，后续可补充。）
