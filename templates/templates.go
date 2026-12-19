// Package templates 内嵌随 Truss 分发的浏览器演示模板。
//
// 演示页由 templates/demo-web/index.html 提供，宿主以同源 GET /demo/ 静态托管；
// 服务端只替换版本/数据目录占位符，**永远不注入 admin token**。
//
// truss: v2.2.0-alpha
package templates

import _ "embed"

// DemoIndexHTML 是 demo-web 的入口 HTML（单文件，无外部资源）。
//
//go:embed demo-web/index.html
var DemoIndexHTML []byte
