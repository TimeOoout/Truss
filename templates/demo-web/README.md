# demo-web 演示模板（历史/测试保留）

旧的内嵌演示页（单文件 HTML，无外部依赖；源码在本目录，`templates/templates.go` 用 go:embed 打进 exe）。
当前 `GET /` 与 `GET /demo/` 都重定向到工作台 `/workbench/`，插件 Web UI 走 `/ui/<plugin>/`；宿主不再挂载演示页，也没有 `handleDemo` 入口（旧入口已删除），本模板仅保留作模板内容回归测试与历史参考。

页面里的管理员令牌输入由用户手填，仅存 `sessionStorage`；**服务端 HTML 永远不注入 admin token**。`truss-plugins/timeooout-dev-workflow/scripts/build_template_dist.py` 仍会把本目录打进分发包。
