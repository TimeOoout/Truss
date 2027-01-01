// Package templates 内嵌随 Truss 分发的旧浏览器演示模板（历史/测试保留）。
//
// 模板来自 templates/demo-web/index.html；`/` 与 `/demo/` 已重定向到工作台 `/workbench/`，
// 宿主不再挂载演示页、也不再做服务端占位符替换（CR-396 已删除不可达的 handleDemo）。
// 模板内容仍保留作回归测试与历史参考，**永远不注入 admin token**。
//
// truss: v2.7.10-alpha
package templates

import _ "embed"

// DemoIndexHTML 是 demo-web 的入口 HTML（单文件，无外部资源）。
//
//go:embed demo-web/index.html
var DemoIndexHTML []byte
