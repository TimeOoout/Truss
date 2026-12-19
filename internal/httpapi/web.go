// 本文件（web.go）：内嵌演示模板（templates/demo-web）的 HTTP 入口 GET /demo/。
//
// 页面来自 templates.DemoIndexHTML（go:embed 在 templates 包）；服务端只替换版本/数据目录占位符，
// **不再注入 admin token**：页面里的管理员令牌输入由用户手填，仅存浏览器 sessionStorage。
// GET / 302 到 /demo/；旧的内嵌控制台页不再单独维护。
//
// truss: v2.2.0-alpha
package httpapi

import (
	"html"
	"net/http"
	"strings"

	"github.com/TimeOoout/truss/templates"
)

const (
	versionPlaceholder = "__TRUSS_VERSION__"
	dataDirPlaceholder = "__TRUSS_DATA_DIR__"
)

// pageInfo 是渲染演示页时需要注入的运行期信息（不含 token）。
type pageInfo struct {
	Version string
	DataDir string
}

// handleDemo 返回独立演示模板页（同源 /demo/），只替换版本与数据目录。
func handleDemo(info pageInfo) http.HandlerFunc {
	page := string(templates.DemoIndexHTML)
	page = strings.Replace(page, versionPlaceholder, html.EscapeString(info.Version), 1)
	page = strings.Replace(page, dataDirPlaceholder, html.EscapeString(info.DataDir), 1)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(page))
	}
}
