// 本文件（http_server_test.go）：Host HTTP server 超时配置与优雅关闭独立测试。
//
// truss: v2.5.8-alpha

package host

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestNewHTTPServerConfig(t *testing.T) {
	srv := NewHTTPServer(http.NotFoundHandler())
	if srv.ReadHeaderTimeout != 5*time.Second || srv.ReadTimeout != 30*time.Second ||
		srv.WriteTimeout != 60*time.Second || srv.IdleTimeout != 120*time.Second || srv.MaxHeaderBytes != 64<<10 {
		t.Fatalf("http server config wrong: %+v", srv)
	}
}

func TestServeHTTPGracefulShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := NewHTTPServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- ServeHTTP(ctx, srv, ln, 0, nil, nil) }()
	// 不用 keep-alive：服务端在响应后即可关闭连接，避免取消时仍有一条
	// 处于 active/idle 边界的连接拖住 Shutdown（慢 runner 上会超出测试等待）。
	client := &http.Client{
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
		Timeout:   3 * time.Second,
	}
	resp, err := client.Get("http://" + ln.Addr().String())
	if err != nil {
		cancel()
		t.Fatalf("GET server: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	client.CloseIdleConnections()
	if string(body) != "ok" {
		cancel()
		t.Fatalf("response = %q", body)
	}
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("ServeHTTP on cancellation = %v", err)
		}
	// 等待上限必须大于 ServeHTTP 内部 5s 的优雅关闭预算，否则慢 CI 会误报；
	// 正常路径在 Shutdown 完成后立即返回。
	case <-time.After(10 * time.Second):
		t.Fatal("ServeHTTP did not return after cancellation")
	}
}
