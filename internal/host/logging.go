// 本文件（logging.go）：Host 最外层 HTTP 访问日志与 panic 捕获中间件。
//
// truss: v2.5.8-alpha
package host

import (
	"net/http"
	"runtime/debug"
	"time"

	"github.com/TimeOoout/truss/internal/support/logging"
)

// withLogging 记录每个请求，并在 panic 时写崩溃现场。
//
// 放在最外层而不是 httpapi 里：这一层能看到"所有"请求，包括将来可能加进来的
// 静态资源与 SSE；而 httpapi 只该关心业务路由。
func WithLogging(l *logging.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		defer func() {
			if v := recover(); v != nil {
				_ = l.Crash(v, debug.Stack())
				l.Error("http.panic", map[string]any{"method": r.Method, "path": r.URL.Path})
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			l.Info("http.request", map[string]any{
				"method": r.Method,
				"path":   r.URL.Path,
				"ms":     time.Since(start).Milliseconds(),
			})
		}()

		next.ServeHTTP(w, r)
	})
}
