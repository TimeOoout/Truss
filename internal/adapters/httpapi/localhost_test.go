// 本文件（localhost_test.go）：Host 白名单中间件测试（DNS rebinding 加固）。
//
// truss: v2.2.0-alpha
package httpapi

import "testing"

func TestIsLocalHost(t *testing.T) {
	for _, h := range []string{"127.0.0.1", "127.0.0.1:7777", "localhost:7777", "[::1]:7777", "LOCALHOST"} {
		if !isLocalHost(h) {
			t.Errorf("%q 应被允许", h)
		}
	}
	for _, h := range []string{"", "evil.com", "127.0.0.1.evil.com", "localhost.evil.com:80", "[fe80::1]:7777"} {
		if isLocalHost(h) {
			t.Errorf("%q 应被拒绝", h)
		}
	}
}
