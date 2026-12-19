// 本文件（web.go）：把演示页嵌进二进制。
//
// go:embed 而不是运行时读文件：交付物保持单个 exe，拷到别的机器也能打开演示页。
//
// truss: v1.0.9-beta

package httpapi

import (
	_ "embed"
	"html"
	"net/http"
	"strings"
)

// indexHTML 是演示页。用 go:embed 打进二进制，
// 这样交付物仍然只有一个 exe，拷到别的机器上也能直接打开演示页。
//
//go:embed web/index.html
var indexHTML []byte

const (
	versionPlaceholder = "__TRUSS_VERSION__"
	dataDirPlaceholder = "__TRUSS_DATA_DIR__"
)

// pageInfo 是渲染演示页时需要注入的运行期信息。
type pageInfo struct {
	Version string
	DataDir string
}

// handleIndex 返回演示页，只注入版本与数据目录，**不再注入 admin token**。
// 页面里的管理员令牌输入框由用户手动粘贴，放到浏览器 sessionStorage；服务端 HTML 永远不含令牌
// （Host 白名单只是 DNS rebinding 加固，不能替代不把全权 token 写进页面）。
func handleIndex(info pageInfo) http.HandlerFunc {
	page := string(indexHTML)
	page = strings.Replace(page, versionPlaceholder, html.EscapeString(info.Version), 1)
	page = strings.Replace(page, dataDirPlaceholder, html.EscapeString(info.DataDir), 1)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// 演示页永远取最新构建版本，避免改完页面后浏览器还拿旧缓存。
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(page))
	}
}
