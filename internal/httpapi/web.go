package httpapi

import (
	_ "embed"
	"net/http"
)

// indexHTML 是演示页。用 go:embed 打进二进制，
// 这样交付物仍然只有一个 exe，拷到别的机器上也能直接打开演示页。
//
//go:embed web/index.html
var indexHTML []byte

// handleIndex 返回演示页。
//
// 这一页只是**演示壳**，不是产品 UI：产品形态的界面在项目范围之外，
// 它的作用是让人在浏览器里点几下，直观看到 Gate 的判定与修复过程。
func handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// 演示页永远取最新构建版本，避免改完页面后浏览器还拿旧缓存。
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(indexHTML)
}
