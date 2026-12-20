# demo-web 演示模板

独立演示页（单文件 HTML，无外部依赖）；由宿主 `GET /demo/` 同源托管（源码在本目录，`templates/templates.go` 用 go:embed 打进 exe）。
页面里的管理员令牌输入由用户手填，仅存 `sessionStorage`；**服务端 HTML 永远不注入 admin token**。

旧的内嵌 `/` 页面已删除：`GET /` 302 到 `/demo/`。`truss-plugins/timeooout-dev-workflow/scripts/build_template_dist.py` 也会把本目录打进分发包。
