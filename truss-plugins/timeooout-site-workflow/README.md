# site-workflow Python 插件

> 本插件只用于 Truss 仓库文档站（Pages / CONTRIBUTING）的构建与校验，**不再随 `truss.exe` 内嵌**；
> `truss plugin install --builtin site-workflow` 已移除。需要时按下面步骤从源码构建安装，或作为普通项目插件分发。

页面会话的文档站构建与校验工具，把原来手工执行的三步包成两个插件工具。
构建脚本、校验脚本和 MkDocs hook 都随插件源码一起打包：

- `site-build`：运行插件自带的 `build_site.py`，然后 `mkdocs build --strict`；
- `site-check`：运行插件自带的 `check_site.py`。
- `site_sources.py`：仓库 `mkdocs.yml` 的 hook 入口，用于原地读取源文档页。

两个工具在项目根执行命令，优先使用根目录 `.venv` 下的 Python；也可以用环境变量
`TRUSS_SITE_PYTHON` 指定带 MkDocs 依赖的解释器。`truss.project/workflows/page.json`
里的 `site-build` 和 `site-check` 节点引用本插件。

## 构建与安装

构建插件包：

```powershell
truss build --target=python --out .truss/.temp truss-plugins/timeooout-site-workflow
```

启动 Truss 宿主后，把生成的 `.truss/.temp/site-workflow-python.zip` 以管理员令牌
POST 到宿主 `/v1/plugins/install`（与
`truss-plugins/timeooout-dev-workflow/scripts/repo_workflow_selfcheck.py` 的安装步骤相同）。
当前仓库本地已经装入 `.truss` 注册表，列表应显示 `site-workflow 1.1.8`。
项目 `truss.project/project.json` 的 `plugins` 需声明
`github.com/timeooout/site-workflow@1.1.8`，然后运行：

```powershell
truss project check .
truss run -workflow page .
```
