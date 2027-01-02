// 本文件（local_auth.go）：0117 本机免登录的请求判定（只用于自动建立受保护会话）。
//
// 本机判定 = RemoteAddr 为回环地址 + Host 通过 LocalHostOnly 白名单 + 无代理转发头
// + 浏览器同源信号（Sec-Fetch-Site/Origin，阻止跨站页面触发自动建会话）。
// 该判定只决定「是否可自动签发会话」；已有会话的鉴权、写请求的 Origin + CSRF、
// 插件 UI 的 cookie/CSRF/asset token 语义全部保持原样，绝不把 loopback 直接当管理员。
//
// truss: v2.7.11-alpha
package httpapi

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// localAuthForwardHeaders 是出现即按「经代理/转发」处理的请求头。
// 即使值是空字符串，只要请求里带了这些头，就不自动建立本机会话。
var localAuthForwardHeaders = []string{
	"Forwarded",
	"X-Forwarded-For",
	"X-Forwarded-Host",
	"X-Forwarded-Proto",
	"X-Forwarded-Port",
	"X-Forwarded-Server",
	"X-Forwarded-Prefix",
	"X-Forwarded-Ssl",
	"X-Forwarded-Scheme",
	"X-Real-IP",
	"X-Client-IP",
	"CF-Connecting-IP",
	"True-Client-IP",
	"X-Original-Forwarded-For",
	"X-Original-URL",
	"X-Original-Host",
	"X-Rewrite-URL",
	"Via",
}

// localNoAuthRequest 判断请求是否满足本机免登录的「本机访问」条件。
//
// Host 在真实服务里已由 LocalHostOnly 拦截；这里再次校验，既做纵深防御，
// 也让未包 LocalHostOnly 的调用方（测试、嵌入）不会误开自动会话。
func localNoAuthRequest(r *http.Request) bool {
	if r == nil || !isLocalHost(r.Host) || !isLoopbackRemoteAddr(r.RemoteAddr) {
		return false
	}
	for _, name := range localAuthForwardHeaders {
		if len(r.Header.Values(name)) > 0 {
			return false
		}
	}
	return true
}

// localNoAuthAllowed 在开关、本机请求判定与浏览器同源信号之上给出最终结论：
// -require-local-auth 为 true 时永远不自动登录。
//
// 跨站页面（例如任意网页 fetch 127.0.0.1）同样可能从回环地址发起请求，因此自动
// 建立会话还必须确认浏览器同源信号（P1-2）：
//   - Sec-Fetch-Site 缺失（curl/旧浏览器/测试）允许；same-origin / none 允许；
//     cross-site / same-site 及未知值拒绝；
//   - 带 Origin 时必须与当前请求同源（scheme + Host，Host 大小写归一）；Origin:null 拒绝。
func localNoAuthAllowed(r *http.Request, requireLocalAuth bool) bool {
	if requireLocalAuth || !localNoAuthRequest(r) {
		return false
	}
	return browserSameOriginSignal(r)
}

// browserSameOriginSignal 校验自动建立会话时的浏览器同源信号。
// 非浏览器客户端（curl/测试）通常不带这些头，按缺失允许。
func browserSameOriginSignal(r *http.Request) bool {
	if r == nil {
		return false
	}
	for _, raw := range r.Header.Values("Sec-Fetch-Site") {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "same-origin", "none":
		default:
			return false
		}
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	if origin == "null" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.User != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if !strings.EqualFold(u.Host, strings.TrimSpace(r.Host)) {
		return false
	}
	wantScheme := "http"
	if r.TLS != nil {
		wantScheme = "https"
	}
	return u.Scheme == wantScheme
}

// isLoopbackRemoteAddr 只接受 127.0.0.0/8 与 ::1（含 IPv4-mapped 写法）。
// 生产 HTTP 服务总是给 host:port；兼容测试/嵌入里的裸 IP。
func isLoopbackRemoteAddr(remoteAddr string) bool {
	host := strings.TrimSpace(remoteAddr)
	if host == "" {
		return false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if i := strings.IndexByte(host, '%'); i >= 0 {
		host = host[:i]
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
