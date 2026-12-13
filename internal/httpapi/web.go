// 本文件（web.go）：把演示页嵌进二进制。
//
// go:embed 而不是运行时读文件：交付物保持单个 exe，拷到别的机器也能打开演示页。
//
// truss: v1.0.9-beta.5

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

// adminTokenPlaceholder 是页面里等待注入的占位符。
const (
	adminTokenPlaceholder = "__TRUSS_ADMIN_TOKEN__"
	versionPlaceholder    = "__TRUSS_VERSION__"
	dataDirPlaceholder    = "__TRUSS_DATA_DIR__"
)

// pageInfo 是渲染演示页时需要注入的运行期信息。
type pageInfo struct {
	Token   string
	Version string
	DataDir string
}

// handleIndex 返回演示页，并把管理员令牌注入占位符。
//
// 为什么可以直接注入：页面由本进程自己发，能访问 127.0.0.1 的进程本来就能读
// `<data>/admin.token`；跨站页面受同源策略保护，拿不到注入后的 HTML。
// 这样演示时不用手工粘贴，也不会把令牌暴露给远程站点。
func handleIndex(info pageInfo) http.HandlerFunc {
	page := string(indexHTML)
	page = strings.Replace(page, adminTokenPlaceholder, html.EscapeString(info.Token), 1)
	page = strings.Replace(page, versionPlaceholder, html.EscapeString(info.Version), 1)
	page = strings.Replace(page, dataDirPlaceholder, html.EscapeString(info.DataDir), 1)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// 演示页永远取最新构建版本，避免改完页面后浏览器还拿旧缓存。
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(page))
	}
}
