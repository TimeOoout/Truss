// Package httpapi 只负责 HTTP 编解码与路由分发，不承载任何业务逻辑。
//
// 这是 CONVENTIONS.md 里定下的第三条纪律：handler 只做「解码 → 调用 → 编码」，
// 业务规则一律下沉到 internal/gate、internal/repair 等包。
//
// v1 使用标准库 net/http 而不是 Web 框架：本服务的路由只有 4 个、流量来自本机界面
// （当前是内嵌演示页，M16 会换成官方 UI），框架带来的路由性能优势在这里毫无意义，
// 却会引入 HTTP/3、BSON、validator 等一整套用不到的依赖（实测让二进制从 8 MB 涨到 14 MB）。
//
// milestone: M1
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// NewRouter 构造框架对外的 HTTP 路由。
//
// 这里只做「注册」：把路径映射到 handler，不包含任何业务判断。
// 返回 http.Handler 而不是具体类型，是为了让调用方（app）不依赖实现细节，
// 将来换实现也不用改上层。
func NewRouter(version string) http.Handler {
	mux := http.NewServeMux()

	// 演示页：浏览器打开根路径即可操作，无需任何前端构建。
	mux.HandleFunc("GET /{$}", handleIndex)

	// 健康检查：给托盘、外部探活和运维用。
	// 不挂 /v1 前缀，因为它描述的是进程本身，不是业务资源。
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":  "ok",
			"version": version,
		})
	})

	// 插件列表与依赖图。目前返回空数组，等 internal/registry 落地后填充（ROADMAP M4）。
	// 用 []any{} 而不是 nil：nil 会序列化成 null，调用方还要额外判空。
	mux.HandleFunc("GET /v1/plugins", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"plugins": []any{},
		})
	})

	// 安装前校验：把一批清单交给 TrussGate，拿回结构化诊断。
	// 安装流程（ROADMAP M4）会复用同一套规则，保证「接口里查到的」与
	// 「安装时真正执行的」是同一份逻辑。
	mux.HandleFunc("POST /v1/check", handleCheck)

	// 带预算的修复：在校验的基础上生成修复计划并返回修好的清单。
	mux.HandleFunc("POST /v1/repair", handleRepair)

	// 包一层 panic 恢复，保证单个 handler 出错不会打垮整个进程。
	// 对插件宿主来说这条尤其重要：插件的错误不能传染给框架。
	return recoverMiddleware(mux)
}

// recoverMiddleware 捕获 handler 里的 panic，转成 500 响应。
//
// 标准库没有内置这个能力（框架通常自带），所以自己写一个——只有十行，
// 比为一个功能引入整个框架划算。
func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("httpapi: handler panic", "path", r.URL.Path, "panic", rec)
				writeJSON(w, http.StatusInternalServerError, map[string]any{
					"error": "internal error",
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// writeJSON 是唯一的响应出口。
//
// 统一出口的好处：Content-Type、HTML 转义策略、编码错误处理只在一处定义，
// 不会出现「这个接口转义了、那个没转义」的不一致。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	enc := json.NewEncoder(w)

	// 关掉 HTML 转义：默认会把 > < & 编码成 \u003e 之类。
	// 我们的响应里会出现 ">=2.0.0" 这样的版本范围，转义后人类完全没法读。
	// 这是 JSON API 而不是嵌入 HTML 的场景，关掉是安全的。
	enc.SetEscapeHTML(false)

	if err := enc.Encode(v); err != nil {
		// 此时响应头已经发出，无法再改状态码，只能记录日志。
		slog.Error("httpapi: 编码响应失败", "err", err)
	}
}
