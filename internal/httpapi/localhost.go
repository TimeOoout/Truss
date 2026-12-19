// 本文件（localhost.go）：本地 HTTP 服务的 Host 白名单中间件（DNS rebinding 加固）。
//
// 演示页不再注入 admin.token（用户手动粘贴，sessionStorage）；Host 白名单仍用于防止 DNS rebinding 与其他本机 Host 欺骗。
// 因此所有 HTTP 请求的 Host 仅允许 127.0.0.1 / localhost / [::1]（可带端口）。
//
// truss: v2.2.0-alpha
package httpapi

import (
	"net/http"
	"strings"
)

// LocalHostOnly 包装任意 handler：Host 不是本机回环名时返回 403。
func LocalHostOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLocalHost(r.Host) {
			http.Error(w, "host not allowed", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLocalHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" {
		return false
	}
	if strings.HasPrefix(host, "[") {
		if i := strings.Index(host, "]"); i > 0 {
			host = host[1:i]
		}
	} else if strings.Count(host, ":") == 1 {
		host = strings.SplitN(host, ":", 2)[0]
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	switch host {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}
