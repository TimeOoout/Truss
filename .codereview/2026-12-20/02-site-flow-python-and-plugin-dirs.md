# 02 · page 流 / site-workflow / Python 工具链 / 插件目录改名

> 对应评审：[2026-12-20/README.md](README.md) · 评审版本：`v2.4.0-beta.1` · 基线 `154599e`

本文件覆盖本轮新增的 `truss-plugins/timeooout-site-workflow`（page 流用的 Python 插件）、
M11 收尾的 Python 归档解压改动，以及 `plugins/ → truss-plugins/`、`tools/ → 插件内 scripts/` 的改名核对。

---

<a id="cr-211"></a>
## CR-211 [P2] `site-workflow` 的 `find_root()` 靠进程 cwd 向上找 `truss.project`；`-data` 在仓库外时 page 流 site-build 失败

- **Severity**：P2（新 page 流在非默认数据目录下不可用）
- **Status**：代码阅读（路径推导确定）；未真机跑 MkDocs（需 `.venv`/网络）
- **Where**：[truss-plugins/timeooout-site-workflow/plugin.py:13-24](../../truss-plugins/timeooout-site-workflow/plugin.py#L13-L24)、[build_site.py:50-63](../../truss-plugins/timeooout-site-workflow/build_site.py#L50-L63)、[internal/runtime/exec.go 的 WorkDir 约定](../../internal/runtime/exec.go)

### 现象

`site-workflow` 的两个工具都不接收"项目根"参数（page.json 的节点也没有 `inputs`），
根目录是 plugin.py 自己猜的：

```python
# plugin.py:13-24
def find_root():
    """Find the repository root from the host cwd, then from the installed plugin path."""
    for start in (os.getcwd(), os.path.dirname(os.path.abspath(__file__))):
        cur = os.path.abspath(start)
        while True:
            if os.path.isdir(os.path.join(cur, "truss.project")):
                return cur
            ...
    return os.getcwd()
```

而宿主启动 exec 插件时把子进程的 **cwd（workDir）设为插件自己的产物目录**
（`<data>/.plugin/site-workflow-1.1.0`），不是项目根。`__file__` 也在同一安装目录里。

- 默认 `-data .truss`（在仓库内）时，从 `.truss/.plugin/site-workflow-1.1.0` 向上走能走到仓库根的
  `truss.project` → 能跑（ROADMAP 记录的 page 流全节点通过就是这种情形）。
- **数据目录在仓库外**时（CI/自检脚本用临时 data dir、`truss -data D:\...`、仓库把数据放 AppData…），
  两条起点都在 `<tmp>/…` 下面，走不到任何 `truss.project` → `find_root()` 兜底返回 `os.getcwd()`
  （插件安装目录）；随后 `build_site.py` 的 `_repository_root()` 要求同时有 `truss.project` **和** `mkdocs.yml`，
  在插件目录及其父链上都找不到 → `RuntimeError: cannot locate the Truss repository root for the documentation site`。
- 仓库自己的 `repo_workflow_selfcheck.py` 正是"临时 data dir"模式（脚本第 5 行说明），
  只是它目前只跑 `-workflow default`，没有跑到 page 流，所以没暴露。

### 建议

- 让 page 流的节点把项目根传进来（例如节点 `inputs: {"projectRoot": "..."}`，或宿主在调用插件时注入
  `TRUSS_PROJECT_ROOT` 环境变量——exec 插件本来就能拿到 `TRUSS_HOST_ADDR/TOKEN` 等）；
  `plugin.py` 优先用它，其次才回退 cwd/安装路径；
- 测试：`repo_workflow_selfcheck.py` 用临时 data dir 跑一次 `-workflow page`（或单元级：把 plugin 的
  cwd 设到临时目录，断言 find_root 仍得到仓库根/或明确报"缺项目根"而不是猜）。
- 顺带：`build_site.py` 的 `_repository_root` 已经支持 `TRUSS_SITE_ROOT` 环境变量覆盖（plugin.py 也 set 了），
  但 `find_root()` 没把它当作输入。

---

## 已核对通过

### Python 归档解压（`internal/toolchain/ensure.go` / `python.go`）

- 新增 `tar.TypeSymlink`：绝对链接名拒绝；`Clean(Join(父目录, Linkname))` 必须仍在 `dest` 内（相等或前缀 root+sep）；
  否则报"符号链接逃逸"。`os.Symlink` 失败会返回错误不静默。
- `normalizePythonLayout` 只移动 `dest/python/` 的直接子项再删空目录；旧布局（无内层 `python/`）直接 return。
  `EnsurePython` 校验 `bin` 存在，Archive SHA 固定（有 `verify`，命中已有归档时也校验）。
- 剩余非阻塞观察：`os.Symlink` 在 Windows 需要开发者模式/管理员；如果 Windows 的 tar.gz 归档里带符号链接，
  无权限用户会在解压阶段报错。本轮没有下载归档验证它是否含链接（E2E 由 `TRUSS_TEST_WINDOWS_PYTHON=1` 门控、本机未跑）。

### `site-workflow` 插件本体

- `plugin.json`：`publisher=github.com/timeooout`、`name=site-workflow`、`version=1.1.0`，两个工具
  `site-build` / `site-check`；`truss.project/project.json` 的 `plugins` 与 `workflows/page.json` 的引用一致
  （`project check .` OK，3 个文件）。
- `plugin.py` 的 `run()`：`subprocess.run(args, cwd=root, env=..., timeout=900, capture_output=True)`；
  不拼 shell；失败时 `checked()` 取 stderr/stdout 前 2000 字抛 RuntimeError；输出尾部截 8000。
- `site-build` 顺序：`build_site.py` → `python -m mkdocs build --strict`；`site-check` 跑 `check_site.py`。
- `find_root` 的缺陷见 CR-211；其余未见命令注入/路径拼接问题（参数都是本插件目录内的固定脚本路径）。

### 插件目录改名 / `tools/` 清空

- 顶层 `plugins/` → `truss-plugins/`，目录加 `timeooout-` 前缀；`tools/*` 移入
  `truss-plugins/timeooout-dev-workflow/scripts/` 与 `truss-plugins/timeooout-site-workflow/`。
- 全仓 grep：除 ROADMAP 变更记录与 `.devnote`/`.codereview` 历史快照外，没有残留的
  `plugins/dev-workflow` / `tools/build_site.py` 等旧路径；CI / 自检脚本的入口路径已同步
  （`repo_workflow_selfcheck.py`、`roundselfcheck/main.go` 的改动）。
- `cmd/truss/project_templates.go` 的 `go:embed` 路径同步为 `workflows/default.json`；模板测试通过。
- 运行时数据目录 `.truss/plugins` 与 HTTP `/v1/plugins` 未改名（ROADMAP 已说明，属预期）。
